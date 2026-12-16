// Package causal implementa las tres metodologías de análisis causal, cada una con sus
// reglas estructurales propias:
//   - Modelo de Causalidad de Pérdidas: secuencia falta de control → causas básicas →
//     causas inmediatas → accidente → pérdida (relaciones solo entre niveles contiguos).
//   - Árbol de Causas: un único hecho final; antecedentes enlazados sin ciclos;
//     relaciones de cadena, conjunción y disyunción derivadas de la estructura.
//   - Cinco Porqués: preguntas sucesivas sin límite de profundidad y con ramificaciones.
package causal

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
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

const (
	LossCausation = "loss_causation"
	CauseTree     = "cause_tree"
	FiveWhys      = "five_whys"
)

var lossOrder = []string{"falta_control", "causa_basica", "causa_inmediata", "accidente", "perdida"}

func lossIndex(level string) int {
	for i, l := range lossOrder {
		if l == level {
			return i
		}
	}
	return -1
}

type Analysis struct {
	ID               int64     `json:"id"`
	InvestigationID  int64     `json:"investigation_id"`
	MethodologyCode  string    `json:"methodology_code"`
	MethodologyName  string    `json:"methodology_name"`
	Title            string    `json:"title"`
	ProblemStatement string    `json:"problem_statement"`
	Status           string    `json:"status"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
	ItemsCount       int       `json:"items_count"`
}

type Node struct {
	ID           int64   `json:"id"`
	AnalysisID   int64   `json:"analysis_id"`
	Level        string  `json:"level"`
	Category     string  `json:"category"`
	Description  string  `json:"description"`
	Verification string  `json:"verification"`
	IsVariation  bool    `json:"is_variation"`
	Position     int     `json:"position"`
	EvidenceIDs  []int64 `json:"evidence_ids"`
	Relation     string  `json:"relation,omitempty"` // árbol: cadena | conjuncion (según antecedentes)
	Disjunction  bool    `json:"disjunction,omitempty"`
}

type Link struct {
	ID         int64 `json:"id"`
	FromNodeID int64 `json:"from_node_id"`
	ToNodeID   int64 `json:"to_node_id"`
}

type WhyStep struct {
	ID                      int64   `json:"id"`
	ParentID                *int64  `json:"parent_id"`
	Question                string  `json:"question"`
	Answer                  string  `json:"answer"`
	Verification            string  `json:"verification"`
	IsRootCause             bool    `json:"is_root_cause"`
	InterventionOpportunity string  `json:"intervention_opportunity"`
	Position                int     `json:"position"`
	Depth                   int     `json:"depth"`
	EvidenceIDs             []int64 `json:"evidence_ids"`
}

type Finding struct {
	Level   string `json:"level"` // error | advertencia | info
	Message string `json:"message"`
}

type Full struct {
	Analysis
	Nodes    []Node    `json:"nodes"`
	Links    []Link    `json:"links"`
	Whys     []WhyStep `json:"whys"`
	Findings []Finding `json:"findings"`
}

type Handler struct {
	DB    *database.DB
	Guard auth.Guard
}

const anSelect = `SELECT x.id, x.investigation_id, x.methodology_code, m.name, x.title, x.problem_statement, x.status, x.created_at, x.updated_at,
	(SELECT count(*) FROM causal_nodes n WHERE n.analysis_id=x.id) + (SELECT count(*) FROM why_steps s WHERE s.analysis_id=x.id)
	FROM causal_analyses x JOIN methodologies m ON m.code=x.methodology_code`

func scanAn(row pgx.Row) (Analysis, error) {
	var a Analysis
	err := row.Scan(&a.ID, &a.InvestigationID, &a.MethodologyCode, &a.MethodologyName, &a.Title, &a.ProblemStatement, &a.Status, &a.CreatedAt, &a.UpdatedAt, &a.ItemsCount)
	return a, err
}

func ListAnalyses(ctx context.Context, db database.DBTX, invID int64) ([]Analysis, error) {
	rows, err := db.Query(ctx, anSelect+` WHERE x.investigation_id=$1 ORDER BY x.id`, invID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Analysis{}
	for rows.Next() {
		a, err := scanAn(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// Load obtiene un análisis completo con la validación estructural de su metodología.
func Load(ctx context.Context, db database.DBTX, id int64) (*Full, error) {
	a, err := scanAn(db.QueryRow(ctx, anSelect+` WHERE x.id=$1`, id))
	if err != nil {
		return nil, err
	}
	f := &Full{Analysis: a, Nodes: []Node{}, Links: []Link{}, Whys: []WhyStep{}}
	rows, err := db.Query(ctx, `SELECT n.id, n.analysis_id, n.level, n.category, n.description, n.verification, n.is_variation, n.position,
		COALESCE(array_agg(ne.evidence_id ORDER BY ne.evidence_id) FILTER (WHERE ne.evidence_id IS NOT NULL), '{}')
		FROM causal_nodes n LEFT JOIN node_evidence ne ON ne.node_id=n.id WHERE n.analysis_id=$1 GROUP BY n.id ORDER BY n.position, n.id`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var n Node
		if err := rows.Scan(&n.ID, &n.AnalysisID, &n.Level, &n.Category, &n.Description, &n.Verification, &n.IsVariation, &n.Position, &n.EvidenceIDs); err != nil {
			rows.Close()
			return nil, err
		}
		f.Nodes = append(f.Nodes, n)
	}
	rows.Close()
	rows, err = db.Query(ctx, `SELECT id, from_node_id, to_node_id FROM causal_links WHERE analysis_id=$1 ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var l Link
		if err := rows.Scan(&l.ID, &l.FromNodeID, &l.ToNodeID); err != nil {
			rows.Close()
			return nil, err
		}
		f.Links = append(f.Links, l)
	}
	rows.Close()
	rows, err = db.Query(ctx, `WITH RECURSIVE t AS (
			SELECT s.*, 1 AS depth FROM why_steps s WHERE s.analysis_id=$1 AND s.parent_id IS NULL
			UNION ALL SELECT c.*, t.depth+1 FROM why_steps c JOIN t ON c.parent_id=t.id)
		SELECT t.id, t.parent_id, t.question, t.answer, t.verification, t.is_root_cause, t.intervention_opportunity, t.position, t.depth,
		COALESCE((SELECT array_agg(evidence_id ORDER BY evidence_id) FROM why_step_evidence WHERE step_id=t.id), '{}')
		FROM t ORDER BY t.depth, t.position, t.id`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var s WhyStep
		if err := rows.Scan(&s.ID, &s.ParentID, &s.Question, &s.Answer, &s.Verification, &s.IsRootCause, &s.InterventionOpportunity, &s.Position, &s.Depth, &s.EvidenceIDs); err != nil {
			rows.Close()
			return nil, err
		}
		f.Whys = append(f.Whys, s)
	}
	rows.Close()
	f.Findings = validate(f)
	return f, nil
}

// blamePattern detecta conclusiones que atribuyen la causa únicamente al trabajador.
var blamePattern = regexp.MustCompile(`(?i)\b(descuido|negligencia|imprudencia|error humano|culpa del trabajador|falta de atenci[oó]n|distracci[oó]n)\b`)

func validate(f *Full) []Finding {
	out := []Finding{}
	add := func(level, msg string, args ...any) { out = append(out, Finding{level, fmt.Sprintf(msg, args...)}) }
	byID := map[int64]*Node{}
	for i := range f.Nodes {
		byID[f.Nodes[i].ID] = &f.Nodes[i]
	}
	incoming, outgoing := map[int64]int{}, map[int64]int{}
	for _, l := range f.Links {
		incoming[l.ToNodeID]++
		outgoing[l.FromNodeID]++
	}
	hyp := 0
	for _, n := range f.Nodes {
		if n.Verification == "hipotesis" {
			hyp++
		}
	}
	switch f.MethodologyCode {
	case LossCausation:
		count := map[string]int{}
		for _, n := range f.Nodes {
			count[n.Level]++
		}
		for _, l := range lossOrder {
			if count[l] == 0 {
				add("advertencia", "No hay elementos en el nivel «%s»", catalogs.Label("loss_level", l))
			}
		}
		for _, n := range f.Nodes {
			if n.Level != "falta_control" && incoming[n.ID] == 0 && n.Verification != "descartado" {
				add("advertencia", "«%s» no está vinculado a ninguna causa del nivel anterior", clip(n.Description))
			}
			if n.Level != "perdida" && outgoing[n.ID] == 0 && n.Verification != "descartado" {
				add("advertencia", "«%s» no está vinculado a ningún efecto del nivel siguiente", clip(n.Description))
			}
			if n.Level == "causa_inmediata" && n.Category == "acto_subestandar" && blamePattern.MatchString(n.Description) {
				add("advertencia", "«%s»: evite atribuir la causa al trabajador; identifique los factores del trabajo y la falta de control que la explican", clip(n.Description))
			}
		}
	case CauseTree:
		finals := 0
		for i := range f.Nodes {
			n := &f.Nodes[i]
			if n.Level == "hecho_final" {
				finals++
			}
			switch {
			case incoming[n.ID] >= 2:
				n.Relation = "conjuncion"
			case incoming[n.ID] == 1:
				n.Relation = "cadena"
			}
			n.Disjunction = outgoing[n.ID] >= 2
		}
		if finals == 0 {
			add("error", "Debe identificar el hecho final (lesión o daño) del árbol")
		}
		if finals > 1 {
			add("error", "El árbol debe tener un único hecho final")
		}
		reach := reachableToFinal(f)
		for _, n := range f.Nodes {
			if n.Level == "antecedente" && !reach[n.ID] {
				add("advertencia", "Hecho aislado: «%s» no está conectado con el hecho final", clip(n.Description))
			}
			if n.Level == "antecedente" && incoming[n.ID] == 0 && n.IsVariation && n.Verification != "descartado" {
				add("info", "«%s» es una variación sin antecedentes: pregunte «¿qué fue necesario para que se produjera?»", clip(n.Description))
			}
		}
	case FiveWhys:
		if len(f.Whys) == 0 {
			add("advertencia", "Registre la primera pregunta a partir del problema inicial")
		}
		roots, maxDepth := 0, 0
		for _, s := range f.Whys {
			if s.Depth > maxDepth {
				maxDepth = s.Depth
			}
			if s.IsRootCause {
				roots++
				if s.Verification != "hecho_comprobado" {
					add("advertencia", "La causa subyacente «%s» aún es una hipótesis: verifíquela antes de concluir", clip(s.Answer))
				}
				if blamePattern.MatchString(s.Answer) {
					add("advertencia", "«%s»: una respuesta centrada en la conducta del trabajador suele requerir más «¿por qué?» hasta llegar a factores organizacionales", clip(s.Answer))
				}
				if strings.TrimSpace(s.InterventionOpportunity) == "" {
					add("info", "Defina la oportunidad de intervención para «%s»", clip(s.Answer))
				}
			}
			if strings.TrimSpace(s.Answer) != "" && len(s.EvidenceIDs) == 0 && s.Verification == "hecho_comprobado" {
				add("advertencia", "La respuesta «%s» figura como comprobada pero no tiene evidencia vinculada", clip(s.Answer))
			}
		}
		if len(f.Whys) > 0 && roots == 0 {
			add("info", "Aún no se ha identificado una causa subyacente (marque la respuesta que la representa)")
		}
		if maxDepth > 0 && maxDepth < 3 && roots > 0 {
			add("info", "El análisis tiene %d nivel(es); confirme que la causa identificada no tiene un «¿por qué?» más profundo", maxDepth)
		}
	}
	if hyp > 0 {
		add("info", "%d elemento(s) se mantienen como hipótesis pendientes de verificación", hyp)
	}
	for _, n := range f.Nodes {
		if n.Verification == "hecho_comprobado" && len(n.EvidenceIDs) == 0 {
			add("advertencia", "«%s» figura como hecho comprobado pero no tiene evidencia vinculada", clip(n.Description))
		}
	}
	return out
}

func reachableToFinal(f *Full) map[int64]bool {
	effects := map[int64][]int64{}
	for _, l := range f.Links {
		effects[l.ToNodeID] = append(effects[l.ToNodeID], l.FromNodeID) // del efecto a sus causas
	}
	seen := map[int64]bool{}
	var stack []int64
	for _, n := range f.Nodes {
		if n.Level == "hecho_final" {
			stack = append(stack, n.ID)
		}
	}
	for len(stack) > 0 {
		id := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[id] {
			continue
		}
		seen[id] = true
		stack = append(stack, effects[id]...)
	}
	return seen
}

func clip(s string) string {
	r := []rune(s)
	if len(r) > 70 {
		return string(r[:70]) + "…"
	}
	return s
}

// ---------------------------------------------------------------- Análisis

func (h Handler) List(w http.ResponseWriter, r *http.Request) error {
	invID, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	if err := h.Guard.Investigation(r.Context(), auth.FromContext(r.Context()), invID); err != nil {
		return err
	}
	list, err := ListAnalyses(r.Context(), h.DB.Pool, invID)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"data": list})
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
	var in struct {
		MethodologyCode  string `json:"methodology_code"`
		Title            string `json:"title"`
		ProblemStatement string `json:"problem_statement"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	v := httpx.NewValidator()
	v.OneOf("methodology_code", in.MethodologyCode, LossCausation, CauseTree, FiveWhys)
	v.Required("title", in.Title)
	v.MaxLen("title", in.Title, 200)
	v.MaxLen("problem_statement", in.ProblemStatement, 3000)
	if in.MethodologyCode == FiveWhys {
		v.Required("problem_statement", in.ProblemStatement)
	}
	if err := v.Err(); err != nil {
		return err
	}
	var id int64
	err = h.DB.WithTx(r.Context(), func(tx pgx.Tx) error {
		ctx := r.Context()
		if err := tx.QueryRow(ctx, `INSERT INTO causal_analyses (investigation_id, methodology_code, title, problem_statement, created_by)
			VALUES ($1,$2,$3,$4,$5) RETURNING id`, invID, in.MethodologyCode, strings.TrimSpace(in.Title), in.ProblemStatement, p.ID).Scan(&id); err != nil {
			return err
		}
		// Crear un análisis pasa la investigación de "abierta" a "en análisis".
		if _, err := tx.Exec(ctx, `UPDATE investigations SET status='en_analisis', updated_at=now() WHERE id=$1 AND status='abierta'`, invID); err != nil {
			return err
		}
		if in.MethodologyCode == CauseTree && strings.TrimSpace(in.ProblemStatement) != "" {
			if _, err := tx.Exec(ctx, `INSERT INTO causal_nodes (analysis_id, level, description, verification) VALUES ($1,'hecho_final',$2,'hecho_comprobado')`, id, in.ProblemStatement); err != nil {
				return err
			}
		}
		return audit.Log(ctx, tx, p.Actor(), "crear", "analysis", id, map[string]any{"investigation_id": invID, "methodology": in.MethodologyCode})
	})
	if err != nil {
		return err
	}
	full, err := Load(r.Context(), h.DB.Pool, id)
	if err != nil {
		return err
	}
	return httpx.Created(w, map[string]any{"data": full})
}

func (h Handler) Detail(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	if _, err := h.Guard.InvestigationOf(r.Context(), auth.FromContext(r.Context()), "causal_analyses", id); err != nil {
		return err
	}
	full, err := Load(r.Context(), h.DB.Pool, id)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"data": full})
}

// editable verifica acceso y que la investigación esté abierta; devuelve la metodología.
func (h Handler) editable(ctx context.Context, p *auth.Principal, analysisID int64) (string, int64, error) {
	invID, err := h.Guard.InvestigationOf(ctx, p, "causal_analyses", analysisID)
	if err != nil {
		return "", 0, err
	}
	if err := investigations.EnsureOpen(ctx, h.DB.Pool, invID); err != nil {
		return "", 0, err
	}
	var m string
	err = h.DB.Pool.QueryRow(ctx, `SELECT methodology_code FROM causal_analyses WHERE id=$1`, analysisID).Scan(&m)
	return m, invID, err
}

func (h Handler) respond(w http.ResponseWriter, r *http.Request, analysisID int64, status int) error {
	full, err := Load(r.Context(), h.DB.Pool, analysisID)
	if err != nil {
		return err
	}
	return httpx.JSON(w, status, map[string]any{"data": full})
}

func (h Handler) Update(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	m, _, err := h.editable(r.Context(), p, id)
	if err != nil {
		return err
	}
	var in struct {
		Title            string `json:"title"`
		ProblemStatement string `json:"problem_statement"`
		Status           string `json:"status"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	v := httpx.NewValidator()
	v.Required("title", in.Title)
	v.MaxLen("title", in.Title, 200)
	v.OneOf("status", in.Status, "borrador", "en_revision", "validado")
	if err := v.Err(); err != nil {
		return err
	}
	if in.Status == "validado" {
		full, err := Load(r.Context(), h.DB.Pool, id)
		if err != nil {
			return err
		}
		for _, f := range full.Findings {
			if f.Level == "error" {
				return httpx.Conflict("No se puede validar el análisis: " + f.Message)
			}
		}
		if full.ItemsCount == 0 {
			return httpx.Conflict("No se puede validar un análisis vacío")
		}
	}
	_ = m
	if _, err := h.DB.Pool.Exec(r.Context(), `UPDATE causal_analyses SET title=$1, problem_statement=$2, status=$3, updated_at=now() WHERE id=$4`,
		strings.TrimSpace(in.Title), in.ProblemStatement, in.Status, id); err != nil {
		return err
	}
	audit.Log(r.Context(), h.DB.Pool, p.Actor(), "actualizar", "analysis", id, map[string]any{"status": in.Status})
	return h.respond(w, r, id, http.StatusOK)
}

func (h Handler) Delete(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	if _, _, err := h.editable(r.Context(), p, id); err != nil {
		return err
	}
	if _, err := h.DB.Pool.Exec(r.Context(), `DELETE FROM causal_analyses WHERE id=$1`, id); err != nil {
		return err
	}
	audit.Log(r.Context(), h.DB.Pool, p.Actor(), "eliminar", "analysis", id, nil)
	return httpx.NoContent(w)
}

// ---------------------------------------------------------------- Nodos (pérdidas / árbol)

type nodeInput struct {
	Level        string  `json:"level"`
	Category     string  `json:"category"`
	Description  string  `json:"description"`
	Verification string  `json:"verification"`
	IsVariation  bool    `json:"is_variation"`
	Position     int     `json:"position"`
	EvidenceIDs  []int64 `json:"evidence_ids"`
}

func (h Handler) validateNode(ctx context.Context, methodology string, analysisID, invID, nodeID int64, in *nodeInput) error {
	in.Description = strings.TrimSpace(in.Description)
	if in.Verification == "" {
		in.Verification = "hipotesis"
	}
	v := httpx.NewValidator()
	v.Required("description", in.Description)
	v.MaxLen("description", in.Description, 2000)
	v.Check(catalogs.Valid("verification", in.Verification), "verification", "Estado de verificación inválido")
	v.Check(investigations.ValidateEvidenceIDs(ctx, h.DB.Pool, invID, in.EvidenceIDs), "evidence_ids", "Alguna evidencia no pertenece a la investigación")
	switch methodology {
	case LossCausation:
		v.Check(lossIndex(in.Level) >= 0, "level", "Nivel inválido para el Modelo de Causalidad de Pérdidas")
		if in.Category != "" {
			v.Check(catalogs.Valid("loss_category", in.Category) && catalogs.Hint("loss_category", in.Category) == in.Level, "category", "La categoría no corresponde al nivel seleccionado")
		} else if in.Level != "accidente" {
			v.Add("category", "Seleccione la categoría del elemento")
		}
		if in.Level == "accidente" {
			var n int
			_ = h.DB.Pool.QueryRow(ctx, `SELECT count(*) FROM causal_nodes WHERE analysis_id=$1 AND level='accidente' AND id<>$2`, analysisID, nodeID).Scan(&n)
			v.Check(n == 0, "level", "El modelo admite un único suceso (accidente/incidente)")
		}
	case CauseTree:
		v.OneOf("level", in.Level, "hecho_final", "antecedente")
		in.Category = ""
		if in.Level == "hecho_final" {
			var n int
			_ = h.DB.Pool.QueryRow(ctx, `SELECT count(*) FROM causal_nodes WHERE analysis_id=$1 AND level='hecho_final' AND id<>$2`, analysisID, nodeID).Scan(&n)
			v.Check(n == 0, "level", "El árbol ya tiene un hecho final")
		}
	default:
		return httpx.BadRequest("El método de los Cinco Porqués utiliza preguntas, no nodos")
	}
	return v.Err()
}

func (h Handler) CreateNode(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	m, invID, err := h.editable(r.Context(), p, id)
	if err != nil {
		return err
	}
	var in nodeInput
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := h.validateNode(r.Context(), m, id, invID, 0, &in); err != nil {
		return err
	}
	err = h.DB.WithTx(r.Context(), func(tx pgx.Tx) error {
		var nodeID int64
		if err := tx.QueryRow(r.Context(), `INSERT INTO causal_nodes (analysis_id, level, category, description, verification, is_variation, position)
			VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`, id, in.Level, in.Category, in.Description, in.Verification, in.IsVariation, in.Position).Scan(&nodeID); err != nil {
			return err
		}
		if err := investigations.SetEvidenceLinks(r.Context(), tx, "node_evidence", "node_id", nodeID, in.EvidenceIDs); err != nil {
			return err
		}
		_, err := tx.Exec(r.Context(), `UPDATE causal_analyses SET updated_at=now() WHERE id=$1`, id)
		return err
	})
	if err != nil {
		return err
	}
	return h.respond(w, r, id, http.StatusCreated)
}

func (h Handler) nodeAnalysis(ctx context.Context, nodeID int64) (int64, error) {
	var aid int64
	if err := h.DB.Pool.QueryRow(ctx, `SELECT analysis_id FROM causal_nodes WHERE id=$1`, nodeID).Scan(&aid); err != nil {
		return 0, httpx.NotFound("Elemento no encontrado")
	}
	return aid, nil
}

func (h Handler) UpdateNode(w http.ResponseWriter, r *http.Request) error {
	nodeID, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	aid, err := h.nodeAnalysis(r.Context(), nodeID)
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	m, invID, err := h.editable(r.Context(), p, aid)
	if err != nil {
		return err
	}
	var in nodeInput
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := h.validateNode(r.Context(), m, aid, invID, nodeID, &in); err != nil {
		return err
	}
	err = h.DB.WithTx(r.Context(), func(tx pgx.Tx) error {
		var oldLevel string
		if err := tx.QueryRow(r.Context(), `SELECT level FROM causal_nodes WHERE id=$1`, nodeID).Scan(&oldLevel); err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `UPDATE causal_nodes SET level=$1, category=$2, description=$3, verification=$4, is_variation=$5, position=$6 WHERE id=$7`,
			in.Level, in.Category, in.Description, in.Verification, in.IsVariation, in.Position, nodeID); err != nil {
			return err
		}
		if oldLevel != in.Level { // un cambio de nivel invalida las relaciones existentes
			if _, err := tx.Exec(r.Context(), `DELETE FROM causal_links WHERE from_node_id=$1 OR to_node_id=$1`, nodeID); err != nil {
				return err
			}
		}
		return investigations.SetEvidenceLinks(r.Context(), tx, "node_evidence", "node_id", nodeID, in.EvidenceIDs)
	})
	if err != nil {
		return err
	}
	audit.Log(r.Context(), h.DB.Pool, p.Actor(), "actualizar", "causal_node", nodeID, map[string]any{"verification": in.Verification})
	return h.respond(w, r, aid, http.StatusOK)
}

func (h Handler) DeleteNode(w http.ResponseWriter, r *http.Request) error {
	nodeID, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	aid, err := h.nodeAnalysis(r.Context(), nodeID)
	if err != nil {
		return err
	}
	if _, _, err := h.editable(r.Context(), auth.FromContext(r.Context()), aid); err != nil {
		return err
	}
	if _, err := h.DB.Pool.Exec(r.Context(), `DELETE FROM causal_nodes WHERE id=$1`, nodeID); err != nil {
		return err
	}
	return h.respond(w, r, aid, http.StatusOK)
}

// ---------------------------------------------------------------- Relaciones

func (h Handler) CreateLink(w http.ResponseWriter, r *http.Request) error {
	aid, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	m, _, err := h.editable(r.Context(), p, aid)
	if err != nil {
		return err
	}
	var in struct {
		FromNodeID int64 `json:"from_node_id"`
		ToNodeID   int64 `json:"to_node_id"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	full, err := Load(r.Context(), h.DB.Pool, aid)
	if err != nil {
		return err
	}
	nodes := map[int64]Node{}
	for _, n := range full.Nodes {
		nodes[n.ID] = n
	}
	from, okF := nodes[in.FromNodeID]
	to, okT := nodes[in.ToNodeID]
	if !okF || !okT || in.FromNodeID == in.ToNodeID {
		return httpx.BadRequest("Seleccione dos elementos distintos del mismo análisis")
	}
	switch m {
	case LossCausation:
		if lossIndex(to.Level) != lossIndex(from.Level)+1 {
			return httpx.BadRequest(fmt.Sprintf("En el Modelo de Causalidad de Pérdidas «%s» solo puede vincularse con el nivel siguiente («%s»)",
				catalogs.Label("loss_level", from.Level), catalogs.Label("loss_level", nextLevel(from.Level))))
		}
	case CauseTree:
		if from.Level == "hecho_final" {
			return httpx.BadRequest("El hecho final no puede ser antecedente de otro hecho")
		}
		if createsCycle(full.Links, in.FromNodeID, in.ToNodeID) {
			return httpx.BadRequest("La relación crearía un ciclo en el árbol de causas")
		}
	}
	_, err = h.DB.Pool.Exec(r.Context(), `INSERT INTO causal_links (analysis_id, from_node_id, to_node_id) VALUES ($1,$2,$3)`, aid, in.FromNodeID, in.ToNodeID)
	if database.IsUniqueViolation(err) {
		return httpx.Conflict("La relación ya existe")
	}
	if err != nil {
		return err
	}
	return h.respond(w, r, aid, http.StatusCreated)
}

func nextLevel(l string) string {
	i := lossIndex(l)
	if i >= 0 && i+1 < len(lossOrder) {
		return lossOrder[i+1]
	}
	return "—"
}

// createsCycle comprueba si ya existe un camino to → from (la nueva arista cerraría un ciclo).
func createsCycle(links []Link, from, to int64) bool {
	adj := map[int64][]int64{}
	for _, l := range links {
		adj[l.FromNodeID] = append(adj[l.FromNodeID], l.ToNodeID)
	}
	seen := map[int64]bool{}
	stack := []int64{to}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if n == from {
			return true
		}
		if seen[n] {
			continue
		}
		seen[n] = true
		stack = append(stack, adj[n]...)
	}
	return false
}

func (h Handler) DeleteLink(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var aid int64
	if err := h.DB.Pool.QueryRow(r.Context(), `SELECT analysis_id FROM causal_links WHERE id=$1`, id).Scan(&aid); err != nil {
		return httpx.NotFound("Relación no encontrada")
	}
	if _, _, err := h.editable(r.Context(), auth.FromContext(r.Context()), aid); err != nil {
		return err
	}
	if _, err := h.DB.Pool.Exec(r.Context(), `DELETE FROM causal_links WHERE id=$1`, id); err != nil {
		return err
	}
	return h.respond(w, r, aid, http.StatusOK)
}

// ---------------------------------------------------------------- Cinco porqués

type whyInput struct {
	ParentID                *int64  `json:"parent_id"`
	Question                string  `json:"question"`
	Answer                  string  `json:"answer"`
	Verification            string  `json:"verification"`
	IsRootCause             bool    `json:"is_root_cause"`
	InterventionOpportunity string  `json:"intervention_opportunity"`
	Position                int     `json:"position"`
	EvidenceIDs             []int64 `json:"evidence_ids"`
}

func (h Handler) validateWhy(ctx context.Context, aid, invID, stepID int64, in *whyInput) error {
	in.Question, in.Answer = strings.TrimSpace(in.Question), strings.TrimSpace(in.Answer)
	if in.Verification == "" {
		in.Verification = "hipotesis"
	}
	v := httpx.NewValidator()
	v.Required("question", in.Question)
	v.MaxLen("question", in.Question, 1000)
	v.MaxLen("answer", in.Answer, 3000)
	v.MaxLen("intervention_opportunity", in.InterventionOpportunity, 2000)
	v.Check(catalogs.Valid("verification", in.Verification), "verification", "Estado de verificación inválido")
	v.Check(investigations.ValidateEvidenceIDs(ctx, h.DB.Pool, invID, in.EvidenceIDs), "evidence_ids", "Alguna evidencia no pertenece a la investigación")
	if in.IsRootCause {
		v.Check(in.Answer != "", "answer", "Una causa subyacente requiere una respuesta fundamentada")
	}
	if in.ParentID != nil {
		var ok bool
		_ = h.DB.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM why_steps WHERE id=$1 AND analysis_id=$2)`, *in.ParentID, aid).Scan(&ok)
		v.Check(ok && *in.ParentID != stepID, "parent_id", "La pregunta anterior no pertenece a este análisis")
		if ok && stepID != 0 {
			// Impedir que una pregunta quede colgando de su propia descendencia.
			var cyc bool
			_ = h.DB.Pool.QueryRow(ctx, `WITH RECURSIVE d AS (SELECT id FROM why_steps WHERE parent_id=$1 UNION ALL SELECT s.id FROM why_steps s JOIN d ON s.parent_id=d.id)
				SELECT EXISTS(SELECT 1 FROM d WHERE id=$2)`, stepID, *in.ParentID).Scan(&cyc)
			v.Check(!cyc, "parent_id", "Relación circular entre preguntas")
		}
	}
	return v.Err()
}

func (h Handler) whyAnalysis(ctx context.Context, p *auth.Principal, analysisID int64) (int64, error) {
	m, invID, err := h.editable(ctx, p, analysisID)
	if err != nil {
		return 0, err
	}
	if m != FiveWhys {
		return 0, httpx.BadRequest("Las preguntas sucesivas corresponden al método de los Cinco Porqués")
	}
	return invID, nil
}

func (h Handler) CreateWhy(w http.ResponseWriter, r *http.Request) error {
	aid, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	invID, err := h.whyAnalysis(r.Context(), p, aid)
	if err != nil {
		return err
	}
	var in whyInput
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := h.validateWhy(r.Context(), aid, invID, 0, &in); err != nil {
		return err
	}
	err = h.DB.WithTx(r.Context(), func(tx pgx.Tx) error {
		var sid int64
		if err := tx.QueryRow(r.Context(), `INSERT INTO why_steps (analysis_id, parent_id, question, answer, verification, is_root_cause, intervention_opportunity, position)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, aid, in.ParentID, in.Question, in.Answer, in.Verification, in.IsRootCause,
			in.InterventionOpportunity, in.Position).Scan(&sid); err != nil {
			return err
		}
		return investigations.SetEvidenceLinks(r.Context(), tx, "why_step_evidence", "step_id", sid, in.EvidenceIDs)
	})
	if err != nil {
		return err
	}
	return h.respond(w, r, aid, http.StatusCreated)
}

func (h Handler) UpdateWhy(w http.ResponseWriter, r *http.Request) error {
	sid, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var aid int64
	if err := h.DB.Pool.QueryRow(r.Context(), `SELECT analysis_id FROM why_steps WHERE id=$1`, sid).Scan(&aid); err != nil {
		return httpx.NotFound("Pregunta no encontrada")
	}
	p := auth.FromContext(r.Context())
	invID, err := h.whyAnalysis(r.Context(), p, aid)
	if err != nil {
		return err
	}
	var in whyInput
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := h.validateWhy(r.Context(), aid, invID, sid, &in); err != nil {
		return err
	}
	err = h.DB.WithTx(r.Context(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `UPDATE why_steps SET parent_id=$1, question=$2, answer=$3, verification=$4, is_root_cause=$5,
			intervention_opportunity=$6, position=$7 WHERE id=$8`, in.ParentID, in.Question, in.Answer, in.Verification, in.IsRootCause,
			in.InterventionOpportunity, in.Position, sid); err != nil {
			return err
		}
		return investigations.SetEvidenceLinks(r.Context(), tx, "why_step_evidence", "step_id", sid, in.EvidenceIDs)
	})
	if err != nil {
		return err
	}
	audit.Log(r.Context(), h.DB.Pool, p.Actor(), "actualizar", "why_step", sid, map[string]any{"verification": in.Verification, "root": in.IsRootCause})
	return h.respond(w, r, aid, http.StatusOK)
}

func (h Handler) DeleteWhy(w http.ResponseWriter, r *http.Request) error {
	sid, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var aid int64
	if err := h.DB.Pool.QueryRow(r.Context(), `SELECT analysis_id FROM why_steps WHERE id=$1`, sid).Scan(&aid); err != nil {
		return httpx.NotFound("Pregunta no encontrada")
	}
	if _, err := h.whyAnalysis(r.Context(), auth.FromContext(r.Context()), aid); err != nil {
		return err
	}
	if _, err := h.DB.Pool.Exec(r.Context(), `DELETE FROM why_steps WHERE id=$1`, sid); err != nil {
		return err
	}
	return h.respond(w, r, aid, http.StatusOK)
}
