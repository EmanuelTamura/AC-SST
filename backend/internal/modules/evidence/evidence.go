// Package evidence gestiona las evidencias de la investigación. Los archivos se guardan
// en el almacenamiento configurado; la base de datos solo conserva metadatos y hash.
package evidence

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"acsst/internal/modules/audit"
	"acsst/internal/modules/auth"
	"acsst/internal/modules/catalogs"
	"acsst/internal/modules/investigations"
	"acsst/internal/platform/database"
	"acsst/internal/platform/httpx"
	"acsst/internal/platform/storage"
)

type Evidence struct {
	ID              int64      `json:"id"`
	InvestigationID int64      `json:"investigation_id"`
	Kind            string     `json:"kind"`
	Title           string     `json:"title"`
	Description     string     `json:"description"`
	FileName        string     `json:"file_name"`
	MimeType        string     `json:"mime_type"`
	SizeBytes       int64      `json:"size_bytes"`
	SHA256          string     `json:"sha256"`
	CollectedAt     *time.Time `json:"collected_at"`
	CollectedBy     string     `json:"collected_by"`
	UploadedBy      *string    `json:"uploaded_by"`
	CreatedAt       time.Time  `json:"created_at"`
	storageKey      string
}

// Tipos de archivo permitidos (extensión → MIME servido).
var allowed = map[string]string{
	".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".webp": "image/webp", ".gif": "image/gif",
	".pdf": "application/pdf", ".txt": "text/plain; charset=utf-8", ".csv": "text/csv; charset=utf-8",
	".doc": "application/msword", ".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xls": "application/vnd.ms-excel", ".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".odt": "application/vnd.oasis.opendocument.text", ".mp4": "video/mp4", ".webm": "video/webm", ".mov": "video/quicktime",
	".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".wav": "audio/wav",
}

type Handler struct {
	DB       *database.DB
	Guard    auth.Guard
	Store    storage.Store
	MaxBytes int64
}

const evSelect = `SELECT e.id, e.investigation_id, e.kind, e.title, e.description, e.file_name, e.mime_type, e.size_bytes, e.sha256,
	e.collected_at, e.collected_by, u.full_name, e.created_at, e.storage_key
	FROM evidence e LEFT JOIN users u ON u.id = e.uploaded_by`

func scanEv(row interface{ Scan(...any) error }) (Evidence, error) {
	var e Evidence
	err := row.Scan(&e.ID, &e.InvestigationID, &e.Kind, &e.Title, &e.Description, &e.FileName, &e.MimeType, &e.SizeBytes, &e.SHA256,
		&e.CollectedAt, &e.CollectedBy, &e.UploadedBy, &e.CreatedAt, &e.storageKey)
	return e, err
}

func List(ctx context.Context, db database.DBTX, invID int64) ([]Evidence, error) {
	rows, err := db.Query(ctx, evSelect+` WHERE e.investigation_id=$1 ORDER BY e.created_at, e.id`, invID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Evidence{}
	for rows.Next() {
		e, err := scanEv(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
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
	list, err := List(r.Context(), h.DB.Pool, invID)
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"data": list})
}

func sanitizeName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, name)
	if len(name) > 180 {
		ext := filepath.Ext(name)
		name = name[:180-len(ext)] + ext
	}
	return name
}

// Upload recibe multipart/form-data: file, kind, title, description, collected_at, collected_by.
func (h Handler) Upload(w http.ResponseWriter, r *http.Request) error {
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
	r.Body = http.MaxBytesReader(w, r.Body, h.MaxBytes+1<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		return httpx.BadRequest(fmt.Sprintf("Formulario inválido o archivo superior a %d MB", h.MaxBytes>>20))
	}
	defer r.MultipartForm.RemoveAll()
	file, header, err := r.FormFile("file")
	if err != nil {
		return httpx.NewValidator().ErrWith("file", "Adjunte un archivo")
	}
	defer file.Close()

	kind, title := r.FormValue("kind"), strings.TrimSpace(r.FormValue("title"))
	fileName := sanitizeName(header.Filename)
	ext := strings.ToLower(filepath.Ext(fileName))
	v := httpx.NewValidator()
	v.Check(catalogs.Valid("evidence_kind", kind), "kind", "Tipo de evidencia inválido")
	if title == "" {
		title = fileName
	}
	v.MaxLen("title", title, 200)
	v.MaxLen("description", r.FormValue("description"), 5000)
	mime, ok := allowed[ext]
	v.Check(ok, "file", "Tipo de archivo no permitido ("+ext+")")
	var collectedAt *time.Time
	if s := strings.TrimSpace(r.FormValue("collected_at")); s != "" {
		if t, ok := httpx.ParseDate(s); ok {
			collectedAt = &t
		} else {
			v.Add("collected_at", "Fecha inválida (AAAA-MM-DD)")
		}
	}
	if err := v.Err(); err != nil {
		return err
	}
	// Verificación del contenido real frente a la extensión declarada (imágenes y PDF).
	head := make([]byte, 512)
	n, _ := io.ReadFull(file, head)
	sniffed := http.DetectContentType(head[:n])
	if strings.HasPrefix(mime, "image/") && !strings.HasPrefix(sniffed, "image/") ||
		mime == "application/pdf" && sniffed != "application/pdf" {
		return httpx.NewValidator().ErrWith("file", "El contenido del archivo no corresponde a su extensión")
	}
	saved, err := h.Store.Save(fmt.Sprintf("evidence/%d", invID), ext, io.MultiReader(strings.NewReader(string(head[:n])), file), h.MaxBytes)
	if errors.Is(err, storage.ErrTooLarge) {
		return httpx.BadRequest(fmt.Sprintf("El archivo supera el máximo de %d MB", h.MaxBytes>>20))
	}
	if err != nil {
		return err
	}
	var id int64
	err = h.DB.Pool.QueryRow(r.Context(), `INSERT INTO evidence (investigation_id, kind, title, description, file_name, storage_key, mime_type,
		size_bytes, sha256, collected_at, collected_by, uploaded_by) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING id`,
		invID, kind, title, r.FormValue("description"), fileName, saved.Key, mime, saved.Size, saved.SHA256, collectedAt,
		strings.TrimSpace(r.FormValue("collected_by")), p.ID).Scan(&id)
	if err != nil {
		_ = h.Store.Delete(saved.Key)
		return err
	}
	audit.Log(r.Context(), h.DB.Pool, p.Actor(), "adjuntar", "evidence", id, map[string]any{"investigation_id": invID, "sha256": saved.SHA256, "file": fileName})
	e, err := scanEv(h.DB.Pool.QueryRow(r.Context(), evSelect+` WHERE e.id=$1`, id))
	if err != nil {
		return err
	}
	return httpx.Created(w, map[string]any{"data": e})
}

func (h Handler) Update(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	invID, err := h.Guard.InvestigationOf(r.Context(), p, "evidence", id)
	if err != nil {
		return err
	}
	if err := investigations.EnsureOpen(r.Context(), h.DB.Pool, invID); err != nil {
		return err
	}
	var in struct {
		Kind        string `json:"kind"`
		Title       string `json:"title"`
		Description string `json:"description"`
		CollectedAt string `json:"collected_at"`
		CollectedBy string `json:"collected_by"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	v := httpx.NewValidator()
	v.Check(catalogs.Valid("evidence_kind", in.Kind), "kind", "Tipo de evidencia inválido")
	v.Required("title", in.Title)
	v.MaxLen("title", in.Title, 200)
	v.MaxLen("description", in.Description, 5000)
	var collected *time.Time
	if in.CollectedAt != "" {
		t, ok := httpx.ParseDate(in.CollectedAt)
		v.Check(ok, "collected_at", "Fecha inválida (AAAA-MM-DD)")
		collected = &t
	}
	if err := v.Err(); err != nil {
		return err
	}
	if _, err := h.DB.Pool.Exec(r.Context(), `UPDATE evidence SET kind=$1, title=$2, description=$3, collected_at=$4, collected_by=$5 WHERE id=$6`,
		in.Kind, strings.TrimSpace(in.Title), in.Description, collected, in.CollectedBy, id); err != nil {
		return err
	}
	audit.Log(r.Context(), h.DB.Pool, p.Actor(), "actualizar", "evidence", id, nil)
	return httpx.OK(w, map[string]any{"data": map[string]any{"id": id}})
}

func (h Handler) Delete(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	invID, err := h.Guard.InvestigationOf(r.Context(), p, "evidence", id)
	if err != nil {
		return err
	}
	if err := investigations.EnsureOpen(r.Context(), h.DB.Pool, invID); err != nil {
		return err
	}
	var key, sha string
	if err := h.DB.Pool.QueryRow(r.Context(), `DELETE FROM evidence WHERE id=$1 RETURNING storage_key, sha256`, id).Scan(&key, &sha); err != nil {
		return err
	}
	_ = h.Store.Delete(key)
	audit.Log(r.Context(), h.DB.Pool, p.Actor(), "eliminar", "evidence", id, map[string]any{"investigation_id": invID, "sha256": sha})
	return httpx.NoContent(w)
}

// Download entrega el archivo tras verificar permisos; la descarga queda auditada.
func (h Handler) Download(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	if _, err := h.Guard.InvestigationOf(r.Context(), p, "evidence", id); err != nil {
		return err
	}
	e, err := scanEv(h.DB.Pool.QueryRow(r.Context(), evSelect+` WHERE e.id=$1`, id))
	if err != nil {
		return err
	}
	f, err := h.Store.Open(e.storageKey)
	if err != nil {
		return httpx.NotFound("El archivo de la evidencia no está disponible en el almacenamiento")
	}
	defer f.Close()
	disposition := "attachment"
	if strings.HasPrefix(e.MimeType, "image/") || e.MimeType == "application/pdf" || strings.HasPrefix(e.MimeType, "video/") || strings.HasPrefix(e.MimeType, "audio/") {
		disposition = "inline"
	}
	if r.URL.Query().Get("download") == "1" {
		disposition = "attachment"
	}
	w.Header().Set("Content-Type", e.MimeType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("%s; filename*=UTF-8''%s", disposition, url.PathEscape(e.FileName)))
	w.Header().Set("Content-Security-Policy", "sandbox")
	w.Header().Set("Content-Length", fmt.Sprint(e.SizeBytes))
	audit.Log(r.Context(), h.DB.Pool, p.Actor(), "descargar", "evidence", id, nil)
	_, err = io.Copy(w, f)
	return err
}
