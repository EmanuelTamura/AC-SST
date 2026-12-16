package ai

import (
	"context"
	"fmt"
	"strings"
)

// DemoProvider es el MODO DEMOSTRATIVO: se usa cuando no hay proveedor de IA configurado.
// No es inteligencia artificial: aplica reglas deterministas y listas de verificación
// sobre los datos reales de la investigación. Todas sus salidas se identifican como tales.
type DemoProvider struct{}

func (DemoProvider) Name() string  { return "reglas-demostrativas" }
func (DemoProvider) Model() string { return "" }
func (DemoProvider) Mode() string  { return "demostrativo" }

const demoTag = "[Modo demostrativo — regla predefinida, no generada por IA] "

// Preguntas de verificación por tipo de accidente (lista de verificación técnica).
var checklist = map[string][]string{
	"Caída a distinto nivel": {
		"¿A qué altura se realizaba la tarea y existía un sistema de protección contra caídas (barandas, líneas de vida, puntos de anclaje)?",
		"¿Se emitió y verificó un permiso de trabajo en altura antes de iniciar la tarea?",
		"¿El arnés y los elementos de conexión fueron inspeccionados? ¿Existe registro?",
		"¿El trabajador contaba con capacitación y aptitud médica para trabajos en altura?",
	},
	"Caída al mismo nivel": {
		"¿Cuál era el estado del piso (derrames, desniveles, obstáculos) y desde cuándo existía esa condición?",
		"¿La iluminación del área era adecuada al momento del suceso?",
		"¿Existía un programa de orden y limpieza con inspecciones registradas?",
	},
	"Atrapamiento por o entre objetos": {
		"¿La máquina contaba con guardas y dispositivos de seguridad operativos?",
		"¿Se aplicó el procedimiento de bloqueo y etiquetado (LOTO) antes de intervenir el equipo?",
		"¿La tarea estaba descrita en un procedimiento escrito de trabajo seguro?",
	},
	"Contacto eléctrico": {
		"¿Se desenergizó, bloqueó y verificó la ausencia de tensión antes de intervenir?",
		"¿El trabajador estaba calificado y autorizado para trabajos eléctricos?",
		"¿Las herramientas y EPP dieléctricos estaban certificados e inspeccionados?",
	},
	"Corte o punzonamiento": {
		"¿La herramienta de corte era la adecuada para la tarea y estaba en buen estado?",
		"¿Existía un estándar sobre el uso de guantes anticorte y se suministraron?",
	},
	"Golpe por objeto / caída de objetos": {
		"¿El material estaba correctamente apilado, asegurado o izado según estándar?",
		"¿Se delimitó y señalizó el área de influencia de la maniobra?",
	},
	"Sobreesfuerzo / ergonómico": {
		"¿Cuál era el peso de la carga y la frecuencia de manipulación? ¿Existían ayudas mecánicas?",
		"¿Se realizó una evaluación ergonómica del puesto?",
	},
}

var generic = []string{
	"¿Qué estaba haciendo exactamente el trabajador segundos antes del suceso y quién le asignó la tarea?",
	"¿Existía un procedimiento o estándar escrito para la tarea y se conocía en el área?",
	"¿Qué supervisión había en el momento del accidente?",
	"¿Ocurrieron incidentes similares anteriormente en el área o con el mismo equipo?",
}

func (DemoProvider) Run(_ context.Context, task string, c *CaseContext) (Result, error) {
	var s []Suggestion
	add := func(kind, stype, content, rationale, support string, ev []int64, insufficient bool) {
		s = append(s, Suggestion{Kind: kind, StatementType: stype, Content: content, Rationale: demoTag + rationale,
			SupportedBy: support, EvidenceIDs: ev, InsufficientInfo: insufficient})
	}
	a := c.Accident
	switch task {
	case "descripcion":
		missing := map[string]string{
			"Secuencia de acontecimientos":     a.EventSequence,
			"Condiciones del entorno":          a.EnvironmentConditions,
			"Equipo, maquinaria o herramienta": a.Equipment,
			"Actividad que realizaba":          a.Activity,
			"Testigos":                         a.Witnesses,
			"Área de trabajo":                  a.Area,
			"Ubicación específica":             a.SpecificLocation,
			"Puesto de trabajo":                a.JobPosition,
		}
		for field, val := range missing {
			if strings.TrimSpace(val) == "" {
				add("informacion_faltante", "hecho", "El registro no contiene: "+field+".", "Campo vacío en el registro del accidente.", "Registro del accidente: campo «"+field+"» vacío", nil, false)
			}
		}
		if !a.WorkerRegistered {
			add("informacion_faltante", "hecho", "No se ha vinculado al trabajador accidentado.", "Necesario para estadísticas y seguimiento médico.", "Registro del accidente", nil, false)
		}
		if n := len([]rune(a.Narrative)); n < 300 {
			add("analisis_descripcion", "inferencia", fmt.Sprintf("El relato tiene %d caracteres; podría no describir con suficiente detalle el antes, durante y después del suceso.", n),
				"Un relato completo facilita la reconstrucción de hechos.", "Registro del accidente: relato", nil, false)
		}
		qs := checklist[a.AccidentType]
		qs = append(qs, generic...)
		for _, q := range qs {
			add("pregunta", "pregunta", q, "Pregunta de la lista de verificación para «"+a.AccidentType+"».", "Tipo de accidente registrado: "+a.AccidentType, nil, false)
		}
	case "evidencias":
		if len(c.Evidence) == 0 {
			add("informacion_faltante", "hecho", "La investigación no tiene evidencias registradas.", "Sin evidencias no es posible confirmar hipótesis.", "Listado de evidencias vacío", nil, false)
		}
		kinds := map[string]int{}
		for _, e := range c.Evidence {
			kinds[e.Kind]++
			if strings.TrimSpace(e.Description) == "" || e.CollectedAt == "" || strings.TrimSpace(e.CollectedBy) == "" {
				add("clasificacion_evidencia", "hecho", fmt.Sprintf("La evidencia #%d «%s» tiene metadatos incompletos (descripción, fecha o responsable de la recolección).", e.ID, e.Title),
					"La cadena de custodia requiere fecha y responsable.", fmt.Sprintf("Evidencia #%d", e.ID), []int64{e.ID}, false)
			}
		}
		for _, k := range []string{"fotografia", "declaracion", "registro_inspeccion"} {
			if kinds[k] == 0 {
				add("informacion_faltante", "recomendacion", "No hay evidencias del tipo «"+k+"». Evalúe si corresponde recolectarlas.", "Lista de verificación de evidencias mínimas.", "Listado de evidencias", nil, false)
			}
		}
		for _, h := range c.Hypotheses {
			if len(h.EvidenceIDs) == 0 && h.Status == "pendiente_verificacion" {
				add("relacion_evidencia_hipotesis", "hipotesis", fmt.Sprintf("La hipótesis #%d «%s» no tiene evidencias vinculadas.", h.ID, h.Statement),
					"Una hipótesis solo puede confirmarse con evidencia.", fmt.Sprintf("Hipótesis #%d", h.ID), nil, true)
			}
		}
	case "causas":
		for _, q := range checklist[a.AccidentType] {
			add("causa_inmediata", "hipotesis", "Verificar: "+strings.TrimPrefix(q, "¿"), "Hipótesis genérica derivada de la lista de verificación del tipo de accidente. No se basa en el análisis del relato.",
				"Tipo de accidente registrado: "+a.AccidentType, nil, true)
		}
		for _, x := range []string{"Factores del trabajo: ¿el estándar o procedimiento de la tarea era adecuado y estaba disponible?",
			"Factores personales: ¿la capacitación y la experiencia eran suficientes para la tarea asignada?",
			"Falta de control: ¿se realizaban inspecciones y se corregían las desviaciones detectadas?"} {
			kind := "causa_basica"
			if strings.HasPrefix(x, "Falta") {
				kind = "deficiencia_organizacional"
			}
			add(kind, "hipotesis", x, "Pregunta guía del Modelo de Causalidad de Pérdidas.", "", nil, true)
		}
	case "medidas":
		withAction := map[int64]bool{}
		for _, ac := range c.Actions {
			if ac.CauseID != nil {
				withAction[*ac.CauseID] = true
			}
		}
		for _, cs := range c.Causes {
			if cs.Verification == "confirmada" && !withAction[cs.ID] {
				add("medida", "recomendacion", fmt.Sprintf("Defina una acción para la causa confirmada #%d «%s», evaluando primero eliminación, sustitución o controles de ingeniería antes de controles administrativos o EPP.", cs.ID, cs.Description),
					"Causa confirmada sin acción asociada.", fmt.Sprintf("Causa #%d", cs.ID), nil, false)
			}
		}
		if len(s) == 0 {
			add("medida", "recomendacion", "Todas las causas confirmadas tienen al menos una acción asociada. Revise si los controles priorizan los niveles superiores de la jerarquía.", "Revisión del plan de acción.", "Plan de acción", nil, false)
		}
	case "coherencia":
		pending := 0
		for _, h := range c.Hypotheses {
			if h.Status == "pendiente_verificacion" {
				pending++
				if strings.Contains(strings.ToLower(c.Investigation.Conclusions), strings.ToLower(firstWords(h.Statement, 4))) {
					add("coherencia", "inferencia", fmt.Sprintf("Las conclusiones parecen mencionar la hipótesis #%d, que aún no está verificada.", h.ID),
						"Las conclusiones no deben incluir hipótesis no verificadas.", "Conclusiones e hipótesis registradas", nil, false)
				}
			}
		}
		confirmed := 0
		for _, cs := range c.Causes {
			if cs.Verification == "confirmada" {
				confirmed++
			}
		}
		if confirmed == 0 {
			add("coherencia", "hecho", "No hay causas confirmadas en el registro consolidado de causas.", "El informe final requiere causas confirmadas.", "Registro de causas", nil, false)
		}
		for _, ac := range c.Actions {
			if ac.CauseID == nil {
				add("coherencia", "hecho", fmt.Sprintf("La acción #%d no está vinculada a una causa.", ac.ID), "Trazabilidad causa–acción.", fmt.Sprintf("Acción #%d", ac.ID), nil, false)
			}
		}
		if len(c.Analyses) == 0 {
			add("coherencia", "hecho", "No se ha aplicado ninguna metodología de análisis causal.", "", "Análisis causales", nil, false)
		}
		if pending > 0 {
			add("coherencia", "hecho", fmt.Sprintf("Quedan %d hipótesis pendientes de verificación.", pending), "Deben verificarse o descartarse antes del cierre.", "Hipótesis", nil, false)
		}
	}
	return Result{Summary: demoTag + fmt.Sprintf("Se aplicaron %d reglas de verificación a la tarea «%s».", len(s), Tasks[task]), Suggestions: s}, nil
}

func firstWords(s string, n int) string {
	f := strings.Fields(s)
	if len(f) > n {
		f = f[:n]
	}
	return strings.Join(f, " ")
}
