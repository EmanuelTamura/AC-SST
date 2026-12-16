-- AC-SST · Esquema inicial
-- Modelo relacional para investigación y análisis causal de accidentes laborales.

-- ---------------------------------------------------------------
-- Seguridad: roles, usuarios, sesiones, recuperación de contraseña
-- ---------------------------------------------------------------
CREATE TABLE roles (
    code        TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT ''
);

INSERT INTO roles (code, name, description) VALUES
 ('admin',        'Administrador',      'Acceso completo, gestión de usuarios, empresas y configuración'),
 ('investigator', 'Investigador SST',   'Registro de accidentes, evidencias, análisis causal e informes'),
 ('supervisor',   'Supervisor',         'Consulta de investigaciones autorizadas, seguimiento y validación de acciones'),
 ('auditor',      'Consultor/Auditor',  'Lectura de investigaciones, informes y evidencias autorizadas');

CREATE TABLE users (
    id                   BIGSERIAL PRIMARY KEY,
    email                TEXT NOT NULL UNIQUE,
    full_name            TEXT NOT NULL,
    password_hash        TEXT NOT NULL,
    role_code            TEXT NOT NULL REFERENCES roles(code),
    active               BOOLEAN NOT NULL DEFAULT TRUE,
    must_change_password BOOLEAN NOT NULL DEFAULT FALSE,
    failed_logins        INT NOT NULL DEFAULT 0,
    locked_until         TIMESTAMPTZ,
    last_login_at        TIMESTAMPTZ,
    external_id          TEXT,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash  TEXT NOT NULL UNIQUE,
    ip          TEXT NOT NULL DEFAULT '',
    user_agent  TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at  TIMESTAMPTZ NOT NULL,
    revoked_at  TIMESTAMPTZ
);
CREATE INDEX idx_sessions_user ON sessions(user_id);

CREATE TABLE password_resets (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash  TEXT NOT NULL UNIQUE,
    expires_at  TIMESTAMPTZ NOT NULL,
    used_at     TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------
-- Organización: empresas, áreas, trabajadores
-- is_demo separa el caso demostrativo de los registros reales.
-- ---------------------------------------------------------------
CREATE TABLE companies (
    id          BIGSERIAL PRIMARY KEY,
    name        TEXT NOT NULL,
    tax_id      TEXT NOT NULL UNIQUE,
    sector      TEXT NOT NULL DEFAULT '',
    address     TEXT NOT NULL DEFAULT '',
    is_demo     BOOLEAN NOT NULL DEFAULT FALSE,
    external_id TEXT UNIQUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE areas (
    id          BIGSERIAL PRIMARY KEY,
    company_id  BIGINT NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    name        TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    external_id TEXT UNIQUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (company_id, name)
);

CREATE TABLE workers (
    id              BIGSERIAL PRIMARY KEY,
    company_id      BIGINT NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    area_id         BIGINT REFERENCES areas(id) ON DELETE SET NULL,
    document_number TEXT NOT NULL,
    full_name       TEXT NOT NULL,
    job_title       TEXT NOT NULL DEFAULT '',
    birth_date      DATE,
    hire_date       DATE,
    phone           TEXT NOT NULL DEFAULT '',
    external_id     TEXT UNIQUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (company_id, document_number)
);

-- ---------------------------------------------------------------
-- Accidentes e investigaciones
-- ---------------------------------------------------------------
CREATE TABLE accidents (
    id                     BIGSERIAL PRIMARY KEY,
    code                   TEXT NOT NULL UNIQUE,
    occurred_at            TIMESTAMPTZ NOT NULL,
    company_id             BIGINT NOT NULL REFERENCES companies(id) ON DELETE RESTRICT,
    area_id                BIGINT REFERENCES areas(id) ON DELETE SET NULL,
    specific_location      TEXT NOT NULL DEFAULT '',
    job_position           TEXT NOT NULL DEFAULT '',
    worker_id              BIGINT REFERENCES workers(id) ON DELETE SET NULL,
    narrative              TEXT NOT NULL,
    activity               TEXT NOT NULL DEFAULT '',
    equipment              TEXT NOT NULL DEFAULT '',
    environment_conditions TEXT NOT NULL DEFAULT '',
    event_sequence         TEXT NOT NULL DEFAULT '',
    witnesses              TEXT NOT NULL DEFAULT '',
    accident_type          TEXT NOT NULL,
    injury_type            TEXT NOT NULL DEFAULT '',
    body_part              TEXT NOT NULL DEFAULT '',
    severity               TEXT NOT NULL,
    rest_days              INT NOT NULL DEFAULT 0 CHECK (rest_days >= 0),
    is_demo                BOOLEAN NOT NULL DEFAULT FALSE,
    created_by             BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_accidents_company ON accidents(company_id);
CREATE INDEX idx_accidents_occurred ON accidents(occurred_at);

CREATE TABLE investigations (
    id                    BIGSERIAL PRIMARY KEY,
    accident_id           BIGINT NOT NULL UNIQUE REFERENCES accidents(id) ON DELETE CASCADE,
    lead_investigator_id  BIGINT REFERENCES users(id) ON DELETE SET NULL,
    team                  TEXT NOT NULL DEFAULT '',
    status                TEXT NOT NULL DEFAULT 'abierta'
                          CHECK (status IN ('abierta','en_analisis','en_revision','cerrada')),
    facts_reconstruction  TEXT NOT NULL DEFAULT '',
    contributing_factors  TEXT NOT NULL DEFAULT '',
    conclusions           TEXT NOT NULL DEFAULT '',
    recommendations       TEXT NOT NULL DEFAULT '',
    started_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    closed_at             TIMESTAMPTZ,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Investigaciones autorizadas para supervisores y auditores
CREATE TABLE investigation_access (
    investigation_id BIGINT NOT NULL REFERENCES investigations(id) ON DELETE CASCADE,
    user_id          BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    granted_by       BIGINT REFERENCES users(id) ON DELETE SET NULL,
    granted_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (investigation_id, user_id)
);

-- ---------------------------------------------------------------
-- Evidencias (archivo en almacenamiento externo, metadatos en BD)
-- ---------------------------------------------------------------
CREATE TABLE evidence (
    id               BIGSERIAL PRIMARY KEY,
    investigation_id BIGINT NOT NULL REFERENCES investigations(id) ON DELETE CASCADE,
    kind             TEXT NOT NULL CHECK (kind IN ('fotografia','documento','declaracion','registro_inspeccion','video','otro')),
    title            TEXT NOT NULL,
    description      TEXT NOT NULL DEFAULT '',
    file_name        TEXT NOT NULL,
    storage_key      TEXT NOT NULL UNIQUE,
    mime_type        TEXT NOT NULL,
    size_bytes       BIGINT NOT NULL,
    sha256           TEXT NOT NULL,
    collected_at     TIMESTAMPTZ,
    collected_by     TEXT NOT NULL DEFAULT '',
    uploaded_by      BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_evidence_investigation ON evidence(investigation_id);

-- ---------------------------------------------------------------
-- Análisis causal: metodologías, análisis, nodos, relaciones, 5 porqués
-- ---------------------------------------------------------------
CREATE TABLE methodologies (
    code        TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    description TEXT NOT NULL
);
INSERT INTO methodologies (code, name, description) VALUES
 ('loss_causation', 'Modelo de Causalidad de Pérdidas', 'Secuencia falta de control → causas básicas → causas inmediatas → accidente → pérdida'),
 ('cause_tree',     'Árbol de Causas', 'Reconstrucción cronológica y lógica de antecedentes necesarios y suficientes a partir del hecho final'),
 ('five_whys',      'Cinco Porqués', 'Análisis progresivo de preguntas sucesivas hasta las causas subyacentes (sin límite fijo de niveles)');

CREATE TABLE causal_analyses (
    id                BIGSERIAL PRIMARY KEY,
    investigation_id  BIGINT NOT NULL REFERENCES investigations(id) ON DELETE CASCADE,
    methodology_code  TEXT NOT NULL REFERENCES methodologies(code),
    title             TEXT NOT NULL,
    problem_statement TEXT NOT NULL DEFAULT '',
    status            TEXT NOT NULL DEFAULT 'borrador' CHECK (status IN ('borrador','en_revision','validado')),
    created_by        BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Nodos para Modelo de Causalidad de Pérdidas y Árbol de Causas
CREATE TABLE causal_nodes (
    id            BIGSERIAL PRIMARY KEY,
    analysis_id   BIGINT NOT NULL REFERENCES causal_analyses(id) ON DELETE CASCADE,
    level         TEXT NOT NULL,      -- loss: falta_control|causa_basica|causa_inmediata|accidente|perdida ; tree: hecho_final|antecedente
    category      TEXT NOT NULL DEFAULT '',
    description   TEXT NOT NULL,
    verification  TEXT NOT NULL DEFAULT 'hipotesis' CHECK (verification IN ('hecho_comprobado','hipotesis','descartado')),
    is_variation  BOOLEAN NOT NULL DEFAULT FALSE,   -- Árbol de causas: hecho inhabitual (variación) vs permanente
    position      INT NOT NULL DEFAULT 0,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_nodes_analysis ON causal_nodes(analysis_id);

CREATE TABLE causal_links (
    id           BIGSERIAL PRIMARY KEY,
    analysis_id  BIGINT NOT NULL REFERENCES causal_analyses(id) ON DELETE CASCADE,
    from_node_id BIGINT NOT NULL REFERENCES causal_nodes(id) ON DELETE CASCADE,  -- causa / antecedente
    to_node_id   BIGINT NOT NULL REFERENCES causal_nodes(id) ON DELETE CASCADE,  -- efecto / consecuencia
    UNIQUE (from_node_id, to_node_id),
    CHECK (from_node_id <> to_node_id)
);

CREATE TABLE node_evidence (
    node_id     BIGINT NOT NULL REFERENCES causal_nodes(id) ON DELETE CASCADE,
    evidence_id BIGINT NOT NULL REFERENCES evidence(id) ON DELETE CASCADE,
    PRIMARY KEY (node_id, evidence_id)
);

CREATE TABLE why_steps (
    id                       BIGSERIAL PRIMARY KEY,
    analysis_id              BIGINT NOT NULL REFERENCES causal_analyses(id) ON DELETE CASCADE,
    parent_id                BIGINT REFERENCES why_steps(id) ON DELETE CASCADE,
    question                 TEXT NOT NULL,
    answer                   TEXT NOT NULL DEFAULT '',
    verification             TEXT NOT NULL DEFAULT 'hipotesis' CHECK (verification IN ('hecho_comprobado','hipotesis','descartado')),
    is_root_cause            BOOLEAN NOT NULL DEFAULT FALSE,
    intervention_opportunity TEXT NOT NULL DEFAULT '',
    position                 INT NOT NULL DEFAULT 0,
    created_at               TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE why_step_evidence (
    step_id     BIGINT NOT NULL REFERENCES why_steps(id) ON DELETE CASCADE,
    evidence_id BIGINT NOT NULL REFERENCES evidence(id) ON DELETE CASCADE,
    PRIMARY KEY (step_id, evidence_id)
);

-- ---------------------------------------------------------------
-- Hipótesis y causas identificadas (registro consolidado)
-- ---------------------------------------------------------------
CREATE TABLE hypotheses (
    id               BIGSERIAL PRIMARY KEY,
    investigation_id BIGINT NOT NULL REFERENCES investigations(id) ON DELETE CASCADE,
    statement        TEXT NOT NULL,
    status           TEXT NOT NULL DEFAULT 'pendiente_verificacion'
                     CHECK (status IN ('pendiente_verificacion','confirmada','descartada')),
    verification_notes TEXT NOT NULL DEFAULT '',
    source           TEXT NOT NULL DEFAULT 'investigador' CHECK (source IN ('investigador','asistente_ia')),
    created_by       BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE hypothesis_evidence (
    hypothesis_id BIGINT NOT NULL REFERENCES hypotheses(id) ON DELETE CASCADE,
    evidence_id   BIGINT NOT NULL REFERENCES evidence(id) ON DELETE CASCADE,
    PRIMARY KEY (hypothesis_id, evidence_id)
);

CREATE TABLE identified_causes (
    id               BIGSERIAL PRIMARY KEY,
    investigation_id BIGINT NOT NULL REFERENCES investigations(id) ON DELETE CASCADE,
    cause_level      TEXT NOT NULL CHECK (cause_level IN
                     ('acto_subestandar','condicion_subestandar','factor_personal','factor_trabajo','falta_control')),
    description      TEXT NOT NULL,
    verification     TEXT NOT NULL DEFAULT 'hipotesis' CHECK (verification IN ('confirmada','hipotesis','descartada')),
    analysis_id      BIGINT REFERENCES causal_analyses(id) ON DELETE SET NULL,
    created_by       BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------
-- Plan de acciones correctivas y preventivas
-- ---------------------------------------------------------------
CREATE TABLE corrective_actions (
    id                     BIGSERIAL PRIMARY KEY,
    investigation_id       BIGINT NOT NULL REFERENCES investigations(id) ON DELETE CASCADE,
    cause_id               BIGINT REFERENCES identified_causes(id) ON DELETE SET NULL,
    action_type            TEXT NOT NULL DEFAULT 'correctiva' CHECK (action_type IN ('correctiva','preventiva')),
    description            TEXT NOT NULL,
    control_level          TEXT NOT NULL CHECK (control_level IN ('eliminacion','sustitucion','ingenieria','administrativo','epp')),
    responsible_name       TEXT NOT NULL,
    responsible_user_id    BIGINT REFERENCES users(id) ON DELETE SET NULL,
    start_date             DATE NOT NULL,
    due_date               DATE NOT NULL,
    resources              TEXT NOT NULL DEFAULT '',
    status                 TEXT NOT NULL DEFAULT 'planificada'
                           CHECK (status IN ('planificada','en_progreso','implementada','verificada','cancelada')),
    compliance_evidence    TEXT NOT NULL DEFAULT '',
    compliance_evidence_id BIGINT REFERENCES evidence(id) ON DELETE SET NULL,
    effectiveness          TEXT NOT NULL DEFAULT 'pendiente' CHECK (effectiveness IN ('pendiente','eficaz','no_eficaz')),
    effectiveness_notes    TEXT NOT NULL DEFAULT '',
    verified_by            BIGINT REFERENCES users(id) ON DELETE SET NULL,
    verified_at            TIMESTAMPTZ,
    external_id            TEXT UNIQUE,
    created_by             BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (due_date >= start_date)
);

CREATE TABLE action_followups (
    id           BIGSERIAL PRIMARY KEY,
    action_id    BIGINT NOT NULL REFERENCES corrective_actions(id) ON DELETE CASCADE,
    note         TEXT NOT NULL,
    progress_pct INT NOT NULL DEFAULT 0 CHECK (progress_pct BETWEEN 0 AND 100),
    status_after TEXT NOT NULL,
    created_by   BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------
-- Asistente de IA: ejecuciones y sugerencias con revisión humana
-- ---------------------------------------------------------------
CREATE TABLE ai_runs (
    id               BIGSERIAL PRIMARY KEY,
    investigation_id BIGINT NOT NULL REFERENCES investigations(id) ON DELETE CASCADE,
    task             TEXT NOT NULL,
    mode             TEXT NOT NULL CHECK (mode IN ('ia','demostrativo')),
    provider         TEXT NOT NULL,
    model            TEXT NOT NULL DEFAULT '',
    input_tokens     INT NOT NULL DEFAULT 0,
    output_tokens    INT NOT NULL DEFAULT 0,
    summary          TEXT NOT NULL DEFAULT '',
    error            TEXT NOT NULL DEFAULT '',
    created_by       BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE ai_suggestions (
    id               BIGSERIAL PRIMARY KEY,
    run_id           BIGINT NOT NULL REFERENCES ai_runs(id) ON DELETE CASCADE,
    investigation_id BIGINT NOT NULL REFERENCES investigations(id) ON DELETE CASCADE,
    kind             TEXT NOT NULL,
    statement_type   TEXT NOT NULL CHECK (statement_type IN ('hecho','inferencia','hipotesis','pregunta','recomendacion')),
    content          TEXT NOT NULL,
    rationale        TEXT NOT NULL DEFAULT '',
    supported_by     TEXT NOT NULL DEFAULT '',
    evidence_ids     BIGINT[] NOT NULL DEFAULT '{}',
    insufficient_info BOOLEAN NOT NULL DEFAULT FALSE,
    status           TEXT NOT NULL DEFAULT 'pendiente'
                     CHECK (status IN ('pendiente','aceptada','modificada','rechazada','confirmada')),
    modified_content TEXT NOT NULL DEFAULT '',
    reviewer_notes   TEXT NOT NULL DEFAULT '',
    reviewed_by      BIGINT REFERENCES users(id) ON DELETE SET NULL,
    reviewed_at      TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_ai_sugg_inv ON ai_suggestions(investigation_id);

-- ---------------------------------------------------------------
-- Informes, auditoría e integración
-- ---------------------------------------------------------------
CREATE TABLE reports (
    id               BIGSERIAL PRIMARY KEY,
    investigation_id BIGINT NOT NULL REFERENCES investigations(id) ON DELETE CASCADE,
    version          INT NOT NULL,
    storage_key      TEXT NOT NULL UNIQUE,
    sha256           TEXT NOT NULL,
    size_bytes       BIGINT NOT NULL,
    generated_by     BIGINT REFERENCES users(id) ON DELETE SET NULL,
    generated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (investigation_id, version)
);

CREATE TABLE audit_log (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT REFERENCES users(id) ON DELETE SET NULL,
    user_email  TEXT NOT NULL DEFAULT '',
    action      TEXT NOT NULL,
    entity      TEXT NOT NULL,
    entity_id   TEXT NOT NULL DEFAULT '',
    details     JSONB NOT NULL DEFAULT '{}',
    ip          TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_audit_entity ON audit_log(entity, entity_id);
CREATE INDEX idx_audit_created ON audit_log(created_at DESC);

CREATE TABLE integration_sync_log (
    id              BIGSERIAL PRIMARY KEY,
    system          TEXT NOT NULL DEFAULT 'idempiere',
    adapter         TEXT NOT NULL,                 -- mock | rest
    direction       TEXT NOT NULL CHECK (direction IN ('import','export','test')),
    entity          TEXT NOT NULL,
    local_id        TEXT NOT NULL DEFAULT '',
    external_id     TEXT NOT NULL DEFAULT '',
    idempotency_key TEXT UNIQUE,
    method          TEXT NOT NULL DEFAULT '',
    endpoint        TEXT NOT NULL DEFAULT '',
    request_body    TEXT NOT NULL DEFAULT '',
    response_status INT NOT NULL DEFAULT 0,
    response_body   TEXT NOT NULL DEFAULT '',
    status          TEXT NOT NULL CHECK (status IN ('ok','error','duplicado')),
    error           TEXT NOT NULL DEFAULT '',
    created_by      BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
