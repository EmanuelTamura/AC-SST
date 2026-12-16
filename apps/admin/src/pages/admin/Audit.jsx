import React, { useState } from 'react';
import { api } from '../../api';
import { useFetch } from '../../state';
import { Empty, ErrorBox, Field, Select, Spinner, fmtDateTime } from '../../ui';

const entities = [
  ['accident', 'Accidente'], ['investigation', 'Investigación'], ['evidence', 'Evidencia'], ['analysis', 'Análisis causal'],
  ['hypothesis', 'Hipótesis'], ['cause', 'Causa'], ['action', 'Acción'], ['ai_suggestion', 'Sugerencia del asistente'],
  ['report', 'Informe'], ['user', 'Usuario'], ['company', 'Empresa'], ['worker', 'Trabajador'], ['integration', 'Integración'], ['session', 'Sesión'],
].map(([value, label]) => ({ value, label }));

export default function Audit() {
  const [entity, setEntity] = useState('');
  const [entityId, setEntityId] = useState('');
  const [limit, setLimit] = useState('100');
  const q = useFetch(() => api.get('/audit', { entity, entity_id: entityId.trim(), limit }), [entity, entityId, limit]);
  const rows = q.data?.data || [];
  return (
    <div>
      <div className="page-head">
        <div>
          <h1>Bitácora de auditoría</h1>
          <p>Registro inmutable de las operaciones relevantes: quién hizo qué, cuándo y desde qué dirección.</p>
        </div>
      </div>
      <div className="filters card" style={{ padding: 12 }}>
        <Field label="Entidad">
          <Select value={entity} onChange={setEntity} placeholder="Todas" options={entities} />
        </Field>
        <Field label="ID de la entidad">
          <input value={entityId} onChange={(e) => setEntityId(e.target.value)} inputMode="numeric" />
        </Field>
        <Field label="Registros">
          <Select value={limit} onChange={setLimit} options={['50', '100', '250', '500'].map((v) => ({ value: v, label: v }))} />
        </Field>
      </div>
      <ErrorBox error={q.error} onRetry={q.reload} />
      {q.loading && !q.data ? <Spinner /> : rows.length === 0 ? <Empty title="Sin registros" /> : (
        <div className="table-wrap">
          <table>
            <thead><tr><th>Fecha</th><th>Usuario</th><th>Acción</th><th>Entidad</th><th>Detalle</th><th>IP</th></tr></thead>
            <tbody>
              {rows.map((r) => (
                <tr key={r.id}>
                  <td className="small">{fmtDateTime(r.created_at)}</td>
                  <td className="small">{r.user_email || 'Sistema'}</td>
                  <td className="small">{r.action}</td>
                  <td className="small">{entities.find((e) => e.value === r.entity)?.label || r.entity} #{r.entity_id}</td>
                  <td className="mono" style={{ maxWidth: 380 }}>{r.details ? JSON.stringify(r.details) : ''}</td>
                  <td className="small">{r.ip}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
