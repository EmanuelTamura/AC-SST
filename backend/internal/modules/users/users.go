// Package users gestiona usuarios y roles (solo administradores).
package users

import (
	"net/http"
	"net/mail"
	"strings"
	"time"

	"acsst/internal/modules/audit"
	"acsst/internal/modules/auth"
	"acsst/internal/platform/database"
	"acsst/internal/platform/httpx"
)

type User struct {
	ID                 int64      `json:"id"`
	Email              string     `json:"email"`
	FullName           string     `json:"full_name"`
	Role               string     `json:"role"`
	RoleName           string     `json:"role_name"`
	Active             bool       `json:"active"`
	MustChangePassword bool       `json:"must_change_password"`
	LastLoginAt        *time.Time `json:"last_login_at"`
	CreatedAt          time.Time  `json:"created_at"`
}

type Handler struct {
	DB   *database.DB
	Auth *auth.Service
}

const userSelect = `SELECT u.id, u.email, u.full_name, u.role_code, r.name, u.active, u.must_change_password, u.last_login_at, u.created_at
	FROM users u JOIN roles r ON r.code = u.role_code`

func scanUser(row interface{ Scan(...any) error }) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Email, &u.FullName, &u.Role, &u.RoleName, &u.Active, &u.MustChangePassword, &u.LastLoginAt, &u.CreatedAt)
	return u, err
}

func (h Handler) Roles(w http.ResponseWriter, r *http.Request) error {
	rows, err := h.DB.Pool.Query(r.Context(), `SELECT code, name, description FROM roles ORDER BY code`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type role struct {
		Code        string   `json:"code"`
		Name        string   `json:"name"`
		Description string   `json:"description"`
		Permissions []string `json:"permissions"`
	}
	out := []role{}
	for rows.Next() {
		var ro role
		if err := rows.Scan(&ro.Code, &ro.Name, &ro.Description); err != nil {
			return err
		}
		ro.Permissions = auth.PermissionsOf(ro.Code)
		out = append(out, ro)
	}
	return httpx.OK(w, map[string]any{"data": out})
}

func (h Handler) List(w http.ResponseWriter, r *http.Request) error {
	rows, err := h.DB.Pool.Query(r.Context(), userSelect+` ORDER BY u.full_name`)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return err
		}
		out = append(out, u)
	}
	return httpx.OK(w, map[string]any{"data": out})
}

// Directory: lista mínima (id, nombre, rol) para asignar responsables y accesos.
func (h Handler) Directory(w http.ResponseWriter, r *http.Request) error {
	rows, err := h.DB.Pool.Query(r.Context(), `SELECT id, full_name, role_code FROM users WHERE active ORDER BY full_name`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type entry struct {
		ID       int64  `json:"id"`
		FullName string `json:"full_name"`
		Role     string `json:"role"`
	}
	out := []entry{}
	for rows.Next() {
		var e entry
		if err := rows.Scan(&e.ID, &e.FullName, &e.Role); err != nil {
			return err
		}
		out = append(out, e)
	}
	return httpx.OK(w, map[string]any{"data": out})
}

type input struct {
	Email    string `json:"email"`
	FullName string `json:"full_name"`
	Role     string `json:"role"`
	Active   *bool  `json:"active"`
	Password string `json:"password"`
}

func (in *input) validate(creating bool) error {
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.FullName = strings.TrimSpace(in.FullName)
	v := httpx.NewValidator()
	v.Required("full_name", in.FullName)
	v.MaxLen("full_name", in.FullName, 150)
	v.Check(auth.ValidRole(in.Role), "role", "Rol inválido")
	if creating {
		if _, err := mail.ParseAddress(in.Email); err != nil {
			v.Add("email", "Correo inválido")
		}
		if in.Password != "" {
			if err := auth.ValidatePasswordPolicy(in.Password); err != nil {
				v.Add("password", err.Error())
			}
		}
	}
	return v.Err()
}

// Create registra un usuario. Si no se indica contraseña se genera una temporal que
// se devuelve una única vez; el usuario deberá cambiarla en su primer acceso.
func (h Handler) Create(w http.ResponseWriter, r *http.Request) error {
	var in input
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(true); err != nil {
		return err
	}
	temp := ""
	if in.Password == "" {
		temp = auth.RandomPassword()
		in.Password = temp
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		return err
	}
	var id int64
	err = h.DB.Pool.QueryRow(r.Context(), `INSERT INTO users (email, full_name, password_hash, role_code, must_change_password)
		VALUES ($1,$2,$3,$4,true) RETURNING id`, in.Email, in.FullName, hash, in.Role).Scan(&id)
	if database.IsUniqueViolation(err) {
		return httpx.Conflict("Ya existe un usuario con ese correo")
	}
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	audit.Log(r.Context(), h.DB.Pool, p.Actor(), "crear", "user", id, map[string]any{"email": in.Email, "role": in.Role})
	u, err := scanUser(h.DB.Pool.QueryRow(r.Context(), userSelect+` WHERE u.id=$1`, id))
	if err != nil {
		return err
	}
	resp := map[string]any{"data": u}
	if temp != "" {
		resp["temporary_password"] = temp
	}
	return httpx.Created(w, resp)
}

func (h Handler) Update(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in input
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(false); err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	active := true
	if in.Active != nil {
		active = *in.Active
	}
	if id == p.ID && (!active || in.Role != auth.RoleAdmin) {
		return httpx.BadRequest("No puede desactivar ni quitar el rol de administrador a su propia cuenta")
	}
	tag, err := h.DB.Pool.Exec(r.Context(), `UPDATE users SET full_name=$1, role_code=$2, active=$3, updated_at=now() WHERE id=$4`,
		in.FullName, in.Role, active, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.NotFound("Usuario no encontrado")
	}
	if !active {
		_, _ = h.DB.Pool.Exec(r.Context(), `UPDATE sessions SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`, id)
	}
	audit.Log(r.Context(), h.DB.Pool, p.Actor(), "actualizar", "user", id, map[string]any{"role": in.Role, "active": active})
	u, err := scanUser(h.DB.Pool.QueryRow(r.Context(), userSelect+` WHERE u.id=$1`, id))
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"data": u})
}

// ResetLink genera un enlace de recuperación para entregarlo por un canal seguro.
func (h Handler) ResetLink(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var exists bool
	if err := h.DB.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1)`, id).Scan(&exists); err != nil || !exists {
		return httpx.NotFound("Usuario no encontrado")
	}
	link, err := h.Auth.CreateResetToken(r.Context(), id)
	if err != nil {
		return err
	}
	audit.Log(r.Context(), h.DB.Pool, auth.FromContext(r.Context()).Actor(), "generar_enlace_recuperacion", "user", id, nil)
	return httpx.OK(w, map[string]any{"reset_link": link, "expires_in_minutes": 60})
}
