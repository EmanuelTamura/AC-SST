import React, { useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { AlertTriangle, ArrowLeft, Info, Plus, Save, Trash2, XCircle } from 'lucide-react';
import { api } from '../../api';
import { useAuth, useCatalogs, useFetch, useToast } from '../../state';
import { Badge, Button, Empty, ErrorBox, EvidencePicker, Field, Modal, Select, Spinner, fmtDateTime, useConfirm, useSubmit } from '../../ui';
import LossBoard from './LossBoard';
import CauseTree from './CauseTree';
import FiveWhys from './FiveWhys';

export const methodologies = [
  {
    code: 'loss_causation',
    label: 'Modelo de Causalidad de Pérdidas',
    help: 'Encadena falta de control → causas básicas → causas inmediatas → accidente → pérdida.',
  },
  {
    code: 'cause_tree',
    label: 'Árbol de Causas',
    help: 'Parte del hecho final y reconstruye, hacia atrás, los antecedentes necesarios (cadena, conjunción, disyunción).',
  },
  {
    code: 'five_whys',
    label: 'Cinco Porqués',
    help: 'Encadena preguntas «¿por qué?» con ramificaciones hasta llegar a causas subyacentes (no se limita a cinco).',
  },
];
const anStatus = [
  { code: 'borrador', label: 'Borrador' },
  { code: 'en_revision', label: 'En revisión' },
  { code: 'validado', label: 'Validado' },
];
const anStatusLabel = Object.fromEntries(anStatus.map((x) => [x.code, x.label]));
const verif = [
  { code: 'hecho_comprobado', label: 'Hecho comprobado' },
  { code: 'hipotesis', label: 'Hipótesis (por verificar)' },
  { code: 'descartado', label: 'Descartado' },
];

export function Findings({ findings }) {
  if (!findings?.length) return null;
  const icon = { error: XCircle, advertencia: AlertTriangle, info: Info };
  const cls = { error: 'finding-error', advertencia: 'finding-warning', info: 'finding-info' };
  return (
    <div className="card">
      <h3>Revisión metodológica automática</h3>
      <div className="stack" style={{ gap: 6 }}>
        {findings.map((f, i) => {
          const I = icon[f.level] || Info;
          return (
            <div key={i} className={`finding ${cls[f.level] || 'finding-info'}`}>
              <I size={16} aria-hidden="true" style={{ flexShrink: 0, marginTop: 2 }} />
              <span>{f.message}</span>
            </div>
          );
        })}
      </div>
    </div>
  );
}

// Formulario de nodo (Causalidad de Pérdidas y Árbol de Causas).
export function NodeForm({ methodology, node, defaults, evidence, onClose, onSubmit, title }) {
  const { options } = useCatalogs();
  const [f, setF] = useState({
    level: node?.level || defaults?.level || '',
    category: node?.category || '',
    description: node?.description || '',
    verification: node?.verification || 'hipotesis',
    is_variation: node?.is_variation || false,
    position: node?.position || 0,
    evidence_ids: node?.evidence_ids || [],
  });
  const s = useSubmit();
  const isLoss = methodology === 'loss_causation';
  const cats = options('loss_category').filter((c) => c.hint === f.level);
  const save = async () => {
    try {
      await s.run(() => onSubmit(f));
    } catch {
      /* mostrado */
    }
  };
  return (
    <Modal
      title={title || (node ? 'Editar elemento' : 'Nuevo elemento')}
      onClose={onClose}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>Cancelar</Button>
          <Button loading={s.busy} disabled={!f.description.trim() || !f.level} onClick={save}>Guardar</Button>
        </>
      }
    >
      <ErrorBox error={s.error} />
      <div className="form-grid">
        {isLoss ? (
          <>
            <Field label="Nivel" required error={s.fieldError('level')}>
              <Select value={f.level} onChange={(v) => setF({ ...f, level: v, category: '' })} placeholder="Seleccione…" options={options('loss_level')} />
            </Field>
            <Field label="Categoría" required={f.level !== 'accidente'} error={s.fieldError('category')}>
              <Select value={f.category} onChange={(v) => setF({ ...f, category: v })} placeholder={f.level ? 'Seleccione…' : 'Elija primero el nivel'} options={cats} disabled={!f.level} />
            </Field>
          </>
        ) : (
          <>
            <Field label="Tipo de hecho" error={s.fieldError('level')}>
              <Select
                value={f.level}
                onChange={(v) => setF({ ...f, level: v })}
                options={[
                  { code: 'antecedente', label: 'Antecedente' },
                  { code: 'hecho_final', label: 'Hecho final (lesión / daño)' },
                ]}
              />
            </Field>
            <Field label="Variación" hint="Hecho que se apartó de lo habitual o previsto.">
              <label className="check" style={{ marginTop: 8 }}>
                <input type="checkbox" checked={f.is_variation} onChange={(e) => setF({ ...f, is_variation: e.target.checked })} />
                <span>Es una variación respecto de lo habitual</span>
              </label>
            </Field>
          </>
        )}
        <Field label={isLoss ? 'Descripción' : 'Hecho (redactado de forma objetiva)'} required wide error={s.fieldError('description')}>
          <textarea rows={3} value={f.description} onChange={(e) => setF({ ...f, description: e.target.value })} />
        </Field>
        <Field label="Verificación" error={s.fieldError('verification')} hint="Un hecho comprobado debe tener evidencia vinculada.">
          <Select value={f.verification} onChange={(v) => setF({ ...f, verification: v })} options={verif} />
        </Field>
        <Field label="Orden" hint="Posición dentro de la columna.">
          <input type="number" min={0} value={f.position} onChange={(e) => setF({ ...f, position: Number(e.target.value) || 0 })} />
        </Field>
        <Field label="Evidencias que lo sustentan" wide error={s.fieldError('evidence_ids')}>
          <EvidencePicker evidence={evidence} value={f.evidence_ids} onChange={(v) => setF({ ...f, evidence_ids: v })} />
        </Field>
      </div>
    </Modal>
  );
}

function NewAnalysis({ inv, onClose, onCreated }) {
  const [f, setF] = useState({ methodology_code: '', title: '', problem_statement: '' });
  const s = useSubmit();
  const m = methodologies.find((x) => x.code === f.methodology_code);
  const save = async () => {
    try {
      const r = await s.run(() => api.post(`/investigations/${inv.id}/analyses`, f));
      onCreated(r.data);
    } catch {
      /* mostrado */
    }
  };
  return (
    <Modal
      title="Nuevo análisis causal"
      onClose={onClose}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>Cancelar</Button>
          <Button loading={s.busy} disabled={!f.methodology_code || !f.title.trim() || !f.problem_statement.trim()} onClick={save}>Crear</Button>
        </>
      }
    >
      <ErrorBox error={s.error} />
      <Field label="Metodología" required error={s.fieldError('methodology_code')} hint={m?.help}>
        <Select value={f.methodology_code} onChange={(v) => setF({ ...f, methodology_code: v })} placeholder="Seleccione…" options={methodologies} />
      </Field>
      <Field label="Título" required error={s.fieldError('title')}>
        <input value={f.title} maxLength={300} onChange={(e) => setF({ ...f, title: e.target.value })} />
      </Field>
      <Field
        label={f.methodology_code === 'cause_tree' ? 'Hecho final (lesión o daño)' : 'Problema o suceso analizado'}
        required
        error={s.fieldError('problem_statement')}
        hint={f.methodology_code === 'cause_tree' ? 'Se creará automáticamente como nodo raíz del árbol.' : undefined}
      >
        <textarea rows={2} value={f.problem_statement} onChange={(e) => setF({ ...f, problem_statement: e.target.value })} />
      </Field>
    </Modal>
  );
}

function AnalysisHeader({ full, setFull, writable, onBack, onDeleted }) {
  const toast = useToast();
  const confirm = useConfirm();
  const [f, setF] = useState({ title: full.title, problem_statement: full.problem_statement, status: full.status });
  const s = useSubmit();
  const dirty = f.title !== full.title || f.problem_statement !== full.problem_statement || f.status !== full.status;
  const save = async () => {
    try {
      const r = await s.run(() => api.put(`/analyses/${full.id}`, f));
      setFull(r.data);
      toast.ok('Análisis actualizado');
    } catch {
      /* mostrado */
    }
  };
  const del = async () => {
    const ok = await confirm({
      title: 'Eliminar análisis',
      message: `Se eliminará «${full.title}» con todos sus elementos. Esta acción no se puede deshacer.`,
      confirmLabel: 'Eliminar',
      danger: true,
    });
    if (!ok) return;
    try {
      await api.del(`/analyses/${full.id}`);
      toast.ok('Análisis eliminado');
      onDeleted();
    } catch (e) {
      toast.error(e.message);
    }
  };
  return (
    <div className="card">
      <div className="row-between" style={{ marginBottom: 8 }}>
        <Button variant="ghost" className="btn-sm" icon={ArrowLeft} onClick={onBack}>Todos los análisis</Button>
        <span className="muted small">Actualizado {fmtDateTime(full.updated_at)}</span>
      </div>
      <Badge tone="info">{full.methodology_name}</Badge>
      {writable ? (
        <div className="form-grid" style={{ marginTop: 10 }}>
          <Field label="Título" error={s.fieldError('title')}>
            <input value={f.title} onChange={(e) => setF({ ...f, title: e.target.value })} />
          </Field>
          <Field label="Estado del análisis">
            <Select value={f.status} onChange={(v) => setF({ ...f, status: v })} options={anStatus} />
          </Field>
          <Field label="Problema / suceso analizado" wide error={s.fieldError('problem_statement')}>
            <textarea rows={2} value={f.problem_statement} onChange={(e) => setF({ ...f, problem_statement: e.target.value })} />
          </Field>
          <div className="row field-wide">
            <Button icon={Save} disabled={!dirty} loading={s.busy} onClick={save}>Guardar cambios</Button>
            <Button variant="ghost" icon={Trash2} onClick={del}>Eliminar análisis</Button>
          </div>
          <ErrorBox error={s.error} />
        </div>
      ) : (
        <>
          <h2 style={{ marginTop: 8 }}>{full.title}</h2>
          <p>{full.problem_statement}</p>
          <Badge>{anStatusLabel[full.status]}</Badge>
        </>
      )}
    </div>
  );
}

function AnalysisDetail({ id, inv, evidence, closed, onBack, reloadInv }) {
  const { can } = useAuth();
  const q = useFetch(() => api.get(`/analyses/${id}`), [id]);
  const [override, setOverride] = useState(null);
  const full = override && override.id === Number(id) ? override : q.data?.data;
  if (q.error) return <ErrorBox error={q.error} onRetry={q.reload} />;
  if (!full) return <Spinner />;
  const writable = can('analysis:write') && !closed;
  const setFull = (f) => setOverride(f);
  const props = { full, setFull, writable, evidence };
  return (
    <div>
      <AnalysisHeader
        key={full.updated_at}
        full={full}
        setFull={setFull}
        writable={writable}
        onBack={onBack}
        onDeleted={() => {
          reloadInv();
          onBack();
        }}
      />
      <Findings findings={full.findings} />
      <div className="card">
        {full.methodology_code === 'loss_causation' && <LossBoard {...props} />}
        {full.methodology_code === 'cause_tree' && <CauseTree {...props} />}
        {full.methodology_code === 'five_whys' && <FiveWhys {...props} />}
      </div>
    </div>
  );
}

export default function Analyses({ inv, evidence, closed, reloadInv }) {
  const { can } = useAuth();
  const [params, setParams] = useSearchParams();
  const sel = params.get('analisis');
  const list = useFetch(() => api.get(`/investigations/${inv.id}/analyses`), [inv.id, sel]);
  const [creating, setCreating] = useState(false);
  const open = (id) => {
    const p = new URLSearchParams(params);
    id ? p.set('analisis', id) : p.delete('analisis');
    setParams(p);
  };
  if (sel) return <AnalysisDetail id={sel} inv={inv} evidence={evidence} closed={closed} onBack={() => open(null)} reloadInv={reloadInv} />;
  const rows = list.data?.data || [];
  return (
    <div>
      <div className="row-between" style={{ marginBottom: 12 }}>
        <p className="muted">Las tres metodologías son independientes: puede aplicar una o varias sobre el mismo accidente.</p>
        {can('analysis:write') && !closed && <Button icon={Plus} onClick={() => setCreating(true)}>Nuevo análisis</Button>}
      </div>
      <ErrorBox error={list.error} onRetry={list.reload} />
      {list.loading && !list.data ? (
        <Spinner />
      ) : rows.length === 0 ? (
        <Empty title="Aún no hay análisis causales">Cree un análisis con el Modelo de Causalidad de Pérdidas, el Árbol de Causas o los Cinco Porqués.</Empty>
      ) : (
        <div className="grid-3">
          {methodologies.map((m) => (
            <div key={m.code} className="card" style={{ margin: 0 }}>
              <h3>{m.label}</h3>
              <p className="muted small" style={{ marginBottom: 10 }}>{m.help}</p>
              {rows.filter((r) => r.methodology_code === m.code).length === 0 && <div className="muted small">Sin análisis con esta metodología.</div>}
              {rows
                .filter((r) => r.methodology_code === m.code)
                .map((r) => (
                  <button key={r.id} className="list-item" style={{ width: '100%', textAlign: 'left', cursor: 'pointer', font: 'inherit' }} onClick={() => open(r.id)}>
                    <strong>{r.title}</strong>
                    <span className="muted small">{r.problem_statement}</span>
                    <span className="row">
                      <Badge>{anStatusLabel[r.status] || r.status}</Badge>
                      <span className="muted small">{r.items_count} elementos</span>
                    </span>
                  </button>
                ))}
            </div>
          ))}
        </div>
      )}
      {creating && (
        <NewAnalysis
          inv={inv}
          onClose={() => setCreating(false)}
          onCreated={(a) => {
            setCreating(false);
            reloadInv();
            open(a.id);
          }}
        />
      )}
    </div>
  );
}
