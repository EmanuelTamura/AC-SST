// Package audit registra la trazabilidad de operaciones (quién, qué, cuándo, desde dónde).
package audit

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"acsst/internal/platform/database"
	"acsst/internal/platform/httpx"
)

// Actor identifica a quien realiza la operación.
type Actor struct {
	UserID int64
	Email  string
	IP     string
}

type Entry struct {
	ID        int64           `json:"id" db:"id"`
	UserID    *int64          `json:"user_id" db:"user_id"`
	UserEmail string          `json:"user_email" db:"user_email"`
	Action    string          `json:"action" db:"action"`
	Entity    string          `json:"entity" db:"entity"`
	EntityID  string          `json:"entity_id" db:"entity_id"`
	Details   json.RawMessage `json:"details" db:"details"`
	IP        string          `json:"ip" db:"ip"`
	CreatedAt time.Time       `json:"created_at" db:"created_at"`
}

// Log inserta un registro de auditoría. Acepta un pool o una transacción, para que el
// registro se confirme o revierta junto con la operación auditada.
func Log(ctx context.Context, db database.DBTX, a Actor, action, entity string, entityID int64, details any) error {
	b, err := json.Marshal(details)
	if err != nil || details == nil {
		b = []byte("{}")
	}
	var uid *int64
	if a.UserID > 0 {
		uid = &a.UserID
	}
	_, err = db.Exec(ctx, `INSERT INTO audit_log (user_id, user_email, action, entity, entity_id, details, ip)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`, uid, a.Email, action, entity, strconv.FormatInt(entityID, 10), b, a.IP)
	if err != nil {
		slog.Error("no se pudo registrar auditoría", "action", action, "error", err)
	}
	return err
}

type Handler struct{ DB *database.DB }

// List devuelve el historial filtrable por entidad.
func (h Handler) List(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := h.DB.Pool.Query(r.Context(), `SELECT id, user_id, user_email, action, entity, entity_id, details, ip, created_at
		FROM audit_log
		WHERE ($1 = '' OR entity = $1) AND ($2 = '' OR entity_id = $2)
		ORDER BY id DESC LIMIT $3`, q.Get("entity"), q.Get("entity_id"), limit)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.ID, &e.UserID, &e.UserEmail, &e.Action, &e.Entity, &e.EntityID, &e.Details, &e.IP, &e.CreatedAt); err != nil {
			return err
		}
		out = append(out, e)
	}
	return httpx.OK(w, map[string]any{"data": out})
}
