import React, { useEffect, useState } from 'react';
import { api } from '../api';
import { useCatalogs, useFetch } from '../state';
import { Badge, Button, ErrorBox, Field, Modal, Select, Spinner, StatusBadge, fmtDate, fmtDateTime, isoDate, useSubmit } from '../ui';

export function ProgressBar({ value }) {
  return (
    <div className="progress-cell" title={`${value} %`}>
      <div className="small">{value} %</div>
      <div className="meter"><div style={{ width: `${value}%` }} /></div>
    </div>
  );
}

export function ActionStatus({ a }) {
  const { label } = useCatalogs();
  return (
    <div className="row" style={{ gap: 2 }}>
      <StatusBadge code={a.status} label={label('action_status', a.status)} />
      {a.overdue && <Badge tone="danger">Vencida</Badge>}
      {a.effectiveness !== 'pendiente' && <StatusBadge code={a.effectiveness} label={a.effectiveness === 'eficaz' ? 'Eficaz' : 'No eficaz'} />}
    </div>
  );
}

export function ActionForm({ inv, item, causes, onClose, onSaved }) {
  const { options } = useCatalogs();
  const [users, setUsers] = useState([]);
  useEffect(() => {
    api.get('/users/directory').then((r) => setUsers(r.data)).catch(() => {});
  }, []);
  const today = isoDate(new Date().toISOString());
  const [f, setF] = useState({
    cause_id: item?.cause_id ? String(item.cause_id) : '',
    action_type: item?.action_type || 'correctiva',
    description: item?.description || '',
    control_level: item?.control_level || '',
    responsible_name: item?.responsible_name || '',
    responsible_user_id: item?.responsible_user_id ? String(item.responsible_user_id) : '',
    start_date: isoDate(item?.start_date) || today,
    due_date: isoDate(item?.due_date),
    resources: item?.resources || '',
    status: item?.status || 'planificada',
    compliance_evidence: item?.compliance_evidence || '',
    compliance_evidence_id: item?.compliance_evidence_id ?? null,
  });
  const [errors, setErrors] = useState({});
  const s = useSubmit();
  const level = options('control_level').find((c) => c.code === f.control_level);
  const save = async () => {
    const e = {};
    if (f.description.trim().length < 10) e.description = 'Describa la acción (mínimo 10 caracteres)';
    if (!f.control_level) e.control_level = 'Seleccione el nivel de la jerarquía de controles';
    if (!f.responsible_name.trim() && !f.responsible_user_id) e.responsible_name = 'Indique un responsable';
    if (!f.due_date) e.due_date = 'Indique la fecha límite';
    else if (f.start_date && f.due_date < f.start_date) e.due_date = 'La fecha límite no puede ser anterior al inicio';
    if (f.action_type === 'correctiva' && !f.cause_id) e.cause_id = 'Una acción correctiva debe atender una causa identificada';
    setErrors(e);
    if (Object.keys(e).length) return;
    const body = {
      ...f,
      cause_id: f.cause_id ? Number(f.cause_id) : null,
      responsible_user_id: f.responsible_user_id ? Number(f.responsible_user_id) : null,
      responsible_name: f.responsible_name || users.find((u) => String(u.id) === f.responsible_user_id)?.full_name || '',
    };
    try {
      await s.run(() => (item ? api.put(`/actions/${item.id}`, body) : api.post(`/investigations/${inv.id}/actions`, body)));
      onSaved();
    } catch {
      /* mostrado */
    }
  };
  const err = (k) => errors[k] || s.fieldError(k);
  return (
    <Modal
      title={item ? 'Editar acción' : 'Nueva acción'}
      size="lg"
      onClose={onClose}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>Cancelar</Button>
          <Button loading={s.busy} onClick={save}>Guardar</Button>
        </>
      }
    >
      <ErrorBox error={s.error} />
      <div className="form-grid">
        <Field label="Tipo" required>
          <Select value={f.action_type} onChange={(v) => setF({ ...f, action_type: v })} options={[{ code: 'correctiva', label: 'Correctiva (atiende una causa)' }, { code: 'preventiva', label: 'Preventiva' }]} />
        </Field>
        <Field label="Causa que atiende" required={f.action_type === 'correctiva'} error={err('cause_id')}>
          <Select value={f.cause_id} onChange={(v) => setF({ ...f, cause_id: v })} placeholder="Ninguna" options={causes.filter((c) => c.verification !== 'descartada').map((c) => ({ value: c.id, label: `${c.description}${c.verification === 'hipotesis' ? ' (hipótesis)' : ''}` }))} />
        </Field>
        <Field label="Descripción de la acción" required wide error={err('description')}>
          <textarea rows={3} value={f.description} onChange={(e) => setF({ ...f, description: e.target.value })} />
        </Field>
        <Field label="Jerarquía de controles" required error={err('control_level')} hint={level?.hint || 'Priorice eliminación, sustitución e ingeniería sobre controles administrativos y EPP.'}>
          <Select value={f.control_level} onChange={(v) => setF({ ...f, control_level: v })} placeholder="Seleccione…" options={options('control_level')} />
        </Field>
        {item ? (
          <Field label="Estado" error={err('status')} hint="El avance se registra con «Seguimiento». Aquí solo puede cancelar o reactivar la acción.">
            <Select
              value={f.status}
              onChange={(v) => setF({ ...f, status: v })}
              options={
                item.status === 'cancelada'
                  ? [{ code: 'cancelada', label: 'Cancelada' }, { code: 'planificada', label: 'Reactivar (planificada)' }]
                  : [{ code: item.status, label: options('action_status').find((x) => x.code === item.status)?.label || item.status }, { code: 'cancelada', label: 'Cancelar acción' }]
              }
            />
          </Field>
        ) : (
          <Field label="Estado inicial"><input value="Planificada" disabled /></Field>
        )}
        <Field label="Responsable (usuario del sistema)">
          <Select value={f.responsible_user_id} onChange={(v) => setF({ ...f, responsible_user_id: v })} placeholder="Ninguno" options={users.map((u) => ({ value: u.id, label: u.full_name }))} />
        </Field>
        <Field label="Responsable (nombre / cargo)" error={err('responsible_name')}>
          <input value={f.responsible_name} onChange={(e) => setF({ ...f, responsible_name: e.target.value })} />
        </Field>
        <Field label="Fecha de inicio" error={err('start_date')}>
          <input type="date" value={f.start_date} onChange={(e) => setF({ ...f, start_date: e.target.value })} />
        </Field>
        <Field label="Fecha límite" required error={err('due_date')}>
          <input type="date" value={f.due_date} min={f.start_date || undefined} onChange={(e) => setF({ ...f, due_date: e.target.value })} />
        </Field>
        <Field label="Recursos necesarios" wide>
          <textarea rows={2} value={f.resources} onChange={(e) => setF({ ...f, resources: e.target.value })} />
        </Field>
      </div>
    </Modal>
  );
}

export function FollowupModal({ action, canFollow, onClose, onSaved }) {
  const { options } = useCatalogs();
  const hist = useFetch(() => api.get(`/actions/${action.id}/followups`), [action.id]);
  const [f, setF] = useState({ note: '', progress_pct: action.progress, status: action.status === 'planificada' ? 'en_progreso' : action.status, compliance_evidence: action.compliance_evidence || '' });
  const s = useSubmit();
  const finishing = f.status === 'implementada';
  const save = async () => {
    try {
      await s.run(() => api.post(`/actions/${action.id}/followups`, { ...f, progress_pct: Number(f.progress_pct) }));
      onSaved();
    } catch {
      /* mostrado */
    }
  };
  const closedState = ['verificada', 'cancelada'].includes(action.status);
  return (
    <Modal
      title="Seguimiento de la acción"
      size="lg"
      onClose={onClose}
      footer={
        canFollow && !closedState ? (
          <>
            <Button variant="ghost" onClick={onClose}>Cerrar</Button>
            <Button loading={s.busy} disabled={!f.note.trim() || (finishing && (Number(f.progress_pct) !== 100 || !f.compliance_evidence.trim()))} onClick={save}>Registrar avance</Button>
          </>
        ) : (
          <Button variant="ghost" onClick={onClose}>Cerrar</Button>
        )
      }
    >
      <div className="small">
        <strong>{action.description}</strong>
        <div className="muted">Responsable: {action.responsible_name || '—'} · Vence {fmtDate(action.due_date)}</div>
      </div>
      <ErrorBox error={s.error} />
      {canFollow && !closedState && (
        <div className="form-grid">
          <Field label="Avance (%)" error={s.fieldError('progress_pct')}>
            <input type="range" min={0} max={100} step={5} value={f.progress_pct} onChange={(e) => setF({ ...f, progress_pct: e.target.value })} />
            <span className="small">{f.progress_pct} %</span>
          </Field>
          <Field label="Nuevo estado" error={s.fieldError('status')}>
            <Select value={f.status} onChange={(v) => setF({ ...f, status: v, ...(v === 'implementada' ? { progress_pct: 100 } : {}) })} options={options('action_status').filter((x) => ['en_progreso', 'implementada'].includes(x.code))} />
          </Field>
          <Field label="Nota de avance" required wide error={s.fieldError('note')}>
            <textarea rows={2} value={f.note} onChange={(e) => setF({ ...f, note: e.target.value })} />
          </Field>
          {finishing && (
            <Field label="Evidencia de cumplimiento" required wide error={s.fieldError('compliance_evidence')} hint="Describa el registro que demuestra la implementación (acta, fotografía, orden de trabajo…).">
              <textarea rows={2} value={f.compliance_evidence} onChange={(e) => setF({ ...f, compliance_evidence: e.target.value })} />
            </Field>
          )}
        </div>
      )}
      <h3 style={{ marginTop: 8 }}>Historial</h3>
      {hist.loading && !hist.data ? <Spinner /> : !hist.data?.data.length ? <div className="muted small">Sin registros de avance.</div> : (
        <div className="table-wrap">
          <table>
            <thead><tr><th>Fecha</th><th>Avance</th><th>Estado</th><th>Nota</th><th>Registrado por</th></tr></thead>
            <tbody>
              {hist.data.data.map((h) => (
                <tr key={h.id}>
                  <td className="small">{fmtDateTime(h.created_at)}</td>
                  <td className="num">{h.progress_pct} %</td>
                  <td className="small">{options('action_status').find((x) => x.code === h.status_after)?.label || h.status_after}</td>
                  <td className="small">{h.note}</td>
                  <td className="small">{h.created_by}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Modal>
  );
}

export function VerifyModal({ action, onClose, onSaved }) {
  const { options } = useCatalogs();
  const [f, setF] = useState({ effectiveness: '', notes: '' });
  const s = useSubmit();
  const save = async () => {
    try {
      await s.run(() => api.post(`/actions/${action.id}/verify`, f));
      onSaved();
    } catch {
      /* mostrado */
    }
  };
  return (
    <Modal
      title="Verificar eficacia"
      onClose={onClose}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>Cancelar</Button>
          <Button loading={s.busy} disabled={!f.effectiveness || !f.notes.trim()} onClick={save}>Registrar verificación</Button>
        </>
      }
    >
      <ErrorBox error={s.error} />
      <div className="small"><strong>{action.description}</strong></div>
      <div className="small muted">Evidencia de cumplimiento: {action.compliance_evidence || '—'}</div>
      <Field label="Resultado" required error={s.fieldError('effectiveness')} hint="Si no es eficaz, la acción vuelve a «En progreso» para replantearla.">
        <Select value={f.effectiveness} onChange={(v) => setF({ ...f, effectiveness: v })} placeholder="Seleccione…" options={options('effectiveness').filter((x) => x.code !== 'pendiente')} />
      </Field>
      <Field label="Sustento de la verificación" required error={s.fieldError('notes')}>
        <textarea rows={3} value={f.notes} onChange={(e) => setF({ ...f, notes: e.target.value })} />
      </Field>
    </Modal>
  );
}
