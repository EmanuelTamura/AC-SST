// Package auth implementa autenticación (sesiones opacas en servidor), recuperación de
// contraseña, middlewares de protección de rutas y autorización por permisos.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"acsst/internal/modules/audit"
	"acsst/internal/platform/database"
	"acsst/internal/platform/httpx"
)

const CookieName = "acsst_session"

// Principal es el usuario autenticado de la solicitud.
type Principal struct {
	ID                 int64  `json:"id"`
	Email              string `json:"email"`
	FullName           string `json:"full_name"`
	Role               string `json:"role"`
	MustChangePassword bool   `json:"must_change_password"`
	viaCookie          bool
	ip                 string
}

func (p *Principal) Can(perm string) bool { return Can(p.Role, perm) }

func (p *Principal) Actor() audit.Actor {
	return audit.Actor{UserID: p.ID, Email: p.Email, IP: p.ip}
}

type ctxKey struct{}

func FromContext(ctx context.Context) *Principal {
	p, _ := ctx.Value(ctxKey{}).(*Principal)
	return p
}

func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, ctxKey{}, p)
}

type Service struct {
	DB           *database.DB
	SessionTTL   time.Duration
	CookieSecure bool
	AppBaseURL   string
	Production   bool
}

// ---------------------------------------------------------------------------
// Contraseñas
// ---------------------------------------------------------------------------

func HashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), 12)
	return string(b), err
}

// ValidatePasswordPolicy: mínimo 10 caracteres, con letras y números.
func ValidatePasswordPolicy(pw string) error {
	if len([]rune(pw)) < 10 {
		return httpx.BadRequest("La contraseña debe tener al menos 10 caracteres")
	}
	var letter, digit bool
	for _, c := range pw {
		if unicode.IsLetter(c) {
			letter = true
		}
		if unicode.IsDigit(c) {
			digit = true
		}
	}
	if !letter || !digit {
		return httpx.BadRequest("La contraseña debe combinar letras y números")
	}
	if len(pw) > 72 {
		return httpx.BadRequest("La contraseña no puede superar 72 bytes")
	}
	return nil
}

// RandomPassword genera una contraseña robusta (para usuarios iniciales).
func RandomPassword() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b) + "9a"
}

func newToken() (token, hash string) {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, hashToken(token)
}

func hashToken(t string) string {
	s := sha256.Sum256([]byte(t))
	return hex.EncodeToString(s[:])
}

// ---------------------------------------------------------------------------
// Sesiones
// ---------------------------------------------------------------------------

var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("acsst-dummy-password-1"), 12)

var errInvalidCredentials = httpx.Unauthorized("Correo o contraseña incorrectos")

func (s *Service) Login(ctx context.Context, email, password, ip, ua string) (string, *Principal, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	var (
		p          Principal
		hash       string
		active     bool
		lockedTill *time.Time
	)
	err := s.DB.Pool.QueryRow(ctx, `SELECT id, email, full_name, role_code, must_change_password, password_hash, active, locked_until
		FROM users WHERE email=$1`, email).Scan(&p.ID, &p.Email, &p.FullName, &p.Role, &p.MustChangePassword, &hash, &active, &lockedTill)
	if errors.Is(err, database.ErrNoRows) {
		// Comparación ficticia para igualar tiempos de respuesta.
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		audit.Log(ctx, s.DB.Pool, audit.Actor{Email: email, IP: ip}, "login_fallido", "auth", 0, map[string]any{"motivo": "usuario_inexistente"})
		return "", nil, errInvalidCredentials
	}
	if err != nil {
		return "", nil, err
	}
	if lockedTill != nil && lockedTill.After(time.Now()) {
		return "", nil, httpx.NewError(http.StatusTooManyRequests, "cuenta_bloqueada", "Cuenta bloqueada temporalmente por intentos fallidos. Intente más tarde.")
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		_, _ = s.DB.Pool.Exec(ctx, `UPDATE users SET failed_logins = failed_logins + 1,
			locked_until = CASE WHEN failed_logins + 1 >= 5 THEN now() + interval '15 minutes' ELSE locked_until END
			WHERE id=$1`, p.ID)
		audit.Log(ctx, s.DB.Pool, audit.Actor{UserID: p.ID, Email: email, IP: ip}, "login_fallido", "auth", p.ID, nil)
		return "", nil, errInvalidCredentials
	}
	if !active {
		return "", nil, httpx.Forbidden("Usuario desactivado")
	}
	token, th := newToken()
	if _, err := s.DB.Pool.Exec(ctx, `INSERT INTO sessions (user_id, token_hash, ip, user_agent, expires_at) VALUES ($1,$2,$3,$4,$5)`,
		p.ID, th, ip, truncate(ua, 300), time.Now().Add(s.SessionTTL)); err != nil {
		return "", nil, err
	}
	_, _ = s.DB.Pool.Exec(ctx, `UPDATE users SET failed_logins=0, locked_until=NULL, last_login_at=now() WHERE id=$1`, p.ID)
	p.ip = ip
	audit.Log(ctx, s.DB.Pool, p.Actor(), "login", "auth", p.ID, nil)
	return token, &p, nil
}

func (s *Service) Logout(ctx context.Context, token string) error {
	_, err := s.DB.Pool.Exec(ctx, `UPDATE sessions SET revoked_at=now() WHERE token_hash=$1 AND revoked_at IS NULL`, hashToken(token))
	return err
}

func (s *Service) principalFromToken(ctx context.Context, token string) (*Principal, error) {
	var p Principal
	err := s.DB.Pool.QueryRow(ctx, `SELECT u.id, u.email, u.full_name, u.role_code, u.must_change_password
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash=$1 AND s.revoked_at IS NULL AND s.expires_at > now() AND u.active`, hashToken(token)).
		Scan(&p.ID, &p.Email, &p.FullName, &p.Role, &p.MustChangePassword)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func tokenFrom(r *http.Request) (string, bool) {
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(h, "Bearer ")), false
	}
	if c, err := r.Cookie(CookieName); err == nil && c.Value != "" {
		return c.Value, true
	}
	return "", false
}

// Authenticate exige una sesión válida. Para sesiones por cookie y métodos que
// modifican datos exige además la cabecera X-ACSST-Client (mitigación CSRF: una
// cabecera personalizada obliga a una verificación CORS previa).
func (s *Service) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, viaCookie := tokenFrom(r)
		if token == "" {
			httpx.WriteError(w, r, httpx.Unauthorized("Debe iniciar sesión"))
			return
		}
		p, err := s.principalFromToken(r.Context(), token)
		if err != nil {
			httpx.WriteError(w, r, httpx.Unauthorized("Sesión inválida o expirada"))
			return
		}
		if viaCookie && r.Method != http.MethodGet && r.Method != http.MethodHead && r.Header.Get("X-ACSST-Client") == "" {
			httpx.WriteError(w, r, httpx.Forbidden("Falta la cabecera X-ACSST-Client"))
			return
		}
		p.viaCookie = viaCookie
		p.ip = httpx.ClientIP(r)
		next.ServeHTTP(w, r.WithContext(WithPrincipal(r.Context(), p)))
	})
}

// Require envuelve un handler exigiendo un permiso (se usa dentro de Authenticate).
func Require(perm string, h httpx.HandlerFunc) http.Handler {
	return httpx.HandlerFunc(func(w http.ResponseWriter, r *http.Request) error {
		p := FromContext(r.Context())
		if p == nil {
			return httpx.Unauthorized("Debe iniciar sesión")
		}
		if perm != "" && !p.Can(perm) {
			return httpx.Forbidden("No tiene permisos para esta operación")
		}
		if p.MustChangePassword && perm != "" {
			return httpx.NewError(http.StatusForbidden, "cambio_contrasena_requerido", "Debe cambiar su contraseña antes de continuar")
		}
		return h(w, r)
	})
}

// ---------------------------------------------------------------------------
// Recuperación de contraseña
// ---------------------------------------------------------------------------

// CreateResetToken genera un enlace de restablecimiento válido por 1 hora.
func (s *Service) CreateResetToken(ctx context.Context, userID int64) (string, error) {
	token, th := newToken()
	_, err := s.DB.Pool.Exec(ctx, `INSERT INTO password_resets (user_id, token_hash, expires_at) VALUES ($1,$2, now() + interval '1 hour')`, userID, th)
	if err != nil {
		return "", err
	}
	return s.AppBaseURL + "/admin/restablecer?token=" + token, nil
}

func (s *Service) RequestReset(ctx context.Context, email, ip string) {
	var id int64
	err := s.DB.Pool.QueryRow(ctx, `SELECT id FROM users WHERE email=$1 AND active`, strings.ToLower(strings.TrimSpace(email))).Scan(&id)
	if err != nil {
		return // respuesta genérica: no revelar si el correo existe
	}
	link, err := s.CreateResetToken(ctx, id)
	if err != nil {
		slog.Error("no se pudo crear token de recuperación", "error", err)
		return
	}
	audit.Log(ctx, s.DB.Pool, audit.Actor{UserID: id, Email: email, IP: ip}, "recuperacion_solicitada", "user", id, nil)
	// No hay servidor de correo configurado: en desarrollo el enlace se escribe en el log.
	// En producción el enlace nunca se registra; el administrador puede generarlo desde
	// Gestión de usuarios y entregarlo por un canal seguro (o integrar un servicio SMTP).
	if !s.Production {
		slog.Info("ENLACE DE RECUPERACIÓN (solo desarrollo)", "email", email, "link", link)
	}
}

func (s *Service) ResetPassword(ctx context.Context, token, newPassword string) error {
	if err := ValidatePasswordPolicy(newPassword); err != nil {
		return err
	}
	hash, err := HashPassword(newPassword)
	if err != nil {
		return err
	}
	return s.DB.WithTx(ctx, func(tx pgx.Tx) error {
		var resetID, userID int64
		err := tx.QueryRow(ctx, `SELECT id, user_id FROM password_resets WHERE token_hash=$1 AND used_at IS NULL AND expires_at > now() FOR UPDATE`, hashToken(token)).Scan(&resetID, &userID)
		if err != nil {
			return httpx.BadRequest("Enlace de recuperación inválido o expirado")
		}
		if _, err := tx.Exec(ctx, `UPDATE password_resets SET used_at=now() WHERE id=$1`, resetID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET password_hash=$1, must_change_password=false, failed_logins=0, locked_until=NULL, updated_at=now() WHERE id=$2`, hash, userID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`, userID); err != nil {
			return err
		}
		return audit.Log(ctx, tx, audit.Actor{UserID: userID}, "contrasena_restablecida", "user", userID, nil)
	})
}

func (s *Service) ChangePassword(ctx context.Context, p *Principal, current, next string) error {
	var hash string
	if err := s.DB.Pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE id=$1`, p.ID).Scan(&hash); err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(current)) != nil {
		return httpx.BadRequest("La contraseña actual no es correcta")
	}
	if current == next {
		return httpx.BadRequest("La nueva contraseña debe ser diferente de la actual")
	}
	if err := ValidatePasswordPolicy(next); err != nil {
		return err
	}
	newHash, err := HashPassword(next)
	if err != nil {
		return err
	}
	if _, err := s.DB.Pool.Exec(ctx, `UPDATE users SET password_hash=$1, must_change_password=false, updated_at=now() WHERE id=$2`, newHash, p.ID); err != nil {
		return err
	}
	return audit.Log(ctx, s.DB.Pool, p.Actor(), "contrasena_cambiada", "user", p.ID, nil)
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// ---------------------------------------------------------------------------
// Handlers HTTP
// ---------------------------------------------------------------------------

func (s *Service) setCookie(w http.ResponseWriter, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: token, Path: "/", HttpOnly: true, Secure: s.CookieSecure,
		SameSite: http.SameSiteStrictMode, MaxAge: maxAge,
	})
}

func (s *Service) HandleLogin(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	v := httpx.NewValidator()
	v.Required("email", in.Email)
	v.Required("password", in.Password)
	if err := v.Err(); err != nil {
		return err
	}
	token, p, err := s.Login(r.Context(), in.Email, in.Password, httpx.ClientIP(r), r.UserAgent())
	if err != nil {
		return err
	}
	s.setCookie(w, token, int(s.SessionTTL.Seconds()))
	return httpx.OK(w, map[string]any{
		"token":       token, // para clientes API (Postman, integraciones); el navegador usa la cookie HttpOnly
		"expires_in":  int(s.SessionTTL.Seconds()),
		"user":        p,
		"permissions": PermissionsOf(p.Role),
	})
}

func (s *Service) HandleLogout(w http.ResponseWriter, r *http.Request) error {
	if token, _ := tokenFrom(r); token != "" {
		_ = s.Logout(r.Context(), token)
	}
	if p := FromContext(r.Context()); p != nil {
		audit.Log(r.Context(), s.DB.Pool, p.Actor(), "logout", "auth", p.ID, nil)
	}
	s.setCookie(w, "", -1)
	return httpx.NoContent(w)
}

func (s *Service) HandleMe(w http.ResponseWriter, r *http.Request) error {
	p := FromContext(r.Context())
	return httpx.OK(w, map[string]any{"user": p, "permissions": PermissionsOf(p.Role)})
}

func (s *Service) HandleForgot(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Email string `json:"email"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	s.RequestReset(r.Context(), in.Email, httpx.ClientIP(r))
	return httpx.OK(w, map[string]string{"message": "Si el correo está registrado, se generó un enlace de recuperación válido por 1 hora."})
}

func (s *Service) HandleReset(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := s.ResetPassword(r.Context(), in.Token, in.Password); err != nil {
		return err
	}
	return httpx.OK(w, map[string]string{"message": "Contraseña actualizada. Inicie sesión nuevamente."})
}

func (s *Service) HandleChangePassword(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Current string `json:"current_password"`
		New     string `json:"new_password"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := s.ChangePassword(r.Context(), FromContext(r.Context()), in.Current, in.New); err != nil {
		return err
	}
	return httpx.OK(w, map[string]string{"message": "Contraseña actualizada"})
}
