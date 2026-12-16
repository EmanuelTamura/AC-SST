import React, { useState } from 'react';
import { Pencil, Plus, Trash2 } from 'lucide-react';
import { api } from '../../api';
import { useAuth, useCatalogs, useFetch, useToast } from '../../state';
import { Badge, Button, Empty, ErrorBox, EvidencePicker, EvidenceRefs, Field, Modal, Select, Spinner, StatusBadge, useConfirm, useSubmit } from '../../ui';

const hypStatus = [
  { code: 'pendiente_verificacion', label: 'Pendiente de verificación' },
  { code: 'confirmada', label: 'Confirmada con evidencia' },
  { code: 'descartada', label: 'Descartada' },
];
const causeVerif = [
  { code: 'hipotesis', label: 'Hipótesis (por verificar)' },
  { code: 'confirmada', label: 'Confirmada' },
  { code: 'descartada', label: 'Descartada' },
];
const causeVerifLabel = Object.fromEntries(causeVerif.map((x) => [x.code, x.label]));
const hypLabel = Object.fromEntries(hypStatus.map((x) => [x.code, x.label]));
const sourceLabel = { investigador: 'Investigador', asistente_ia: 'Asistente (revisada por persona)' };

function HypothesisForm({ inv, item, evidence, onClose, onSaved }) {
  const toast = useToast();
  const [f, setF] = useState({
    statement: item?.statement || '',
    status: item?.status || 'pendiente_verificacion',
    verification_notes: item?.verification_notes || '',
    evidence_ids: item?.evidence_ids || [],
  });
  const [errors, setErrors] = useState({});
  const s = useSubmit();
  const save = async () => {
    const e = {};
    if (f.statement.trim().length < 10) e.statement = 'Redacte la hipótesis (mínimo 10 caracteres)';
    if (f.status === 'confirmada' && !f.evidence_ids.length) e.evidence_ids = 'Para confirmar una hipótesis vincule al menos una evidencia';
    if (f.status !== 'pendiente_verificacion' && !f.verification_notes.trim()) e.verification_notes = 'Explique cómo se verificó o por qué se descarta';
    setErrors(e);
    if (Object.keys(e).length) return;
    try {
      await s.run(() => (item ? api.put(`/hypotheses/${item.id}`, f) : api.post(`/investigations/${inv.id}/hypotheses`, f)));
      toast.ok('Hipótesis guardada');
      onSaved();
    } catch {
      /* mostrado */
    }
  };
  return (
    <Modal
      title={item ? 'Editar hipótesis' : 'Nueva hipótesis'}
      onClose={onClose}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>Cancelar</Button>
          <Button loading={s.busy} onClick={save}>Guardar</Button>
        </>
      }
    >
      <ErrorBox error={s.error} />
      <div className="alert alert-info"><div>Una hipótesis es una explicación posible que aún debe comprobarse. Solo las hipótesis confirmadas con evidencia pueden sustentar conclusiones.</div></div>
      <Field label="Enunciado" required error={errors.statement || s.fieldError('statement')}>
        <textarea rows={3} value={f.statement} onChange={(e) => setF({ ...f, statement: e.target.value })} />
      </Field>
      <Field label="Estado de verificación" error={s.fieldError('status')}>
        <Select value={f.status} onChange={(v) => setF({ ...f, status: v })} options={hypStatus} />
      </Field>
      <Field label="Notas de verificación" required={f.status !== 'pendiente_verificacion'} error={errors.verification_notes || s.fieldError('verification_notes')}>
        <textarea rows={2} value={f.verification_notes} onChange={(e) => setF({ ...f, verification_notes: e.target.value })} />
      </Field>
      <Field label="Evidencias que la sustentan" error={errors.evidence_ids || s.fieldError('evidence_ids')}>
        <EvidencePicker evidence={evidence} value={f.evidence_ids} onChange={(v) => setF({ ...f, evidence_ids: v })} />
      </Field>
    </Modal>
  );
}

function CauseForm({ inv, item, analyses, onClose, onSaved }) {
  const { options } = useCatalogs();
  const toast = useToast();
  const [f, setF] = useState({
    cause_level: item?.cause_level || '',
    description: item?.description || '',
    verification: item?.verification || 'hipotesis',
    analysis_id: item?.analysis_id ? String(item.analysis_id) : '',
  });
  const [errors, setErrors] = useState({});
  const s = useSubmit();
  const save = async () => {
    const e = {};
    if (!f.cause_level) e.cause_level = 'Seleccione el nivel de la causa';
    if (f.description.trim().length < 5) e.description = 'Describa la causa';
    setErrors(e);
    if (Object.keys(e).length) return;
    const body = { ...f, analysis_id: f.analysis_id ? Number(f.analysis_id) : null };
    try {
      await s.run(() => (item ? api.put(`/causes/${item.id}`, body) : api.post(`/investigations/${inv.id}/causes`, body)));
      toast.ok('Causa guardada');
      onSaved();
    } catch {
      /* mostrado */
    }
  };
  return (
    <Modal
      title={item ? 'Editar causa' : 'Registrar causa identificada'}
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
        <Field label="Nivel" required error={errors.cause_level || s.fieldError('cause_level')}>
          <Select value={f.cause_level} onChange={(v) => setF({ ...f, cause_level: v })} placeholder="Seleccione…" options={options('cause_level')} />
        </Field>
        <Field label="Verificación" error={s.fieldError('verification')} hint="Marque «confirmada» solo si la causa está demostrada por el análisis y las evidencias.">
          <Select value={f.verification} onChange={(v) => setF({ ...f, verification: v })} options={causeVerif} />
        </Field>
        <Field label="Descripción" required wide error={errors.description || s.fieldError('description')}>
          <textarea rows={2} value={f.description} onChange={(e) => setF({ ...f, description: e.target.value })} />
        </Field>
        <Field label="Análisis de origen" wide>
          <Select value={f.analysis_id} onChange={(v) => setF({ ...f, analysis_id: v })} placeholder="No vinculado" options={analyses.map((a) => ({ value: a.id, label: `${a.methodology_name}: ${a.title}` }))} />
        </Field>
      </div>
    </Modal>
  );
}

export default function Findings({ inv, evidence, closed, reloadInv }) {
  const { can } = useAuth();
  const { label } = useCatalogs();
  const toast = useToast();
  const confirm = useConfirm();
  const hyp = useFetch(() => api.get(`/investigations/${inv.id}/hypotheses`), [inv.id]);
  const causes = useFetch(() => api.get(`/investigations/${inv.id}/causes`), [inv.id]);
  const analyses = useFetch(() => api.get(`/investigations/${inv.id}/analyses`), [inv.id]);
  const [hForm, setHForm] = useState(null);
  const [cForm, setCForm] = useState(null);
  const writable = can('analysis:write') && !closed;

  const remove = async (kind, item) => {
    const ok = await confirm({
      title: kind === 'h' ? 'Eliminar hipótesis' : 'Eliminar causa',
      message: `Se eliminará «${item.statement || item.description}».`,
      confirmLabel: 'Eliminar',
      danger: true,
    });
    if (!ok) return;
    try {
      await api.del(kind === 'h' ? `/hypotheses/${item.id}` : `/causes/${item.id}`);
      toast.ok('Eliminado');
      kind === 'h' ? hyp.reload() : causes.reload();
      reloadInv();
    } catch (e) {
      toast.error(e.message);
    }
  };
  const saved = (kind) => {
    kind === 'h' ? (setHForm(null), hyp.reload()) : (setCForm(null), causes.reload());
    reloadInv();
  };

  return (
    <div className="grid-2" style={{ alignItems: 'start' }}>
      <div className="card">
        <div className="row-between">
          <h2>Hipótesis</h2>
          {writable && <Button variant="secondary" icon={Plus} onClick={() => setHForm({})}>Nueva hipótesis</Button>}
        </div>
        <ErrorBox error={hyp.error} />
        {hyp.loading && !hyp.data ? <Spinner /> : !hyp.data?.data.length ? (
          <Empty title="Sin hipótesis registradas" />
        ) : (
          hyp.data.data.map((h) => (
            <div key={h.id} className="list-item">
              <div className="row-between">
                <StatusBadge code={h.status} label={hypLabel[h.status]} />
                <span className="muted small">{sourceLabel[h.source] || h.source}</span>
              </div>
              <div>{h.statement}</div>
              {h.verification_notes && <div className="muted small">{h.verification_notes}</div>}
              <div className="row-between">
                <EvidenceRefs ids={h.evidence_ids} />
                {writable && (
                  <div className="row">
                    <button className="icon-btn" aria-label="Editar" title="Editar o verificar" onClick={() => setHForm({ item: h })}><Pencil size={15} /></button>
                    <button className="icon-btn" aria-label="Eliminar" title="Eliminar" onClick={() => remove('h', h)}><Trash2 size={15} /></button>
                  </div>
                )}
              </div>
            </div>
          ))
        )}
      </div>

      <div className="card">
        <div className="row-between">
          <h2>Causas identificadas</h2>
          {writable && <Button variant="secondary" icon={Plus} onClick={() => setCForm({})}>Registrar causa</Button>}
        </div>
        <p className="muted small" style={{ marginBottom: 8 }}>Solo las causas confirmadas se presentan como conclusiones en el informe final y en los indicadores.</p>
        <ErrorBox error={causes.error} />
        {causes.loading && !causes.data ? <Spinner /> : !causes.data?.data.length ? (
          <Empty title="Sin causas registradas" />
        ) : (
          causes.data.data.map((c) => (
            <div key={c.id} className="list-item">
              <div className="row-between">
                <Badge tone="info">{label('cause_level', c.cause_level)}</Badge>
                <StatusBadge code={c.verification} label={causeVerifLabel[c.verification]} />
              </div>
              <div>{c.description}</div>
              <div className="row-between">
                <span className="muted small">
                  {c.analysis_id ? `Origen: ${analyses.data?.data.find((a) => a.id === c.analysis_id)?.methodology_name || 'análisis #' + c.analysis_id}` : 'Sin análisis vinculado'}
                </span>
                {writable && (
                  <div className="row">
                    <button className="icon-btn" aria-label="Editar" title="Editar" onClick={() => setCForm({ item: c })}><Pencil size={15} /></button>
                    <button className="icon-btn" aria-label="Eliminar" title="Eliminar" onClick={() => remove('c', c)}><Trash2 size={15} /></button>
                  </div>
                )}
              </div>
            </div>
          ))
        )}
      </div>
      {hForm && <HypothesisForm inv={inv} item={hForm.item} evidence={evidence} onClose={() => setHForm(null)} onSaved={() => saved('h')} />}
      {cForm && <CauseForm inv={inv} item={cForm.item} analyses={analyses.data?.data || []} onClose={() => setCForm(null)} onSaved={() => saved('c')} />}
    </div>
  );
}
