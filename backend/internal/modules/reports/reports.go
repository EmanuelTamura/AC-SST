// Package reports genera el informe técnico final de la investigación en PDF y conserva
// cada versión emitida (almacenamiento externo + hash SHA-256 en base de datos).
package reports

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"

	"acsst/internal/modules/actions"
	"acsst/internal/modules/ai"
	"acsst/internal/modules/audit"
	"acsst/internal/modules/auth"
	"acsst/internal/modules/catalogs"
	"acsst/internal/modules/causal"
	"acsst/internal/modules/evidence"
	"acsst/internal/modules/investigations"
	"acsst/internal/platform/database"
	"acsst/internal/platform/httpx"
	"acsst/internal/platform/storage"
)

type Report struct {
	ID          int64     `json:"id"`
	Version     int       `json:"version"`
	SHA256      string    `json:"sha256"`
	SizeBytes   int64     `json:"size_bytes"`
	GeneratedBy *string   `json:"generated_by"`
	GeneratedAt time.Time `json:"generated_at"`
}

type Handler struct {
	DB    *database.DB
	Guard auth.Guard
	Store storage.Store
}

func (h Handler) List(w http.ResponseWriter, r *http.Request) error {
	invID, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	if err := h.Guard.Investigation(r.Context(), auth.FromContext(r.Context()), invID); err != nil {
		return err
	}
	rows, err := h.DB.Pool.Query(r.Context(), `SELECT r.id, r.version, r.sha256, r.size_bytes, u.full_name, r.generated_at
		FROM reports r LEFT JOIN users u ON u.id=r.generated_by WHERE r.investigation_id=$1 ORDER BY r.version DESC`, invID)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []Report{}
	for rows.Next() {
		var x Report
		if err := rows.Scan(&x.ID, &x.Version, &x.SHA256, &x.SizeBytes, &x.GeneratedBy, &x.GeneratedAt); err != nil {
			return err
		}
		out = append(out, x)
	}
	return httpx.OK(w, map[string]any{"data": out})
}

func (h Handler) Generate(w http.ResponseWriter, r *http.Request) error {
	invID, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	if err := h.Guard.Investigation(r.Context(), p, invID); err != nil {
		return err
	}
	var version int
	if err := h.DB.Pool.QueryRow(r.Context(), `SELECT COALESCE(max(version),0)+1 FROM reports WHERE investigation_id=$1`, invID).Scan(&version); err != nil {
		return err
	}
	pdfBytes, err := Build(r.Context(), h.DB.Pool, invID, version, p.FullName)
	if err != nil {
		return err
	}
	saved, err := h.Store.Save(fmt.Sprintf("reports/%d", invID), ".pdf", bytes.NewReader(pdfBytes), 100<<20)
	if err != nil {
		return err
	}
	var id int64
	err = h.DB.Pool.QueryRow(r.Context(), `INSERT INTO reports (investigation_id, version, storage_key, sha256, size_bytes, generated_by)
		VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`, invID, version, saved.Key, saved.SHA256, saved.Size, p.ID).Scan(&id)
	if err != nil {
		_ = h.Store.Delete(saved.Key)
		if database.IsUniqueViolation(err) {
			return httpx.Conflict("Se generó otra versión simultáneamente; intente nuevamente")
		}
		return err
	}
	audit.Log(r.Context(), h.DB.Pool, p.Actor(), "generar_informe", "investigation", invID, map[string]any{"version": version, "sha256": saved.SHA256})
	return httpx.Created(w, map[string]any{"data": Report{ID: id, Version: version, SHA256: saved.SHA256, SizeBytes: saved.Size, GeneratedBy: &p.FullName, GeneratedAt: time.Now()}})
}

func (h Handler) Download(w http.ResponseWriter, r *http.Request) error {
	id, err := httpx.PathID(r, "id")
	if err != nil {
		return err
	}
	p := auth.FromContext(r.Context())
	if _, err := h.Guard.InvestigationOf(r.Context(), p, "reports", id); err != nil {
		return err
	}
	var key, code string
	var version int
	if err := h.DB.Pool.QueryRow(r.Context(), `SELECT r.storage_key, r.version, a.code FROM reports r JOIN investigations i ON i.id=r.investigation_id
		JOIN accidents a ON a.id=i.accident_id WHERE r.id=$1`, id).Scan(&key, &version, &code); err != nil {
		return err
	}
	f, err := h.Store.Open(key)
	if err != nil {
		return httpx.NotFound("El archivo del informe no está disponible")
	}
	defer f.Close()
	name := fmt.Sprintf("Informe_%s_v%d.pdf", code, version)
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", "inline; filename*=UTF-8''"+url.PathEscape(name))
	audit.Log(r.Context(), h.DB.Pool, p.Actor(), "descargar_informe", "report", id, nil)
	_, err = io.Copy(w, f)
	return err
}

// ---------------------------------------------------------------------------
// Construcción del PDF
// ---------------------------------------------------------------------------

type doc struct {
	pdf *fpdf.Fpdf
	tr  func(string) string
	sec int
}

var (
	navy  = [3]int{14, 42, 85}
	sky   = [3]int{56, 160, 214}
	light = [3]int{232, 242, 250}
	grey  = [3]int{90, 100, 115}
)

func (d *doc) section(title string) {
	d.sec++
	if d.pdf.GetY() > 250 {
		d.pdf.AddPage()
	}
	d.pdf.Ln(3)
	d.pdf.SetFillColor(navy[0], navy[1], navy[2])
	d.pdf.SetTextColor(255, 255, 255)
	d.pdf.SetFont("Helvetica", "B", 11)
	d.pdf.CellFormat(0, 8, d.tr(fmt.Sprintf(" %d. %s", d.sec, strings.ToUpper(title))), "", 1, "L", true, 0, "")
	d.pdf.SetTextColor(20, 20, 20)
	d.pdf.Ln(2)
}

func (d *doc) sub(title string) {
	d.pdf.SetFont("Helvetica", "B", 10)
	d.pdf.SetTextColor(navy[0], navy[1], navy[2])
	d.pdf.MultiCell(0, 5.5, d.tr(title), "", "L", false)
	d.pdf.SetTextColor(20, 20, 20)
}

func (d *doc) para(text string) {
	if strings.TrimSpace(text) == "" {
		text = "— Sin información registrada —"
		d.pdf.SetTextColor(grey[0], grey[1], grey[2])
	}
	d.pdf.SetFont("Helvetica", "", 9.5)
	d.pdf.MultiCell(0, 5, d.tr(text), "", "J", false)
	d.pdf.SetTextColor(20, 20, 20)
	d.pdf.Ln(1.5)
}

func (d *doc) note(text string) {
	d.pdf.SetFont("Helvetica", "I", 8.5)
	d.pdf.SetTextColor(grey[0], grey[1], grey[2])
	d.pdf.MultiCell(0, 4.5, d.tr(text), "", "L", false)
	d.pdf.SetTextColor(20, 20, 20)
	d.pdf.Ln(1)
}

func (d *doc) kv(rows [][2]string) {
	for _, r := range rows {
		d.table(nil, []float64{55, 125}, [][]string{{r[0], r[1]}}, true)
	}
	d.pdf.Ln(2)
}

// table dibuja una tabla con ajuste de texto por celda y salto de página automático.
func (d *doc) table(headers []string, widths []float64, rows [][]string, firstColBold bool) {
	pdf := d.pdf
	lineH := 4.6
	drawRow := func(cells []string, header bool) {
		maxLines := 1
		for i, c := range cells {
			n := len(pdf.SplitLines([]byte(d.tr(c)), widths[i]-2))
			if n > maxLines {
				maxLines = n
			}
		}
		h := float64(maxLines)*lineH + 2
		if pdf.GetY()+h > 275 {
			pdf.AddPage()
			if !header && headers != nil {
				drawHeader(d, headers, widths, lineH)
			}
		}
		x, y := pdf.GetXY()
		for i, c := range cells {
			if header {
				pdf.SetFillColor(sky[0], sky[1], sky[2])
				pdf.SetTextColor(255, 255, 255)
				pdf.SetFont("Helvetica", "B", 8.5)
			} else {
				pdf.SetTextColor(20, 20, 20)
				if i == 0 && firstColBold {
					pdf.SetFillColor(light[0], light[1], light[2])
					pdf.SetFont("Helvetica", "B", 8.5)
				} else {
					pdf.SetFillColor(255, 255, 255)
					pdf.SetFont("Helvetica", "", 8.5)
				}
			}
			pdf.Rect(x, y, widths[i], h, "FD")
			pdf.SetXY(x+1, y+1)
			pdf.MultiCell(widths[i]-2, lineH, d.tr(c), "", "L", false)
			x += widths[i]
			pdf.SetXY(x, y)
		}
		pdf.SetX(15)
		pdf.SetY(y + h)
		pdf.SetTextColor(20, 20, 20)
	}
	pdf.SetDrawColor(190, 205, 220)
	if headers != nil {
		drawRow(headers, true)
	}
	for _, r := range rows {
		drawRow(r, false)
	}
}

func drawHeader(d *doc, headers []string, widths []float64, lineH float64) {
	pdf := d.pdf
	x, y := pdf.GetXY()
	pdf.SetFillColor(sky[0], sky[1], sky[2])
	pdf.SetTextColor(255, 255, 255)
	pdf.SetFont("Helvetica", "B", 8.5)
	for i, c := range headers {
		pdf.Rect(x, y, widths[i], lineH+2, "FD")
		pdf.SetXY(x+1, y+1)
		pdf.CellFormat(widths[i]-2, lineH, d.tr(c), "", 0, "L", false, 0, "")
		x += widths[i]
	}
	pdf.SetY(y + lineH + 2)
}

func verifLabel(v string) string {
	switch v {
	case "hecho_comprobado", "confirmada":
		return "Comprobado"
	case "descartado", "descartada":
		return "Descartado"
	default:
		return "HIPÓTESIS"
	}
}

func dateStr(t time.Time) string { return t.Format("02/01/2006") }

// Build construye el PDF del informe técnico.
func Build(ctx context.Context, db database.DBTX, invID int64, version int, generatedBy string) ([]byte, error) {
	inv, err := investigations.GetInvestigation(ctx, db, invID)
	if err != nil {
		return nil, err
	}
	var (
		occurred                                                                time.Time
		company, taxID                                                          string
		area                                                                    *string
		location, position, narrative, activity, equipment, env, seq, witnesses string
		accType, injury, body, severity                                         string
		restDays                                                                int
		hasWorker                                                               bool
	)
	if err := db.QueryRow(ctx, `SELECT a.occurred_at, c.name, c.tax_id, ar.name, a.specific_location, a.job_position, a.narrative, a.activity,
		a.equipment, a.environment_conditions, a.event_sequence, a.witnesses, a.accident_type, a.injury_type, a.body_part, a.severity, a.rest_days,
		a.worker_id IS NOT NULL FROM accidents a JOIN companies c ON c.id=a.company_id LEFT JOIN areas ar ON ar.id=a.area_id WHERE a.id=$1`, inv.AccidentID).
		Scan(&occurred, &company, &taxID, &area, &location, &position, &narrative, &activity, &equipment, &env, &seq, &witnesses,
			&accType, &injury, &body, &severity, &restDays, &hasWorker); err != nil {
		return nil, err
	}
	evs, err := evidence.List(ctx, db, invID)
	if err != nil {
		return nil, err
	}
	hyps, err := investigations.ListHypotheses(ctx, db, invID)
	if err != nil {
		return nil, err
	}
	causes, err := investigations.ListCauses(ctx, db, invID)
	if err != nil {
		return nil, err
	}
	analyses, err := causal.ListAnalyses(ctx, db, invID)
	if err != nil {
		return nil, err
	}
	acts, err := actions.ListByInvestigation(ctx, db, invID)
	if err != nil {
		return nil, err
	}
	sugs, err := ai.ListSuggestions(ctx, db, invID)
	if err != nil {
		return nil, err
	}

	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(15, 26, 15)
	pdf.SetAutoPageBreak(true, 20)
	pdf.AliasNbPages("{nb}")
	d := &doc{pdf: pdf, tr: pdf.UnicodeTranslatorFromDescriptor("")}
	generated := time.Now()
	pdf.SetHeaderFunc(func() {
		pdf.SetFillColor(navy[0], navy[1], navy[2])
		pdf.Rect(0, 0, 210, 16, "F")
		pdf.SetXY(15, 4)
		pdf.SetTextColor(255, 255, 255)
		pdf.SetFont("Helvetica", "B", 11)
		pdf.CellFormat(90, 8, d.tr("AC-SST · Informe técnico de investigación"), "", 0, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 9)
		pdf.CellFormat(90, 8, d.tr(fmt.Sprintf("%s · Versión %d", inv.AccidentCode, version)), "", 0, "R", false, 0, "")
		if inv.IsDemo {
			pdf.SetXY(15, 17.5)
			pdf.SetFillColor(196, 30, 58)
			pdf.SetFont("Helvetica", "B", 9)
			pdf.CellFormat(180, 6, d.tr("CASO DEMOSTRATIVO — DATOS FICTICIOS"), "", 0, "C", true, 0, "")
		}
		pdf.SetTextColor(20, 20, 20)
		pdf.SetY(27)
	})
	pdf.SetFooterFunc(func() {
		pdf.SetY(-14)
		pdf.SetDrawColor(sky[0], sky[1], sky[2])
		pdf.Line(15, pdf.GetY(), 195, pdf.GetY())
		pdf.SetFont("Helvetica", "", 7.5)
		pdf.SetTextColor(grey[0], grey[1], grey[2])
		pdf.CellFormat(120, 8, d.tr(fmt.Sprintf("Generado por AC-SST el %s por %s · Documento controlado", generated.Format("02/01/2006 15:04"), generatedBy)), "", 0, "L", false, 0, "")
		pdf.CellFormat(60, 8, d.tr(fmt.Sprintf("Página %d de {nb}", pdf.PageNo())), "", 0, "R", false, 0, "")
	})
	pdf.AddPage()

	// Portada / título
	pdf.SetFont("Helvetica", "B", 17)
	pdf.SetTextColor(navy[0], navy[1], navy[2])
	pdf.MultiCell(0, 8, d.tr("Informe de investigación de accidente de trabajo"), "", "L", false)
	pdf.SetFont("Helvetica", "", 10)
	pdf.SetTextColor(grey[0], grey[1], grey[2])
	pdf.MultiCell(0, 5, d.tr(fmt.Sprintf("%s · %s · Estado de la investigación: %s", inv.AccidentCode, company, catalogs.Label("investigation_status", inv.Status))), "", "L", false)
	if inv.Status != "cerrada" {
		pdf.SetTextColor(196, 30, 58)
		pdf.MultiCell(0, 5, d.tr("BORRADOR: la investigación no está cerrada; el contenido puede cambiar."), "", "L", false)
	}
	pdf.SetTextColor(20, 20, 20)

	confirmed := []investigations.Cause{}
	for _, c := range causes {
		if c.Verification == "confirmada" {
			confirmed = append(confirmed, c)
		}
	}
	pendingHyp := []investigations.Hypothesis{}
	for _, h := range hyps {
		if h.Status == "pendiente_verificacion" {
			pendingHyp = append(pendingHyp, h)
		}
	}

	// 1. Resumen
	d.section("Resumen del accidente")
	d.para(fmt.Sprintf("El %s se registró un evento de tipo «%s» con consecuencia «%s» en %s%s. La investigación aplicó %d metodología(s) de análisis causal, identificó %d causa(s) confirmada(s) y estableció %d acción(es) correctivas o preventivas. Permanecen %d hipótesis pendientes de verificación, que no forman parte de las conclusiones.",
		occurred.Format("02/01/2006 a las 15:04"), catalogs.Label("accident_type", accType), catalogs.Label("severity", severity), company,
		map[bool]string{true: " (" + deref(area) + ")", false: ""}[area != nil], len(analyses), len(confirmed), len(acts), len(pendingHyp)))

	// 2. Datos generales
	d.section("Datos generales")
	worker := "No registrado"
	if hasWorker {
		worker = "Registrado (datos personales protegidos; consultar el registro con los permisos correspondientes)"
	}
	d.kv([][2]string{
		{"Código de investigación", inv.AccidentCode},
		{"Fecha y hora", occurred.Format("02/01/2006 15:04")},
		{"Empresa", company + " (" + taxID + ")"},
		{"Área de trabajo", deref(area)},
		{"Ubicación específica", location},
		{"Puesto de trabajo", position},
		{"Trabajador", worker},
		{"Tipo de accidente", catalogs.Label("accident_type", accType)},
		{"Tipo de lesión", catalogs.Label("injury_type", injury)},
		{"Parte del cuerpo afectada", catalogs.Label("body_part", body)},
		{"Gravedad / consecuencia", catalogs.Label("severity", severity)},
		{"Días de descanso médico", fmt.Sprint(restDays)},
		{"Investigador responsable", deref(inv.LeadInvestigator)},
		{"Equipo investigador", inv.Team},
		{"Inicio de la investigación", dateStr(inv.StartedAt)},
	})

	// 3. Descripción
	d.section("Descripción de los acontecimientos")
	d.sub("Relato de lo sucedido")
	d.para(narrative)
	d.sub("Actividad que realizaba el trabajador")
	d.para(activity)
	d.sub("Equipo, maquinaria o herramienta involucrada")
	d.para(equipment)
	d.sub("Condiciones del entorno")
	d.para(env)
	d.sub("Secuencia de acontecimientos")
	d.para(seq)
	d.sub("Testigos")
	d.para(witnesses)

	// 4. Metodología
	d.section("Metodología utilizada")
	if len(analyses) == 0 {
		d.para("")
	}
	descs := map[string]string{
		causal.LossCausation: "Modelo de Causalidad de Pérdidas: identifica la secuencia falta de control → causas básicas (factores personales y del trabajo) → causas inmediatas (actos y condiciones subestándar) → accidente → pérdida.",
		causal.CauseTree:     "Árbol de Causas: reconstrucción cronológica y lógica, desde el hecho final, de los antecedentes necesarios y suficientes, diferenciando hechos comprobados de hipótesis.",
		causal.FiveWhys:      "Cinco Porqués: análisis progresivo mediante preguntas sucesivas, sin límite fijo de niveles, hasta identificar causas subyacentes y oportunidades de intervención.",
	}
	used := map[string]bool{}
	for _, a := range analyses {
		used[a.MethodologyCode] = true
	}
	for _, m := range []string{causal.LossCausation, causal.CauseTree, causal.FiveWhys} {
		if used[m] {
			d.para("• " + descs[m])
		}
	}
	d.note("Se aplicaron como apoyo técnico herramientas de análisis y, cuando se indica, un asistente de IA cuyas sugerencias fueron revisadas por el investigador. Ninguna sugerencia del asistente se considera causa sin verificación.")

	// 5. Evidencias
	d.section("Evidencias recopiladas")
	if len(evs) == 0 {
		d.para("")
	} else {
		rows := [][]string{}
		for _, e := range evs {
			col := ""
			if e.CollectedAt != nil {
				col = dateStr(*e.CollectedAt)
			}
			rows = append(rows, []string{fmt.Sprintf("E-%d", e.ID), catalogs.Label("evidence_kind", e.Kind), e.Title + nz(" — "+e.Description, e.Description), col, e.CollectedBy})
		}
		d.table([]string{"Ref.", "Tipo", "Descripción", "Fecha", "Recolectada por"}, []float64{15, 28, 87, 22, 28}, rows, true)
	}

	// 6. Reconstrucción
	d.section("Reconstrucción de los hechos")
	d.para(inv.FactsReconstruction)

	// 7. Análisis de causas
	d.section("Análisis de causas")
	for _, a := range analyses {
		full, err := causal.Load(ctx, db, a.ID)
		if err != nil {
			return nil, err
		}
		d.sub(fmt.Sprintf("%s — %s (%s)", a.MethodologyName, a.Title, a.Status))
		if a.ProblemStatement != "" {
			d.note("Problema / hecho analizado: " + a.ProblemStatement)
		}
		renderAnalysis(d, full)
		d.pdf.Ln(2)
	}
	d.sub("Registro consolidado de causas confirmadas")
	if len(confirmed) == 0 {
		d.para("No hay causas confirmadas.")
	} else {
		rows := [][]string{}
		for _, c := range confirmed {
			rows = append(rows, []string{catalogs.Label("cause_level", c.CauseLevel), c.Description})
		}
		d.table([]string{"Nivel", "Causa confirmada"}, []float64{60, 120}, rows, true)
	}

	// 8. Factores contribuyentes
	d.section("Factores contribuyentes")
	d.para(inv.ContributingFactors)

	// 9. Conclusiones
	d.section("Conclusiones")
	d.para(inv.Conclusions)
	if len(pendingHyp) > 0 {
		d.sub("Hipótesis no verificadas (excluidas de las conclusiones)")
		for _, h := range pendingHyp {
			d.para(fmt.Sprintf("• H-%d: %s", h.ID, h.Statement))
		}
		d.note("Estas hipótesis no fueron confirmadas mediante la investigación y no deben interpretarse como causas del accidente.")
	}

	// 10. Recomendaciones
	d.section("Recomendaciones")
	d.para(inv.Recommendations)

	// 11. Plan de acciones
	d.section("Plan de acciones correctivas y preventivas")
	if len(acts) == 0 {
		d.para("")
	} else {
		rows := [][]string{}
		for _, a := range acts {
			rows = append(rows, []string{fmt.Sprintf("A-%d", a.ID), a.Description + "\nCausa: " + deref(a.CauseDescription),
				catalogs.Label("control_level", a.ControlLevel), a.ResponsibleName, dateStr(a.DueDate),
				catalogs.Label("action_status", a.Status) + "\nEficacia: " + catalogs.Label("effectiveness", a.Effectiveness)})
		}
		d.table([]string{"Ref.", "Acción y causa relacionada", "Jerarquía", "Responsable", "Plazo", "Estado"}, []float64{13, 67, 30, 28, 18, 24}, rows, true)
	}

	// 12. Responsables y plazos
	d.section("Responsables y plazos")
	type resp struct {
		n       int
		first   time.Time
		last    time.Time
		pending int
	}
	byResp := map[string]*resp{}
	for _, a := range acts {
		x, ok := byResp[a.ResponsibleName]
		if !ok {
			x = &resp{first: a.DueDate, last: a.DueDate}
			byResp[a.ResponsibleName] = x
		}
		x.n++
		if a.DueDate.Before(x.first) {
			x.first = a.DueDate
		}
		if a.DueDate.After(x.last) {
			x.last = a.DueDate
		}
		if a.Status != "verificada" && a.Status != "cancelada" {
			x.pending++
		}
	}
	names := make([]string, 0, len(byResp))
	for n := range byResp {
		names = append(names, n)
	}
	sort.Strings(names)
	if len(names) == 0 {
		d.para("")
	} else {
		rows := [][]string{}
		for _, n := range names {
			x := byResp[n]
			rows = append(rows, []string{n, fmt.Sprint(x.n), fmt.Sprint(x.pending), dateStr(x.first), dateStr(x.last)})
		}
		d.table([]string{"Responsable", "Acciones", "Pendientes", "Primer plazo", "Último plazo"}, []float64{70, 25, 25, 30, 30}, rows, true)
	}

	// 13. Anexos
	d.section("Anexos y evidencias")
	if len(evs) > 0 {
		rows := [][]string{}
		for _, e := range evs {
			rows = append(rows, []string{fmt.Sprintf("E-%d", e.ID), e.FileName, fmt.Sprintf("%.1f KB", float64(e.SizeBytes)/1024), e.SHA256[:16] + "…"})
		}
		d.table([]string{"Ref.", "Archivo", "Tamaño", "SHA-256 (integridad)"}, []float64{15, 95, 25, 45}, rows, true)
		d.note("Los archivos originales se conservan en el repositorio de evidencias de AC-SST. El hash SHA-256 permite verificar su integridad.")
	}
	if len(sugs) > 0 {
		count := map[string]int{}
		for _, s := range sugs {
			count[s.Status]++
		}
		d.sub("Trazabilidad del asistente de IA")
		d.para(fmt.Sprintf("Sugerencias registradas: %d · confirmadas: %d · aceptadas: %d · modificadas: %d · rechazadas: %d · pendientes: %d.",
			len(sugs), count["confirmada"], count["aceptada"], count["modificada"], count["rechazada"], count["pendiente"]))
		if sugs[0].RunMode == "demostrativo" {
			d.note("Las sugerencias se generaron en MODO DEMOSTRATIVO (reglas predefinidas), no con un proveedor de IA.")
		}
	}

	// Firmas
	if pdf.GetY() > 215 {
		pdf.AddPage()
	}
	d.pdf.Ln(6)
	d.sub("Validación y firmas")
	y := pdf.GetY() + 4
	for i, role := range []string{"Investigador responsable", "Jefe de área / Supervisor", "Responsable SST / Comité"} {
		x := 15 + float64(i)*61
		pdf.SetDrawColor(navy[0], navy[1], navy[2])
		pdf.Rect(x, y, 57, 38, "D")
		pdf.Line(x+5, y+22, x+52, y+22)
		pdf.SetXY(x, y+23)
		pdf.SetFont("Helvetica", "B", 8)
		pdf.CellFormat(57, 4.5, d.tr(role), "", 2, "C", false, 0, "")
		pdf.SetFont("Helvetica", "", 7.5)
		pdf.CellFormat(57, 4.5, d.tr("Nombre:"), "", 2, "L", false, 0, "")
		pdf.CellFormat(57, 4.5, d.tr("Fecha:"), "", 2, "L", false, 0, "")
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func renderAnalysis(d *doc, f *causal.Full) {
	byID := map[int64]causal.Node{}
	for _, n := range f.Nodes {
		byID[n.ID] = n
	}
	evRefs := func(ids []int64) string {
		if len(ids) == 0 {
			return ""
		}
		s := []string{}
		for _, id := range ids {
			s = append(s, fmt.Sprintf("E-%d", id))
		}
		return " [" + strings.Join(s, ", ") + "]"
	}
	switch f.MethodologyCode {
	case causal.LossCausation:
		rows := [][]string{}
		for _, lvl := range []string{"falta_control", "causa_basica", "causa_inmediata", "accidente", "perdida"} {
			for _, n := range f.Nodes {
				if n.Level != lvl {
					continue
				}
				effects := []string{}
				for _, l := range f.Links {
					if l.FromNodeID == n.ID {
						effects = append(effects, clip(byID[l.ToNodeID].Description, 40))
					}
				}
				cat := catalogs.Label("loss_category", n.Category)
				if n.Category == "" {
					cat = "—"
				}
				rows = append(rows, []string{catalogs.Label("loss_level", lvl), cat, n.Description + evRefs(n.EvidenceIDs), verifLabel(n.Verification), strings.Join(effects, "; ")})
			}
		}
		d.table([]string{"Nivel", "Categoría", "Elemento", "Estado", "Conduce a"}, []float64{30, 32, 63, 22, 33}, rows, true)
	case causal.CauseTree:
		rows := [][]string{}
		for _, n := range f.Nodes {
			causes := []string{}
			for _, l := range f.Links {
				if l.ToNodeID == n.ID {
					causes = append(causes, clip(byID[l.FromNodeID].Description, 45))
				}
			}
			kind := "Antecedente"
			if n.Level == "hecho_final" {
				kind = "HECHO FINAL"
			}
			if n.IsVariation {
				kind += " (variación)"
			}
			rel := map[string]string{"cadena": "Cadena", "conjuncion": "Conjunción", "": "—"}[n.Relation]
			rows = append(rows, []string{kind, n.Description + evRefs(n.EvidenceIDs), verifLabel(n.Verification), rel, strings.Join(causes, "; ")})
		}
		d.table([]string{"Tipo", "Hecho", "Estado", "Relación", "Antecedentes"}, []float64{27, 63, 22, 20, 48}, rows, true)
	case causal.FiveWhys:
		for _, s := range f.Whys {
			indent := strings.Repeat("    ", s.Depth-1)
			mark := ""
			if s.IsRootCause {
				mark = "  ► CAUSA SUBYACENTE"
			}
			d.para(fmt.Sprintf("%s%d. %s\n%s   R: %s [%s]%s%s", indent, s.Depth, s.Question, indent, nz(s.Answer, s.Answer), verifLabel(s.Verification), evRefs(s.EvidenceIDs), mark))
			if s.IsRootCause && s.InterventionOpportunity != "" {
				d.note(indent + "Oportunidad de intervención: " + s.InterventionOpportunity)
			}
		}
	}
	for _, fd := range f.Findings {
		if fd.Level != "info" {
			d.note("Observación de consistencia: " + fd.Message)
		}
	}
}

func deref(s *string) string {
	if s == nil {
		return "—"
	}
	return *s
}

func nz(v, cond string) string {
	if strings.TrimSpace(cond) == "" {
		return ""
	}
	return v
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
