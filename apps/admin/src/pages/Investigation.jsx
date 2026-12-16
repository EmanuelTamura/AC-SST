import React from 'react';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { ArrowLeft } from 'lucide-react';
import { api } from '../api';
import { useAuth, useCatalogs, useDataset, useFetch } from '../state';
import { Badge, ErrorBox, Spinner, StatusBadge, Tabs, fmtDateTime } from '../ui';
import { DemoBanner } from '../Layout';
import Summary from './inv/Summary';
import Evidence from './inv/Evidence';
import Analyses from './inv/Analyses';
import Findings from './inv/Findings';
import Assistant from './inv/Assistant';
import Actions from './inv/Actions';
import Reports from './inv/Reports';

// Expediente de investigación: concentra todas las etapas del análisis de un accidente.
export default function Investigation() {
  const { id } = useParams();
  const [params, setParams] = useSearchParams();
  const tab = params.get('tab') || 'resumen';
  const { can } = useAuth();
  const { isDemo } = useDataset();
  const { label } = useCatalogs();
  const nav = useNavigate();
  const inv = useFetch(() => api.get(`/investigations/${id}`), [id]);
  const acc = useFetch(
    () => (inv.data ? api.get(`/accidents/${inv.data.data.accident_id}`) : Promise.resolve(null)),
    [inv.data?.data?.accident_id]
  );
  // Evidencias: compartidas por varias pestañas para vincularlas a hipótesis, nodos y causas.
  const ev = useFetch(() => (can('evidence:read') ? api.get(`/investigations/${id}/evidence`) : Promise.resolve({ data: [] })), [id]);

  if (inv.error) return <ErrorBox error={inv.error} onRetry={inv.reload} />;
  if (!inv.data || !acc.data) return <Spinner />;
  const i = inv.data.data;
  const a = acc.data.data;
  const c = i.counts;
  const closed = i.status === 'cerrada';
  const refresh = inv.reload;
  const ctx = {
    inv: i,
    accident: a,
    evidence: ev.data?.data || [],
    reloadEvidence: ev.reload,
    reloadInv: refresh,
    reloadAccident: acc.reload,
    closed,
  };

  const tabs = [
    { id: 'resumen', label: 'Resumen' },
    can('evidence:read') && { id: 'evidencias', label: 'Evidencias', count: c.evidence },
    { id: 'analisis', label: 'Análisis causal', count: c.analyses },
    { id: 'hallazgos', label: 'Hipótesis y causas', count: c.hypotheses + c.causes },
    { id: 'asistente', label: 'Asistente IA', count: c.pending_ai_suggestions || null },
    { id: 'acciones', label: 'Plan de acción', count: c.actions },
    can('reports:read') && { id: 'informe', label: 'Informe final', count: c.reports },
  ].filter(Boolean);

  return (
    <div>
      {i.is_demo && !isDemo && <div style={{ margin: '-22px -24px 16px' }}><DemoBanner /></div>}
      <button className="btn btn-ghost btn-sm" onClick={() => nav('/accidentes')} style={{ marginBottom: 10 }}>
        <ArrowLeft size={14} /> Volver a la lista
      </button>
      <div className="inv-head">
        <div>
          <h1>
            Investigación del accidente {i.accident_code} {i.is_demo && <Badge tone="demo">DEMO</Badge>}
          </h1>
          <div className="muted">
            {label('accident_type', a.accident_type)} · {fmtDateTime(a.occurred_at)} · {a.company_name}
            {a.area_name ? ` · ${a.area_name}` : ''}
          </div>
        </div>
        <div className="row">
          <StatusBadge code={i.status} label={label('investigation_status', i.status)} />
          {i.lead_investigator && <span className="muted small">Líder: {i.lead_investigator}</span>}
        </div>
      </div>
      {closed && (
        <div className="alert alert-info">
          <div>
            Investigación <strong>cerrada</strong> el {fmtDateTime(i.closed_at)}: su contenido es de solo lectura. Solo se
            permite el seguimiento y la verificación de las acciones. {can('investigations:write') && 'Para modificarla, reábrala desde el Resumen.'}
          </div>
        </div>
      )}
      <Tabs tabs={tabs} active={tab} onChange={(t) => setParams({ tab: t })} />
      {tab === 'resumen' && <Summary {...ctx} />}
      {tab === 'evidencias' && <Evidence {...ctx} />}
      {tab === 'analisis' && <Analyses {...ctx} />}
      {tab === 'hallazgos' && <Findings {...ctx} />}
      {tab === 'asistente' && <Assistant {...ctx} />}
      {tab === 'acciones' && <Actions {...ctx} />}
      {tab === 'informe' && <Reports {...ctx} />}
      <div className="muted small" style={{ marginTop: 24 }}>
        <Link to="/accidentes">Accidentes</Link> / {i.accident_code}
      </div>
    </div>
  );
}
