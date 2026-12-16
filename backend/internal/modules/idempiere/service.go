package idempiere

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"time"

	"acsst/internal/modules/audit"
	"acsst/internal/modules/auth"
	"acsst/internal/platform/config"
	"acsst/internal/platform/database"
	"acsst/internal/platform/httpx"
)

type Handler struct {
	DB      *database.DB
	Adapter Adapter // nil si la integración está deshabilitada
	Cfg     config.IDempiereConfig
}

func (h Handler) adapter() (Adapter, error) {
	if h.Adapter == nil {
		return nil, httpx.NewError(http.StatusServiceUnavailable, "integracion_deshabilitada", "La integración con iDempiere está deshabilitada (IDEMPIERE_MODE=disabled)")
	}
	return h.Adapter, nil
}

// logExchanges registra cada solicitud HTTP realizada (o simulada) contra el ERP.
func (h Handler) logExchanges(ctx context.Context, userID int64, direction, entity, localID, externalID, idem, status, errText string, exs []Exchange) {
	if len(exs) == 0 {
		exs = []Exchange{{}}
	}
	for i, ex := range exs {
		var key *string
		if i == len(exs)-1 && idem != "" {
			key = &idem
		}
		_, _ = h.DB.Pool.Exec(ctx, `INSERT INTO integration_sync_log (adapter, direction, entity, local_id, external_id, idempotency_key, method, endpoint,
			request_body, response_status, response_body, status, error, created_by) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
			h.Adapter.Name(), direction, entity, localID, externalID, key, ex.Method, ex.Endpoint, ex.RequestBody, ex.Status, ex.ResponseBody,
			status, errText, userID)
	}
}

func (h Handler) Status(w http.ResponseWriter, r *http.Request) error {
	var total, errors int
	var last *time.Time
	_ = h.DB.Pool.QueryRow(r.Context(), `SELECT count(*), count(*) FILTER (WHERE status='error'), max(created_at) FROM integration_sync_log`).Scan(&total, &errors, &last)
	notice := "Integración REST con iDempiere. Verifique endpoints y tablas contra la versión de su instancia antes de usar en producción."
	switch h.Cfg.Mode {
	case "mock":
		notice = "ADAPTADOR DE PRUEBAS: no hay conexión con iDempiere. Los datos devueltos son simulados y se importan solo como datos demostrativos."
	case "disabled":
		notice = "Integración deshabilitada."
	}
	return httpx.OK(w, map[string]any{
		"mode": h.Cfg.Mode, "base_url": h.Cfg.BaseURL, "user_configured": h.Cfg.User != "",
		"tables":  map[string]string{"organizations": h.Cfg.OrgTable, "employees": h.Cfg.BPartnerTable, "requests": h.Cfg.RequestTable},
		"context": map[string]int{"client_id": h.Cfg.ClientID, "role_id": h.Cfg.RoleID, "org_id": h.Cfg.OrgID, "request_type_id": h.Cfg.RequestTypeID},
		"log":     map[string]any{"total": total, "errors": errors, "last": last},
		"notice":  notice,
	})
}

func (h Handler) Test(w http.ResponseWriter, r *http.Request) error {
	a, err := h.adapter()
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	exs, err := a.TestConnection(r.Context())
	status, errText := "ok", ""
	if err != nil {
		status, errText = "error", err.Error()
	}
	h.logExchanges(r.Context(), p.ID, "test", "connection", "", "", "", status, errText, exs)
	if err != nil {
		return httpx.NewError(http.StatusBadGateway, "idempiere_error", err.Error())
	}
	return httpx.OK(w, map[string]any{"ok": true, "adapter": a.Name()})
}

// ImportOrganizations importa organizaciones (AD_Org) como empresas, evitando duplicados
// mediante el identificador externo. Con el adaptador de pruebas se importan como datos demostrativos.
func (h Handler) ImportOrganizations(w http.ResponseWriter, r *http.Request) error {
	a, err := h.adapter()
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	orgs, exs, err := a.ListOrganizations(r.Context())
	if err != nil {
		h.logExchanges(r.Context(), p.ID, "import", "organization", "", "", "", "error", err.Error(), exs)
		return httpx.NewError(http.StatusBadGateway, "idempiere_error", err.Error())
	}
	h.logExchanges(r.Context(), p.ID, "import", "organization", "", "", "", "ok", "", exs)
	isDemo := a.Name() == "mock"
	created, updated := 0, 0
	for _, o := range orgs {
		ext := fmt.Sprintf("idempiere:%s:%d", h.Cfg.OrgTable, o.ID)
		taxID := o.Value
		if taxID == "" {
			taxID = fmt.Sprintf("IDEMP-ORG-%d", o.ID)
		}
		var inserted bool
		err := h.DB.Pool.QueryRow(r.Context(), `INSERT INTO companies (name, tax_id, sector, is_demo, external_id) VALUES ($1,$2,$3,$4,$5)
			ON CONFLICT (external_id) DO UPDATE SET name=EXCLUDED.name, updated_at=now()
			RETURNING (xmax = 0)`, o.Name, taxID, o.Description, isDemo, ext).Scan(&inserted)
		if database.IsUniqueViolation(err) {
			h.logExchanges(r.Context(), p.ID, "import", "organization", "", ext, "", "duplicado", "Identificador tributario ya registrado: "+taxID, nil)
			continue
		}
		if err != nil {
			return err
		}
		if inserted {
			created++
		} else {
			updated++
		}
	}
	audit.Log(r.Context(), h.DB.Pool, p.Actor(), "importar_organizaciones", "integration", 0, map[string]any{"adapter": a.Name(), "creadas": created, "actualizadas": updated})
	return httpx.OK(w, map[string]any{"received": len(orgs), "created": created, "updated": updated, "adapter": a.Name(), "imported_as_demo": isDemo})
}

// ImportEmployees importa socios de negocio marcados como empleados (C_BPartner.IsEmployee) como trabajadores.
func (h Handler) ImportEmployees(w http.ResponseWriter, r *http.Request) error {
	a, err := h.adapter()
	if err != nil {
		return err
	}
	var in struct {
		CompanyID int64 `json:"company_id"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	var companyDemo bool
	if err := h.DB.Pool.QueryRow(r.Context(), `SELECT is_demo FROM companies WHERE id=$1`, in.CompanyID).Scan(&companyDemo); err != nil {
		return httpx.NotFound("Empresa no encontrada")
	}
	if a.Name() == "mock" && !companyDemo {
		return httpx.BadRequest("El adaptador de pruebas solo puede importar datos simulados en empresas demostrativas")
	}
	p := auth.FromContext(r.Context())
	emps, exs, err := a.ListEmployees(r.Context())
	if err != nil {
		h.logExchanges(r.Context(), p.ID, "import", "employee", "", "", "", "error", err.Error(), exs)
		return httpx.NewError(http.StatusBadGateway, "idempiere_error", err.Error())
	}
	h.logExchanges(r.Context(), p.ID, "import", "employee", fmt.Sprint(in.CompanyID), "", "", "ok", "", exs)
	created, updated, skipped := 0, 0, 0
	for _, e := range emps {
		ext := fmt.Sprintf("idempiere:%s:%d", h.Cfg.BPartnerTable, e.ID)
		doc := e.TaxID
		if doc == "" {
			doc = e.Value
		}
		var inserted bool
		err := h.DB.Pool.QueryRow(r.Context(), `INSERT INTO workers (company_id, document_number, full_name, external_id) VALUES ($1,$2,$3,$4)
			ON CONFLICT (external_id) DO UPDATE SET full_name=EXCLUDED.full_name, updated_at=now() RETURNING (xmax = 0)`,
			in.CompanyID, doc, e.Name, ext).Scan(&inserted)
		if database.IsUniqueViolation(err) {
			skipped++
			continue
		}
		if err != nil {
			return err
		}
		if inserted {
			created++
		} else {
			updated++
		}
	}
	audit.Log(r.Context(), h.DB.Pool, p.Actor(), "importar_empleados", "integration", in.CompanyID, map[string]any{"adapter": a.Name(), "creados": created})
	return httpx.OK(w, map[string]any{"received": len(emps), "created": created, "updated": updated, "skipped_duplicates": skipped, "adapter": a.Name()})
}

// ExportAction envía una acción correctiva como Solicitud (R_Request), con control de duplicidad.
func (h Handler) ExportAction(w http.ResponseWriter, r *http.Request) error {
	a, err := h.adapter()
	if err != nil {
		return err
	}
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	var (
		desc, code, responsible string
		due                     time.Time
		extID                   *string
		isDemo                  bool
	)
	if err := h.DB.Pool.QueryRow(r.Context(), `SELECT x.description, a.code, x.responsible_name, x.due_date, x.external_id, a.is_demo
		FROM corrective_actions x JOIN investigations i ON i.id=x.investigation_id JOIN accidents a ON a.id=i.accident_id WHERE x.id=$1`, id).
		Scan(&desc, &code, &responsible, &due, &extID, &isDemo); err != nil {
		return httpx.NotFound("Acción no encontrada")
	}
	if extID != nil {
		h.logExchanges(r.Context(), p.ID, "export", "action", fmt.Sprint(id), *extID, "", "duplicado", "La acción ya fue exportada", nil)
		return httpx.Conflict("La acción ya fue exportada a iDempiere con identificador " + *extID)
	}
	if a.Name() == "mock" && !isDemo {
		return httpx.BadRequest("El adaptador de pruebas solo exporta acciones de datos demostrativos (para no marcar registros reales con identificadores simulados)")
	}
	summary := fmt.Sprintf("[AC-SST %s] %s — Responsable: %s", code, desc, responsible)
	sum := sha256.Sum256([]byte(summary + due.String()))
	idem := fmt.Sprintf("action:%d:%s", id, hex.EncodeToString(sum[:8]))
	var dup bool
	_ = h.DB.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM integration_sync_log WHERE idempotency_key=$1 AND status='ok')`, idem).Scan(&dup)
	if dup {
		return httpx.Conflict("Ya existe una exportación exitosa con el mismo contenido (control de duplicidad)")
	}
	external, exs, err := a.CreateRequest(r.Context(), RequestPayload{Summary: summary, DueDate: due, Reference: fmt.Sprintf("ACSST-A%d", id), OrgID: h.Cfg.OrgID})
	if err != nil {
		h.logExchanges(r.Context(), p.ID, "export", "action", fmt.Sprint(id), "", "", "error", err.Error(), exs)
		return httpx.NewError(http.StatusBadGateway, "idempiere_error", err.Error())
	}
	ext := "idempiere:" + h.Cfg.RequestTable + ":" + external
	h.logExchanges(r.Context(), p.ID, "export", "action", fmt.Sprint(id), ext, idem, "ok", "", exs)
	if _, err := h.DB.Pool.Exec(r.Context(), `UPDATE corrective_actions SET external_id=$1, updated_at=now() WHERE id=$2`, ext, id); err != nil {
		return err
	}
	audit.Log(r.Context(), h.DB.Pool, p.Actor(), "exportar_accion", "action", id, map[string]any{"adapter": a.Name(), "external_id": ext})
	return httpx.OK(w, map[string]any{"external_id": ext, "adapter": a.Name()})
}

func (h Handler) Logs(w http.ResponseWriter, r *http.Request) error {
	rows, err := h.DB.Pool.Query(r.Context(), `SELECT id, adapter, direction, entity, local_id, external_id, method, endpoint, request_body,
		response_status, response_body, status, error, created_at FROM integration_sync_log ORDER BY id DESC LIMIT 200`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type entry struct {
		ID             int64     `json:"id"`
		Adapter        string    `json:"adapter"`
		Direction      string    `json:"direction"`
		Entity         string    `json:"entity"`
		LocalID        string    `json:"local_id"`
		ExternalID     string    `json:"external_id"`
		Method         string    `json:"method"`
		Endpoint       string    `json:"endpoint"`
		RequestBody    string    `json:"request_body"`
		ResponseStatus int       `json:"response_status"`
		ResponseBody   string    `json:"response_body"`
		Status         string    `json:"status"`
		Error          string    `json:"error"`
		CreatedAt      time.Time `json:"created_at"`
	}
	out := []entry{}
	for rows.Next() {
		var e entry
		if err := rows.Scan(&e.ID, &e.Adapter, &e.Direction, &e.Entity, &e.LocalID, &e.ExternalID, &e.Method, &e.Endpoint, &e.RequestBody,
			&e.ResponseStatus, &e.ResponseBody, &e.Status, &e.Error, &e.CreatedAt); err != nil {
			return err
		}
		out = append(out, e)
	}
	return httpx.OK(w, map[string]any{"data": out})
}
