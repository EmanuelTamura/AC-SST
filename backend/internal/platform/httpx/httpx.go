// Package httpx contiene utilidades HTTP compartidas: respuestas JSON, errores tipados,
// validación de entradas y middlewares transversales.
package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"acsst/internal/platform/database"
)

// Error es un error de negocio con código HTTP asociado.
type Error struct {
	Status  int               `json:"-"`
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

func (e *Error) Error() string { return e.Message }

func NewError(status int, code, msg string) *Error {
	return &Error{Status: status, Code: code, Message: msg}
}
func BadRequest(msg string) *Error { return NewError(http.StatusBadRequest, "solicitud_invalida", msg) }
func NotFound(msg string) *Error   { return NewError(http.StatusNotFound, "no_encontrado", msg) }
func Forbidden(msg string) *Error  { return NewError(http.StatusForbidden, "acceso_denegado", msg) }
func Conflict(msg string) *Error   { return NewError(http.StatusConflict, "conflicto", msg) }
func Unauthorized(msg string) *Error {
	return NewError(http.StatusUnauthorized, "no_autenticado", msg)
}

// HandlerFunc es un handler que devuelve error; Wrap lo traduce a respuesta JSON.
type HandlerFunc func(w http.ResponseWriter, r *http.Request) error

func (h HandlerFunc) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := h(w, r); err != nil {
		WriteError(w, r, err)
	}
}

func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	var e *Error
	switch {
	case errors.As(err, &e):
	case errors.Is(err, database.ErrNoRows):
		e = NotFound("Registro no encontrado")
	case database.IsUniqueViolation(err):
		e = Conflict("Ya existe un registro con esos datos únicos")
	case database.IsFKViolation(err):
		e = Conflict("La operación viola una relación entre registros (referencia inexistente o registro en uso)")
	case database.IsCheckViolation(err):
		e = BadRequest("Algún valor no cumple las reglas de validación del sistema")
	default:
		slog.Error("error interno", "method", r.Method, "path", r.URL.Path, "error", err)
		e = NewError(http.StatusInternalServerError, "error_interno", "Error interno del servidor")
	}
	JSON(w, e.Status, map[string]any{"error": e})
}

func JSON(w http.ResponseWriter, status int, v any) error {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return nil
	}
	return json.NewEncoder(w).Encode(v)
}

func OK(w http.ResponseWriter, v any) error      { return JSON(w, http.StatusOK, v) }
func Created(w http.ResponseWriter, v any) error { return JSON(w, http.StatusCreated, v) }
func NoContent(w http.ResponseWriter) error {
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// Decode lee un cuerpo JSON (máx. 1 MiB) en dst.
func Decode(r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return BadRequest("JSON inválido: " + err.Error())
	}
	return nil
}

// PathID obtiene un identificador numérico positivo de la ruta.
func PathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id <= 0 {
		return 0, BadRequest("Identificador inválido: " + name)
	}
	return id, nil
}

// QueryInt64 obtiene un parámetro numérico opcional de la consulta.
func QueryInt64(r *http.Request, name string) (*int64, error) {
	v := strings.TrimSpace(r.URL.Query().Get(name))
	if v == "" {
		return nil, nil
	}
	id, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return nil, BadRequest("Parámetro numérico inválido: " + name)
	}
	return &id, nil
}

// QueryDate obtiene una fecha opcional (YYYY-MM-DD).
func QueryDate(r *http.Request, name string) (*time.Time, error) {
	v := strings.TrimSpace(r.URL.Query().Get(name))
	if v == "" {
		return nil, nil
	}
	t, err := time.Parse("2006-01-02", v)
	if err != nil {
		return nil, BadRequest("Fecha inválida (use AAAA-MM-DD): " + name)
	}
	return &t, nil
}

// Dataset interpreta el parámetro ?dataset=real|demo (por defecto real). Los datos del
// caso demostrativo nunca se mezclan con los registros reales en listados ni indicadores.
func Dataset(r *http.Request) (isDemo bool, err error) {
	switch r.URL.Query().Get("dataset") {
	case "", "real":
		return false, nil
	case "demo":
		return true, nil
	}
	return false, BadRequest("dataset debe ser 'real' o 'demo'")
}

// ---------------------------------------------------------------------------
// Validación
// ---------------------------------------------------------------------------

type Validator struct{ fields map[string]string }

func NewValidator() *Validator { return &Validator{fields: map[string]string{}} }

func (v *Validator) Add(field, msg string) {
	if _, ok := v.fields[field]; !ok {
		v.fields[field] = msg
	}
}

func (v *Validator) Required(field, value string) {
	if strings.TrimSpace(value) == "" {
		v.Add(field, "Campo obligatorio")
	}
}

func (v *Validator) MaxLen(field, value string, n int) {
	if utf8.RuneCountInString(value) > n {
		v.Add(field, fmt.Sprintf("Máximo %d caracteres", n))
	}
}

func (v *Validator) OneOf(field, value string, allowed ...string) {
	for _, a := range allowed {
		if value == a {
			return
		}
	}
	v.Add(field, "Valor no permitido: "+value)
}

func (v *Validator) Check(ok bool, field, msg string) {
	if !ok {
		v.Add(field, msg)
	}
}

// ErrWith devuelve un error de validación con un único campo.
func (v *Validator) ErrWith(field, msg string) error {
	v.Add(field, msg)
	return v.Err()
}

func (v *Validator) Err() error {
	if len(v.fields) == 0 {
		return nil
	}
	return &Error{Status: http.StatusUnprocessableEntity, Code: "validacion", Message: "Revise los datos ingresados", Fields: v.fields}
}

// ParseDate interpreta AAAA-MM-DD.
func ParseDate(s string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(s))
	return t, err == nil
}

// ---------------------------------------------------------------------------
// Middlewares
// ---------------------------------------------------------------------------

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func Logger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: 200}
		next.ServeHTTP(rec, r)
		if strings.HasPrefix(r.URL.Path, "/api/") {
			slog.Info("http", "method", r.Method, "path", r.URL.Path, "status", rec.status, "ms", time.Since(start).Milliseconds())
		}
	})
}

func Recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rv := recover(); rv != nil {
				slog.Error("panic", "path", r.URL.Path, "panic", rv)
				WriteError(w, r, fmt.Errorf("panic: %v", rv))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Permissions-Policy", "camera=(self), geolocation=()")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

// CORS habilita orígenes explícitos (desarrollo con Vite). En producción el frontend
// se sirve desde el mismo origen y no se requiere CORS.
func CORS(origins []string) func(http.Handler) http.Handler {
	allowed := map[string]bool{}
	for _, o := range origins {
		allowed[o] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin != "" && allowed[origin] {
				h := w.Header()
				h.Set("Access-Control-Allow-Origin", origin)
				h.Set("Access-Control-Allow-Credentials", "true")
				h.Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-ACSST-Client")
				h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				h.Add("Vary", "Origin")
				if r.Method == http.MethodOptions {
					w.WriteHeader(http.StatusNoContent)
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ClientIP devuelve la IP del cliente (considera X-Forwarded-For del proxy inverso).
func ClientIP(r *http.Request) string {
	if xf := r.Header.Get("X-Forwarded-For"); xf != "" {
		return strings.TrimSpace(strings.Split(xf, ",")[0])
	}
	host := r.RemoteAddr
	if i := strings.LastIndex(host, ":"); i > 0 {
		host = host[:i]
	}
	return host
}
