package auth

// Permisos del sistema. La autorización se evalúa SIEMPRE en el backend;
// el frontend solo los usa para adaptar la interfaz.
const (
	PermUsersManage        = "users:manage"
	PermOrgsRead           = "orgs:read"
	PermOrgsManage         = "orgs:manage"
	PermWorkersManage      = "workers:manage"
	PermWorkersSensitive   = "workers:read_sensitive"
	PermAccidentsRead      = "accidents:read"
	PermAccidentsWrite     = "accidents:write"
	PermInvestigationWrite = "investigations:write"
	PermInvestigationGrant = "investigations:grant_access"
	PermEvidenceRead       = "evidence:read"
	PermEvidenceWrite      = "evidence:write"
	PermAnalysisWrite      = "analysis:write"
	PermAIUse              = "ai:use"
	PermActionsWrite       = "actions:write"
	PermActionsFollowup    = "actions:followup"
	PermActionsVerify      = "actions:verify"
	PermReportsGenerate    = "reports:generate"
	PermReportsRead        = "reports:read"
	PermStatsRead          = "stats:read"
	PermAuditRead          = "audit:read"
	PermIntegrationManage  = "integration:manage"
)

const (
	RoleAdmin        = "admin"
	RoleInvestigator = "investigator"
	RoleSupervisor   = "supervisor"
	RoleAuditor      = "auditor"
)

var rolePerms = map[string][]string{
	RoleAdmin: {"*"},
	RoleInvestigator: {
		PermOrgsRead, PermWorkersManage, PermWorkersSensitive, PermAccidentsRead, PermAccidentsWrite,
		PermInvestigationWrite, PermInvestigationGrant, PermEvidenceRead, PermEvidenceWrite,
		PermAnalysisWrite, PermAIUse, PermActionsWrite, PermActionsFollowup, PermActionsVerify,
		PermReportsGenerate, PermReportsRead, PermStatsRead,
	},
	RoleSupervisor: {
		PermOrgsRead, PermAccidentsRead, PermEvidenceRead, PermActionsFollowup, PermActionsVerify,
		PermReportsRead, PermStatsRead,
	},
	RoleAuditor: {
		PermOrgsRead, PermAccidentsRead, PermEvidenceRead, PermReportsRead, PermStatsRead,
	},
}

// Can indica si el rol posee el permiso.
func Can(role, perm string) bool {
	for _, p := range rolePerms[role] {
		if p == "*" || p == perm {
			return true
		}
	}
	return false
}

// PermissionsOf lista los permisos efectivos del rol (para el frontend).
func PermissionsOf(role string) []string {
	if role == RoleAdmin {
		return []string{PermUsersManage, PermOrgsRead, PermOrgsManage, PermWorkersManage, PermWorkersSensitive,
			PermAccidentsRead, PermAccidentsWrite, PermInvestigationWrite, PermInvestigationGrant,
			PermEvidenceRead, PermEvidenceWrite, PermAnalysisWrite, PermAIUse, PermActionsWrite,
			PermActionsFollowup, PermActionsVerify, PermReportsGenerate, PermReportsRead, PermStatsRead,
			PermAuditRead, PermIntegrationManage}
	}
	return append([]string{}, rolePerms[role]...)
}

// SeesAllInvestigations: administradores e investigadores acceden a todas las
// investigaciones; supervisores y auditores solo a las autorizadas explícitamente.
func SeesAllInvestigations(role string) bool {
	return role == RoleAdmin || role == RoleInvestigator
}

func ValidRole(role string) bool {
	_, ok := rolePerms[role]
	return ok
}
