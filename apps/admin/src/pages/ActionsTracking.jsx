import React, { useState } from 'react';
import { Link } from 'react-router-dom';
import { ClipboardCheck, ListChecks } from 'lucide-react';
import { api } from '../api';
import { useAuth, useCatalogs, useDataset, useFetch, useToast } from '../state';
import { Empty, ErrorBox, Field, Select, Spinner, fmtDate } from '../ui';
import { ActionStatus, FollowupModal, ProgressBar, VerifyModal } from './actionParts';

// Seguimiento consolidado de acciones de todas las investigaciones accesibles.
export default function ActionsTracking() {
  const { can } = useAuth();
  const { dataset } = useDataset();
  const { label, options } = useCatalogs();
  const toast = useToast();
  const [status, setStatus] = useState('');
  const [overdue, setOverdue] = useState(false);
  const [q, setQ] = useState('');
  const list = useFetch(() => api.get('/actions', { dataset, status, overdue: overdue ? 'true' : '' }), [dataset, status, overdue]);
  const [follow, setFollow] = useState(null);
  const [verify, setVerify] = useState(null);
  const term = q.trim().toLowerCase();
  const rows = (list.data?.data || []).filter(
    (a) => !term || a.description.toLowerCase().includes(term) || a.accident_code.toLowerCase().includes(term) || (a.responsible_name || '').toLowerCase().includes(term)
  );
  return (
    <div>
      <div className="page-head">
        <div>
          <h1>Plan de acción</h1>
          <p>Seguimiento de las acciones correctivas y preventivas de todas las investigaciones a las que tiene acceso.</p>
        </div>
      </div>
      <div className="filters card" style={{ padding: 12 }}>
        <Field label="Buscar">
          <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="Acción, código, responsable…" />
        </Field>
        <Field label="Estado">
          <Select value={status} onChange={setStatus} placeholder="Todos" options={options('action_status')} />
        </Field>
        <label className="check" style={{ marginBottom: 10 }}>
          <input type="checkbox" checked={overdue} onChange={(e) => setOverdue(e.target.checked)} />
          <span>Solo vencidas</span>
        </label>
      </div>
      <ErrorBox error={list.error} onRetry={list.reload} />
      {list.loading && !list.data ? <Spinner /> : rows.length === 0 ? <Empty title="No hay acciones para mostrar" /> : (
        <div className="table-wrap" style={{ opacity: list.loading ? 0.6 : 1 }}>
          <table>
            <thead>
              <tr><th>Accidente</th><th>Acción</th><th>Control</th><th>Responsable</th><th>Vence</th><th>Avance</th><th>Estado</th><th></th></tr>
            </thead>
            <tbody>
              {rows.map((a) => (
                <tr key={a.id}>
                  <td><Link to={`/investigaciones/${a.investigation_id}?tab=acciones`}>{a.accident_code}</Link></td>
                  <td style={{ maxWidth: 340 }}>{a.description}</td>
                  <td className="small">{label('control_level', a.control_level)}</td>
                  <td className="small">{a.responsible_name || '—'}</td>
                  <td className="small">{fmtDate(a.due_date)}</td>
                  <td><ProgressBar value={a.progress} /></td>
                  <td><ActionStatus a={a} /></td>
                  <td>
                    <div className="row" style={{ flexWrap: 'nowrap' }}>
                      <button className="icon-btn" title="Seguimiento" aria-label="Seguimiento" onClick={() => setFollow(a)}><ListChecks size={16} /></button>
                      {can('actions:verify') && a.status === 'implementada' && (
                        <button className="icon-btn" title="Verificar eficacia" aria-label="Verificar eficacia" onClick={() => setVerify(a)}><ClipboardCheck size={16} /></button>
                      )}
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {follow && (
        <FollowupModal action={follow} canFollow={can('actions:followup')} onClose={() => setFollow(null)} onSaved={() => { setFollow(null); toast.ok('Avance registrado'); list.reload(); }} />
      )}
      {verify && (
        <VerifyModal action={verify} onClose={() => setVerify(null)} onSaved={() => { setVerify(null); toast.ok('Verificación registrada'); list.reload(); }} />
      )}
    </div>
  );
}
