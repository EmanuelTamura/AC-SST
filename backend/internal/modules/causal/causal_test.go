package causal

import (
	"strings"
	"testing"
)

func hasFinding(fs []Finding, level, substr string) bool {
	for _, f := range fs {
		if f.Level == level && strings.Contains(f.Message, substr) {
			return true
		}
	}
	return false
}

func TestCreatesCycle(t *testing.T) {
	links := []Link{{FromNodeID: 1, ToNodeID: 2}, {FromNodeID: 2, ToNodeID: 3}}
	if !createsCycle(links, 3, 1) {
		t.Fatal("3→1 cierra el ciclo 1→2→3→1")
	}
	if createsCycle(links, 1, 3) {
		t.Fatal("1→3 no crea ciclo")
	}
	if !createsCycle(nil, 5, 5) {
		t.Fatal("un vínculo de un nodo consigo mismo es un ciclo")
	}
}

func TestNextLevelFollowsLossOrder(t *testing.T) {
	cases := map[string]string{
		"falta_control":   "causa_basica",
		"causa_basica":    "causa_inmediata",
		"causa_inmediata": "accidente",
		"accidente":       "perdida",
		"perdida":         "—",
		"desconocido":     "—",
	}
	for in, want := range cases {
		if got := nextLevel(in); got != want {
			t.Errorf("nextLevel(%q) = %q, se esperaba %q", in, got, want)
		}
	}
}

func TestValidateCauseTreeRequiresSingleFinal(t *testing.T) {
	f := &Full{Analysis: Analysis{MethodologyCode: CauseTree}, Nodes: []Node{{ID: 1, Level: "antecedente", Description: "A"}}}
	if !hasFinding(validate(f), "error", "hecho final") {
		t.Fatal("sin hecho final debe producir un error")
	}
	f.Nodes = append(f.Nodes, Node{ID: 2, Level: "hecho_final"}, Node{ID: 3, Level: "hecho_final"})
	if !hasFinding(validate(f), "error", "único hecho final") {
		t.Fatal("dos hechos finales deben producir un error")
	}
}

func TestValidateCauseTreeRelationsAndIsolatedFacts(t *testing.T) {
	f := &Full{
		Analysis: Analysis{MethodologyCode: CauseTree},
		Nodes: []Node{
			{ID: 1, Level: "hecho_final", Description: "Lesión", Verification: "hecho_comprobado", EvidenceIDs: []int64{9}},
			{ID: 2, Level: "antecedente", Description: "Piso mojado", Verification: "hecho_comprobado", EvidenceIDs: []int64{9}},
			{ID: 3, Level: "antecedente", Description: "Calzado inadecuado", Verification: "hipotesis"},
			{ID: 4, Level: "antecedente", Description: "Hecho suelto", Verification: "hecho_comprobado"},
		},
		Links: []Link{{FromNodeID: 2, ToNodeID: 1}, {FromNodeID: 3, ToNodeID: 1}},
	}
	fs := validate(f)
	if f.Nodes[0].Relation != "conjuncion" {
		t.Errorf("el hecho final con dos antecedentes es una conjunción, se obtuvo %q", f.Nodes[0].Relation)
	}
	if !hasFinding(fs, "advertencia", "Hecho aislado: «Hecho suelto»") {
		t.Error("debe advertir hechos no conectados al hecho final")
	}
	if hasFinding(fs, "advertencia", "Hecho aislado: «Piso mojado»") {
		t.Error("un antecedente conectado no es aislado")
	}
	if !hasFinding(fs, "info", "1 elemento(s) se mantienen como hipótesis") {
		t.Error("debe informar las hipótesis pendientes")
	}
	if !hasFinding(fs, "advertencia", "«Hecho suelto» figura como hecho comprobado pero no tiene evidencia") {
		t.Error("un hecho comprobado sin evidencia debe advertirse")
	}
}

func TestValidateLossCausationLinksAndBlame(t *testing.T) {
	f := &Full{
		Analysis: Analysis{MethodologyCode: LossCausation},
		Nodes: []Node{
			{ID: 1, Level: "causa_inmediata", Category: "acto_subestandar", Description: "Negligencia del operario", Verification: "hipotesis"},
		},
	}
	fs := validate(f)
	if !hasFinding(fs, "advertencia", "No hay elementos en el nivel") {
		t.Error("debe advertir niveles vacíos")
	}
	if !hasFinding(fs, "advertencia", "evite atribuir la causa al trabajador") {
		t.Error("debe advertir la atribución de culpa al trabajador")
	}
	if !hasFinding(fs, "advertencia", "no está vinculado a ninguna causa del nivel anterior") {
		t.Error("debe advertir nodos sin causa")
	}
}

func TestValidateFiveWhys(t *testing.T) {
	f := &Full{Analysis: Analysis{MethodologyCode: FiveWhys}}
	if !hasFinding(validate(f), "advertencia", "primera pregunta") {
		t.Fatal("un análisis vacío debe pedir la primera pregunta")
	}
	f.Whys = []WhyStep{
		{ID: 1, Question: "¿Por qué?", Answer: "Falta de atención", Verification: "hipotesis", IsRootCause: true, Depth: 1},
	}
	fs := validate(f)
	if !hasFinding(fs, "advertencia", "aún es una hipótesis") {
		t.Error("una causa subyacente no verificada debe advertirse")
	}
	if !hasFinding(fs, "advertencia", "conducta del trabajador") {
		t.Error("una causa centrada en el trabajador debe advertirse")
	}
	if !hasFinding(fs, "info", "oportunidad de intervención") {
		t.Error("debe pedir la oportunidad de intervención")
	}
	if !hasFinding(fs, "info", "1 nivel(es)") {
		t.Error("un análisis poco profundo debe sugerir más «¿por qué?»")
	}
}

func TestFiveWhysIsNotLimitedToFiveLevels(t *testing.T) {
	f := &Full{Analysis: Analysis{MethodologyCode: FiveWhys}}
	var parent *int64
	for i := int64(1); i <= 8; i++ {
		f.Whys = append(f.Whys, WhyStep{ID: i, ParentID: parent, Question: "¿Por qué?", Answer: "r", Verification: "hecho_comprobado",
			EvidenceIDs: []int64{1}, Depth: int(i), IsRootCause: i == 8, InterventionOpportunity: "x"})
		id := i
		parent = &id
	}
	for _, fd := range validate(f) {
		if fd.Level == "error" {
			t.Fatalf("ocho niveles no deben producir errores: %s", fd.Message)
		}
	}
}
