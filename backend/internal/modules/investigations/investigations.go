// Package investigations gestiona el ciclo de vida de las investigaciones, el acceso
// autorizado, las hipótesis y el registro consolidado de causas identificadas.
package investigations

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"acsst/internal/modules/audit"
	"acsst/internal/modules/auth"
	"acsst/internal/modules/catalogs"
	"acsst/internal/platform/database"
	"acsst/internal/platform/httpx"
)

type Investigation struct {
	ID                  int64      `json:"id"`
	AccidentID          int64      `json:"accident_id"`
	AccidentCode        string     `json:"accident_code"`
	CompanyName         string     `json:"company_name"`
	OccurredAt          time.Time  `json:"occurred_at"`
	IsDemo              bool       `json:"is_demo"`
	LeadInvestigatorID  *int64     `json:"lead_investigator_id"`
	LeadInvestigator    *string    `json:"lead_investigator"`
	Team                string     `json:"team"`
	Status              string     `json:"status"`
	FactsReconstruction string     `json:"facts_reconstruction"`
	ContributingFactors string     `json:"contributing_factors"`
	Conclusions         string     `json:"conclusions"`
	Recommendations     string     `json:"recommendations"`
	StartedAt           time.Time  `json:"started_at"`
	ClosedAt            *time.Time `json:"closed_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
	Counts              Counts     `json:"counts"`
}

type Counts struct {
	Evidence          int `json:"evidence"`
	Analyses          int `json:"analyses"`
	Hypotheses        int `json:"hypotheses"`
	PendingHypotheses int `json:"pending_hypotheses"`
	ConfirmedCauses   int `json:"confirmed_causes"`
	Causes            int `json:"causes"`
	Actions           int `json:"actions"`
	OpenActions       int `json:"open_actions"`
	PendingAI         int `json:"pending_ai_suggestions"`
	Reports           int `json:"reports"`
}

type Handler struct {
	DB    *database.DB
	Guard auth.Guard
}

// EnsureOpen impide modificar una investigación cerrada.
func EnsureOpen(ctx context.Context, db database.DBTX, invID int64) error {
	var status string
	if err := db.QueryRow(ctx, `SELECT status FROM investigations WHERE id=$1`, invID).Scan(&status); err != nil {
		return httpx.NotFound("Investigación no encontrada")
	}
	if status == "cerrada" {
		return httpx.Conflict("La investigación está cerrada. Reábrala para realizar cambios.")
	}
	return nil
}

const invSelect = `SELECT i.id, i.accident_id, a.code, c.name, a.occurred_at, a.is_demo, i.lead_investigator_id, u.full_name, i.team, i.status,
	i.facts_reconstruction, i.contributing_factors, i.conclusions, i.recommendations, i.started_at, i.closed_at, i.updated_at,
	(SELECT count(*) FROM evidence e WHERE e.investigation_id=i.id),
	(SELECT count(*) FROM causal_analyses x WHERE x.investigation_id=i.id),
	(SELECT count(*) FROM hypotheses x WHERE x.investigation_id=i.id),
	(SELECT count(*) FROM hypotheses x WHERE x.investigation_id=i.id AND x.status='pendiente_verificacion'),
	(SELECT count(*) FROM identified_causes x WHERE x.investigation_id=i.id AND x.verification='confirmada'),
	(SELECT count(*) FROM identified_causes x WHERE x.investigation_id=i.id),
	(SELECT count(*) FROM corrective_actions x WHERE x.investigation_id=i.id),
	(SELECT count(*) FROM corrective_actions x WHERE x.investigation_id=i.id AND x.status NOT IN ('verificada','cancelada')),
	(SELECT count(*) FROM ai_suggestions x WHERE x.investigation_id=i.id AND x.status='pendiente'),
	(SELECT count(*) FROM reports x WHERE x.investigation_id=i.id)
	FROM investigations i JOIN accidents a ON a.id=i.accident_id JOIN companies c ON c.id=a.company_id
	LEFT JOIN users u ON u.id=i.lead_investigator_id`

func scanInv(row pgx.Row) (Investigation, error) {
	var i Investigation
	c := &i.Counts
	err := row.Scan(&i.ID, &i.AccidentID, &i.AccidentCode, &i.CompanyName, &i.OccurredAt, &i.IsDemo, &i.LeadInvestigatorID, &i.LeadInvestigator,
		&i.Team, &i.Status, &i.FactsReconstruction, &i.ContributingFactors, &i.Conclusions, &i.Recommendations, &i.StartedAt, &i.ClosedAt,
		&i.UpdatedAt, &c.Evidence, &c.Analyses, &c.Hypotheses, &c.PendingHypotheses, &c.ConfirmedCauses, &c.Causes, &c.Actions,
		&c.OpenActions, &c.PendingAI, &c.Reports)
	return i, err
}

func GetInvestigation(ctx context.Context, db database.DBTX, id int64) (*Investigation, error) {
	i, err := scanInv(db.QueryRow(ctx, invSelect+` WHERE i.id=$1`, id))
	if err != nil {
		return nil, err
	}
	return &i, nil
}

func (h Handler) List(w http.ResponseWriter, r *http.Request) error {
	p := auth.FromContext(r.Context())
	demo, err := httpx.Dataset(r)
	if err != nil {
		return err
	}
	scope, _ := auth.ScopeSQL(p, "i.id", 3)
	rows, err := h.DB.Pool.Query(r.Context(), invSelect+` WHERE a.is_demo=$1 AND ($2='' OR i.status=$2) AND ($3::bigint IS NOT NULL) AND `+scope+`
		ORDER BY a.occurred_at DESC LIMIT 500`, demo, r.URL.Query().Get("status"), p.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []Investigation{}
	for rows.Next() {
		i, err := scanInv(rows)
		if err != nil {
			return err
		}
		out = append(out, i)
	}
	return httpx.OK(w, map[string]any{"data": out})
}

func (h Handler) Detail(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	if err := h.Guard.Investigation(r.Context(), auth.FromContext(r.Context()), id); err != nil {
		return err
	}
	i, err := GetInvestigation(r.Context(), h.DB.Pool, id)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"data": i})
}

func (h Handler) Update(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	if err := h.Guard.Investigation(r.Context(), p, id); err != nil {
		return err
	}
	if err := EnsureOpen(r.Context(), h.DB.Pool, id); err != nil {
		return err
	}
	var in struct {
		LeadInvestigatorID  *int64 `json:"lead_investigator_id"`
		Team                string `json:"team"`
		FactsReconstruction string `json:"facts_reconstruction"`
		ContributingFactors string `json:"contributing_factors"`
		Conclusions         string `json:"conclusions"`
		Recommendations     string `json:"recommendations"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	v := httpx.NewValidator()
	v.MaxLen("team", in.Team, 2000)
	for f, val := range map[string]string{"facts_reconstruction": in.FactsReconstruction, "contributing_factors": in.ContributingFactors,
		"conclusions": in.Conclusions, "recommendations": in.Recommendations} {
		v.MaxLen(f, val, 30000)
	}
	if in.LeadInvestigatorID != nil {
		var role string
		err := h.DB.Pool.QueryRow(r.Context(), `SELECT role_code FROM users WHERE id=$1 AND active`, *in.LeadInvestigatorID).Scan(&role)
		v.Check(err == nil && (role == auth.RoleInvestigator || role == auth.RoleAdmin), "lead_investigator_id", "El responsable debe ser un investigador SST o administrador activo")
	}
	if err := v.Err(); err != nil {
		return err
	}
	_, err = h.DB.Pool.Exec(r.Context(), `UPDATE investigations SET lead_investigator_id=COALESCE($1, lead_investigator_id), team=$2,
		facts_reconstruction=$3, contributing_factors=$4, conclusions=$5, recommendations=$6, updated_at=now() WHERE id=$7`,
		in.LeadInvestigatorID, in.Team, in.FactsReconstruction, in.ContributingFactors, in.Conclusions, in.Recommendations, id)
	if err != nil {
		return err
	}
	audit.Log(r.Context(), h.DB.Pool, p.Actor(), "actualizar", "investigation", id, nil)
	i, err := GetInvestigation(r.Context(), h.DB.Pool, id)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"data": i})
}

var transitions = map[string][]string{
	"abierta":     {"en_analisis"},
	"en_analisis": {"abierta", "en_revision"},
	"en_revision": {"en_analisis", "cerrada"},
	"cerrada":     {"en_revision"}, // reapertura
}

// ChangeStatus aplica la máquina de estados con reglas de cierre técnico.
func (h Handler) ChangeStatus(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	if err := h.Guard.Investigation(r.Context(), p, id); err != nil {
		return err
	}
	var in struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	inv, err := GetInvestigation(r.Context(), h.DB.Pool, id)
	if err != nil {
		return err
	}
	allowed := false
	for _, s := range transitions[inv.Status] {
		allowed = allowed || s == in.Status
	}
	if !allowed {
		return httpx.BadRequest("Transición de estado no permitida: " + inv.Status + " → " + in.Status)
	}
	if in.Status == "cerrada" {
		var problems []string
		if inv.Counts.ConfirmedCauses == 0 {
			problems = append(problems, "debe existir al menos una causa confirmada mediante la investigación")
		}
		if strings.TrimSpace(inv.Conclusions) == "" {
			problems = append(problems, "debe redactar las conclusiones")
		}
		if inv.Counts.Actions == 0 {
			problems = append(problems, "debe registrar al menos una acción correctiva o preventiva")
		}
		if inv.Counts.Analyses == 0 {
			problems = append(problems, "debe aplicar al menos una metodología de análisis causal")
		}
		if len(problems) > 0 {
			return httpx.Conflict("No se puede cerrar la investigación: " + strings.Join(problems, "; "))
		}
	}
	if inv.Status == "cerrada" && strings.TrimSpace(in.Reason) == "" {
		return httpx.BadRequest("Indique el motivo de la reapertura")
	}
	_, err = h.DB.Pool.Exec(r.Context(), `UPDATE investigations SET status=$1, closed_at = CASE WHEN $1='cerrada' THEN now() ELSE NULL END,
		updated_at=now() WHERE id=$2`, in.Status, id)
	if err != nil {
		return err
	}
	audit.Log(r.Context(), h.DB.Pool, p.Actor(), "cambiar_estado", "investigation", id, map[string]any{"de": inv.Status, "a": in.Status, "motivo": in.Reason})
	i, err := GetInvestigation(r.Context(), h.DB.Pool, id)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"data": i})
}

// ---------------------------------------------------------------- Acceso autorizado

func (h Handler) ListAccess(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	if err := h.Guard.Investigation(r.Context(), auth.FromContext(r.Context()), id); err != nil {
		return err
	}
	rows, err := h.DB.Pool.Query(r.Context(), `SELECT u.id, u.full_name, u.email, u.role_code, ia.granted_at
		FROM investigation_access ia JOIN users u ON u.id=ia.user_id WHERE ia.investigation_id=$1 ORDER BY u.full_name`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	type entry struct {
		UserID    int64     `json:"user_id"`
		FullName  string    `json:"full_name"`
		Email     string    `json:"email"`
		Role      string    `json:"role"`
		GrantedAt time.Time `json:"granted_at"`
	}
	out := []entry{}
	for rows.Next() {
		var e entry
		if err := rows.Scan(&e.UserID, &e.FullName, &e.Email, &e.Role, &e.GrantedAt); err != nil {
			return err
		}
		out = append(out, e)
	}
	return httpx.OK(w, map[string]any{"data": out})
}

func (h Handler) GrantAccess(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	if err := h.Guard.Investigation(r.Context(), p, id); err != nil {
		return err
	}
	var in struct {
		UserID int64 `json:"user_id"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	var role string
	if err := h.DB.Pool.QueryRow(r.Context(), `SELECT role_code FROM users WHERE id=$1 AND active`, in.UserID).Scan(&role); err != nil {
		return httpx.NotFound("Usuario no encontrado")
	}
	if auth.SeesAllInvestigations(role) {
		return httpx.BadRequest("Ese rol ya tiene acceso a todas las investigaciones")
	}
	_, err = h.DB.Pool.Exec(r.Context(), `INSERT INTO investigation_access (investigation_id, user_id, granted_by) VALUES ($1,$2,$3)
		ON CONFLICT DO NOTHING`, id, in.UserID, p.ID)
	if err != nil {
		return err
	}
	audit.Log(r.Context(), h.DB.Pool, p.Actor(), "autorizar_acceso", "investigation", id, map[string]any{"user_id": in.UserID})
	return httpx.NoContent(w)
}

func (h Handler) RevokeAccess(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	uid, err := httpx.PathID(r, "userId")
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	if err := h.Guard.Investigation(r.Context(), p, id); err != nil {
		return err
	}
	if _, err := h.DB.Pool.Exec(r.Context(), `DELETE FROM investigation_access WHERE investigation_id=$1 AND user_id=$2`, id, uid); err != nil {
		return err
	}
	audit.Log(r.Context(), h.DB.Pool, p.Actor(), "revocar_acceso", "investigation", id, map[string]any{"user_id": uid})
	return httpx.NoContent(w)
}

// ---------------------------------------------------------------- Hipótesis

type Hypothesis struct {
	ID                int64     `json:"id"`
	InvestigationID   int64     `json:"investigation_id"`
	Statement         string    `json:"statement"`
	Status            string    `json:"status"`
	VerificationNotes string    `json:"verification_notes"`
	Source            string    `json:"source"`
	EvidenceIDs       []int64   `json:"evidence_ids"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

func ListHypotheses(ctx context.Context, db database.DBTX, invID int64) ([]Hypothesis, error) {
	rows, err := db.Query(ctx, `SELECT h.id, h.investigation_id, h.statement, h.status, h.verification_notes, h.source,
		COALESCE(array_agg(he.evidence_id ORDER BY he.evidence_id) FILTER (WHERE he.evidence_id IS NOT NULL), '{}'), h.created_at, h.updated_at
		FROM hypotheses h LEFT JOIN hypothesis_evidence he ON he.hypothesis_id=h.id
		WHERE h.investigation_id=$1 GROUP BY h.id ORDER BY h.id`, invID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Hypothesis{}
	for rows.Next() {
		var x Hypothesis
		if err := rows.Scan(&x.ID, &x.InvestigationID, &x.Statement, &x.Status, &x.VerificationNotes, &x.Source, &x.EvidenceIDs, &x.CreatedAt, &x.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (h Handler) ListHypotheses(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	if err := h.Guard.Investigation(r.Context(), auth.FromContext(r.Context()), id); err != nil {
		return err
	}
	list, err := ListHypotheses(r.Context(), h.DB.Pool, id)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"data": list})
}

type hypothesisInput struct {
	Statement         string  `json:"statement"`
	Status            string  `json:"status"`
	VerificationNotes string  `json:"verification_notes"`
	EvidenceIDs       []int64 `json:"evidence_ids"`
}

// ValidateEvidenceIDs comprueba que las evidencias pertenezcan a la investigación.
func ValidateEvidenceIDs(ctx context.Context, db database.DBTX, invID int64, ids []int64) bool {
	if len(ids) == 0 {
		return true
	}
	var n int
	_ = db.QueryRow(ctx, `SELECT count(DISTINCT id) FROM evidence WHERE investigation_id=$1 AND id = ANY($2)`, invID, ids).Scan(&n)
	uniq := map[int64]bool{}
	for _, id := range ids {
		uniq[id] = true
	}
	return n == len(uniq)
}

func (h Handler) validateHypothesis(ctx context.Context, invID int64, in *hypothesisInput) error {
	in.Statement = strings.TrimSpace(in.Statement)
	if in.Status == "" {
		in.Status = "pendiente_verificacion"
	}
	v := httpx.NewValidator()
	v.Required("statement", in.Statement)
	v.MaxLen("statement", in.Statement, 3000)
	v.OneOf("status", in.Status, "pendiente_verificacion", "confirmada", "descartada")
	v.Check(ValidateEvidenceIDs(ctx, h.DB.Pool, invID, in.EvidenceIDs), "evidence_ids", "Alguna evidencia no pertenece a la investigación")
	// Rigor técnico: una hipótesis solo se confirma con evidencia vinculada y fundamento escrito.
	if in.Status == "confirmada" {
		v.Check(len(in.EvidenceIDs) > 0, "evidence_ids", "Para confirmar una hipótesis debe vincular al menos una evidencia")
		v.Check(strings.TrimSpace(in.VerificationNotes) != "", "verification_notes", "Describa cómo se verificó la hipótesis")
	}
	if in.Status == "descartada" {
		v.Check(strings.TrimSpace(in.VerificationNotes) != "", "verification_notes", "Indique por qué se descarta la hipótesis")
	}
	return v.Err()
}

func setLinks(ctx context.Context, tx pgx.Tx, table, col string, ownerID int64, ids []int64) error {
	if _, err := tx.Exec(ctx, `DELETE FROM `+table+` WHERE `+col+`=$1`, ownerID); err != nil {
		return err
	}
	for _, eid := range ids {
		if _, err := tx.Exec(ctx, `INSERT INTO `+table+` (`+col+`, evidence_id) VALUES ($1,$2) ON CONFLICT DO NOTHING`, ownerID, eid); err != nil {
			return err
		}
	}
	return nil
}

// SetEvidenceLinks reemplaza los vínculos de evidencia de un elemento (tabla controlada por código).
func SetEvidenceLinks(ctx context.Context, tx pgx.Tx, table, col string, ownerID int64, ids []int64) error {
	return setLinks(ctx, tx, table, col, ownerID, ids)
}

func (h Handler) CreateHypothesis(w http.ResponseWriter, r *http.Request) error {
	invID, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	if err := h.Guard.Investigation(r.Context(), p, invID); err != nil {
		return err
	}
	if err := EnsureOpen(r.Context(), h.DB.Pool, invID); err != nil {
		return err
	}
	var in hypothesisInput
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := h.validateHypothesis(r.Context(), invID, &in); err != nil {
		return err
	}
	var id int64
	err = h.DB.WithTx(r.Context(), func(tx pgx.Tx) error {
		if err := tx.QueryRow(r.Context(), `INSERT INTO hypotheses (investigation_id, statement, status, verification_notes, created_by)
			VALUES ($1,$2,$3,$4,$5) RETURNING id`, invID, in.Statement, in.Status, in.VerificationNotes, p.ID).Scan(&id); err != nil {
			return err
		}
		if err := setLinks(r.Context(), tx, "hypothesis_evidence", "hypothesis_id", id, in.EvidenceIDs); err != nil {
			return err
		}
		return audit.Log(r.Context(), tx, p.Actor(), "crear", "hypothesis", id, map[string]any{"investigation_id": invID, "status": in.Status})
	})
	if err != nil {
		return err
	}
	return httpx.Created(w, map[string]any{"data": map[string]any{"id": id}})
}

func (h Handler) UpdateHypothesis(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	invID, err := h.Guard.InvestigationOf(r.Context(), p, "hypotheses", id)
	if err != nil {
		return err
	}
	if err := EnsureOpen(r.Context(), h.DB.Pool, invID); err != nil {
		return err
	}
	var in hypothesisInput
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := h.validateHypothesis(r.Context(), invID, &in); err != nil {
		return err
	}
	err = h.DB.WithTx(r.Context(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `UPDATE hypotheses SET statement=$1, status=$2, verification_notes=$3, updated_at=now() WHERE id=$4`,
			in.Statement, in.Status, in.VerificationNotes, id); err != nil {
			return err
		}
		if err := setLinks(r.Context(), tx, "hypothesis_evidence", "hypothesis_id", id, in.EvidenceIDs); err != nil {
			return err
		}
		return audit.Log(r.Context(), tx, p.Actor(), "actualizar", "hypothesis", id, map[string]any{"status": in.Status})
	})
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"data": map[string]any{"id": id}})
}

func (h Handler) DeleteHypothesis(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	invID, err := h.Guard.InvestigationOf(r.Context(), p, "hypotheses", id)
	if err != nil {
		return err
	}
	if err := EnsureOpen(r.Context(), h.DB.Pool, invID); err != nil {
		return err
	}
	if _, err := h.DB.Pool.Exec(r.Context(), `DELETE FROM hypotheses WHERE id=$1`, id); err != nil {
		return err
	}
	audit.Log(r.Context(), h.DB.Pool, p.Actor(), "eliminar", "hypothesis", id, nil)
	return httpx.NoContent(w)
}

// ---------------------------------------------------------------- Causas identificadas

type Cause struct {
	ID              int64     `json:"id"`
	InvestigationID int64     `json:"investigation_id"`
	CauseLevel      string    `json:"cause_level"`
	Description     string    `json:"description"`
	Verification    string    `json:"verification"`
	AnalysisID      *int64    `json:"analysis_id"`
	CreatedAt       time.Time `json:"created_at"`
}

func ListCauses(ctx context.Context, db database.DBTX, invID int64) ([]Cause, error) {
	rows, err := db.Query(ctx, `SELECT id, investigation_id, cause_level, description, verification, analysis_id, created_at
		FROM identified_causes WHERE investigation_id=$1
		ORDER BY array_position(ARRAY['acto_subestandar','condicion_subestandar','factor_personal','factor_trabajo','falta_control'], cause_level), id`, invID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Cause{}
	for rows.Next() {
		var c Cause
		if err := rows.Scan(&c.ID, &c.InvestigationID, &c.CauseLevel, &c.Description, &c.Verification, &c.AnalysisID, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (h Handler) ListCauses(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	if err := h.Guard.Investigation(r.Context(), auth.FromContext(r.Context()), id); err != nil {
		return err
	}
	list, err := ListCauses(r.Context(), h.DB.Pool, id)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"data": list})
}

type causeInput struct {
	CauseLevel   string `json:"cause_level"`
	Description  string `json:"description"`
	Verification string `json:"verification"`
	AnalysisID   *int64 `json:"analysis_id"`
}

func (h Handler) validateCause(ctx context.Context, invID int64, in *causeInput) error {
	in.Description = strings.TrimSpace(in.Description)
	if in.Verification == "" {
		in.Verification = "hipotesis"
	}
	v := httpx.NewValidator()
	v.Check(catalogs.Valid("cause_level", in.CauseLevel), "cause_level", "Nivel de causa inválido")
	v.Required("description", in.Description)
	v.MaxLen("description", in.Description, 3000)
	v.OneOf("verification", in.Verification, "confirmada", "hipotesis", "descartada")
	if in.AnalysisID != nil {
		var ok bool
		_ = h.DB.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM causal_analyses WHERE id=$1 AND investigation_id=$2)`, *in.AnalysisID, invID).Scan(&ok)
		v.Check(ok, "analysis_id", "El análisis no pertenece a la investigación")
	}
	return v.Err()
}

func (h Handler) CreateCause(w http.ResponseWriter, r *http.Request) error {
	invID, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	if err := h.Guard.Investigation(r.Context(), p, invID); err != nil {
		return err
	}
	if err := EnsureOpen(r.Context(), h.DB.Pool, invID); err != nil {
		return err
	}
	var in causeInput
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := h.validateCause(r.Context(), invID, &in); err != nil {
		return err
	}
	var id int64
	if err := h.DB.Pool.QueryRow(r.Context(), `INSERT INTO identified_causes (investigation_id, cause_level, description, verification, analysis_id, created_by)
		VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`, invID, in.CauseLevel, in.Description, in.Verification, in.AnalysisID, p.ID).Scan(&id); err != nil {
		return err
	}
	audit.Log(r.Context(), h.DB.Pool, p.Actor(), "crear", "cause", id, map[string]any{"investigation_id": invID, "verification": in.Verification})
	return httpx.Created(w, map[string]any{"data": map[string]any{"id": id}})
}

func (h Handler) UpdateCause(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	invID, err := h.Guard.InvestigationOf(r.Context(), p, "identified_causes", id)
	if err != nil {
		return err
	}
	if err := EnsureOpen(r.Context(), h.DB.Pool, invID); err != nil {
		return err
	}
	var in causeInput
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := h.validateCause(r.Context(), invID, &in); err != nil {
		return err
	}
	if _, err := h.DB.Pool.Exec(r.Context(), `UPDATE identified_causes SET cause_level=$1, description=$2, verification=$3, analysis_id=$4, updated_at=now() WHERE id=$5`,
		in.CauseLevel, in.Description, in.Verification, in.AnalysisID, id); err != nil {
		return err
	}
	audit.Log(r.Context(), h.DB.Pool, p.Actor(), "actualizar", "cause", id, map[string]any{"verification": in.Verification})
	return httpx.OK(w, map[string]any{"data": map[string]any{"id": id}})
}

func (h Handler) DeleteCause(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	invID, err := h.Guard.InvestigationOf(r.Context(), p, "identified_causes", id)
	if err != nil {
		return err
	}
	if err := EnsureOpen(r.Context(), h.DB.Pool, invID); err != nil {
		return err
	}
	if _, err := h.DB.Pool.Exec(r.Context(), `DELETE FROM identified_causes WHERE id=$1`, id); err != nil {
		return err
	}
	audit.Log(r.Context(), h.DB.Pool, p.Actor(), "eliminar", "cause", id, nil)
	return httpx.NoContent(w)
}
