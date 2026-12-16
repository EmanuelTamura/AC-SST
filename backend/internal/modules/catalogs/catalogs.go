// Package catalogs define los catálogos técnicos de SST usados para validar y presentar datos.
package catalogs

import (
	"net/http"

	"acsst/internal/platform/httpx"
)

type Item struct {
	Code  string `json:"code"`
	Label string `json:"label"`
	Hint  string `json:"hint,omitempty"`
}

var All = map[string][]Item{
	"accident_type": {
		{"caida_mismo_nivel", "Caída al mismo nivel", ""},
		{"caida_distinto_nivel", "Caída a distinto nivel", ""},
		{"golpe_contra_objeto", "Golpe contra objeto", ""},
		{"golpe_por_objeto", "Golpe por objeto / caída de objetos", ""},
		{"atrapamiento", "Atrapamiento por o entre objetos", ""},
		{"corte", "Corte o punzonamiento", ""},
		{"proyeccion_particulas", "Proyección de partículas o fragmentos", ""},
		{"contacto_electrico", "Contacto eléctrico", ""},
		{"contacto_termico", "Contacto con superficies o sustancias calientes/frías", ""},
		{"contacto_sustancia_quimica", "Contacto o exposición a sustancias químicas", ""},
		{"sobreesfuerzo", "Sobreesfuerzo / ergonómico", ""},
		{"atropello_vehiculo", "Atropello o choque de vehículos", ""},
		{"incendio_explosion", "Incendio o explosión", ""},
		{"otro", "Otro", ""},
	},
	"severity": {
		{"incidente", "Incidente (sin lesión)", ""},
		{"incidente_peligroso", "Incidente peligroso", ""},
		{"leve", "Accidente leve", "Lesión que genera, como máximo, un día de descanso"},
		{"incapacitante_temporal", "Incapacitante — total temporal", ""},
		{"incapacitante_parcial_permanente", "Incapacitante — parcial permanente", ""},
		{"incapacitante_total_permanente", "Incapacitante — total permanente", ""},
		{"mortal", "Accidente mortal", ""},
	},
	"injury_type": {
		{"ninguna", "Sin lesión", ""},
		{"contusion", "Contusión", ""},
		{"herida", "Herida / laceración", ""},
		{"fractura", "Fractura", ""},
		{"esguince", "Esguince / luxación", ""},
		{"quemadura", "Quemadura", ""},
		{"amputacion", "Amputación", ""},
		{"intoxicacion", "Intoxicación", ""},
		{"lesion_ocular", "Lesión ocular", ""},
		{"trauma_multiple", "Traumatismos múltiples", ""},
		{"otra", "Otra", ""},
	},
	"body_part": {
		{"cabeza", "Cabeza", ""}, {"ojos", "Ojos", ""}, {"cara", "Cara", ""}, {"cuello", "Cuello", ""},
		{"tronco", "Tronco / espalda", ""}, {"miembro_superior", "Miembro superior", ""}, {"mano", "Mano / dedos", ""},
		{"miembro_inferior", "Miembro inferior", ""}, {"pie", "Pie / dedos", ""}, {"multiples", "Múltiples partes", ""},
		{"ninguna", "No aplica", ""},
	},
	"evidence_kind": {
		{"fotografia", "Fotografía", ""}, {"documento", "Documento", ""}, {"declaracion", "Declaración", ""},
		{"registro_inspeccion", "Registro de inspección", ""}, {"video", "Video", ""}, {"otro", "Otro", ""},
	},
	"investigation_status": {
		{"abierta", "Abierta", ""}, {"en_analisis", "En análisis", ""}, {"en_revision", "En revisión", ""}, {"cerrada", "Cerrada", ""},
	},
	"control_level": {
		{"eliminacion", "1. Eliminación", "Eliminar físicamente el peligro"},
		{"sustitucion", "2. Sustitución", "Reemplazar por algo menos peligroso"},
		{"ingenieria", "3. Controles de ingeniería", "Aislar a las personas del peligro"},
		{"administrativo", "4. Controles administrativos", "Cambiar la forma en que trabajan las personas"},
		{"epp", "5. Equipos de protección personal", "Proteger al trabajador con EPP"},
	},
	"action_status": {
		{"planificada", "Planificada", ""}, {"en_progreso", "En progreso", ""}, {"implementada", "Implementada", ""},
		{"verificada", "Verificada", ""}, {"cancelada", "Cancelada", ""},
	},
	"effectiveness": {
		{"pendiente", "Pendiente de verificación", ""}, {"eficaz", "Eficaz — el riesgo se redujo o eliminó", ""},
		{"no_eficaz", "No eficaz — el riesgo persiste", ""},
	},
	"cause_level": {
		{"acto_subestandar", "Causa inmediata — Acto subestándar", ""},
		{"condicion_subestandar", "Causa inmediata — Condición subestándar", ""},
		{"factor_personal", "Causa básica — Factor personal", ""},
		{"factor_trabajo", "Causa básica — Factor del trabajo", ""},
		{"falta_control", "Falta de control (sistema de gestión)", ""},
	},
	"loss_level": {
		{"falta_control", "1. Falta de control", ""},
		{"causa_basica", "2. Causas básicas", ""},
		{"causa_inmediata", "3. Causas inmediatas", ""},
		{"accidente", "4. Accidente / incidente", ""},
		{"perdida", "5. Pérdida", ""},
	},
	"loss_category": {
		{"deficiencia_estandares", "Deficiencias en los estándares", "falta_control"},
		{"deficiencia_sistema_gestion", "Deficiencias en el sistema de gestión / programa", "falta_control"},
		{"falta_cumplimiento", "Falta de cumplimiento o seguimiento de estándares", "falta_control"},
		{"deficiencia_supervision", "Deficiencias de supervisión y control", "falta_control"},
		{"factor_personal", "Factor personal", "causa_basica"},
		{"factor_trabajo", "Factor del trabajo", "causa_basica"},
		{"acto_subestandar", "Acto subestándar", "causa_inmediata"},
		{"condicion_subestandar", "Condición subestándar", "causa_inmediata"},
		{"suceso", "Suceso (contacto con energía o sustancia)", "accidente"},
		{"lesion_personal", "Lesiones personales", "perdida"},
		{"dano_material", "Daños materiales", "perdida"},
		{"interrupcion_proceso", "Interrupción de procesos", "perdida"},
		{"otra_consecuencia", "Otras consecuencias", "perdida"},
	},
	"verification": {
		{"hecho_comprobado", "Hecho comprobado", ""}, {"hipotesis", "Hipótesis", ""}, {"descartado", "Descartado", ""},
	},
	"suggestion_status": {
		{"pendiente", "Pendiente de revisión", ""}, {"aceptada", "Aceptada por el investigador", ""},
		{"modificada", "Modificada", ""}, {"rechazada", "Rechazada", ""}, {"confirmada", "Confirmada mediante investigación", ""},
	},
}

func Valid(catalog, code string) bool {
	for _, it := range All[catalog] {
		if it.Code == code {
			return true
		}
	}
	return false
}

func Label(catalog, code string) string {
	for _, it := range All[catalog] {
		if it.Code == code {
			return it.Label
		}
	}
	return code
}

// Hint devuelve el texto auxiliar (en loss_category indica el nivel al que pertenece).
func Hint(catalog, code string) string {
	for _, it := range All[catalog] {
		if it.Code == code {
			return it.Hint
		}
	}
	return ""
}

func Handle(w http.ResponseWriter, _ *http.Request) error {
	return httpx.OK(w, All)
}
