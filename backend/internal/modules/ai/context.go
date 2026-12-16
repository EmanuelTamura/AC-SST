package ai

import (
	"context"
	"time"

	"acsst/internal/modules/actions"
	"acsst/internal/modules/catalogs"
	"acsst/internal/modules/causal"
	"acsst/internal/modules/evidence"
	"acsst/internal/modules/investigations"
	"acsst/internal/platform/database"
)

// CaseContext es la información del caso que se entrega al asistente. Por privacidad NO
// incluye datos personales del trabajador (nombre, documento, teléfono, fecha de nacimiento)
// ni el contenido de los archivos de evidencia: solo sus metadatos.
type CaseContext struct {
	InvestigationID int64           `json:"investigation_id"`
	Status          string          `json:"estado_investigacion"`
	Accident        AccidentCtx     `json:"accidente"`
	Investigation   InvestigationCx `json:"investigacion"`
	Evidence        []EvidenceCtx   `json:"evidencias"`
	Hypotheses      []HypothesisCtx `json:"hipotesis"`
	Causes          []CauseCtx      `json:"causas_identificadas"`
	Analyses        []AnalysisCtx   `json:"analisis_causales"`
	Actions         []ActionCtx     `json:"acciones"`
}

type AccidentCtx struct {
	Code                  string `json:"codigo"`
	OccurredAt            string `json:"fecha_hora"`
	Company               string `json:"empresa"`
	Area                  string `json:"area"`
	SpecificLocation      string `json:"ubicacion"`
	JobPosition           string `json:"puesto_trabajo"`
	WorkerRegistered      bool   `json:"trabajador_registrado"`
	Narrative             string `json:"relato"`
	Activity              string `json:"actividad"`
	Equipment             string `json:"equipo_maquinaria_herramienta"`
	EnvironmentConditions string `json:"condiciones_entorno"`
	EventSequence         string `json:"secuencia_acontecimientos"`
	Witnesses             string `json:"testigos"`
	AccidentType          string `json:"tipo_accidente"`
	InjuryType            string `json:"tipo_lesion"`
	BodyPart              string `json:"parte_cuerpo"`
	Severity              string `json:"gravedad"`
	RestDays              int    `json:"dias_descanso"`
}

type InvestigationCx struct {
	FactsReconstruction string `json:"reconstruccion_hechos"`
	ContributingFactors string `json:"factores_contribuyentes"`
	Conclusions         string `json:"conclusiones"`
	Recommendations     string `json:"recomendaciones"`
}

type EvidenceCtx struct {
	ID          int64  `json:"id"`
	Kind        string `json:"tipo"`
	Title       string `json:"titulo"`
	Description string `json:"descripcion"`
	FileName    string `json:"archivo"`
	CollectedAt string `json:"fecha_recoleccion"`
	CollectedBy string `json:"recolectada_por"`
}

type HypothesisCtx struct {
	ID          int64   `json:"id"`
	Statement   string  `json:"enunciado"`
	Status      string  `json:"estado"`
	Notes       string  `json:"notas_verificacion"`
	EvidenceIDs []int64 `json:"evidencias"`
}

type CauseCtx struct {
	ID           int64  `json:"id"`
	Level        string `json:"nivel"`
	Description  string `json:"descripcion"`
	Verification string `json:"verificacion"`
}

type AnalysisCtx struct {
	Methodology string     `json:"metodologia"`
	Title       string     `json:"titulo"`
	Problem     string     `json:"problema"`
	Status      string     `json:"estado"`
	Elements    []ElemCtx  `json:"elementos"`
	Relations   [][2]int64 `json:"relaciones_causa_efecto,omitempty"`
}

type ElemCtx struct {
	ID           int64   `json:"id"`
	Level        string  `json:"nivel,omitempty"`
	Category     string  `json:"categoria,omitempty"`
	Text         string  `json:"texto"`
	Answer       string  `json:"respuesta,omitempty"`
	ParentID     *int64  `json:"pregunta_anterior,omitempty"`
	Verification string  `json:"verificacion"`
	RootCause    bool    `json:"causa_subyacente,omitempty"`
	EvidenceIDs  []int64 `json:"evidencias,omitempty"`
}

type ActionCtx struct {
	ID            int64  `json:"id"`
	CauseID       *int64 `json:"causa_id"`
	Description   string `json:"descripcion"`
	ControlLevel  string `json:"jerarquia_control"`
	Status        string `json:"estado"`
	DueDate       string `json:"fecha_limite"`
	Effectiveness string `json:"eficacia"`
}

func opt(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// BuildContext reúne el estado actual de la investigación.
func BuildContext(ctx context.Context, db database.DBTX, invID int64) (*CaseContext, error) {
	inv, err := investigations.GetInvestigation(ctx, db, invID)
	if err != nil {
		return nil, err
	}
	c := &CaseContext{InvestigationID: invID, Status: inv.Status, Investigation: InvestigationCx{
		FactsReconstruction: inv.FactsReconstruction, ContributingFactors: inv.ContributingFactors,
		Conclusions: inv.Conclusions, Recommendations: inv.Recommendations}}
	var a AccidentCtx
	var occurred time.Time
	var area *string
	var workerID *int64
	if err := db.QueryRow(ctx, `SELECT a.code, a.occurred_at, c.name, ar.name, a.specific_location, a.job_position, a.worker_id, a.narrative,
		a.activity, a.equipment, a.environment_conditions, a.event_sequence, a.witnesses, a.accident_type, a.injury_type, a.body_part,
		a.severity, a.rest_days FROM accidents a JOIN companies c ON c.id=a.company_id LEFT JOIN areas ar ON ar.id=a.area_id
		WHERE a.id=$1`, inv.AccidentID).Scan(&a.Code, &occurred, &a.Company, &area, &a.SpecificLocation, &a.JobPosition, &workerID,
		&a.Narrative, &a.Activity, &a.Equipment, &a.EnvironmentConditions, &a.EventSequence, &a.Witnesses, &a.AccidentType,
		&a.InjuryType, &a.BodyPart, &a.Severity, &a.RestDays); err != nil {
		return nil, err
	}
	a.OccurredAt = occurred.Format("2006-01-02 15:04")
	a.Area = opt(area)
	a.WorkerRegistered = workerID != nil
	a.AccidentType = catalogs.Label("accident_type", a.AccidentType)
	a.Severity = catalogs.Label("severity", a.Severity)
	if a.InjuryType != "" {
		a.InjuryType = catalogs.Label("injury_type", a.InjuryType)
	}
	if a.BodyPart != "" {
		a.BodyPart = catalogs.Label("body_part", a.BodyPart)
	}
	c.Accident = a

	evs, err := evidence.List(ctx, db, invID)
	if err != nil {
		return nil, err
	}
	for _, e := range evs {
		ec := EvidenceCtx{ID: e.ID, Kind: e.Kind, Title: e.Title, Description: e.Description, FileName: e.FileName, CollectedBy: e.CollectedBy}
		if e.CollectedAt != nil {
			ec.CollectedAt = e.CollectedAt.Format("2006-01-02")
		}
		c.Evidence = append(c.Evidence, ec)
	}
	hs, err := investigations.ListHypotheses(ctx, db, invID)
	if err != nil {
		return nil, err
	}
	for _, h := range hs {
		c.Hypotheses = append(c.Hypotheses, HypothesisCtx{h.ID, h.Statement, h.Status, h.VerificationNotes, h.EvidenceIDs})
	}
	cs, err := investigations.ListCauses(ctx, db, invID)
	if err != nil {
		return nil, err
	}
	for _, x := range cs {
		c.Causes = append(c.Causes, CauseCtx{x.ID, x.CauseLevel, x.Description, x.Verification})
	}
	ans, err := causal.ListAnalyses(ctx, db, invID)
	if err != nil {
		return nil, err
	}
	for _, an := range ans {
		full, err := causal.Load(ctx, db, an.ID)
		if err != nil {
			return nil, err
		}
		ac := AnalysisCtx{Methodology: an.MethodologyName, Title: an.Title, Problem: an.ProblemStatement, Status: an.Status}
		for _, n := range full.Nodes {
			ac.Elements = append(ac.Elements, ElemCtx{ID: n.ID, Level: n.Level, Category: n.Category, Text: n.Description, Verification: n.Verification, EvidenceIDs: n.EvidenceIDs})
		}
		for _, l := range full.Links {
			ac.Relations = append(ac.Relations, [2]int64{l.FromNodeID, l.ToNodeID})
		}
		for _, s := range full.Whys {
			ac.Elements = append(ac.Elements, ElemCtx{ID: s.ID, Text: s.Question, Answer: s.Answer, ParentID: s.ParentID, Verification: s.Verification, RootCause: s.IsRootCause, EvidenceIDs: s.EvidenceIDs})
		}
		c.Analyses = append(c.Analyses, ac)
	}
	acts, err := actions.ListByInvestigation(ctx, db, invID)
	if err != nil {
		return nil, err
	}
	for _, x := range acts {
		c.Actions = append(c.Actions, ActionCtx{x.ID, x.CauseID, x.Description, x.ControlLevel, x.Status, x.DueDate.Format("2006-01-02"), x.Effectiveness})
	}
	return c, nil
}
