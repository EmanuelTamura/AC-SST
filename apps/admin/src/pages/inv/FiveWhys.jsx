import React, { useState } from 'react';
import { CornerDownRight, Pencil, Plus, Target, Trash2 } from 'lucide-react';
import { api } from '../../api';
import { useToast } from '../../state';
import { Badge, Button, ErrorBox, EvidencePicker, EvidenceRefs, Field, Modal, Select, StatusBadge, useConfirm, useSubmit } from '../../ui';

const verif = [
  { code: 'hecho_comprobado', label: 'Hecho comprobado' },
  { code: 'hipotesis', label: 'Hipótesis (por verificar)' },
  { code: 'descartado', label: 'Descartado' },
];
const verifLabel = Object.fromEntries(verif.map((v) => [v.code, v.label]));

function WhyForm({ step, parent, evidence, onClose, onSubmit }) {
  const [f, setF] = useState({
    parent_id: step ? step.parent_id : parent?.id ?? null,
    question: step?.question || '¿Por qué ',
    answer: step?.answer || '',
    verification: step?.verification || 'hipotesis',
    is_root_cause: step?.is_root_cause || false,
    intervention_opportunity: step?.intervention_opportunity || '',
    position: step?.position || 0,
    evidence_ids: step?.evidence_ids || [],
  });
  const s = useSubmit();
  const save = async () => {
    try {
      await s.run(() => onSubmit(f));
    } catch {
      /* mostrado */
    }
  };
  return (
    <Modal
      title={step ? 'Editar «¿por qué?»' : parent ? 'Nuevo «¿por qué?» encadenado' : 'Primer «¿por qué?»'}
      onClose={onClose}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>Cancelar</Button>
          <Button loading={s.busy} disabled={!f.question.trim()} onClick={save}>Guardar</Button>
        </>
      }
    >
      <ErrorBox error={s.error} />
      {parent && (
        <div className="alert alert-info">
          <div>
            <strong>Respuesta anterior:</strong> {parent.answer || '(sin respuesta)'}
          </div>
        </div>
      )}
      <Field label="Pregunta" required error={s.fieldError('question')}>
        <input value={f.question} onChange={(e) => setF({ ...f, question: e.target.value })} />
      </Field>
      <Field label="Respuesta" error={s.fieldError('answer')} hint="Describa hechos y condiciones; evite respuestas que solo atribuyan la culpa al trabajador.">
        <textarea rows={3} value={f.answer} onChange={(e) => setF({ ...f, answer: e.target.value })} />
      </Field>
      <div className="form-grid">
        <Field label="Verificación" error={s.fieldError('verification')}>
          <Select value={f.verification} onChange={(v) => setF({ ...f, verification: v })} options={verif} />
        </Field>
        <Field label="Causa subyacente">
          <label className="check" style={{ marginTop: 8 }}>
            <input type="checkbox" checked={f.is_root_cause} onChange={(e) => setF({ ...f, is_root_cause: e.target.checked })} />
            <span>Esta respuesta es una causa subyacente</span>
          </label>
        </Field>
      </div>
      {f.is_root_cause && (
        <Field label="Oportunidad de intervención" error={s.fieldError('intervention_opportunity')}>
          <textarea rows={2} value={f.intervention_opportunity} onChange={(e) => setF({ ...f, intervention_opportunity: e.target.value })} />
        </Field>
      )}
      <Field label="Evidencias" error={s.fieldError('evidence_ids')}>
        <EvidencePicker evidence={evidence} value={f.evidence_ids} onChange={(v) => setF({ ...f, evidence_ids: v })} />
      </Field>
    </Modal>
  );
}

// Cinco Porqués con ramificaciones: cada respuesta puede originar uno o más «¿por qué?».
export default function FiveWhys({ full, setFull, writable, evidence }) {
  const toast = useToast();
  const confirm = useConfirm();
  const [form, setForm] = useState(null);
  const whys = full.whys;
  const children = (pid) => whys.filter((w) => (w.parent_id ?? null) === pid).sort((a, b) => a.position - b.position || a.id - b.id);

  const submit = async (f) => {
    const r = form.step ? await api.put(`/whys/${form.step.id}`, f) : await api.post(`/analyses/${full.id}/whys`, f);
    setFull(r.data);
    setForm(null);
    toast.ok('Guardado');
  };
  const del = async (w) => {
    const sub = whys.filter((x) => x.parent_id === w.id).length;
    const ok = await confirm({
      title: 'Eliminar «¿por qué?»',
      message: sub ? `Se eliminará esta pregunta y las ${sub} ramas que dependen de ella.` : 'Se eliminará esta pregunta.',
      confirmLabel: 'Eliminar',
      danger: true,
    });
    if (!ok) return;
    try {
      const r = await api.del(`/whys/${w.id}`);
      setFull(r.data);
      toast.ok('Eliminado');
    } catch (e) {
      toast.error(e.message);
    }
  };

  const render = (pid) =>
    children(pid).map((w) => (
      <div key={w.id} className="why">
        <div className={`why-card ${w.is_root_cause ? 'root' : ''}`}>
          <div className="row-between">
            <span className="small muted">Nivel {w.depth}</span>
            <div className="row">
              {w.is_root_cause && <Badge tone="info"><Target size={12} /> Causa subyacente</Badge>}
              <StatusBadge code={w.verification} label={verifLabel[w.verification]} />
            </div>
          </div>
          <strong>{w.question}</strong>
          <div>{w.answer || <span className="muted">Sin respuesta</span>}</div>
          {w.intervention_opportunity && (
            <div className="small">
              <strong>Oportunidad de intervención:</strong> {w.intervention_opportunity}
            </div>
          )}
          <div className="row-between">
            <EvidenceRefs ids={w.evidence_ids} />
            {writable && (
              <div className="row">
                <Button variant="secondary" className="btn-sm" icon={CornerDownRight} disabled={!w.answer} title={!w.answer ? 'Responda primero esta pregunta' : undefined} onClick={() => setForm({ parent: w })}>
                  ¿Por qué?
                </Button>
                <button className="icon-btn" aria-label="Editar" title="Editar" onClick={() => setForm({ step: w })}><Pencil size={15} /></button>
                <button className="icon-btn" aria-label="Eliminar" title="Eliminar" onClick={() => del(w)}><Trash2 size={15} /></button>
              </div>
            )}
          </div>
        </div>
        {render(w.id)}
      </div>
    ));

  return (
    <div className="stack">
      <div className="row-between">
        <div>
          <strong>Problema inicial:</strong> {full.problem_statement}
        </div>
        {writable && <Button icon={Plus} onClick={() => setForm({})}>{whys.length ? 'Nueva rama desde el problema' : 'Primer «¿por qué?»'}</Button>}
      </div>
      <p className="muted small">
        Continúe preguntando «¿por qué?» hasta llegar a causas sobre las que la organización pueda intervenir; el número de niveles no se limita a cinco.
        Cada respuesta puede ramificarse cuando existe más de una explicación.
      </p>
      {whys.length === 0 ? <div className="empty">Aún no se registran preguntas.</div> : render(null)}
      {form && <WhyForm step={form.step} parent={form.parent} evidence={evidence} onClose={() => setForm(null)} onSubmit={submit} />}
    </div>
  );
}
