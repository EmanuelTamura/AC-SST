// Package organizations gestiona empresas, áreas de trabajo y trabajadores.
package organizations

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"acsst/internal/modules/audit"
	"acsst/internal/modules/auth"
	"acsst/internal/platform/database"
	"acsst/internal/platform/httpx"
)

type Company struct {
	ID         int64     `json:"id"`
	Name       string    `json:"name"`
	TaxID      string    `json:"tax_id"`
	Sector     string    `json:"sector"`
	Address    string    `json:"address"`
	IsDemo     bool      `json:"is_demo"`
	ExternalID *string   `json:"external_id"`
	AreasCount int       `json:"areas_count"`
	CreatedAt  time.Time `json:"created_at"`
}

type Area struct {
	ID          int64   `json:"id"`
	CompanyID   int64   `json:"company_id"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	ExternalID  *string `json:"external_id"`
}

type Worker struct {
	ID             int64      `json:"id"`
	CompanyID      int64      `json:"company_id"`
	AreaID         *int64     `json:"area_id"`
	AreaName       *string    `json:"area_name"`
	DocumentNumber string     `json:"document_number"`
	FullName       string     `json:"full_name"`
	JobTitle       string     `json:"job_title"`
	BirthDate      *time.Time `json:"birth_date"`
	HireDate       *time.Time `json:"hire_date"`
	Phone          string     `json:"phone"`
	ExternalID     *string    `json:"external_id"`
	Restricted     bool       `json:"restricted"`
}

// Mask oculta los datos personales del trabajador a roles sin permiso.
func (wk *Worker) Mask() {
	wk.FullName = "Trabajador #" + itoa(wk.ID)
	wk.DocumentNumber = "••••••"
	wk.BirthDate = nil
	wk.Phone = ""
	wk.Restricted = true
}

func itoa(n int64) string {
	return strconv.FormatInt(n, 10)
}

type Handler struct{ DB *database.DB }

// ---------------------------------------------------------------- Empresas

func (h Handler) ListCompanies(w http.ResponseWriter, r *http.Request) error {
	demo, err := httpx.Dataset(r)
	if err != nil {
		return err
	}
	rows, err := h.DB.Pool.Query(r.Context(), `SELECT c.id, c.name, c.tax_id, c.sector, c.address, c.is_demo, c.external_id,
		(SELECT count(*) FROM areas a WHERE a.company_id=c.id), c.created_at
		FROM companies c WHERE c.is_demo=$1 ORDER BY c.name`, demo)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []Company{}
	for rows.Next() {
		var c Company
		if err := rows.Scan(&c.ID, &c.Name, &c.TaxID, &c.Sector, &c.Address, &c.IsDemo, &c.ExternalID, &c.AreasCount, &c.CreatedAt); err != nil {
			return err
		}
		out = append(out, c)
	}
	return httpx.OK(w, map[string]any{"data": out})
}

type companyInput struct {
	Name    string `json:"name"`
	TaxID   string `json:"tax_id"`
	Sector  string `json:"sector"`
	Address string `json:"address"`
}

func (in *companyInput) validate() error {
	in.Name, in.TaxID = strings.TrimSpace(in.Name), strings.TrimSpace(in.TaxID)
	v := httpx.NewValidator()
	v.Required("name", in.Name)
	v.Required("tax_id", in.TaxID)
	v.MaxLen("name", in.Name, 200)
	v.MaxLen("tax_id", in.TaxID, 30)
	v.MaxLen("sector", in.Sector, 120)
	v.MaxLen("address", in.Address, 300)
	return v.Err()
}

// CreateCompany: las empresas creadas por usuarios son siempre registros reales.
func (h Handler) CreateCompany(w http.ResponseWriter, r *http.Request) error {
	var in companyInput
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	var id int64
	err := h.DB.Pool.QueryRow(r.Context(), `INSERT INTO companies (name, tax_id, sector, address) VALUES ($1,$2,$3,$4) RETURNING id`,
		in.Name, in.TaxID, in.Sector, in.Address).Scan(&id)
	if database.IsUniqueViolation(err) {
		return httpx.Conflict("Ya existe una empresa con ese identificador tributario")
	}
	if err != nil {
		return err
	}
	audit.Log(r.Context(), h.DB.Pool, auth.FromContext(r.Context()).Actor(), "crear", "company", id, in)
	return httpx.Created(w, map[string]any{"data": map[string]any{"id": id}})
}

func (h Handler) UpdateCompany(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in companyInput
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	tag, err := h.DB.Pool.Exec(r.Context(), `UPDATE companies SET name=$1, tax_id=$2, sector=$3, address=$4, updated_at=now() WHERE id=$5`,
		in.Name, in.TaxID, in.Sector, in.Address, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.NotFound("Empresa no encontrada")
	}
	audit.Log(r.Context(), h.DB.Pool, auth.FromContext(r.Context()).Actor(), "actualizar", "company", id, in)
	return httpx.OK(w, map[string]any{"data": map[string]any{"id": id}})
}

func (h Handler) DeleteCompany(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	tag, err := h.DB.Pool.Exec(r.Context(), `DELETE FROM companies WHERE id=$1 AND NOT is_demo`, id)
	if database.IsFKViolation(err) {
		return httpx.Conflict("No se puede eliminar: la empresa tiene áreas, trabajadores o accidentes asociados")
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.NotFound("Empresa no encontrada (las empresas demostrativas no se eliminan)")
	}
	audit.Log(r.Context(), h.DB.Pool, auth.FromContext(r.Context()).Actor(), "eliminar", "company", id, nil)
	return httpx.NoContent(w)
}

// ---------------------------------------------------------------- Áreas

func (h Handler) ListAreas(w http.ResponseWriter, r *http.Request) error {
	cid, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	rows, err := h.DB.Pool.Query(r.Context(), `SELECT id, company_id, name, description, external_id FROM areas WHERE company_id=$1 ORDER BY name`, cid)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []Area{}
	for rows.Next() {
		var a Area
		if err := rows.Scan(&a.ID, &a.CompanyID, &a.Name, &a.Description, &a.ExternalID); err != nil {
			return err
		}
		out = append(out, a)
	}
	return httpx.OK(w, map[string]any{"data": out})
}

type areaInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (in *areaInput) validate() error {
	in.Name = strings.TrimSpace(in.Name)
	v := httpx.NewValidator()
	v.Required("name", in.Name)
	v.MaxLen("name", in.Name, 150)
	v.MaxLen("description", in.Description, 500)
	return v.Err()
}

func (h Handler) CreateArea(w http.ResponseWriter, r *http.Request) error {
	cid, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in areaInput
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	var id int64
	err = h.DB.Pool.QueryRow(r.Context(), `INSERT INTO areas (company_id, name, description) VALUES ($1,$2,$3) RETURNING id`, cid, in.Name, in.Description).Scan(&id)
	if database.IsUniqueViolation(err) {
		return httpx.Conflict("Ya existe un área con ese nombre en la empresa")
	}
	if database.IsFKViolation(err) {
		return httpx.NotFound("Empresa no encontrada")
	}
	if err != nil {
		return err
	}
	audit.Log(r.Context(), h.DB.Pool, auth.FromContext(r.Context()).Actor(), "crear", "area", id, in)
	return httpx.Created(w, map[string]any{"data": map[string]any{"id": id}})
}

func (h Handler) UpdateArea(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var in areaInput
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := in.validate(); err != nil {
		return err
	}
	tag, err := h.DB.Pool.Exec(r.Context(), `UPDATE areas SET name=$1, description=$2 WHERE id=$3`, in.Name, in.Description, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.NotFound("Área no encontrada")
	}
	audit.Log(r.Context(), h.DB.Pool, auth.FromContext(r.Context()).Actor(), "actualizar", "area", id, in)
	return httpx.OK(w, map[string]any{"data": map[string]any{"id": id}})
}

func (h Handler) DeleteArea(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var used bool
	_ = h.DB.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM accidents WHERE area_id=$1)`, id).Scan(&used)
	if used {
		return httpx.Conflict("No se puede eliminar: el área tiene accidentes registrados")
	}
	tag, err := h.DB.Pool.Exec(r.Context(), `DELETE FROM areas WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.NotFound("Área no encontrada")
	}
	audit.Log(r.Context(), h.DB.Pool, auth.FromContext(r.Context()).Actor(), "eliminar", "area", id, nil)
	return httpx.NoContent(w)
}

// ---------------------------------------------------------------- Trabajadores

func (h Handler) ListWorkers(w http.ResponseWriter, r *http.Request) error {
	cid, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	search := strings.TrimSpace(r.URL.Query().Get("q"))
	p := auth.FromContext(r.Context())
	if !p.Can(auth.PermWorkersSensitive) {
		search = "" // no se permite buscar por datos personales sin permiso
	}
	rows, err := h.DB.Pool.Query(r.Context(), `SELECT w.id, w.company_id, w.area_id, a.name, w.document_number, w.full_name, w.job_title,
		w.birth_date, w.hire_date, w.phone, w.external_id
		FROM workers w LEFT JOIN areas a ON a.id = w.area_id
		WHERE w.company_id=$1 AND ($2 = '' OR w.full_name ILIKE '%' || $2 || '%' OR w.document_number ILIKE '%' || $2 || '%')
		ORDER BY w.full_name LIMIT 500`, cid, search)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []Worker{}
	for rows.Next() {
		var wk Worker
		if err := rows.Scan(&wk.ID, &wk.CompanyID, &wk.AreaID, &wk.AreaName, &wk.DocumentNumber, &wk.FullName, &wk.JobTitle,
			&wk.BirthDate, &wk.HireDate, &wk.Phone, &wk.ExternalID); err != nil {
			return err
		}
		if !p.Can(auth.PermWorkersSensitive) {
			wk.Mask()
		}
		out = append(out, wk)
	}
	return httpx.OK(w, map[string]any{"data": out})
}

type workerInput struct {
	AreaID         *int64 `json:"area_id"`
	DocumentNumber string `json:"document_number"`
	FullName       string `json:"full_name"`
	JobTitle       string `json:"job_title"`
	BirthDate      string `json:"birth_date"`
	HireDate       string `json:"hire_date"`
	Phone          string `json:"phone"`
}

func optDate(v *httpx.Validator, field, s string) *time.Time {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	t, ok := httpx.ParseDate(s)
	if !ok {
		v.Add(field, "Fecha inválida (AAAA-MM-DD)")
		return nil
	}
	return &t
}

func (h Handler) checkAreaBelongs(ctx context.Context, v *httpx.Validator, companyID int64, areaID *int64) {
	if areaID == nil {
		return
	}
	var ok bool
	_ = h.DB.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM areas WHERE id=$1 AND company_id=$2)`, *areaID, companyID).Scan(&ok)
	v.Check(ok, "area_id", "El área no pertenece a la empresa")
}

func (h Handler) saveWorker(w http.ResponseWriter, r *http.Request, companyID, workerID int64) error {
	var in workerInput
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	in.FullName, in.DocumentNumber = strings.TrimSpace(in.FullName), strings.TrimSpace(in.DocumentNumber)
	v := httpx.NewValidator()
	v.Required("full_name", in.FullName)
	v.Required("document_number", in.DocumentNumber)
	v.MaxLen("full_name", in.FullName, 150)
	v.MaxLen("document_number", in.DocumentNumber, 30)
	v.MaxLen("job_title", in.JobTitle, 150)
	birth := optDate(v, "birth_date", in.BirthDate)
	hire := optDate(v, "hire_date", in.HireDate)
	h.checkAreaBelongs(r.Context(), v, companyID, in.AreaID)
	if err := v.Err(); err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	var err error
	if workerID == 0 {
		err = h.DB.Pool.QueryRow(r.Context(), `INSERT INTO workers (company_id, area_id, document_number, full_name, job_title, birth_date, hire_date, phone)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, companyID, in.AreaID, in.DocumentNumber, in.FullName, in.JobTitle, birth, hire, in.Phone).Scan(&workerID)
	} else {
		var tagRows int64
		tag, e := h.DB.Pool.Exec(r.Context(), `UPDATE workers SET area_id=$1, document_number=$2, full_name=$3, job_title=$4, birth_date=$5, hire_date=$6, phone=$7, updated_at=now()
			WHERE id=$8 AND company_id=$9`, in.AreaID, in.DocumentNumber, in.FullName, in.JobTitle, birth, hire, in.Phone, workerID, companyID)
		err = e
		if e == nil {
			tagRows = tag.RowsAffected()
			if tagRows == 0 {
				return httpx.NotFound("Trabajador no encontrado")
			}
		}
	}
	if database.IsUniqueViolation(err) {
		return httpx.Conflict("Ya existe un trabajador con ese documento en la empresa")
	}
	if err != nil {
		return err
	}
	// La auditoría no almacena datos personales del trabajador.
	audit.Log(r.Context(), h.DB.Pool, p.Actor(), "guardar", "worker", workerID, map[string]any{"company_id": companyID})
	return httpx.OK(w, map[string]any{"data": map[string]any{"id": workerID}})
}

func (h Handler) CreateWorker(w http.ResponseWriter, r *http.Request) error {
	cid, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	return h.saveWorker(w, r, cid, 0)
}

func (h Handler) UpdateWorker(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var cid int64
	if err := h.DB.Pool.QueryRow(r.Context(), `SELECT company_id FROM workers WHERE id=$1`, id).Scan(&cid); err != nil {
		return httpx.NotFound("Trabajador no encontrado")
	}
	return h.saveWorker(w, r, cid, id)
}

func (h Handler) DeleteWorker(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	var used bool
	_ = h.DB.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM accidents WHERE worker_id=$1)`, id).Scan(&used)
	if used {
		return httpx.Conflict("No se puede eliminar: el trabajador está vinculado a accidentes registrados")
	}
	tag, err := h.DB.Pool.Exec(r.Context(), `DELETE FROM workers WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.NotFound("Trabajador no encontrado")
	}
	audit.Log(r.Context(), h.DB.Pool, auth.FromContext(r.Context()).Actor(), "eliminar", "worker", id, nil)
	return httpx.NoContent(w)
}
