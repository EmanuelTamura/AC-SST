import React, { useMemo, useState } from 'react';
import { GitBranchPlus, Link2, Pencil, Plus, Trash2, Unlink } from 'lucide-react';
import { api } from '../../api';
import { useToast } from '../../state';
import { Badge, Button, EvidenceRefs, Select, StatusBadge, useConfirm } from '../../ui';
import { NodeForm } from './Analyses';

const W = 210; // ancho de nodo
const H = 78; // alto de nodo
const GX = 70; // separación horizontal entre columnas
const GY = 18; // separación vertical
const verifLabel = { hecho_comprobado: 'Comprobado', hipotesis: 'Hipótesis', descartado: 'Descartado' };

// Distribución del árbol: el hecho final a la derecha y los antecedentes hacia la izquierda,
// en columnas según su distancia al hecho final. Los vínculos van de antecedente → consecuencia.
function layout(nodes, links) {
  const out = {};
  links.forEach((l) => (out[l.from_node_id] = [...(out[l.from_node_id] || []), l.to_node_id]));
  const depth = {};
  const visiting = new Set();
  const d = (id) => {
    if (depth[id] !== undefined) return depth[id];
    if (visiting.has(id)) return 0;
    visiting.add(id);
    const n = nodes.find((x) => x.id === id);
    const targets = out[id] || [];
    const v = n?.level === 'hecho_final' ? 0 : targets.length ? 1 + Math.max(...targets.map(d)) : 1;
    visiting.delete(id);
    depth[id] = v;
    return v;
  };
  nodes.forEach((n) => d(n.id));
  const maxD = Math.max(0, ...Object.values(depth));
  const cols = {};
  nodes.forEach((n) => (cols[depth[n.id]] = [...(cols[depth[n.id]] || []), n]));
  const pos = {};
  for (let k = 0; k <= maxD; k++) {
    const col = cols[k] || [];
    // Ordena por la posición vertical media de sus consecuencias (reduce cruces).
    col.sort((a, b) => {
      const ya = (out[a.id] || []).map((t) => pos[t]?.y ?? 0);
      const yb = (out[b.id] || []).map((t) => pos[t]?.y ?? 0);
      const ma = ya.length ? ya.reduce((s, x) => s + x, 0) / ya.length : Infinity;
      const mb = yb.length ? yb.reduce((s, x) => s + x, 0) / yb.length : Infinity;
      return ma - mb || a.position - b.position;
    });
    col.forEach((n, i) => (pos[n.id] = { x: (maxD - k) * (W + GX) + 20, y: i * (H + GY) + 20 }));
  }
  const rows = Math.max(1, ...Object.values(cols).map((c) => c.length));
  return { pos, width: (maxD + 1) * (W + GX) + 20, height: rows * (H + GY) + 30, out };
}

function NodeBox({ n, p, selected, onClick }) {
  const final = n.level === 'hecho_final';
  const hyp = n.verification === 'hipotesis';
  const disc = n.verification === 'descartado';
  const fill = final ? '#0b2a5b' : n.is_variation ? '#d3ecfa' : '#ffffff';
  const stroke = final ? '#0b2a5b' : hyp ? '#b07a00' : '#12397a';
  return (
    <g transform={`translate(${p.x},${p.y})`} onClick={onClick} style={{ cursor: 'pointer' }} opacity={disc ? 0.45 : 1}>
      {selected && <rect x={-5} y={-5} width={W + 10} height={H + 10} rx={12} fill="none" stroke="#38a9e0" strokeWidth={3} />}
      <rect width={W} height={H} rx={8} fill={fill} stroke={stroke} strokeWidth={2} strokeDasharray={hyp ? '6 4' : undefined} />
      <foreignObject x={8} y={6} width={W - 16} height={H - 12}>
        <div
          style={{
            fontSize: 11.5,
            lineHeight: 1.3,
            color: final ? '#fff' : '#13213a',
            overflow: 'hidden',
            height: H - 12,
            textDecoration: disc ? 'line-through' : undefined,
          }}
          title={n.description}
        >
          {final && <strong style={{ display: 'block', fontSize: 10, letterSpacing: '0.05em' }}>HECHO FINAL</strong>}
          {hyp && <strong style={{ display: 'block', fontSize: 10, color: '#8a5a00' }}>HIPÓTESIS</strong>}
          {n.description}
        </div>
      </foreignObject>
    </g>
  );
}

export default function CauseTree({ full, setFull, writable, evidence }) {
  const toast = useToast();
  const confirm = useConfirm();
  const [form, setForm] = useState(null);
  const [selected, setSelected] = useState(null);
  const [target, setTarget] = useState('');
  const { nodes, links } = full;
  const L = useMemo(() => layout(nodes, links), [nodes, links]);
  const byId = Object.fromEntries(nodes.map((n) => [n.id, n]));
  const sel = selected ? byId[selected] : null;
  const antecedents = sel ? links.filter((l) => l.to_node_id === sel.id) : [];
  const consequences = sel ? links.filter((l) => l.from_node_id === sel.id) : [];

  const mutate = async (fn, msg) => {
    try {
      const r = await fn();
      if (r?.data) setFull(r.data);
      toast.ok(msg);
      return r?.data;
    } catch (e) {
      toast.error(e.message);
      return null;
    }
  };
  // Al crear un antecedente desde un nodo seleccionado se crea también el vínculo.
  const submitNode = async (f) => {
    if (form.node) {
      const r = await api.put(`/nodes/${form.node.id}`, f);
      setFull(r.data);
    } else {
      const before = new Set(full.nodes.map((n) => n.id));
      let r = await api.post(`/analyses/${full.id}/nodes`, f);
      const created = r.data.nodes.find((n) => !before.has(n.id));
      if (form.antecedentOf && created) {
        r = await api.post(`/analyses/${full.id}/links`, { from_node_id: created.id, to_node_id: form.antecedentOf });
      }
      setFull(r.data);
      if (created) setSelected(created.id);
    }
    setForm(null);
    toast.ok('Hecho guardado');
  };
  const delNode = async (n) => {
    if (!(await confirm({ title: 'Eliminar hecho', message: `Se eliminará «${n.description}» y sus relaciones.`, confirmLabel: 'Eliminar', danger: true }))) return;
    setSelected(null);
    mutate(() => api.del(`/nodes/${n.id}`), 'Hecho eliminado');
  };
  const linkTo = () =>
    mutate(() => api.post(`/analyses/${full.id}/links`, { from_node_id: sel.id, to_node_id: Number(target) }), 'Relación creada').then(() => setTarget(''));
  const delLink = (l) => mutate(() => api.del(`/links/${l.id}`), 'Relación eliminada');
  const relationText = sel
    ? antecedents.length >= 2
      ? 'Conjunción: varios antecedentes fueron necesarios a la vez.'
      : antecedents.length === 1
      ? 'Cadena: un antecedente único.'
      : 'Sin antecedentes registrados.'
    : '';
  const linkable = sel && sel.level !== 'hecho_final' ? nodes.filter((n) => n.id !== sel.id && !consequences.some((l) => l.to_node_id === n.id)) : [];

  return (
    <div className="stack">
      <div className="row-between">
        <div className="legend-inline">
          <span><i className="swatch" /> Hecho comprobado</span>
          <span><i className="swatch hyp" /> Hipótesis</span>
          <span><i className="swatch var" /> Variación</span>
          <span><i className="swatch" style={{ background: '#0b2a5b' }} /> Hecho final</span>
        </div>
        {writable && <Button icon={Plus} variant="secondary" onClick={() => setForm({ defaults: { level: 'antecedente' } })}>Agregar hecho suelto</Button>}
      </div>
      <div className="tree-wrap" role="img" aria-label="Árbol de causas: el hecho final a la derecha y sus antecedentes hacia la izquierda">
        <svg width={L.width} height={L.height} style={{ display: 'block' }}>
          <defs>
            <marker id="arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
              <path d="M0,0 L10,5 L0,10 z" fill="#4a5a74" />
            </marker>
          </defs>
          {links.map((l) => {
            const a = L.pos[l.from_node_id];
            const b = L.pos[l.to_node_id];
            if (!a || !b) return null;
            const x1 = a.x + W, y1 = a.y + H / 2, x2 = b.x - 2, y2 = b.y + H / 2;
            const mx = (x1 + x2) / 2;
            const hl = sel && (l.from_node_id === sel.id || l.to_node_id === sel.id);
            return (
              <path key={l.id} d={`M${x1},${y1} C${mx},${y1} ${mx},${y2} ${x2},${y2}`} fill="none" stroke={hl ? '#38a9e0' : '#8a9ab3'} strokeWidth={hl ? 2.5 : 1.5} markerEnd="url(#arrow)" />
            );
          })}
          {nodes.map((n) => (
            <NodeBox key={n.id} n={n} p={L.pos[n.id]} selected={selected === n.id} onClick={() => setSelected(selected === n.id ? null : n.id)} />
          ))}
        </svg>
      </div>
      <p className="muted small">Lea el árbol de izquierda a derecha: cada flecha indica «fue necesario para». Haga clic en un hecho para ver sus relaciones.</p>

      {sel && (
        <div className="card" style={{ background: 'var(--accent-50)' }}>
          <div className="row-between">
            <h3>{sel.description}</h3>
            <div className="row">
              {sel.is_variation && <Badge tone="info">Variación</Badge>}
              <StatusBadge code={sel.verification} label={verifLabel[sel.verification]} />
            </div>
          </div>
          <div className="small">Evidencias: <EvidenceRefs ids={sel.evidence_ids} /></div>
          <div className="small muted" style={{ margin: '6px 0' }}>
            {relationText} {consequences.length >= 2 && 'Disyunción: este hecho originó varias consecuencias.'}
          </div>
          {writable && (
            <div className="row" style={{ marginBottom: 10 }}>
              <Button icon={GitBranchPlus} onClick={() => setForm({ defaults: { level: 'antecedente' }, antecedentOf: sel.id })}>¿Qué fue necesario? (añadir antecedente)</Button>
              <Button variant="ghost" icon={Pencil} onClick={() => setForm({ node: sel })}>Editar</Button>
              <Button variant="ghost" icon={Trash2} onClick={() => delNode(sel)}>Eliminar</Button>
            </div>
          )}
          <div className="grid-2">
            <div>
              <strong className="small">Antecedentes</strong>
              {antecedents.length === 0 && <div className="muted small">Ninguno.</div>}
              {antecedents.map((l) => (
                <div key={l.id} className="row-between small list-item">
                  <span>{byId[l.from_node_id]?.description}</span>
                  {writable && <button className="icon-btn" title="Quitar relación" aria-label="Quitar relación" onClick={() => delLink(l)}><Unlink size={14} /></button>}
                </div>
              ))}
            </div>
            <div>
              <strong className="small">Consecuencias</strong>
              {consequences.length === 0 && <div className="muted small">Ninguna.</div>}
              {consequences.map((l) => (
                <div key={l.id} className="row-between small list-item">
                  <span>{byId[l.to_node_id]?.description}</span>
                  {writable && <button className="icon-btn" title="Quitar relación" aria-label="Quitar relación" onClick={() => delLink(l)}><Unlink size={14} /></button>}
                </div>
              ))}
              {writable && sel.level !== 'hecho_final' && (
                <div className="row" style={{ marginTop: 8 }}>
                  <Select value={target} onChange={setTarget} placeholder="Relacionar como antecedente de…" options={linkable.map((n) => ({ value: n.id, label: n.description }))} />
                  <Button icon={Link2} disabled={!target} onClick={linkTo}>Relacionar</Button>
                </div>
              )}
            </div>
          </div>
        </div>
      )}
      {form && (
        <NodeForm
          methodology="cause_tree"
          node={form.node}
          defaults={form.defaults}
          evidence={evidence}
          title={form.antecedentOf ? `Antecedente de «${byId[form.antecedentOf]?.description.slice(0, 50)}»` : undefined}
          onClose={() => setForm(null)}
          onSubmit={submitNode}
        />
      )}
    </div>
  );
}
