// Package accidents gestiona el registro de accidentes laborales. Al registrar un
// accidente se abre su investigación en la misma transacción.
package accidents

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"acsst/internal/modules/audit"
	"acsst/internal/modules/auth"
	"acsst/internal/modules/catalogs"
	"acsst/internal/modules/organizations"
	"acsst/internal/platform/database"
	"acsst/internal/platform/httpx"
)

type Accident struct {
	ID                    int64     `json:"id"`
	Code                  string    `json:"code"`
	OccurredAt            time.Time `json:"occurred_at"`
	CompanyID             int64     `json:"company_id"`
	CompanyName           string    `json:"company_name"`
	AreaID                *int64    `json:"area_id"`
	AreaName              *string   `json:"area_name"`
	SpecificLocation      string    `json:"specific_location"`
	JobPosition           string    `json:"job_position"`
	WorkerID              *int64    `json:"worker_id"`
	Narrative             string    `json:"narrative"`
	Activity              string    `json:"activity"`
	Equipment             string    `json:"equipment"`
	EnvironmentConditions string    `json:"environment_conditions"`
	EventSequence         string    `json:"event_sequence"`
	Witnesses             string    `json:"witnesses"`
	AccidentType          string    `json:"accident_type"`
	InjuryType            string    `json:"injury_type"`
	BodyPart              string    `json:"body_part"`
	Severity              string    `json:"severity"`
	RestDays              int       `json:"rest_days"`
	IsDemo                bool      `json:"is_demo"`
	InvestigationID       int64     `json:"investigation_id"`
	InvestigationStatus   string    `json:"investigation_status"`
	CreatedAt             time.Time `json:"created_at"`
	UpdatedAt             time.Time `json:"updated_at"`

	Worker *organizations.Worker `json:"worker,omitempty"`
}

type Handler struct {
	DB    *database.DB
	Guard auth.Guard
}

const baseSelect = `SELECT a.id, a.code, a.occurred_at, a.company_id, c.name, a.area_id, ar.name, a.specific_location, a.job_position,
	a.worker_id, a.narrative, a.activity, a.equipment, a.environment_conditions, a.event_sequence, a.witnesses,
	a.accident_type, a.injury_type, a.body_part, a.severity, a.rest_days, a.is_demo, i.id, i.status, a.created_at, a.updated_at
	FROM accidents a
	JOIN companies c ON c.id = a.company_id
	LEFT JOIN areas ar ON ar.id = a.area_id
	JOIN investigations i ON i.accident_id = a.id`

func scan(row pgx.Row) (Accident, error) {
	var a Accident
	err := row.Scan(&a.ID, &a.Code, &a.OccurredAt, &a.CompanyID, &a.CompanyName, &a.AreaID, &a.AreaName, &a.SpecificLocation,
		&a.JobPosition, &a.WorkerID, &a.Narrative, &a.Activity, &a.Equipment, &a.EnvironmentConditions, &a.EventSequence,
		&a.Witnesses, &a.AccidentType, &a.InjuryType, &a.BodyPart, &a.Severity, &a.RestDays, &a.IsDemo,
		&a.InvestigationID, &a.InvestigationStatus, &a.CreatedAt, &a.UpdatedAt)
	return a, err
}

// Get obtiene un accidente con los datos del trabajador según permisos.
func Get(ctx context.Context, db database.DBTX, p *auth.Principal, id int64) (*Accident, error) {
	a, err := scan(db.QueryRow(ctx, baseSelect+` WHERE a.id=$1`, id))
	if err != nil {
		return nil, err
	}
	if a.WorkerID != nil {
		var wk organizations.Worker
		err := db.QueryRow(ctx, `SELECT w.id, w.company_id, w.area_id, ar.name, w.document_number, w.full_name, w.job_title, w.birth_date, w.hire_date, w.phone
			FROM workers w LEFT JOIN areas ar ON ar.id=w.area_id WHERE w.id=$1`, *a.WorkerID).
			Scan(&wk.ID, &wk.CompanyID, &wk.AreaID, &wk.AreaName, &wk.DocumentNumber, &wk.FullName, &wk.JobTitle, &wk.BirthDate, &wk.HireDate, &wk.Phone)
		if err == nil {
			if !p.Can(auth.PermWorkersSensitive) {
				wk.Mask()
			}
			a.Worker = &wk
		}
	}
	return &a, nil
}

func (h Handler) List(w http.ResponseWriter, r *http.Request) error {
	p := auth.FromContext(r.Context())
	demo, err := httpx.Dataset(r)
	if err != nil {
		return err
	}
	companyID, err := httpx.QueryInt64(r, "company_id")
	if err != nil {
		return err
	}
	areaID, err := httpx.QueryInt64(r, "area_id")
	if err != nil {
		return err
	}
	from, err := httpx.QueryDate(r, "from")
	if err != nil {
		return err
	}
	to, err := httpx.QueryDate(r, "to")
	if err != nil {
		return err
	}
	if to != nil {
		t := to.Add(24 * time.Hour)
		to = &t
	}
	q := r.URL.Query()
	args := []any{demo, companyID, areaID, q.Get("accident_type"), q.Get("status"), strings.TrimSpace(q.Get("q")), from, to, p.ID}
	scope, _ := auth.ScopeSQL(p, "i.id", 9)
	sql := baseSelect + ` WHERE a.is_demo = $1
		AND ($2::bigint IS NULL OR a.company_id = $2)
		AND ($3::bigint IS NULL OR a.area_id = $3)
		AND ($4 = '' OR a.accident_type = $4)
		AND ($5 = '' OR i.status = $5)
		AND ($6 = '' OR a.code ILIKE '%' || $6 || '%' OR a.narrative ILIKE '%' || $6 || '%' OR a.specific_location ILIKE '%' || $6 || '%')
		AND ($7::timestamptz IS NULL OR a.occurred_at >= $7)
		AND ($8::timestamptz IS NULL OR a.occurred_at < $8)
		AND ($9::bigint IS NOT NULL) AND ` + scope + `
		ORDER BY a.occurred_at DESC LIMIT 500`
	rows, err := h.DB.Pool.Query(r.Context(), sql, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []Accident{}
	for rows.Next() {
		a, err := scan(rows)
		if err != nil {
			return err
		}
		a.Narrative = clip(a.Narrative, 220)
		out = append(out, a)
	}
	return httpx.OK(w, map[string]any{"data": out})
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func (h Handler) Detail(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	if err := h.Guard.Accident(r.Context(), p, id); err != nil {
		return err
	}
	a, err := Get(r.Context(), h.DB.Pool, p, id)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"data": a})
}

type Input struct {
	Code                  string `json:"code"`
	OccurredAt            string `json:"occurred_at"` // RFC3339 o AAAA-MM-DDTHH:MM
	CompanyID             int64  `json:"company_id"`
	AreaID                *int64 `json:"area_id"`
	SpecificLocation      string `json:"specific_location"`
	JobPosition           string `json:"job_position"`
	WorkerID              *int64 `json:"worker_id"`
	Narrative             string `json:"narrative"`
	Activity              string `json:"activity"`
	Equipment             string `json:"equipment"`
	EnvironmentConditions string `json:"environment_conditions"`
	EventSequence         string `json:"event_sequence"`
	Witnesses             string `json:"witnesses"`
	AccidentType          string `json:"accident_type"`
	InjuryType            string `json:"injury_type"`
	BodyPart              string `json:"body_part"`
	Severity              string `json:"severity"`
	RestDays              int    `json:"rest_days"`
}

func parseTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04", "2006-01-02T15:04:05", "2006-01-02 15:04"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// Validate aplica las reglas de negocio del registro de accidentes.
func (h Handler) Validate(ctx context.Context, in *Input) (time.Time, bool, error) {
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	in.Narrative = strings.TrimSpace(in.Narrative)
	v := httpx.NewValidator()
	occurred, ok := parseTime(in.OccurredAt)
	if !ok {
		v.Add("occurred_at", "Fecha y hora inválidas")
	} else if occurred.After(time.Now().Add(10 * time.Minute)) {
		v.Add("occurred_at", "La fecha del accidente no puede estar en el futuro")
	}
	v.MaxLen("code", in.Code, 40)
	v.Required("narrative", in.Narrative)
	v.Check(len([]rune(in.Narrative)) >= 30 || in.Narrative == "", "narrative", "El relato debe ser detallado (mínimo 30 caracteres)")
	v.MaxLen("narrative", in.Narrative, 20000)
	for f, val := range map[string]string{"specific_location": in.SpecificLocation, "job_position": in.JobPosition, "activity": in.Activity, "equipment": in.Equipment} {
		v.MaxLen(f, val, 2000)
	}
	v.Check(catalogs.Valid("accident_type", in.AccidentType), "accident_type", "Seleccione el tipo de accidente")
	v.Check(catalogs.Valid("severity", in.Severity), "severity", "Seleccione la gravedad o consecuencia")
	v.Check(in.InjuryType == "" || catalogs.Valid("injury_type", in.InjuryType), "injury_type", "Tipo de lesión inválido")
	v.Check(in.BodyPart == "" || catalogs.Valid("body_part", in.BodyPart), "body_part", "Parte del cuerpo inválida")
	v.Check(in.RestDays >= 0 && in.RestDays <= 3650, "rest_days", "Días de descanso fuera de rango")
	if strings.HasPrefix(in.Severity, "incidente") && in.RestDays > 0 {
		v.Add("rest_days", "Un incidente sin lesión no registra días de descanso médico")
	}
	var isDemo bool
	if err := h.DB.Pool.QueryRow(ctx, `SELECT is_demo FROM companies WHERE id=$1`, in.CompanyID).Scan(&isDemo); err != nil {
		v.Add("company_id", "Empresa inexistente")
	}
	if in.AreaID != nil {
		var ok bool
		_ = h.DB.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM areas WHERE id=$1 AND company_id=$2)`, *in.AreaID, in.CompanyID).Scan(&ok)
		v.Check(ok, "area_id", "El área no pertenece a la empresa")
	}
	if in.WorkerID != nil {
		var ok bool
		_ = h.DB.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM workers WHERE id=$1 AND company_id=$2)`, *in.WorkerID, in.CompanyID).Scan(&ok)
		v.Check(ok, "worker_id", "El trabajador no pertenece a la empresa")
	}
	return occurred, isDemo, v.Err()
}

func nextCode(ctx context.Context, tx pgx.Tx, demo bool, year int) (string, error) {
	prefix := fmt.Sprintf("AC-%d-", year)
	if demo {
		prefix = fmt.Sprintf("DEMO-%d-", year)
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM accidents WHERE code LIKE $1 || '%'`, prefix).Scan(&n); err != nil {
		return "", err
	}
	for {
		n++
		code := fmt.Sprintf("%s%04d", prefix, n)
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM accidents WHERE code=$1)`, code).Scan(&exists); err != nil {
			return "", err
		}
		if !exists {
			return code, nil
		}
	}
}

// Create registra el accidente y abre su investigación en una sola transacción.
func (h Handler) Create(w http.ResponseWriter, r *http.Request) error {
	var in Input
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	occurred, isDemo, err := h.Validate(r.Context(), &in)
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	var id int64
	err = h.DB.WithTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		// Bloqueo para generar códigos correlativos sin colisiones.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(424242)`); err != nil {
			return err
		}
		if in.Code == "" {
			c, err := nextCode(ctx, tx, isDemo, occurred.Year())
			if err != nil {
				return err
			}
			in.Code = c
		}
		err := tx.QueryRow(ctx, `INSERT INTO accidents (code, occurred_at, company_id, area_id, specific_location, job_position, worker_id,
			narrative, activity, equipment, environment_conditions, event_sequence, witnesses, accident_type, injury_type, body_part,
			severity, rest_days, is_demo, created_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20) RETURNING id`,
			in.Code, occurred, in.CompanyID, in.AreaID, in.SpecificLocation, in.JobPosition, in.WorkerID, in.Narrative, in.Activity,
			in.Equipment, in.EnvironmentConditions, in.EventSequence, in.Witnesses, in.AccidentType, in.InjuryType, in.BodyPart,
			in.Severity, in.RestDays, isDemo, p.ID).Scan(&id)
		if database.IsUniqueViolation(err) {
			return httpx.Conflict("Ya existe un accidente con el código " + in.Code)
		}
		if err != nil {
			return err
		}
		var invID int64
		if err := tx.QueryRow(ctx, `INSERT INTO investigations (accident_id, lead_investigator_id) VALUES ($1,$2) RETURNING id`, id, p.ID).Scan(&invID); err != nil {
			return err
		}
		if err := audit.Log(ctx, tx, p.Actor(), "registrar", "accident", id, map[string]any{"code": in.Code, "investigation_id": invID}); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	a, err := Get(r.Context(), h.DB.Pool, p, id)
	if err != nil {
		return err
	}
	return httpx.Created(w, map[string]any{"data": a})
}

func (h Handler) Update(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	if err := h.Guard.Accident(r.Context(), p, id); err != nil {
		return err
	}
	var in Input
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	occurred, isDemo, err := h.Validate(r.Context(), &in)
	if err != nil {
		return err
	}
	var currentDemo bool
	var currentCode string
	if err := h.DB.Pool.QueryRow(r.Context(), `SELECT is_demo, code FROM accidents WHERE id=$1`, id).Scan(&currentDemo, &currentCode); err != nil {
		return err
	}
	if currentDemo != isDemo {
		return httpx.BadRequest("No se puede trasladar un accidente entre datos demostrativos y reales")
	}
	if in.Code == "" {
		in.Code = currentCode
	}
	var status string
	_ = h.DB.Pool.QueryRow(r.Context(), `SELECT status FROM investigations WHERE accident_id=$1`, id).Scan(&status)
	if status == "cerrada" {
		return httpx.Conflict("La investigación está cerrada; reábrala para modificar el registro del accidente")
	}
	_, err = h.DB.Pool.Exec(r.Context(), `UPDATE accidents SET code=$1, occurred_at=$2, company_id=$3, area_id=$4, specific_location=$5,
		job_position=$6, worker_id=$7, narrative=$8, activity=$9, equipment=$10, environment_conditions=$11, event_sequence=$12,
		witnesses=$13, accident_type=$14, injury_type=$15, body_part=$16, severity=$17, rest_days=$18, updated_at=now() WHERE id=$19`,
		in.Code, occurred, in.CompanyID, in.AreaID, in.SpecificLocation, in.JobPosition, in.WorkerID, in.Narrative, in.Activity,
		in.Equipment, in.EnvironmentConditions, in.EventSequence, in.Witnesses, in.AccidentType, in.InjuryType, in.BodyPart,
		in.Severity, in.RestDays, id)
	if database.IsUniqueViolation(err) {
		return httpx.Conflict("Ya existe un accidente con el código " + in.Code)
	}
	if err != nil {
		return err
	}
	audit.Log(r.Context(), h.DB.Pool, p.Actor(), "actualizar", "accident", id, map[string]any{"code": in.Code})
	a, err := Get(r.Context(), h.DB.Pool, p, id)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"data": a})
}

// Delete elimina un accidente y toda su investigación (solo administradores).
func (h Handler) Delete(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	if p.Role != auth.RoleAdmin {
		return httpx.Forbidden("Solo un administrador puede eliminar accidentes")
	}
	var code string
	err = h.DB.WithTx(r.Context(), func(tx pgx.Tx) error {
		if err := tx.QueryRow(r.Context(), `DELETE FROM accidents WHERE id=$1 RETURNING code`, id).Scan(&code); err != nil {
			return err
		}
		return audit.Log(r.Context(), tx, p.Actor(), "eliminar", "accident", id, map[string]any{"code": code})
	})
	if err != nil {
		return err
	}
	return httpx.NoContent(w)
}
