import React, { useState } from 'react';
import { Link2, Pencil, Plus, Trash2, Unlink } from 'lucide-react';
import { api } from '../../api';
import { useCatalogs, useToast } from '../../state';
import { Badge, Button, EvidenceRefs, Select, StatusBadge, useConfirm } from '../../ui';
import { NodeForm } from './Analyses';

const levels = ['falta_control', 'causa_basica', 'causa_inmediata', 'accidente', 'perdida'];
const verifLabel = { hecho_comprobado: 'Comprobado', hipotesis: 'Hipótesis', descartado: 'Descartado' };

// Modelo de Causalidad de Pérdidas: cinco columnas encadenadas. Al seleccionar un
// elemento se resaltan sus causas (nivel anterior) y efectos (nivel siguiente).
export default function LossBoard({ full, setFull, writable, evidence }) {
  const { label } = useCatalogs();
  const toast = useToast();
  const confirm = useConfirm();
  const [form, setForm] = useState(null);
  const [selected, setSelected] = useState(null);
  const [target, setTarget] = useState('');
  const nodes = full.nodes;
  const links = full.links;
  const byId = Object.fromEntries(nodes.map((n) => [n.id, n]));
  const sel = selected ? byId[selected] : null;
  const causes = sel ? links.filter((l) => l.to_node_id === sel.id) : [];
  const effects = sel ? links.filter((l) => l.from_node_id === sel.id) : [];
  const related = new Set([...causes.map((l) => l.from_node_id), ...effects.map((l) => l.to_node_id)]);
  const nextLevel = sel ? levels[levels.indexOf(sel.level) + 1] : null;
  const candidates = nextLevel ? nodes.filter((n) => n.level === nextLevel && !effects.some((l) => l.to_node_id === n.id)) : [];

  const mutate = async (fn, msg) => {
    try {
      const r = await fn();
      if (r?.data) setFull(r.data);
      if (msg) toast.ok(msg);
    } catch (e) {
      toast.error(e.message);
    }
  };
  const submitNode = async (f) => {
    const r = form.node ? await api.put(`/nodes/${form.node.id}`, f) : await api.post(`/analyses/${full.id}/nodes`, f);
    setFull(r.data);
    setForm(null);
    toast.ok('Elemento guardado');
  };
  const delNode = async (n) => {
    if (!(await confirm({ title: 'Eliminar elemento', message: `Se eliminará «${n.description}» y sus vínculos.`, confirmLabel: 'Eliminar', danger: true }))) return;
    setSelected(null);
    mutate(() => api.del(`/nodes/${n.id}`), 'Elemento eliminado');
  };
  const addLink = () =>
    mutate(() => api.post(`/analyses/${full.id}/links`, { from_node_id: sel.id, to_node_id: Number(target) }), 'Vínculo creado').then(() => setTarget(''));
  const delLink = (l) => mutate(() => api.del(`/links/${l.id}`), 'Vínculo eliminado');

  return (
    <div className="stack">
      <div className="row-between">
        <div className="legend-inline">
          <span><i className="swatch" /> Hecho comprobado</span>
          <span><i className="swatch hyp" /> Hipótesis (por verificar)</span>
          <span className="muted">Seleccione un elemento para ver y editar sus vínculos.</span>
        </div>
        {writable && <Button icon={Plus} onClick={() => setForm({ defaults: { level: 'falta_control' } })}>Agregar elemento</Button>}
      </div>
      <div className="loss-board">
        {levels.map((lv) => (
          <div key={lv} className="loss-col">
            <h4>{label('loss_level', lv)}</h4>
            {nodes
              .filter((n) => n.level === lv)
              .map((n) => (
                <div
                  key={n.id}
                  role="button"
                  tabIndex={0}
                  onClick={() => setSelected(selected === n.id ? null : n.id)}
                  onKeyDown={(e) => e.key === 'Enter' && setSelected(n.id)}
                  className={`node-card ${n.verification === 'hipotesis' ? 'hyp' : ''} ${n.verification === 'descartado' ? 'discarded' : ''} ${selected === n.id || related.has(n.id) ? 'selected' : ''}`}
                  style={selected && selected !== n.id && !related.has(n.id) ? { opacity: 0.45 } : undefined}
                >
                  <div>{n.description}</div>
                  <div className="meta">
                    {n.category && <Badge>{label('loss_category', n.category)}</Badge>}
                    <StatusBadge code={n.verification} label={verifLabel[n.verification]} />
                  </div>
                </div>
              ))}
            {writable && (
              <button className="btn btn-ghost btn-sm" onClick={() => setForm({ defaults: { level: lv } })}>
                <Plus size={14} /> Agregar
              </button>
            )}
          </div>
        ))}
      </div>

      {sel && (
        <div className="card" style={{ background: 'var(--accent-50)' }}>
          <div className="row-between">
            <h3>{sel.description}</h3>
            {writable && (
              <div className="row">
                <Button variant="ghost" className="btn-sm" icon={Pencil} onClick={() => setForm({ node: sel })}>Editar</Button>
                <Button variant="ghost" className="btn-sm" icon={Trash2} onClick={() => delNode(sel)}>Eliminar</Button>
              </div>
            )}
          </div>
          <div className="small" style={{ marginBottom: 8 }}>
            Evidencias: <EvidenceRefs ids={sel.evidence_ids} />
          </div>
          <div className="grid-2">
            <div>
              <strong className="small">Causado por (nivel anterior)</strong>
              {causes.length === 0 && <div className="muted small">Sin vínculos.</div>}
              {causes.map((l) => (
                <div key={l.id} className="row-between small list-item">
                  <span>{byId[l.from_node_id]?.description}</span>
                  {writable && <button className="icon-btn" title="Quitar vínculo" aria-label="Quitar vínculo" onClick={() => delLink(l)}><Unlink size={14} /></button>}
                </div>
              ))}
            </div>
            <div>
              <strong className="small">Genera (nivel siguiente)</strong>
              {effects.length === 0 && <div className="muted small">Sin vínculos.</div>}
              {effects.map((l) => (
                <div key={l.id} className="row-between small list-item">
                  <span>{byId[l.to_node_id]?.description}</span>
                  {writable && <button className="icon-btn" title="Quitar vínculo" aria-label="Quitar vínculo" onClick={() => delLink(l)}><Unlink size={14} /></button>}
                </div>
              ))}
              {writable && nextLevel && (
                <div className="row" style={{ marginTop: 8 }}>
                  <Select value={target} onChange={setTarget} placeholder={candidates.length ? `Vincular con «${label('loss_level', nextLevel)}»…` : 'No hay elementos disponibles en el nivel siguiente'} options={candidates.map((n) => ({ value: n.id, label: n.description }))} disabled={!candidates.length} />
                  <Button icon={Link2} disabled={!target} onClick={addLink}>Vincular</Button>
                </div>
              )}
            </div>
          </div>
        </div>
      )}
      {form && (
        <NodeForm
          methodology="loss_causation"
          node={form.node}
          defaults={form.defaults}
          evidence={evidence}
          onClose={() => setForm(null)}
          onSubmit={submitNode}
        />
      )}
    </div>
  );
}
