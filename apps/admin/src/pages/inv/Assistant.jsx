import React, { useState } from 'react';
import { Bot, Check, FlaskConical, Lightbulb, Pencil, ShieldCheck, X } from 'lucide-react';
import { api } from '../../api';
import { useAuth, useCatalogs, useFetch, useToast } from '../../state';
import { Badge, Button, Empty, ErrorBox, EvidenceRefs, Field, Modal, Select, Spinner, StatusBadge, fmtDateTime, useSubmit } from '../../ui';

const typeInfo = {
  hecho: { label: 'Hecho (según registros)', tone: 'ok' },
  inferencia: { label: 'Inferencia', tone: 'info' },
  hipotesis: { label: 'Hipótesis — no confirmada', tone: 'warn' },
  pregunta: { label: 'Pregunta para la investigación', tone: 'neutral' },
  recomendacion: { label: 'Recomendación', tone: 'accent' },
};
const kindLabel = {
  analisis_descripcion: 'Análisis de la descripción',
  pregunta: 'Pregunta sugerida',
  informacion_faltante: 'Información faltante',
  clasificacion_evidencia: 'Clasificación de evidencia',
  causa_inmediata: 'Posible causa inmediata',
  causa_basica: 'Posible causa básica',
  deficiencia_organizacional: 'Posible deficiencia organizacional',
  relacion_evidencia_hipotesis: 'Relación evidencia–hipótesis',
  medida: 'Medida sugerida',
  coherencia: 'Coherencia del análisis',
};
const promotable = ['causa_inmediata', 'causa_basica', 'deficiencia_organizacional', 'relacion_evidencia_hipotesis'];

function ReviewModal({ sug, status, onClose, onSaved }) {
  const [content, setContent] = useState(sug.modified_content || sug.content);
  const [notes, setNotes] = useState(sug.reviewer_notes || '');
  const s = useSubmit();
  const titles = {
    modificada: 'Modificar sugerencia',
    rechazada: 'Rechazar sugerencia',
    confirmada: 'Confirmar mediante la investigación',
  };
  const needNotes = status === 'rechazada' || status === 'confirmada';
  const save = async () => {
    try {
      const r = await s.run(() =>
        api.patch(`/ai/suggestions/${sug.id}`, { status, modified_content: status === 'modificada' ? content : sug.modified_content, reviewer_notes: notes })
      );
      onSaved(r.data);
    } catch {
      /* mostrado */
    }
  };
  return (
    <Modal
      title={titles[status]}
      onClose={onClose}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>Cancelar</Button>
          <Button loading={s.busy} disabled={(needNotes && !notes.trim()) || (status === 'modificada' && !content.trim())} onClick={save}>Guardar</Button>
        </>
      }
    >
      <ErrorBox error={s.error} />
      <div className="muted small">Original: {sug.content}</div>
      {status === 'confirmada' && (
        <div className="alert alert-warn">
          <div>Confirme solo si la investigación (evidencias, verificación en campo, registros) demostró el contenido. La sugerencia por sí sola no es prueba.</div>
        </div>
      )}
      {status === 'modificada' && (
        <Field label="Texto corregido por el investigador" required error={s.fieldError('modified_content')}>
          <textarea rows={4} value={content} onChange={(e) => setContent(e.target.value)} />
        </Field>
      )}
      <Field
        label={status === 'confirmada' ? '¿Cómo se confirmó?' : status === 'rechazada' ? 'Motivo del rechazo' : 'Notas del revisor'}
        required={needNotes}
        error={s.fieldError('reviewer_notes')}
      >
        <textarea rows={3} value={notes} onChange={(e) => setNotes(e.target.value)} />
      </Field>
    </Modal>
  );
}

export default function Assistant({ inv, closed, reloadInv }) {
  const { can } = useAuth();
  const { options } = useCatalogs();
  const toast = useToast();
  const status = useFetch(() => api.get('/ai/status'), []);
  const list = useFetch(() => api.get(`/investigations/${inv.id}/ai`), [inv.id]);
  const [running, setRunning] = useState(null);
  const [runErr, setRunErr] = useState(null);
  const [filter, setFilter] = useState('');
  const [review, setReview] = useState(null);
  const usable = can('ai:use') && !closed;
  const st = status.data;
  const demo = st?.mode === 'demostrativo';

  const run = async (task) => {
    setRunning(task);
    setRunErr(null);
    try {
      const r = await api.post(`/investigations/${inv.id}/ai/run`, { task });
      toast.ok(`${r.count} sugerencia(s) generadas${r.mode === 'demostrativo' ? ' en modo demostrativo' : ''}`);
      list.reload();
      reloadInv();
    } catch (e) {
      setRunErr(e);
    } finally {
      setRunning(null);
    }
  };
  const quick = async (sug, newStatus) => {
    try {
      await api.patch(`/ai/suggestions/${sug.id}`, { status: newStatus, modified_content: sug.modified_content, reviewer_notes: sug.reviewer_notes });
      toast.ok('Revisión registrada');
      list.reload();
      reloadInv();
    } catch (e) {
      toast.error(e.message);
    }
  };
  const promote = async (sug) => {
    try {
      const r = await api.post(`/ai/suggestions/${sug.id}/promote`);
      toast.ok(`Se creó la hipótesis #${r.hypothesis_id} (pendiente de verificación)`);
      reloadInv();
    } catch (e) {
      toast.error(e.message);
    }
  };

  const sugs = (list.data?.data || []).filter((s) => !filter || s.status === filter);
  const runs = list.data?.runs || [];

  return (
    <div className="stack">
      {st && (
        <div className={`alert ${demo ? 'alert-warn' : 'alert-info'}`}>
          {demo ? <FlaskConical size={18} /> : <Bot size={18} />}
          <div>
            <strong>{demo ? 'MODO DEMOSTRATIVO — sin IA' : `Asistente de IA (${st.provider}${st.model ? ` · ${st.model}` : ''})`}</strong>
            <div>{st.notice || 'Las sugerencias son apoyo para el investigador: deben revisarse y no sustituyen la investigación.'}</div>
          </div>
        </div>
      )}
      <div className="card">
        <h2>Solicitar apoyo</h2>
        <p className="muted small" style={{ marginBottom: 10 }}>
          El asistente trabaja solo con la información registrada (sin datos personales del trabajador). Distingue hechos, inferencias e hipótesis,
          cita su sustento y advierte cuando la información es insuficiente. Ninguna sugerencia se incorpora al análisis sin revisión humana.
        </p>
        <ErrorBox error={runErr} />
        {usable ? (
          <div className="row">
            {(st?.tasks || []).map((t) => (
              <Button key={t.code} variant="secondary" icon={Lightbulb} loading={running === t.code} disabled={Boolean(running)} onClick={() => run(t.code)}>
                {t.label}
              </Button>
            ))}
          </div>
        ) : (
          <div className="muted small">{closed ? 'La investigación está cerrada.' : 'Su rol puede consultar las sugerencias, pero no solicitar nuevas ni revisarlas.'}</div>
        )}
      </div>

      <div className="card">
        <div className="row-between">
          <h2>Sugerencias</h2>
          <Field label="Estado">
            <Select value={filter} onChange={setFilter} placeholder="Todas" options={options('suggestion_status')} />
          </Field>
        </div>
        <ErrorBox error={list.error} />
        {list.loading && !list.data ? (
          <Spinner />
        ) : sugs.length === 0 ? (
          <Empty title="Sin sugerencias">Solicite apoyo con alguna de las tareas disponibles.</Empty>
        ) : (
          sugs.map((s) => {
            const ti = typeInfo[s.statement_type] || { label: s.statement_type, tone: 'neutral' };
            return (
              <div key={s.id} className="sug">
                <div className="row-between">
                  <div className="row">
                    <Badge tone={ti.tone}>{ti.label}</Badge>
                    <span className="sug-type muted">{kindLabel[s.kind] || s.kind}</span>
                  </div>
                  <div className="row">
                    <Badge tone={s.run_mode === 'demostrativo' ? 'warn' : 'neutral'}>{s.run_mode === 'demostrativo' ? 'Demostrativo (no IA)' : `IA · ${s.run_provider}`}</Badge>
                    <StatusBadge code={s.status} label={options('suggestion_status').find((x) => x.code === s.status)?.label} />
                  </div>
                </div>
                <div style={s.status === 'modificada' ? { textDecoration: 'line-through', color: 'var(--muted)' } : undefined}>{s.content}</div>
                {s.status === 'modificada' && <div><strong>Versión del investigador:</strong> {s.modified_content}</div>}
                {s.insufficient_info && (
                  <div className="finding finding-warning">Información insuficiente: la sugerencia requiere datos adicionales.</div>
                )}
                <div className="small muted">
                  <strong>Fundamento:</strong> {s.rationale}
                </div>
                <div className="small muted">
                  <strong>Sustento:</strong> {s.supported_by || '—'} · <EvidenceRefs ids={s.evidence_ids} />
                </div>
                {s.reviewer_notes && <div className="small"><strong>Notas del revisor:</strong> {s.reviewer_notes} {s.reviewed_by && `(${s.reviewed_by}, ${fmtDateTime(s.reviewed_at)})`}</div>}
                {usable && (
                  <div className="row">
                    {s.status !== 'aceptada' && <Button variant="ghost" className="btn-sm" icon={Check} onClick={() => quick(s, 'aceptada')}>Aceptar</Button>}
                    <Button variant="ghost" className="btn-sm" icon={Pencil} onClick={() => setReview({ sug: s, status: 'modificada' })}>Modificar</Button>
                    {s.status !== 'rechazada' && <Button variant="ghost" className="btn-sm" icon={X} onClick={() => setReview({ sug: s, status: 'rechazada' })}>Rechazar</Button>}
                    {s.status !== 'confirmada' && <Button variant="ghost" className="btn-sm" icon={ShieldCheck} onClick={() => setReview({ sug: s, status: 'confirmada' })}>Confirmar</Button>}
                    {promotable.includes(s.kind) && ['aceptada', 'modificada'].includes(s.status) && (
                      <Button variant="secondary" className="btn-sm" onClick={() => promote(s)}>Registrar como hipótesis</Button>
                    )}
                  </div>
                )}
              </div>
            );
          })
        )}
      </div>

      {runs.length > 0 && (
        <div className="card">
          <h3>Historial de ejecuciones</h3>
          <div className="table-wrap">
            <table>
              <thead>
                <tr><th>Fecha</th><th>Tarea</th><th>Modo</th><th>Solicitado por</th><th>Resumen / error</th></tr>
              </thead>
              <tbody>
                {runs.map((r) => (
                  <tr key={r.id}>
                    <td className="small">{fmtDateTime(r.created_at)}</td>
                    <td className="small">{st?.tasks?.find((t) => t.code === r.task)?.label || r.task}</td>
                    <td><Badge tone={r.mode === 'demostrativo' ? 'warn' : 'info'}>{r.mode === 'demostrativo' ? 'Demostrativo' : `IA${r.model ? ' · ' + r.model : ''}`}</Badge></td>
                    <td className="small">{r.created_by || 'Sistema (precarga)'}</td>
                    <td className="small">{r.error ? <span style={{ color: 'var(--danger)' }}>{r.error}</span> : r.summary}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
      {review && (
        <ReviewModal
          sug={review.sug}
          status={review.status}
          onClose={() => setReview(null)}
          onSaved={() => {
            setReview(null);
            toast.ok('Revisión registrada');
            list.reload();
            reloadInv();
          }}
        />
      )}
    </div>
  );
}
