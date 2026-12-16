package ai

import (
	"strings"
	"testing"
)

func ctxWithEvidence(ids ...int64) *CaseContext {
	c := &CaseContext{}
	for _, id := range ids {
		c.Evidence = append(c.Evidence, EvidenceCtx{ID: id})
	}
	return c
}

func TestSanitizeDropsNonexistentEvidence(t *testing.T) {
	out := Sanitize([]Suggestion{{Kind: "clasificacion_evidencia", StatementType: "hecho", Content: "x", EvidenceIDs: []int64{1, 99}}}, ctxWithEvidence(1))
	if len(out) != 1 || len(out[0].EvidenceIDs) != 1 || out[0].EvidenceIDs[0] != 1 {
		t.Fatalf("debe conservar solo evidencias existentes: %+v", out)
	}
	if !strings.Contains(out[0].Rationale, "inexistentes") {
		t.Error("debe informar las referencias descartadas")
	}
}

func TestSanitizeCausesAreAlwaysHypotheses(t *testing.T) {
	for _, k := range []string{"causa_inmediata", "causa_basica", "deficiencia_organizacional", "relacion_evidencia_hipotesis"} {
		out := Sanitize([]Suggestion{{Kind: k, StatementType: "hecho", Content: "Causa", SupportedBy: "relato"}}, ctxWithEvidence())
		if out[0].StatementType != "hipotesis" {
			t.Errorf("%s debe ser hipótesis, se obtuvo %q", k, out[0].StatementType)
		}
	}
}

func TestSanitizeUnsupportedFactBecomesInference(t *testing.T) {
	out := Sanitize([]Suggestion{{Kind: "analisis_descripcion", StatementType: "hecho", Content: "Afirmación"}}, ctxWithEvidence())
	if out[0].StatementType != "inferencia" {
		t.Fatalf("un hecho sin respaldo debe degradarse a inferencia, se obtuvo %q", out[0].StatementType)
	}
	out = Sanitize([]Suggestion{{Kind: "analisis_descripcion", StatementType: "hecho", Content: "Afirmación", SupportedBy: "Declaración del testigo"}}, ctxWithEvidence())
	if out[0].StatementType != "hecho" {
		t.Fatalf("un hecho con respaldo citado se mantiene, se obtuvo %q", out[0].StatementType)
	}
}

func TestSanitizeFlagsBlameAndInsufficientInfo(t *testing.T) {
	out := Sanitize([]Suggestion{{Kind: "causa_inmediata", Content: "Imprudencia del trabajador"}}, ctxWithEvidence())
	if !strings.Contains(out[0].Rationale, "conducta del trabajador") {
		t.Error("debe advertir la atribución de culpa")
	}
	if !out[0].InsufficientInfo {
		t.Error("una hipótesis sin sustento debe marcarse como información insuficiente")
	}
}

func TestSanitizeNormalizesUnknownValuesAndDropsEmpty(t *testing.T) {
	out := Sanitize([]Suggestion{
		{Kind: "inventado", StatementType: "certeza", Content: "  Texto  "},
		{Kind: "medida", Content: "   "},
		{Kind: "pregunta", StatementType: "hecho", Content: "¿Había señalización?"},
	}, ctxWithEvidence())
	if len(out) != 2 {
		t.Fatalf("debe descartar contenido vacío, quedaron %d", len(out))
	}
	if out[0].Kind != "analisis_descripcion" || out[0].StatementType != "inferencia" || out[0].Content != "Texto" {
		t.Errorf("normalización incorrecta: %+v", out[0])
	}
	if out[1].StatementType != "pregunta" {
		t.Errorf("una pregunta debe tipificarse como pregunta: %+v", out[1])
	}
}
