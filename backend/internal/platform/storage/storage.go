// Package storage almacena archivos (evidencias, informes PDF) fuera de la base de datos.
// La implementación local usa el sistema de archivos; la interfaz Store permite
// reemplazarla por un almacenamiento de objetos (S3, MinIO, etc.) sin tocar los módulos.
package storage

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Store interface {
	Save(prefix, ext string, r io.Reader, maxBytes int64) (Saved, error)
	Open(key string) (io.ReadCloser, error)
	Delete(key string) error
}

type Saved struct {
	Key    string
	Size   int64
	SHA256 string
}

var ErrTooLarge = errors.New("archivo excede el tamaño máximo permitido")

type Local struct{ root string }

func NewLocal(root string) (*Local, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0o750); err != nil {
		return nil, fmt.Errorf("no se pudo crear el directorio de almacenamiento %s: %w", abs, err)
	}
	return &Local{root: abs}, nil
}

func randomName() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Save escribe el contenido con nombre aleatorio (nunca el nombre provisto por el usuario).
func (l *Local) Save(prefix, ext string, r io.Reader, maxBytes int64) (Saved, error) {
	ext = strings.ToLower(filepath.Ext("x" + ext))
	key := filepath.ToSlash(filepath.Join(prefix, time.Now().Format("2006/01"), randomName()+ext))
	full, err := l.path(key)
	if err != nil {
		return Saved{}, err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		return Saved{}, err
	}
	f, err := os.OpenFile(full, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
	if err != nil {
		return Saved{}, err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(r, maxBytes+1))
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil && n > maxBytes {
		err = ErrTooLarge
	}
	if err != nil {
		os.Remove(full)
		return Saved{}, err
	}
	return Saved{Key: key, Size: n, SHA256: hex.EncodeToString(h.Sum(nil))}, nil
}

func (l *Local) Open(key string) (io.ReadCloser, error) {
	full, err := l.path(key)
	if err != nil {
		return nil, err
	}
	return os.Open(full)
}

func (l *Local) Delete(key string) error {
	full, err := l.path(key)
	if err != nil {
		return err
	}
	if err := os.Remove(full); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// path impide escapar del directorio raíz (path traversal).
func (l *Local) path(key string) (string, error) {
	full := filepath.Join(l.root, filepath.FromSlash(key))
	if !strings.HasPrefix(full, l.root+string(os.PathSeparator)) {
		return "", errors.New("clave de almacenamiento inválida")
	}
	return full, nil
}
