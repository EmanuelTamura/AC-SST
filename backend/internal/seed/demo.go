package seed

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log/slog"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/jackc/pgx/v5"

	"acsst/internal/modules/reports"
	"acsst/internal/platform/database"
	"acsst/internal/platform/storage"
)

const DemoLabel = "CASO DEMOSTRATIVO — DATOS FICTICIOS"

// b acumula el primer error para que el guion del caso demostrativo sea legible.
type b struct {
	ctx context.Context
	tx  pgx.Tx
	err error
}

func (s *b) id(sql string, args ...any) int64 {
	if s.err != nil {
		return 0
	}
	var id int64
	s.err = s.tx.QueryRow(s.ctx, sql, args...).Scan(&id)
	if s.err != nil {
		s.err = fmt.Errorf("%w :: %s", s.err, firstLine(sql))
	}
	return id
}

func (s *b) exec(sql string, args ...any) {
	if s.err != nil {
		return
	}
	_, s.err = s.tx.Exec(s.ctx, sql, args...)
	if s.err != nil {
		s.err = fmt.Errorf("%w :: %s", s.err, firstLine(sql))
	}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i > 0 {
		return s[:i]
	}
	return s
}

func d(s string) time.Time {
	t, _ := time.ParseInLocation("2006-01-02 15:04", s, time.Local)
	return t
}

// EnsureDemo crea el caso demostrativo si aún no existe la empresa demostrativa.
func EnsureDemo(ctx context.Context, db *database.DB, store storage.Store) error {
	var exists bool
	if err := db.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM companies WHERE is_demo AND tax_id='DEMO-20000000001')`).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return nil
	}
	ids := map[string]int64{}
	for _, e := range []string{"investigador@acsst.local", "supervisor@acsst.local", "auditor@acsst.local"} {
		var id int64
		if db.Pool.QueryRow(ctx, `SELECT id FROM users WHERE email=$1`, e).Scan(&id) == nil {
			ids[e] = id
		}
	}
	var adminID int64
	_ = db.Pool.QueryRow(ctx, `SELECT id FROM users WHERE role_code='admin' ORDER BY id LIMIT 1`).Scan(&adminID)
	investigator := ids["investigador@acsst.local"]
	if investigator == 0 {
		investigator = adminID
	}
	var savedKeys []string
	var mainInv int64
	err := db.WithTx(ctx, func(tx pgx.Tx) error {
		s := &b{ctx: ctx, tx: tx}
		company := s.id(`INSERT INTO companies (name, tax_id, sector, address, is_demo) VALUES ($1,'DEMO-20000000001','Manufactura y distribución (ficticio)','Av. Ficticia 123, Parque Industrial Demo',TRUE) RETURNING id`,
			"Industrias Andinas Demo S.A.C. (FICTICIA)")
		areas := map[string]int64{}
		for _, a := range []string{"Almacén de Productos Terminados", "Producción — Línea 2", "Mantenimiento", "Despacho"} {
			areas[a] = s.id(`INSERT INTO areas (company_id, name, description) VALUES ($1,$2,'Área ficticia del caso demostrativo') RETURNING id`, company, a)
		}
		w1 := s.id(`INSERT INTO workers (company_id, area_id, document_number, full_name, job_title, hire_date, birth_date) VALUES ($1,$2,'DEMO-0001','Trabajador Ficticio A','Operario de almacén','2023-03-01','1994-05-12') RETURNING id`, company, areas["Almacén de Productos Terminados"])
		w2 := s.id(`INSERT INTO workers (company_id, area_id, document_number, full_name, job_title, hire_date) VALUES ($1,$2,'DEMO-0002','Trabajadora Ficticia B','Operaria de producción','2021-08-15') RETURNING id`, company, areas["Producción — Línea 2"])
		w3 := s.id(`INSERT INTO workers (company_id, area_id, document_number, full_name, job_title, hire_date) VALUES ($1,$2,'DEMO-0003','Trabajador Ficticio C','Técnico mecánico','2019-01-10') RETURNING id`, company, areas["Mantenimiento"])

		// ------------------------------------------------------------ Caso principal
		acc := s.id(`INSERT INTO accidents (code, occurred_at, company_id, area_id, specific_location, job_position, worker_id, narrative, activity, equipment,
			environment_conditions, event_sequence, witnesses, accident_type, injury_type, body_part, severity, rest_days, is_demo, created_by)
			VALUES ('DEMO-2026-0001',$1,$2,$3,'Pasillo 3, rack R-07, nivel 4 (2,4 m)','Operario de almacén',$4,$5,$6,$7,$8,$9,$10,
			'caida_distinto_nivel','fractura','miembro_superior','incapacitante_temporal',30,TRUE,$11) RETURNING id`,
			d("2026-11-10 09:40"), company, areas["Almacén de Productos Terminados"], w1,
			DemoLabel+". Durante la preparación de un pedido, el operario de almacén subió a una escalera portátil de tijera de 6 peldaños para retirar dos cajas de 12 kg ubicadas en el nivel 4 del rack R-07. Cuando se encontraba aproximadamente a 1,8 m de altura y sostenía la primera caja con ambas manos, la base de la escalera se deslizó hacia atrás. El operario cayó sobre el piso de concreto apoyando la mano izquierda. Fue atendido por la brigada y trasladado a la clínica, donde se diagnosticó fractura de muñeca izquierda.",
			"Preparación de pedido urgente: retiro manual de cajas del nivel 4 del rack.",
			"Escalera portátil de tijera de aluminio, 6 peldaños (código interno ESC-04). Montacargas M-02 operaba en el pasillo contiguo.",
			"Turno mañana, iluminación artificial adecuada. Piso de concreto pulido con una mancha de aceite de aprox. 40 cm al pie del rack R-07.",
			"09:20 se recibe pedido urgente · 09:35 el operario traslada la escalera ESC-04 al pasillo 3 · 09:38 sube a la escalera · 09:40 la base se desliza y el operario cae · 09:42 interviene la brigada · 10:15 traslado a clínica.",
			"Testigo ficticio 1 (operario de montacargas); Testigo ficticio 2 (auxiliar de despacho).", investigator)
		inv := s.id(`INSERT INTO investigations (accident_id, lead_investigator_id, team, status, facts_reconstruction, contributing_factors, conclusions, recommendations, started_at)
			VALUES ($1,$2,$3,'en_revision',$4,$5,$6,$7,$8) RETURNING id`, acc, investigator,
			"Investigadora SST (demo) — líder; Supervisor de Almacén (demo); representante ficticio del Comité de SST.",
			"A partir de las declaraciones, la inspección del lugar y los registros se reconstruyó que: (1) el pedido urgente requería cajas del nivel 4, al que habitualmente se accede con la escalera ESC-04; (2) la escalera presentaba zapatas antideslizantes desgastadas, observación registrada en la inspección de julio de 2026 sin acción correctiva asignada; (3) existía una mancha de aceite al pie del rack, cuyo origen está en verificación; (4) la base de la escalera se deslizó al desplazarse el centro de gravedad del operario cuando retiraba la caja.",
			"Presión de tiempo por pedido urgente; ausencia de un medio de acceso fijo a niveles superiores; tránsito de montacargas en el pasillo contiguo.",
			"El accidente se produjo por el deslizamiento de la base de una escalera portátil con zapatas antideslizantes desgastadas, apoyada sobre un piso con residuo de aceite. Estas condiciones subestándar se explican por un mantenimiento inadecuado de las escaleras portátiles y por la ausencia de seguimiento a las observaciones de las inspecciones (falta de control del sistema de gestión). El origen del aceite y la suficiencia de la capacitación del operario se mantienen como hipótesis no verificadas.",
			"Priorizar la eliminación de la necesidad de acceso manual a niveles superiores, sustituir las escaleras portátiles por escaleras de plataforma con barandas, controlar las fugas de fluidos de los montacargas y establecer el seguimiento formal de hallazgos de inspección.",
			d("2026-11-10 14:00"))
		mainInv = inv

		// Evidencias demostrativas (archivos generados en el almacenamiento)
		type ev struct {
			kind, title, desc, file, ext, by, date string
			data                                   []byte
		}
		evs := []ev{
			{"fotografia", "Fotografía de la escena (pasillo 3, rack R-07)", "Vista general del pasillo con la escalera caída y la mancha de aceite al pie del rack.", "escena_pasillo3.png", ".png", "Investigadora SST (demo)", "2026-11-10", demoImage(color.RGBA{180, 190, 205, 255}, true)},
			{"fotografia", "Fotografía de las zapatas de la escalera ESC-04", "Detalle de las zapatas antideslizantes con desgaste visible en ambas patas traseras.", "zapatas_esc04.png", ".png", "Investigadora SST (demo)", "2026-11-10", demoImage(color.RGBA{150, 150, 150, 255}, false)},
			{"declaracion", "Declaración del trabajador accidentado", "Declaración tomada en la clínica el día del accidente.", "declaracion_trabajador.txt", ".txt", "Investigadora SST (demo)", "2026-11-10", []byte(demoText("DECLARACIÓN DEL TRABAJADOR ACCIDENTADO",
				"Indica que subió a la escalera para retirar las cajas del nivel 4 porque el pedido era urgente. Señala que la escalera \"se movió hacia atrás\" cuando tomó la primera caja. Refiere que no vio la mancha en el piso. Indica que recibió una charla sobre escaleras hace más de un año, pero no recuerda su contenido."))},
			{"declaracion", "Declaración del testigo (operario de montacargas)", "Declaración del testigo presencial.", "declaracion_testigo.txt", ".txt", "Investigadora SST (demo)", "2026-11-10", []byte(demoText("DECLARACIÓN DEL TESTIGO",
				"Indica que vio deslizarse la base de la escalera. Señala que esa mañana había una mancha de aceite cerca del rack R-07 y que \"el montacargas M-02 a veces gotea\", aunque no lo había reportado."))},
			{"registro_inspeccion", "Registro de inspección de escaleras portátiles — julio 2026", "Inspección trimestral. Observación: ESC-04 con zapatas desgastadas, sin responsable ni plazo de corrección.", "inspeccion_escaleras_julio.pdf", ".pdf", "Supervisor de Almacén (demo)", "2026-11-11", demoPDF()},
			{"documento", "Procedimiento de almacenamiento PR-ALM-03 (extracto)", "El procedimiento no define el medio de acceso seguro a los niveles 3 y 4 del rack.", "procedimiento_PR-ALM-03.txt", ".txt", "Supervisor de Almacén (demo)", "2026-11-11", []byte(demoText("PROCEDIMIENTO PR-ALM-03 — EXTRACTO",
				"5. Retiro de productos: el operario retirará los productos según el pedido. Los productos de los niveles superiores se retirarán con el equipo disponible.\n(Nota del caso demostrativo: el procedimiento no especifica qué equipo ni cómo verificar su estado.)"))},
		}
		evIDs := make([]int64, len(evs))
		for i, e := range evs {
			saved, err := store.Save(fmt.Sprintf("evidence/demo-%d", inv), e.ext, bytes.NewReader(e.data), 10<<20)
			if err != nil {
				return err
			}
			savedKeys = append(savedKeys, saved.Key)
			mime := map[string]string{".png": "image/png", ".txt": "text/plain; charset=utf-8", ".pdf": "application/pdf"}[e.ext]
			evIDs[i] = s.id(`INSERT INTO evidence (investigation_id, kind, title, description, file_name, storage_key, mime_type, size_bytes, sha256, collected_at, collected_by, uploaded_by)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING id`, inv, e.kind, e.title, e.desc, e.file, saved.Key, mime, saved.Size, saved.SHA256, d(e.date+" 00:00"), e.by, investigator)
		}
		E := func(i ...int) []int64 {
			out := []int64{}
			for _, x := range i {
				out = append(out, evIDs[x-1])
			}
			return out
		}

		// --- Modelo de Causalidad de Pérdidas
		lc := s.id(`INSERT INTO causal_analyses (investigation_id, methodology_code, title, problem_statement, status, created_by) VALUES ($1,'loss_causation','Causalidad de pérdidas — caída desde escalera ESC-04','Caída del operario desde escalera portátil en el rack R-07','en_revision',$2) RETURNING id`, inv, investigator)
		node := func(an int64, level, cat, desc, verif string, variation bool, pos int, ev []int64) int64 {
			id := s.id(`INSERT INTO causal_nodes (analysis_id, level, category, description, verification, is_variation, position) VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`, an, level, cat, desc, verif, variation, pos)
			for _, e := range ev {
				s.exec(`INSERT INTO node_evidence (node_id, evidence_id) VALUES ($1,$2)`, id, e)
			}
			return id
		}
		link := func(an, from, to int64) {
			s.exec(`INSERT INTO causal_links (analysis_id, from_node_id, to_node_id) VALUES ($1,$2,$3)`, an, from, to)
		}
		fc1 := node(lc, "falta_control", "deficiencia_supervision", "No se dio seguimiento a la observación de la inspección de julio (zapatas desgastadas de ESC-04)", "hecho_comprobado", false, 1, E(5))
		fc2 := node(lc, "falta_control", "deficiencia_estandares", "El procedimiento PR-ALM-03 no define el medio de acceso seguro a niveles superiores del rack", "hecho_comprobado", false, 2, E(6))
		cb1 := node(lc, "causa_basica", "factor_trabajo", "Mantenimiento inadecuado de escaleras portátiles", "hecho_comprobado", false, 1, E(2, 5))
		cb2 := node(lc, "causa_basica", "factor_trabajo", "Ausencia de control de fugas de fluidos de montacargas", "hipotesis", false, 2, E(4))
		cb3 := node(lc, "causa_basica", "factor_personal", "Capacitación insuficiente en uso seguro de escaleras", "hipotesis", false, 3, E(3))
		ci1 := node(lc, "causa_inmediata", "condicion_subestandar", "Escalera con zapatas antideslizantes desgastadas", "hecho_comprobado", false, 1, E(2, 5))
		ci2 := node(lc, "causa_inmediata", "condicion_subestandar", "Residuo de aceite en el piso al pie del rack R-07", "hecho_comprobado", false, 2, E(1, 4))
		ci3 := node(lc, "causa_inmediata", "acto_subestandar", "Uso de la escalera sin verificar el estado de la superficie de apoyo", "hipotesis", false, 3, E(3))
		ac1 := node(lc, "accidente", "suceso", "Deslizamiento de la base de la escalera y caída del operario desde ~1,8 m", "hecho_comprobado", false, 1, E(1, 4))
		pe1 := node(lc, "perdida", "lesion_personal", "Fractura de muñeca izquierda (30 días de descanso médico)", "hecho_comprobado", false, 1, nil)
		pe2 := node(lc, "perdida", "interrupcion_proceso", "Paralización del despacho durante 2 horas", "hipotesis", false, 2, nil)
		link(lc, fc1, cb1)
		link(lc, fc2, cb1)
		link(lc, fc1, cb2)
		link(lc, fc2, cb3)
		link(lc, cb1, ci1)
		link(lc, cb2, ci2)
		link(lc, cb3, ci3)
		link(lc, ci1, ac1)
		link(lc, ci2, ac1)
		link(lc, ci3, ac1)
		link(lc, ac1, pe1)
		link(lc, ac1, pe2)

		// --- Árbol de causas
		ct := s.id(`INSERT INTO causal_analyses (investigation_id, methodology_code, title, problem_statement, status, created_by) VALUES ($1,'cause_tree','Árbol de causas — rack R-07','Fractura de muñeca izquierda del operario','borrador',$2) RETURNING id`, inv, investigator)
		hf := node(ct, "hecho_final", "", "Fractura de muñeca izquierda del operario", "hecho_comprobado", false, 0, nil)
		t1 := node(ct, "antecedente", "", "El operario cae desde ~1,8 m sobre el piso de concreto", "hecho_comprobado", false, 1, E(4))
		t2 := node(ct, "antecedente", "", "La base de la escalera se desliza hacia atrás", "hecho_comprobado", true, 2, E(3, 4))
		t3 := node(ct, "antecedente", "", "El operario sube a la escalera sosteniendo una caja de 12 kg con ambas manos", "hecho_comprobado", true, 3, E(3))
		t4 := node(ct, "antecedente", "", "Piso con residuo de aceite al pie del rack", "hecho_comprobado", true, 4, E(1))
		t5 := node(ct, "antecedente", "", "Zapatas antideslizantes desgastadas", "hecho_comprobado", false, 5, E(2, 5))
		t6 := node(ct, "antecedente", "", "Fuga de aceite del montacargas M-02", "hipotesis", true, 6, E(4))
		t7 := node(ct, "antecedente", "", "Pedido urgente requiere cajas del nivel 4", "hecho_comprobado", true, 7, E(3))
		t8 := node(ct, "antecedente", "", "No se reemplazaron las zapatas tras la inspección de julio", "hecho_comprobado", false, 8, E(5))
		link(ct, t1, hf)
		link(ct, t2, t1)
		link(ct, t3, t1)
		link(ct, t4, t2)
		link(ct, t5, t2)
		link(ct, t6, t4)
		link(ct, t7, t3)
		link(ct, t8, t5)

		// --- Cinco porqués (con una rama y más de cinco niveles posibles)
		fw := s.id(`INSERT INTO causal_analyses (investigation_id, methodology_code, title, problem_statement, status, created_by) VALUES ($1,'five_whys','Cinco porqués — deslizamiento de la escalera','La escalera ESC-04 se deslizó con el operario encima','borrador',$2) RETURNING id`, inv, investigator)
		why := func(parent *int64, q, a, verif string, root bool, opp string, pos int, ev []int64) int64 {
			id := s.id(`INSERT INTO why_steps (analysis_id, parent_id, question, answer, verification, is_root_cause, intervention_opportunity, position) VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, fw, parent, q, a, verif, root, opp, pos)
			for _, e := range ev {
				s.exec(`INSERT INTO why_step_evidence (step_id, evidence_id) VALUES ($1,$2)`, id, e)
			}
			return id
		}
		w1id := why(nil, "¿Por qué se deslizó la escalera?", "Porque sus zapatas estaban desgastadas y la base se apoyaba sobre un piso con aceite.", "hecho_comprobado", false, "", 1, E(1, 2))
		w2id := why(&w1id, "¿Por qué las zapatas estaban desgastadas?", "Porque no se reemplazaron después de que la inspección de julio registró el desgaste.", "hecho_comprobado", false, "", 1, E(5))
		w3id := why(&w2id, "¿Por qué no se reemplazaron?", "Porque la observación no se asignó a ningún responsable ni tuvo plazo de corrección.", "hecho_comprobado", false, "", 1, E(5))
		w4id := why(&w3id, "¿Por qué no se asignó responsable ni plazo?", "Porque el programa de inspecciones no incluye un mecanismo de seguimiento y cierre de hallazgos.", "hipotesis", false, "", 1, nil)
		why(&w4id, "¿Por qué el programa no incluye ese mecanismo?", "Porque el sistema de gestión de SST no define quién es responsable de cerrar los hallazgos de inspección.", "hipotesis", true,
			"Incorporar al programa de inspecciones el registro de hallazgos con responsable, plazo y verificación de cierre.", 1, nil)
		why(&w1id, "¿Por qué había aceite en el piso?", "Posible fuga del montacargas M-02 no reportada (según testigo).", "hipotesis", false, "", 2, E(4))

		// Hipótesis
		hyp := func(stmt, status, notes, src string, ev []int64) {
			id := s.id(`INSERT INTO hypotheses (investigation_id, statement, status, verification_notes, source, created_by) VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`, inv, stmt, status, notes, src, investigator)
			for _, e := range ev {
				s.exec(`INSERT INTO hypothesis_evidence (hypothesis_id, evidence_id) VALUES ($1,$2)`, id, e)
			}
		}
		hyp("La fuga de aceite que generó la mancha proviene del montacargas M-02.", "pendiente_verificacion", "Pendiente: inspección mecánica del M-02 por Mantenimiento.", "investigador", E(4))
		hyp("El operario no recibió capacitación vigente en uso seguro de escaleras portátiles.", "pendiente_verificacion", "Pendiente: revisar registros de capacitación de RR. HH.", "asistente_ia", E(3))
		hyp("Las zapatas desgastadas redujeron la adherencia y permitieron el deslizamiento de la base.", "confirmada", "Confirmada por la fotografía de las zapatas y el registro de inspección de julio.", "investigador", E(2, 5))

		// Causas consolidadas
		cause := func(level, desc, verif string, an int64) int64 {
			return s.id(`INSERT INTO identified_causes (investigation_id, cause_level, description, verification, analysis_id, created_by) VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`, inv, level, desc, verif, an, investigator)
		}
		c1 := cause("condicion_subestandar", "Escalera portátil ESC-04 con zapatas antideslizantes desgastadas", "confirmada", lc)
		c2 := cause("condicion_subestandar", "Residuo de aceite en el piso al pie del rack R-07", "confirmada", lc)
		c3 := cause("factor_trabajo", "Mantenimiento inadecuado de escaleras portátiles", "confirmada", lc)
		c4 := cause("falta_control", "Ausencia de seguimiento y cierre de hallazgos de inspección", "confirmada", fw)
		c5 := cause("factor_personal", "Posible capacitación insuficiente en uso de escaleras", "hipotesis", lc)

		// Plan de acción
		action := func(cause *int64, typ, desc, level, resp, start, due, res, status, compliance string) int64 {
			return s.id(`INSERT INTO corrective_actions (investigation_id, cause_id, action_type, description, control_level, responsible_name, start_date, due_date, resources, status, compliance_evidence, created_by)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING id`, inv, cause, typ, desc, level, resp, start, due, res, status, compliance, investigator)
		}
		a1 := action(&c3, "correctiva", "Reubicar los productos de alta rotación del rack R-07 a niveles 1 y 2 para eliminar la necesidad de acceso manual en altura.", "eliminacion", "Jefe de Almacén (ficticio)", "2026-11-15", "2026-12-20", "Reorganización del layout; 2 días-hombre", "en_progreso", "")
		action(&c1, "correctiva", "Sustituir las escaleras portátiles de tijera por escaleras de plataforma con barandas y ruedas autobloqueantes.", "sustitucion", "Jefe de Almacén (ficticio)", "2026-11-15", "2026-12-15", "Compra de 3 escaleras de plataforma", "planificada", "")
		action(&c2, "correctiva", "Instalar bandejas de contención bajo los puntos de estacionamiento de montacargas e inspeccionar el M-02.", "ingenieria", "Jefe de Mantenimiento (ficticio)", "2026-11-12", "2026-11-30", "Bandejas de contención; horas de taller", "en_progreso", "")
		a4 := action(&c4, "correctiva", "Implementar el registro de hallazgos de inspección con responsable, plazo y verificación de cierre.", "administrativo", "Coordinador SST (ficticio)", "2026-11-12", "2026-11-28", "Formato y capacitación a supervisores", "implementada", "Formato FR-SST-21 aprobado y difundido; primer seguimiento realizado el 27/11/2026.")
		action(&c5, "preventiva", "Capacitación práctica en uso seguro de escaleras y medios de acceso para el personal de almacén.", "administrativo", "Coordinador SST (ficticio)", "2026-11-20", "2026-12-10", "Instructor interno; 2 horas", "planificada", "")
		s.exec(`INSERT INTO action_followups (action_id, note, progress_pct, status_after, created_by) VALUES ($1,'Layout aprobado; reubicación del 40 % de los productos.',40,'en_progreso',$2)`, a1, investigator)
		s.exec(`INSERT INTO action_followups (action_id, note, progress_pct, status_after, created_by) VALUES ($1,'Formato aprobado y difundido a supervisores.',100,'implementada',$2)`, a4, investigator)

		// Sugerencias precargadas del caso demostrativo (no generadas por IA)
		run := s.id(`INSERT INTO ai_runs (investigation_id, task, mode, provider, summary, created_by) VALUES ($1,'descripcion','demostrativo','caso-demostrativo-precargado',$2,$3) RETURNING id`, inv,
			"[Caso demostrativo] Sugerencias de ejemplo precargadas para mostrar el flujo de revisión humana. No fueron generadas por una IA.", investigator)
		sug := func(kind, stype, content, rationale, support, status, notes string, ev []int64, insufficient bool) {
			if ev == nil {
				ev = []int64{}
			}
			s.exec(`INSERT INTO ai_suggestions (run_id, investigation_id, kind, statement_type, content, rationale, supported_by, evidence_ids, insufficient_info, status, reviewer_notes, reviewed_by, reviewed_at)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,CASE WHEN $10='pendiente' THEN NULL ELSE $12::bigint END, CASE WHEN $10='pendiente' THEN NULL ELSE now() END)`,
				run, inv, kind, stype, content, "[Ejemplo del caso demostrativo] "+rationale, support, ev, insufficient, status, notes, investigator)
		}
		sug("pregunta", "pregunta", "¿Existía un estándar que defina el medio de acceso a los niveles 3 y 4 del rack?", "El procedimiento PR-ALM-03 no lo especifica.", "Evidencia: procedimiento PR-ALM-03", "aceptada", "Se incorporó a la revisión del procedimiento.", E(6), false)
		sug("pregunta", "pregunta", "¿Cuándo se realizó el último mantenimiento preventivo del montacargas M-02 y qué registró?", "El testigo menciona goteo del M-02.", "Declaración del testigo", "pendiente", "", E(4), false)
		sug("informacion_faltante", "hecho", "No hay registro de la capacitación del operario en uso de escaleras.", "La declaración del trabajador indica una charla hace más de un año.", "Declaración del trabajador", "pendiente", "", E(3), false)
		sug("causa_basica", "hipotesis", "Posible presión de tiempo por pedidos urgentes sin planificación de acceso seguro.", "El relato menciona un pedido urgente.", "Registro del accidente: relato", "pendiente", "", nil, false)
		sug("causa_inmediata", "hipotesis", "El operario no prestó atención al subir la escalera.", "Sugerencia de ejemplo que atribuye la causa a la conducta del trabajador.", "", "rechazada",
			"Rechazada: no hay evidencia que la respalde y desvía la atención de las condiciones subestándar comprobadas.", nil, true)
		sug("relacion_evidencia_hipotesis", "hipotesis", "La fotografía de las zapatas y el registro de inspección respaldan que el desgaste redujo la adherencia.", "Ambas evidencias documentan el mismo desgaste.", "Evidencias 2 y 5", "confirmada",
			"Confirmada: la hipótesis H-3 fue verificada con ambas evidencias.", E(2, 5), false)

		// Acceso autorizado para supervisor y auditor de demostración
		for _, e := range []string{"supervisor@acsst.local", "auditor@acsst.local"} {
			if ids[e] != 0 {
				s.exec(`INSERT INTO investigation_access (investigation_id, user_id, granted_by) VALUES ($1,$2,$3)`, inv, ids[e], adminID)
			}
		}

		// ------------------------------------------------------------ Casos adicionales para indicadores
		type extra struct {
			code, at, area, typ, injury, body, sev, status, narrative string
			rest                                                      int
			worker                                                    int64
		}
		extras := []extra{
			{"DEMO-2026-0002", "2026-06-18 15:10", "Producción — Línea 2", "atrapamiento", "contusion", "mano", "leve", "cerrada", "atrapamiento leve de dedos al retirar una pieza de la prensa P-3 con la guarda abierta.", 1, w2},
			{"DEMO-2026-0003", "2026-08-05 11:25", "Mantenimiento", "contacto_electrico", "quemadura", "mano", "incapacitante_temporal", "en_analisis", "contacto eléctrico durante la revisión de un tablero sin verificar la ausencia de tensión.", 12, w3},
			{"DEMO-2026-0004", "2026-09-22 08:05", "Despacho", "golpe_por_objeto", "contusion", "miembro_inferior", "leve", "cerrada", "caída de una caja desde la parte superior de un pallet mal apilado.", 0, 0},
			{"DEMO-2026-0005", "2026-10-14 17:45", "Almacén de Productos Terminados", "caida_mismo_nivel", "esguince", "pie", "incapacitante_temporal", "abierta", "resbalón en el pasillo 1 por presencia de film plástico en el piso.", 6, w1},
			{"DEMO-2026-0006", "2026-11-28 10:30", "Producción — Línea 2", "sobreesfuerzo", "otra", "tronco", "incidente_peligroso", "abierta", "incidente peligroso: casi caída de un saco de 50 kg durante manipulación manual; sin lesión.", 0, 0},
		}
		for _, x := range extras {
			var wk *int64
			if x.worker != 0 {
				wk = &x.worker
			}
			aid := s.id(`INSERT INTO accidents (code, occurred_at, company_id, area_id, job_position, worker_id, narrative, accident_type, injury_type, body_part, severity, rest_days, is_demo, created_by)
				VALUES ($1,$2,$3,$4,'Operario',$5,$6,$7,$8,$9,$10,$11,TRUE,$12) RETURNING id`, x.code, d(x.at), company, areas[x.area], wk,
				DemoLabel+". Registro breve para indicadores del tablero: "+x.narrative, x.typ, x.injury, x.body, x.sev, x.rest, investigator)
			var closed any
			if x.status == "cerrada" {
				closed = d(x.at).Add(20 * 24 * time.Hour)
			}
			iid := s.id(`INSERT INTO investigations (accident_id, lead_investigator_id, status, closed_at, started_at, conclusions) VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`,
				aid, investigator, x.status, closed, d(x.at), map[bool]string{true: "Investigación demostrativa cerrada con causas confirmadas.", false: ""}[x.status == "cerrada"])
			if x.status == "cerrada" || x.status == "en_analisis" {
				an := s.id(`INSERT INTO causal_analyses (investigation_id, methodology_code, title, status, created_by) VALUES ($1,'loss_causation','Análisis demostrativo','validado',$2) RETURNING id`, iid, investigator)
				cat := map[string]string{"atrapamiento": "condicion_subestandar", "contacto_electrico": "acto_subestandar", "golpe_por_objeto": "condicion_subestandar"}[x.typ]
				desc := map[string]string{"atrapamiento": "Guarda de la prensa sin enclavamiento", "contacto_electrico": "Intervención sin bloqueo y verificación de ausencia de tensión", "golpe_por_objeto": "Apilamiento de pallets sin estándar de altura"}[x.typ]
				node(an, "causa_inmediata", cat, desc, "hecho_comprobado", false, 1, nil)
				node(an, "falta_control", "deficiencia_estandares", "Estándar de trabajo inexistente o desactualizado", "hecho_comprobado", false, 1, nil)
				cid := s.id(`INSERT INTO identified_causes (investigation_id, cause_level, description, verification, analysis_id, created_by) VALUES ($1,$2,$3,'confirmada',$4,$5) RETURNING id`,
					iid, cat, desc, an, investigator)
				s.exec(`INSERT INTO identified_causes (investigation_id, cause_level, description, verification, analysis_id, created_by) VALUES ($1,'falta_control','Ausencia de mantenimiento de estándares de trabajo','confirmada',$2,$3)`, iid, an, investigator)
				st := map[bool]string{true: "verificada", false: "en_progreso"}[x.status == "cerrada"]
				due := d(x.at).Add(30 * 24 * time.Hour)
				s.exec(`INSERT INTO corrective_actions (investigation_id, cause_id, description, control_level, responsible_name, start_date, due_date, status, effectiveness, created_by)
					VALUES ($1,$2,'Acción correctiva demostrativa','ingenieria','Responsable ficticio',$3,$4,$5,$6,$7)`, iid, cid, d(x.at), due, st,
					map[bool]string{true: "eficaz", false: "pendiente"}[st == "verificada"], investigator)
			}
		}
		return s.err
	})
	if err != nil {
		for _, k := range savedKeys {
			_ = store.Delete(k)
		}
		return fmt.Errorf("caso demostrativo: %w", err)
	}
	// Informe de demostración (versión 1)
	pdfBytes, err := reports.Build(ctx, db.Pool, mainInv, 1, "Sistema (caso demostrativo)")
	if err != nil {
		return fmt.Errorf("informe demostrativo: %w", err)
	}
	saved, err := store.Save(fmt.Sprintf("reports/%d", mainInv), ".pdf", bytes.NewReader(pdfBytes), 100<<20)
	if err != nil {
		return err
	}
	if _, err := db.Pool.Exec(ctx, `INSERT INTO reports (investigation_id, version, storage_key, sha256, size_bytes) VALUES ($1,1,$2,$3,$4)`,
		mainInv, saved.Key, saved.SHA256, saved.Size); err != nil {
		return err
	}
	slog.Info("caso demostrativo creado", "codigo", "DEMO-2026-0001", "investigacion", mainInv)
	return nil
}

func demoText(title, body string) string {
	return DemoLabel + "\n\n" + title + "\n" + strings.Repeat("=", len([]rune(title))) + "\n\n" + body +
		"\n\nDocumento generado automáticamente para el caso demostrativo de AC-SST. Las personas y hechos son ficticios.\n"
}

// demoImage genera una ilustración esquemática (no fotográfica) para el caso demostrativo.
func demoImage(bg color.RGBA, spill bool) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 640, 400))
	for y := 0; y < 400; y++ {
		for x := 0; x < 640; x++ {
			c := bg
			if y > 300 {
				c = color.RGBA{120, 120, 125, 255} // piso
			}
			if (x > 80 && x < 100 || x > 360 && x < 380) && y < 300 {
				c = color.RGBA{30, 70, 140, 255} // parantes del rack
			}
			if (y == 80 || y == 150 || y == 220) && x > 80 && x < 380 {
				c = color.RGBA{230, 120, 30, 255} // vigas
			}
			if spill && (x-230)*(x-230)/4+(y-330)*(y-330) < 500 {
				c = color.RGBA{40, 35, 20, 255} // mancha
			}
			if !spill && y > 320 && y < 360 && (x > 200 && x < 260 || x > 380 && x < 440) {
				c = color.RGBA{60, 60, 60, 255} // zapatas
			}
			if y < 22 {
				c = color.RGBA{196, 30, 58, 255} // franja "datos ficticios"
			}
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func demoPDF() []byte {
	pdf := fpdf.New("P", "mm", "A4", "")
	tr := pdf.UnicodeTranslatorFromDescriptor("")
	pdf.AddPage()
	pdf.SetFont("Helvetica", "B", 12)
	pdf.SetTextColor(196, 30, 58)
	pdf.CellFormat(0, 8, tr(DemoLabel), "", 1, "C", false, 0, "")
	pdf.SetTextColor(0, 0, 0)
	pdf.SetFont("Helvetica", "B", 14)
	pdf.CellFormat(0, 10, tr("Registro de inspección de escaleras portátiles — julio 2026"), "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 10)
	rows := [][]string{{"Código", "Estado", "Observación", "Responsable / plazo"},
		{"ESC-01", "Conforme", "—", "—"}, {"ESC-02", "Conforme", "—", "—"},
		{"ESC-04", "Observada", "Zapatas antideslizantes desgastadas", "(sin asignar)"}}
	for _, r := range rows {
		for i, c := range r {
			w := []float64{25, 30, 75, 50}[i]
			pdf.CellFormat(w, 8, tr(c), "1", 0, "L", false, 0, "")
		}
		pdf.Ln(-1)
	}
	pdf.Ln(4)
	pdf.MultiCell(0, 6, tr("Inspección realizada por el Supervisor de Almacén (demo). Documento ficticio generado para el caso demostrativo."), "", "L", false)
	var buf bytes.Buffer
	_ = pdf.Output(&buf)
	return buf.Bytes()
}
