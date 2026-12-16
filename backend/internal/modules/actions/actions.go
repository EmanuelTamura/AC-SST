// Package actions gestiona el plan de acciones correctivas y preventivas, su
// seguimiento y la verificación de eficacia según la jerarquía de controles.
package actions

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"acsst/internal/modules/audit"
	"acsst/internal/modules/auth"
	"acsst/internal/modules/catalogs"
	"acsst/internal/modules/investigations"
	"acsst/internal/platform/database"
	"acsst/internal/platform/httpx"
)

type Action struct {
	ID                   int64      `json:"id"`
	InvestigationID      int64      `json:"investigation_id"`
	AccidentCode         string     `json:"accident_code"`
	IsDemo               bool       `json:"is_demo"`
	CauseID              *int64     `json:"cause_id"`
	CauseDescription     *string    `json:"cause_description"`
	CauseVerification    *string    `json:"cause_verification"`
	ActionType           string     `json:"action_type"`
	Description          string     `json:"description"`
	ControlLevel         string     `json:"control_level"`
	ResponsibleName      string     `json:"responsible_name"`
	ResponsibleUserID    *int64     `json:"responsible_user_id"`
	StartDate            time.Time  `json:"start_date"`
	DueDate              time.Time  `json:"due_date"`
	Resources            string     `json:"resources"`
	Status               string     `json:"status"`
	ComplianceEvidence   string     `json:"compliance_evidence"`
	ComplianceEvidenceID *int64     `json:"compliance_evidence_id"`
	Effectiveness        string     `json:"effectiveness"`
	EffectivenessNotes   string     `json:"effectiveness_notes"`
	VerifiedBy           *string    `json:"verified_by"`
	VerifiedAt           *time.Time `json:"verified_at"`
	Progress             int        `json:"progress"`
	Overdue              bool       `json:"overdue"`
	ExternalID           *string    `json:"external_id"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

type Followup struct {
	ID          int64     `json:"id"`
	Note        string    `json:"note"`
	ProgressPct int       `json:"progress_pct"`
	StatusAfter string    `json:"status_after"`
	CreatedBy   *string   `json:"created_by"`
	CreatedAt   time.Time `json:"created_at"`
}

type Handler struct {
	DB    *database.DB
	Guard auth.Guard
}

const actSelect = `SELECT x.id, x.investigation_id, a.code, a.is_demo, x.cause_id, c.description, c.verification, x.action_type, x.description,
	x.control_level, x.responsible_name, x.responsible_user_id, x.start_date, x.due_date, x.resources, x.status, x.compliance_evidence,
	x.compliance_evidence_id, x.effectiveness, x.effectiveness_notes, vu.full_name, x.verified_at,
	COALESCE((SELECT f.progress_pct FROM action_followups f WHERE f.action_id=x.id ORDER BY f.id DESC LIMIT 1),
	         CASE WHEN x.status IN ('implementada','verificada') THEN 100 ELSE 0 END),
	(x.due_date < CURRENT_DATE AND x.status NOT IN ('implementada','verificada','cancelada')), x.external_id, x.updated_at
	FROM corrective_actions x
	JOIN investigations i ON i.id=x.investigation_id JOIN accidents a ON a.id=i.accident_id
	LEFT JOIN identified_causes c ON c.id=x.cause_id LEFT JOIN users vu ON vu.id=x.verified_by`

func scanAction(row pgx.Row) (Action, error) {
	var x Action
	err := row.Scan(&x.ID, &x.InvestigationID, &x.AccidentCode, &x.IsDemo, &x.CauseID, &x.CauseDescription, &x.CauseVerification, &x.ActionType,
		&x.Description, &x.ControlLevel, &x.ResponsibleName, &x.ResponsibleUserID, &x.StartDate, &x.DueDate, &x.Resources, &x.Status,
		&x.ComplianceEvidence, &x.ComplianceEvidenceID, &x.Effectiveness, &x.EffectivenessNotes, &x.VerifiedBy, &x.VerifiedAt,
		&x.Progress, &x.Overdue, &x.ExternalID, &x.UpdatedAt)
	return x, err
}

func ListByInvestigation(ctx context.Context, db database.DBTX, invID int64) ([]Action, error) {
	rows, err := db.Query(ctx, actSelect+` WHERE x.investigation_id=$1
		ORDER BY array_position(ARRAY['eliminacion','sustitucion','ingenieria','administrativo','epp'], x.control_level), x.due_date`, invID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Action{}
	for rows.Next() {
		x, err := scanAction(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func Get(ctx context.Context, db database.DBTX, id int64) (Action, error) {
	return scanAction(db.QueryRow(ctx, actSelect+` WHERE x.id=$1`, id))
}

// advice revisa el plan frente a la jerarquía de controles.
func advice(list []Action) []string {
	out := []string{}
	byCause := map[int64][]string{}
	unlinked := 0
	for _, a := range list {
		if a.Status == "cancelada" {
			continue
		}
		if a.CauseID == nil {
			unlinked++
			continue
		}
		byCause[*a.CauseID] = append(byCause[*a.CauseID], a.ControlLevel)
	}
	for _, a := range list {
		if a.CauseID == nil || a.Status == "cancelada" {
			continue
		}
		levels := byCause[*a.CauseID]
		onlyLow := true
		for _, l := range levels {
			if l != "administrativo" && l != "epp" {
				onlyLow = false
			}
		}
		if onlyLow && a.CauseDescription != nil {
			out = append(out, "La causa «"+clip(*a.CauseDescription)+"» solo se aborda con controles administrativos o EPP: evalúe si es viable eliminar, sustituir o aplicar controles de ingeniería.")
			delete(byCause, *a.CauseID)
		}
		if a.CauseVerification != nil && *a.CauseVerification == "hipotesis" {
			out = append(out, "La acción «"+clip(a.Description)+"» se vincula a una causa aún no confirmada; confirme la causa o trate la acción como preventiva.")
		}
	}
	if unlinked > 0 {
		out = append(out, "Hay acciones sin causa relacionada: vincúlelas a una causa identificada para mantener la trazabilidad.")
	}
	return out
}

func clip(s string) string {
	r := []rune(s)
	if len(r) > 80 {
		return string(r[:80]) + "…"
	}
	return s
}

func (h Handler) ListByInvestigation(w http.ResponseWriter, r *http.Request) error {
	invID, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	if err := h.Guard.Investigation(r.Context(), auth.FromContext(r.Context()), invID); err != nil {
		return err
	}
	list, err := ListByInvestigation(r.Context(), h.DB.Pool, invID)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"data": list, "advice": advice(list)})
}

// ListAll: seguimiento global de acciones (filtrable por estado y vencimiento).
func (h Handler) ListAll(w http.ResponseWriter, r *http.Request) error {
	p := auth.FromContext(r.Context())
	demo, err := httpx.Dataset(r)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	scope, _ := auth.ScopeSQL(p, "i.id", 4)
	rows, err := h.DB.Pool.Query(r.Context(), actSelect+` WHERE a.is_demo=$1 AND ($2='' OR x.status=$2)
		AND ($3 <> 'true' OR (x.due_date < CURRENT_DATE AND x.status NOT IN ('implementada','verificada','cancelada')))
		AND ($4::bigint IS NOT NULL) AND `+scope+` ORDER BY x.due_date LIMIT 1000`, demo, q.Get("status"), q.Get("overdue"), p.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []Action{}
	for rows.Next() {
		x, err := scanAction(rows)
		if err != nil {
			return err
		}
		out = append(out, x)
	}
	return httpx.OK(w, map[string]any{"data": out})
}

type actionInput struct {
	CauseID              *int64 `json:"cause_id"`
	ActionType           string `json:"action_type"`
	Description          string `json:"description"`
	ControlLevel         string `json:"control_level"`
	ResponsibleName      string `json:"responsible_name"`
	ResponsibleUserID    *int64 `json:"responsible_user_id"`
	StartDate            string `json:"start_date"`
	DueDate              string `json:"due_date"`
	Resources            string `json:"resources"`
	ComplianceEvidence   string `json:"compliance_evidence"`
	ComplianceEvidenceID *int64 `json:"compliance_evidence_id"`
	Status               string `json:"status"`
}

func (h Handler) validate(ctx context.Context, invID int64, in *actionInput) (time.Time, time.Time, error) {
	in.Description, in.ResponsibleName = strings.TrimSpace(in.Description), strings.TrimSpace(in.ResponsibleName)
	if in.ActionType == "" {
		in.ActionType = "correctiva"
	}
	v := httpx.NewValidator()
	v.Required("description", in.Description)
	v.MaxLen("description", in.Description, 3000)
	v.OneOf("action_type", in.ActionType, "correctiva", "preventiva")
	v.Check(catalogs.Valid("control_level", in.ControlLevel), "control_level", "Seleccione el nivel de la jerarquía de controles")
	v.Required("responsible_name", in.ResponsibleName)
	v.MaxLen("resources", in.Resources, 3000)
	start, okS := httpx.ParseDate(in.StartDate)
	due, okD := httpx.ParseDate(in.DueDate)
	v.Check(okS, "start_date", "Fecha de inicio inválida")
	v.Check(okD, "due_date", "Fecha límite inválida")
	if okS && okD {
		v.Check(!due.Before(start), "due_date", "La fecha límite no puede ser anterior a la de inicio")
	}
	if in.CauseID != nil {
		var ok bool
		_ = h.DB.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM identified_causes WHERE id=$1 AND investigation_id=$2)`, *in.CauseID, invID).Scan(&ok)
		v.Check(ok, "cause_id", "La causa no pertenece a la investigación")
	} else if in.ActionType == "correctiva" {
		v.Add("cause_id", "Una acción correctiva debe vincularse a la causa que corrige")
	}
	if in.ComplianceEvidenceID != nil {
		v.Check(investigations.ValidateEvidenceIDs(ctx, h.DB.Pool, invID, []int64{*in.ComplianceEvidenceID}), "compliance_evidence_id", "La evidencia no pertenece a la investigación")
	}
	if in.ResponsibleUserID != nil {
		var ok bool
		_ = h.DB.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1 AND active)`, *in.ResponsibleUserID).Scan(&ok)
		v.Check(ok, "responsible_user_id", "Usuario responsable inválido")
	}
	return start, due, v.Err()
}

func (h Handler) Create(w http.ResponseWriter, r *http.Request) error {
	invID, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	if err := h.Guard.Investigation(r.Context(), p, invID); err != nil {
		return err
	}
	if err := investigations.EnsureOpen(r.Context(), h.DB.Pool, invID); err != nil {
		return err
	}
	var in actionInput
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	start, due, err := h.validate(r.Context(), invID, &in)
	if err != nil {
		return err
	}
	var id int64
	if err := h.DB.Pool.QueryRow(r.Context(), `INSERT INTO corrective_actions (investigation_id, cause_id, action_type, description, control_level,
		responsible_name, responsible_user_id, start_date, due_date, resources, compliance_evidence, compliance_evidence_id, created_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) RETURNING id`, invID, in.CauseID, in.ActionType, in.Description, in.ControlLevel,
		in.ResponsibleName, in.ResponsibleUserID, start, due, in.Resources, in.ComplianceEvidence, in.ComplianceEvidenceID, p.ID).Scan(&id); err != nil {
		return err
	}
	audit.Log(r.Context(), h.DB.Pool, p.Actor(), "crear", "action", id, map[string]any{"investigation_id": invID, "control_level": in.ControlLevel})
	a, err := Get(r.Context(), h.DB.Pool, id)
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
	invID, err := h.Guard.InvestigationOf(r.Context(), p, "corrective_actions", id)
	if err != nil {
		return err
	}
	if err := investigations.EnsureOpen(r.Context(), h.DB.Pool, invID); err != nil {
		return err
	}
	var in actionInput
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	start, due, err := h.validate(r.Context(), invID, &in)
	if err != nil {
		return err
	}
	cur, err := Get(r.Context(), h.DB.Pool, id)
	if err != nil {
		return err
	}
	status := cur.Status
	if in.Status == "cancelada" || (in.Status == "planificada" && cur.Status == "cancelada") {
		status = in.Status
	}
	if _, err := h.DB.Pool.Exec(r.Context(), `UPDATE corrective_actions SET cause_id=$1, action_type=$2, description=$3, control_level=$4,
		responsible_name=$5, responsible_user_id=$6, start_date=$7, due_date=$8, resources=$9, compliance_evidence=$10, compliance_evidence_id=$11,
		status=$12, updated_at=now() WHERE id=$13`, in.CauseID, in.ActionType, in.Description, in.ControlLevel, in.ResponsibleName,
		in.ResponsibleUserID, start, due, in.Resources, in.ComplianceEvidence, in.ComplianceEvidenceID, status, id); err != nil {
		return err
	}
	audit.Log(r.Context(), h.DB.Pool, p.Actor(), "actualizar", "action", id, map[string]any{"status": status})
	a, err := Get(r.Context(), h.DB.Pool, id)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"data": a})
}

func (h Handler) Delete(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	invID, err := h.Guard.InvestigationOf(r.Context(), p, "corrective_actions", id)
	if err != nil {
		return err
	}
	if err := investigations.EnsureOpen(r.Context(), h.DB.Pool, invID); err != nil {
		return err
	}
	if _, err := h.DB.Pool.Exec(r.Context(), `DELETE FROM corrective_actions WHERE id=$1`, id); err != nil {
		return err
	}
	audit.Log(r.Context(), h.DB.Pool, p.Actor(), "eliminar", "action", id, nil)
	return httpx.NoContent(w)
}

func (h Handler) ListFollowups(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	if _, err := h.Guard.InvestigationOf(r.Context(), auth.FromContext(r.Context()), "corrective_actions", id); err != nil {
		return err
	}
	rows, err := h.DB.Pool.Query(r.Context(), `SELECT f.id, f.note, f.progress_pct, f.status_after, u.full_name, f.created_at
		FROM action_followups f LEFT JOIN users u ON u.id=f.created_by WHERE f.action_id=$1 ORDER BY f.id DESC`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []Followup{}
	for rows.Next() {
		var f Followup
		if err := rows.Scan(&f.ID, &f.Note, &f.ProgressPct, &f.StatusAfter, &f.CreatedBy, &f.CreatedAt); err != nil {
			return err
		}
		out = append(out, f)
	}
	return httpx.OK(w, map[string]any{"data": out})
}

// AddFollowup registra avance (supervisores incluidos). Se permite con la investigación cerrada.
func (h Handler) AddFollowup(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	if _, err := h.Guard.InvestigationOf(r.Context(), p, "corrective_actions", id); err != nil {
		return err
	}
	var in struct {
		Note               string `json:"note"`
		ProgressPct        int    `json:"progress_pct"`
		Status             string `json:"status"`
		ComplianceEvidence string `json:"compliance_evidence"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	cur, err := Get(r.Context(), h.DB.Pool, id)
	if err != nil {
		return err
	}
	v := httpx.NewValidator()
	v.Required("note", in.Note)
	v.MaxLen("note", in.Note, 3000)
	v.Check(in.ProgressPct >= 0 && in.ProgressPct <= 100, "progress_pct", "Avance entre 0 y 100")
	v.OneOf("status", in.Status, "planificada", "en_progreso", "implementada")
	v.Check(cur.Status != "verificada" && cur.Status != "cancelada", "status", "La acción ya fue verificada o cancelada")
	if in.Status == "implementada" {
		v.Check(in.ProgressPct == 100, "progress_pct", "Una acción implementada debe tener 100 % de avance")
		v.Check(strings.TrimSpace(in.ComplianceEvidence) != "" || strings.TrimSpace(cur.ComplianceEvidence) != "" || cur.ComplianceEvidenceID != nil,
			"compliance_evidence", "Describa la evidencia de cumplimiento")
	}
	if err := v.Err(); err != nil {
		return err
	}
	err = h.DB.WithTx(r.Context(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `INSERT INTO action_followups (action_id, note, progress_pct, status_after, created_by) VALUES ($1,$2,$3,$4,$5)`,
			id, in.Note, in.ProgressPct, in.Status, p.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `UPDATE corrective_actions SET status=$1,
			compliance_evidence = CASE WHEN $2 <> '' THEN $2 ELSE compliance_evidence END, updated_at=now() WHERE id=$3`,
			in.Status, strings.TrimSpace(in.ComplianceEvidence), id); err != nil {
			return err
		}
		return audit.Log(r.Context(), tx, p.Actor(), "seguimiento", "action", id, map[string]any{"status": in.Status, "progress": in.ProgressPct})
	})
	if err != nil {
		return err
	}
	a, err := Get(r.Context(), h.DB.Pool, id)
	if err != nil {
		return err
	}
	return httpx.Created(w, map[string]any{"data": a})
}

// Verify registra la verificación de eficacia: ¿la acción redujo o eliminó el riesgo?
func (h Handler) Verify(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	if _, err := h.Guard.InvestigationOf(r.Context(), p, "corrective_actions", id); err != nil {
		return err
	}
	var in struct {
		Effectiveness string `json:"effectiveness"`
		Notes         string `json:"notes"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	cur, err := Get(r.Context(), h.DB.Pool, id)
	if err != nil {
		return err
	}
	v := httpx.NewValidator()
	v.OneOf("effectiveness", in.Effectiveness, "eficaz", "no_eficaz")
	v.Required("notes", in.Notes)
	v.Check(cur.Status == "implementada", "effectiveness", "Solo se verifica la eficacia de acciones implementadas")
	if err := v.Err(); err != nil {
		return err
	}
	newStatus := "verificada"
	if in.Effectiveness == "no_eficaz" {
		newStatus = "en_progreso" // la acción no controló el riesgo: requiere replanteamiento
	}
	err = h.DB.WithTx(r.Context(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `UPDATE corrective_actions SET effectiveness=$1, effectiveness_notes=$2, status=$3, verified_by=$4,
			verified_at=now(), updated_at=now() WHERE id=$5`, in.Effectiveness, in.Notes, newStatus, p.ID, id); err != nil {
			return err
		}
		note := "Verificación de eficacia: " + catalogs.Label("effectiveness", in.Effectiveness) + ". " + in.Notes
		if _, err := tx.Exec(r.Context(), `INSERT INTO action_followups (action_id, note, progress_pct, status_after, created_by) VALUES ($1,$2,$3,$4,$5)`,
			id, note, map[bool]int{true: 100, false: 50}[in.Effectiveness == "eficaz"], newStatus, p.ID); err != nil {
			return err
		}
		return audit.Log(r.Context(), tx, p.Actor(), "verificar_eficacia", "action", id, map[string]any{"effectiveness": in.Effectiveness})
	})
	if err != nil {
		return err
	}
	a, err := Get(r.Context(), h.DB.Pool, id)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"data": a})
}
