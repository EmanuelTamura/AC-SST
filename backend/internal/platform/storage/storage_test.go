package storage

import (
	"errors"
	"io"
	"strings"
	"testing"
)

func TestSaveOpenDeleteAndHash(t *testing.T) {
	l, err := NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s, err := l.Save("evidence", ".TXT", strings.NewReader("hola"), 100)
	if err != nil {
		t.Fatal(err)
	}
	if s.Size != 4 || s.SHA256 != "b221d9dbb083a7f33428d7c2a3c3198ae925614d70210e28716ccaa7cd4ddb79" {
		t.Errorf("tamaño o hash incorrectos: %+v", s)
	}
	if !strings.HasPrefix(s.Key, "evidence/") || !strings.HasSuffix(s.Key, ".txt") {
		t.Errorf("clave inesperada: %s", s.Key)
	}
	f, err := l.Open(s.Key)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(f)
	f.Close()
	if string(b) != "hola" {
		t.Errorf("contenido leído: %q", b)
	}
	if err := l.Delete(s.Key); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Open(s.Key); err == nil {
		t.Error("el archivo debería haberse eliminado")
	}
}

func TestSaveRejectsTooLarge(t *testing.T) {
	l, _ := NewLocal(t.TempDir())
	if _, err := l.Save("evidence", ".bin", strings.NewReader("123456"), 5); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("se esperaba ErrTooLarge, se obtuvo %v", err)
	}
}

func TestPathTraversalIsBlocked(t *testing.T) {
	l, _ := NewLocal(t.TempDir())
	for _, k := range []string{"../fuera.txt", "../../etc/passwd", "a/../../b"} {
		if _, err := l.Open(k); err == nil || !strings.Contains(err.Error(), "inválida") {
			t.Errorf("la clave %q debe rechazarse, se obtuvo %v", k, err)
		}
	}
}
