// Package ai implementa el asistente de investigación. El asistente propone; el
// investigador decide. Toda sugerencia nace "pendiente" y queda trazada con su ejecución,
// su proveedor y su revisión humana.
package ai

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"acsst/internal/modules/audit"
	"acsst/internal/modules/auth"
	"acsst/internal/modules/investigations"
	"acsst/internal/platform/database"
	"acsst/internal/platform/httpx"
)

// Tareas disponibles del asistente (agrupan las 10 funciones requeridas).
var Tasks = map[string]string{
	"descripcion": "Analizar la descripción, identificar información faltante y formular preguntas",
	"evidencias":  "Clasificar evidencias y relacionarlas con las hipótesis causales",
	"causas":      "Sugerir posibles causas inmediatas, básicas y deficiencias organizacionales (hipótesis)",
	"medidas":     "Proponer medidas correctivas y preventivas según la jerarquía de controles",
	"coherencia":  "Revisar la coherencia del análisis realizado",
}

var Kinds = []string{
	"analisis_descripcion", "pregunta", "informacion_faltante", "clasificacion_evidencia", "causa_inmediata",
	"causa_basica", "deficiencia_organizacional", "relacion_evidencia_hipotesis", "medida", "coherencia",
}

type Suggestion struct {
	Kind             string  `json:"kind"`
	StatementType    string  `json:"statement_type"`
	Content          string  `json:"content"`
	Rationale        string  `json:"rationale"`
	SupportedBy      string  `json:"supported_by"`
	EvidenceIDs      []int64 `json:"evidence_ids"`
	InsufficientInfo bool    `json:"insufficient_info"`
}

type Result struct {
	Summary      string
	Suggestions  []Suggestion
	InputTokens  int
	OutputTokens int
}

// Provider es la abstracción del proveedor de IA (real o demostrativo).
type Provider interface {
	Name() string
	Model() string
	Mode() string // "ia" | "demostrativo"
	Run(ctx context.Context, task string, c *CaseContext) (Result, error)
}

type Handler struct {
	DB       *database.DB
	Guard    auth.Guard
	Provider Provider
}

var blame = regexp.MustCompile(`(?i)(descuido|negligencia|imprudencia|error humano|culpa del trabajador|falta de atenci[oó]n|distracci[oó]n|no tuvo cuidado)`)

// Sanitize aplica las reglas fundamentales del asistente en el servidor, con
// independencia de lo que devuelva el modelo:
//   - descarta evidencias inexistentes (nunca inventar evidencias);
//   - las causas sugeridas siempre son hipótesis, nunca causas confirmadas;
//   - un "hecho" sin respaldo verificable se degrada a "inferencia";
//   - advierte cuando una causa se atribuye solo a la conducta del trabajador.
func Sanitize(in []Suggestion, c *CaseContext) []Suggestion {
	valid := map[int64]bool{}
	for _, e := range c.Evidence {
		valid[e.ID] = true
	}
	kinds := map[string]bool{}
	for _, k := range Kinds {
		kinds[k] = true
	}
	out := []Suggestion{}
	for _, s := range in {
		s.Content = strings.TrimSpace(s.Content)
		if s.Content == "" {
			continue
		}
		if !kinds[s.Kind] {
			s.Kind = "analisis_descripcion"
		}
		ids := []int64{}
		dropped := 0
		for _, id := range s.EvidenceIDs {
			if valid[id] {
				ids = append(ids, id)
			} else {
				dropped++
			}
		}
		s.EvidenceIDs = ids
		if dropped > 0 {
			s.Rationale = strings.TrimSpace(s.Rationale + fmt.Sprintf(" [Sistema: se descartaron %d referencia(s) a evidencias inexistentes.]", dropped))
		}
		switch s.Kind {
		case "causa_inmediata", "causa_basica", "deficiencia_organizacional", "relacion_evidencia_hipotesis":
			s.StatementType = "hipotesis"
		case "pregunta":
			s.StatementType = "pregunta"
		case "medida":
			s.StatementType = "recomendacion"
		}
		switch s.StatementType {
		case "hecho", "inferencia", "hipotesis", "pregunta", "recomendacion":
		default:
			s.StatementType = "inferencia"
		}
		if s.StatementType == "hecho" && len(s.EvidenceIDs) == 0 && strings.TrimSpace(s.SupportedBy) == "" {
			s.StatementType = "inferencia"
		}
		if strings.HasPrefix(s.Kind, "causa") && blame.MatchString(s.Content) {
			s.Rationale = strings.TrimSpace(s.Rationale + " [Sistema: esta sugerencia alude a la conducta del trabajador; no atribuya responsabilidad sin analizar los factores del trabajo y la falta de control que la explican.]")
		}
		if len(s.EvidenceIDs) == 0 && strings.TrimSpace(s.SupportedBy) == "" && s.StatementType == "hipotesis" {
			s.InsufficientInfo = true
		}
		out = append(out, s)
	}
	return out
}

func (h Handler) Status(w http.ResponseWriter, r *http.Request) error {
	tasks := []map[string]string{}
	for _, k := range []string{"descripcion", "evidencias", "causas", "medidas", "coherencia"} {
		tasks = append(tasks, map[string]string{"code": k, "label": Tasks[k]})
	}
	notice := "Asistente de IA conectado al proveedor configurado. Las sugerencias requieren revisión del investigador."
	if h.Provider.Mode() == "demostrativo" {
		notice = "MODO DEMOSTRATIVO: no hay un proveedor de IA configurado. Las sugerencias provienen de reglas y listas de verificación predefinidas; NO son resultados de una IA."
	}
	return httpx.OK(w, map[string]any{"mode": h.Provider.Mode(), "provider": h.Provider.Name(), "model": h.Provider.Model(), "notice": notice, "tasks": tasks})
}

type StoredSuggestion struct {
	ID               int64      `json:"id"`
	RunID            int64      `json:"run_id"`
	RunMode          string     `json:"run_mode"`
	RunProvider      string     `json:"run_provider"`
	Kind             string     `json:"kind"`
	StatementType    string     `json:"statement_type"`
	Content          string     `json:"content"`
	Rationale        string     `json:"rationale"`
	SupportedBy      string     `json:"supported_by"`
	EvidenceIDs      []int64    `json:"evidence_ids"`
	InsufficientInfo bool       `json:"insufficient_info"`
	Status           string     `json:"status"`
	ModifiedContent  string     `json:"modified_content"`
	ReviewerNotes    string     `json:"reviewer_notes"`
	ReviewedBy       *string    `json:"reviewed_by"`
	ReviewedAt       *time.Time `json:"reviewed_at"`
	CreatedAt        time.Time  `json:"created_at"`
}

type Run struct {
	ID           int64     `json:"id"`
	Task         string    `json:"task"`
	Mode         string    `json:"mode"`
	Provider     string    `json:"provider"`
	Model        string    `json:"model"`
	Summary      string    `json:"summary"`
	Error        string    `json:"error"`
	InputTokens  int       `json:"input_tokens"`
	OutputTokens int       `json:"output_tokens"`
	CreatedBy    *string   `json:"created_by"`
	CreatedAt    time.Time `json:"created_at"`
}

const sugSelect = `SELECT s.id, s.run_id, r.mode, r.provider, s.kind, s.statement_type, s.content, s.rationale, s.supported_by, s.evidence_ids,
	s.insufficient_info, s.status, s.modified_content, s.reviewer_notes, u.full_name, s.reviewed_at, s.created_at
	FROM ai_suggestions s JOIN ai_runs r ON r.id=s.run_id LEFT JOIN users u ON u.id=s.reviewed_by`

func scanSug(row pgx.Row) (StoredSuggestion, error) {
	var s StoredSuggestion
	err := row.Scan(&s.ID, &s.RunID, &s.RunMode, &s.RunProvider, &s.Kind, &s.StatementType, &s.Content, &s.Rationale, &s.SupportedBy,
		&s.EvidenceIDs, &s.InsufficientInfo, &s.Status, &s.ModifiedContent, &s.ReviewerNotes, &s.ReviewedBy, &s.ReviewedAt, &s.CreatedAt)
	return s, err
}

func ListSuggestions(ctx context.Context, db database.DBTX, invID int64) ([]StoredSuggestion, error) {
	rows, err := db.Query(ctx, sugSelect+` WHERE s.investigation_id=$1 ORDER BY s.id DESC`, invID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StoredSuggestion{}
	for rows.Next() {
		s, err := scanSug(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (h Handler) List(w http.ResponseWriter, r *http.Request) error {
	invID, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	if err := h.Guard.Investigation(r.Context(), auth.FromContext(r.Context()), invID); err != nil {
		return err
	}
	sugs, err := ListSuggestions(r.Context(), h.DB.Pool, invID)
	if err != nil {
		return err
	}
	rows, err := h.DB.Pool.Query(r.Context(), `SELECT r.id, r.task, r.mode, r.provider, r.model, r.summary, r.error, r.input_tokens, r.output_tokens,
		u.full_name, r.created_at FROM ai_runs r LEFT JOIN users u ON u.id=r.created_by WHERE r.investigation_id=$1 ORDER BY r.id DESC LIMIT 50`, invID)
	if err != nil {
		return err
	}
	defer rows.Close()
	runs := []Run{}
	for rows.Next() {
		var x Run
		if err := rows.Scan(&x.ID, &x.Task, &x.Mode, &x.Provider, &x.Model, &x.Summary, &x.Error, &x.InputTokens, &x.OutputTokens, &x.CreatedBy, &x.CreatedAt); err != nil {
			return err
		}
		runs = append(runs, x)
	}
	return httpx.OK(w, map[string]any{"data": sugs, "runs": runs})
}

// RunTask ejecuta una tarea del asistente sobre la investigación y guarda las sugerencias.
func (h Handler) RunTask(w http.ResponseWriter, r *http.Request) error {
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
	var in struct {
		Task string `json:"task"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if _, ok := Tasks[in.Task]; !ok {
		return httpx.BadRequest("Tarea del asistente no válida")
	}
	cc, err := BuildContext(r.Context(), h.DB.Pool, invID)
	if err != nil {
		return err
	}
	res, runErr := h.Provider.Run(r.Context(), in.Task, cc)
	errText := ""
	if runErr != nil {
		slog.Error("asistente IA", "task", in.Task, "error", runErr)
		errText = runErr.Error()
	}
	res.Suggestions = Sanitize(res.Suggestions, cc)
	var runID int64
	err = h.DB.WithTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		if err := tx.QueryRow(ctx, `INSERT INTO ai_runs (investigation_id, task, mode, provider, model, input_tokens, output_tokens, summary, error, created_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id`, invID, in.Task, h.Provider.Mode(), h.Provider.Name(), h.Provider.Model(),
			res.InputTokens, res.OutputTokens, res.Summary, errText, p.ID).Scan(&runID); err != nil {
			return err
		}
		for _, s := range res.Suggestions {
			if _, err := tx.Exec(ctx, `INSERT INTO ai_suggestions (run_id, investigation_id, kind, statement_type, content, rationale, supported_by, evidence_ids, insufficient_info)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`, runID, invID, s.Kind, s.StatementType, s.Content, s.Rationale, s.SupportedBy, s.EvidenceIDs, s.InsufficientInfo); err != nil {
				return err
			}
		}
		return audit.Log(ctx, tx, p.Actor(), "ejecutar_asistente", "investigation", invID, map[string]any{"task": in.Task, "mode": h.Provider.Mode(), "sugerencias": len(res.Suggestions)})
	})
	if err != nil {
		return err
	}
	if runErr != nil {
		return httpx.NewError(http.StatusBadGateway, "ia_no_disponible", "El proveedor de IA no respondió correctamente: "+errText+". La ejecución quedó registrada.")
	}
	return httpx.Created(w, map[string]any{"run_id": runID, "mode": h.Provider.Mode(), "summary": res.Summary, "count": len(res.Suggestions)})
}

// Review registra la decisión del investigador sobre una sugerencia.
func (h Handler) Review(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	invID, err := h.Guard.InvestigationOf(r.Context(), p, "ai_suggestions", id)
	if err != nil {
		return err
	}
	if err := investigations.EnsureOpen(r.Context(), h.DB.Pool, invID); err != nil {
		return err
	}
	var in struct {
		Status          string `json:"status"`
		ModifiedContent string `json:"modified_content"`
		ReviewerNotes   string `json:"reviewer_notes"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	v := httpx.NewValidator()
	v.OneOf("status", in.Status, "pendiente", "aceptada", "modificada", "rechazada", "confirmada")
	if in.Status == "modificada" {
		v.Required("modified_content", in.ModifiedContent)
	}
	if in.Status == "confirmada" || in.Status == "rechazada" {
		v.Check(strings.TrimSpace(in.ReviewerNotes) != "", "reviewer_notes",
			map[bool]string{true: "Indique cómo se confirmó mediante la investigación (evidencias, verificación)", false: "Indique el motivo del rechazo"}[in.Status == "confirmada"])
	}
	v.MaxLen("modified_content", in.ModifiedContent, 5000)
	v.MaxLen("reviewer_notes", in.ReviewerNotes, 3000)
	if err := v.Err(); err != nil {
		return err
	}
	if _, err := h.DB.Pool.Exec(r.Context(), `UPDATE ai_suggestions SET status=$1, modified_content=$2, reviewer_notes=$3, reviewed_by=$4,
		reviewed_at=now() WHERE id=$5`, in.Status, in.ModifiedContent, in.ReviewerNotes, p.ID, id); err != nil {
		return err
	}
	audit.Log(r.Context(), h.DB.Pool, p.Actor(), "revisar_sugerencia", "ai_suggestion", id, map[string]any{"status": in.Status})
	s, err := scanSug(h.DB.Pool.QueryRow(r.Context(), sugSelect+` WHERE s.id=$1`, id))
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"data": s})
}

// Promote convierte una sugerencia aceptada/modificada en hipótesis pendiente de verificación.
func (h Handler) Promote(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	invID, err := h.Guard.InvestigationOf(r.Context(), p, "ai_suggestions", id)
	if err != nil {
		return err
	}
	if err := investigations.EnsureOpen(r.Context(), h.DB.Pool, invID); err != nil {
		return err
	}
	s, err := scanSug(h.DB.Pool.QueryRow(r.Context(), sugSelect+` WHERE s.id=$1`, id))
	if err != nil {
		return err
	}
	if s.Status != "aceptada" && s.Status != "modificada" {
		return httpx.Conflict("Primero acepte o modifique la sugerencia")
	}
	text := s.Content
	if s.Status == "modificada" {
		text = s.ModifiedContent
	}
	var hid int64
	err = h.DB.WithTx(r.Context(), func(tx pgx.Tx) error {
		if err := tx.QueryRow(r.Context(), `INSERT INTO hypotheses (investigation_id, statement, status, source, verification_notes, created_by)
			VALUES ($1,$2,'pendiente_verificacion','asistente_ia',$3,$4) RETURNING id`, invID, text,
			fmt.Sprintf("Originada en la sugerencia #%d del asistente (%s).", s.ID, s.RunMode), p.ID).Scan(&hid); err != nil {
			return err
		}
		if err := investigations.SetEvidenceLinks(r.Context(), tx, "hypothesis_evidence", "hypothesis_id", hid, s.EvidenceIDs); err != nil {
			return err
		}
		return audit.Log(r.Context(), tx, p.Actor(), "convertir_en_hipotesis", "ai_suggestion", id, map[string]any{"hypothesis_id": hid})
	})
	if err != nil {
		return err
	}
	return httpx.Created(w, map[string]any{"hypothesis_id": hid})
}
