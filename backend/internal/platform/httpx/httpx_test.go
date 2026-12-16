package httpx

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDataset(t *testing.T) {
	for q, want := range map[string]bool{"": false, "?dataset=real": false, "?dataset=demo": true} {
		got, err := Dataset(httptest.NewRequest("GET", "/x"+q, nil))
		if err != nil || got != want {
			t.Errorf("Dataset(%q) = %v, %v", q, got, err)
		}
	}
	if _, err := Dataset(httptest.NewRequest("GET", "/x?dataset=todos", nil)); err == nil {
		t.Error("un conjunto desconocido debe rechazarse (no se mezclan datos)")
	}
}

func TestValidatorReturns422WithFields(t *testing.T) {
	v := NewValidator()
	v.Required("nombre", "  ")
	v.MaxLen("codigo", "ñññ", 2)
	v.OneOf("estado", "x", "a", "b")
	v.Required("nombre", "")
	err := v.Err()
	var e *Error
	if !errors.As(err, &e) || e.Status != http.StatusUnprocessableEntity {
		t.Fatalf("se esperaba error 422: %v", err)
	}
	if len(e.Fields) != 3 || e.Fields["nombre"] != "Campo obligatorio" {
		t.Errorf("campos inesperados: %v", e.Fields)
	}
	if NewValidator().Err() != nil {
		t.Error("sin errores debe devolver nil")
	}
}

func TestParseDate(t *testing.T) {
	if _, ok := ParseDate("2026-02-30"); ok {
		t.Error("fecha inexistente aceptada")
	}
	if d, ok := ParseDate(" 2026-12-01 "); !ok || d.Day() != 1 {
		t.Error("fecha válida rechazada")
	}
}
