import React, { useEffect, useState } from 'react';
import { RotateCcw } from 'lucide-react';
import { api } from '../api';
import { useCatalogs, useDataset, useFetch } from '../state';
import { Button, ErrorBox, Field, Select, Spinner, fmtDateTime } from '../ui';
import { ChartCard, Columns, HBar } from '../charts';

const emptyFilters = { company_id: '', area_id: '', from: '', to: '', accident_type: '' };

function Kpi({ label, value, sub, pct }) {
  return (
    <div className="kpi">
      <div className="kpi-label">{label}</div>
      <div className="kpi-value">{value}</div>
      {pct !== undefined && (
        <div className="meter" aria-hidden="true">
          <div style={{ width: `${Math.min(100, pct)}%` }} />
        </div>
      )}
      {sub && <div className="kpi-sub">{sub}</div>}
    </div>
  );
}

export default function Dashboard() {
  const { dataset } = useDataset();
  const { options } = useCatalogs();
  const [f, setF] = useState(emptyFilters);
  const [companies, setCompanies] = useState([]);
  const [areas, setAreas] = useState([]);

  // Al cambiar de conjunto de datos, los filtros por empresa/área dejan de ser válidos.
  useEffect(() => {
    setF(emptyFilters);
    api.get('/companies', { dataset }).then((r) => setCompanies(r.data)).catch(() => setCompanies([]));
  }, [dataset]);
  useEffect(() => {
    setAreas([]);
    if (f.company_id) api.get(`/companies/${f.company_id}/areas`).then((r) => setAreas(r.data)).catch(() => {});
  }, [f.company_id]);

  const { data, loading, error, reload } = useFetch(() => api.get('/stats/dashboard', { dataset, ...f }), [dataset, JSON.stringify(f)]);
  const set = (k) => (v) => setF((x) => ({ ...x, [k]: v, ...(k === 'company_id' ? { area_id: '' } : {}) }));
  const t = data?.totals;
  const active = Object.values(f).some(Boolean);

  return (
    <div>
      <div className="page-head">
        <div>
          <h1>Tablero de indicadores</h1>
          <p>Indicadores calculados en PostgreSQL a partir de los accidentes e investigaciones a los que usted tiene acceso.</p>
        </div>
        {data && <div className="muted small">Actualizado: {fmtDateTime(data.generated_at)}</div>}
      </div>

      <div className="filters card" style={{ padding: 12 }}>
        <Field label="Empresa">
          <Select value={f.company_id} onChange={set('company_id')} placeholder="Todas" options={companies.map((c) => ({ value: c.id, label: c.name }))} />
        </Field>
        <Field label="Área">
          <Select value={f.area_id} onChange={set('area_id')} placeholder={f.company_id ? 'Todas' : 'Elija una empresa'} disabled={!f.company_id} options={areas.map((a) => ({ value: a.id, label: a.name }))} />
        </Field>
        <Field label="Desde">
          <input type="date" value={f.from} onChange={(e) => set('from')(e.target.value)} />
        </Field>
        <Field label="Hasta">
          <input type="date" value={f.to} min={f.from || undefined} onChange={(e) => set('to')(e.target.value)} />
        </Field>
        <Field label="Tipo de accidente">
          <Select value={f.accident_type} onChange={set('accident_type')} placeholder="Todos" options={options('accident_type')} />
        </Field>
        <Button variant="ghost" icon={RotateCcw} onClick={() => setF(emptyFilters)} disabled={!active}>
          Limpiar filtros
        </Button>
      </div>

      <ErrorBox error={error} onRetry={reload} />
      {loading && !data && <Spinner />}
      {data && (
        <div style={{ opacity: loading ? 0.6 : 1, transition: 'opacity .2s' }}>
          <div className="kpis">
            <Kpi label="Accidentes registrados" value={t.accidents} sub={`${t.rest_days} días de descanso médico`} />
            <Kpi label="Investigados" value={t.investigated} sub="Investigación en análisis, revisión o cerrada" />
            <Kpi label="Investigaciones cerradas" value={t.closed} />
            <Kpi label="Avance de cierre" value={`${t.completion_pct.toFixed(0)} %`} pct={t.completion_pct} sub="Cerradas / registradas" />
            <Kpi label="Acciones pendientes" value={t.pending_actions} sub={`${t.overdue_actions} vencidas`} />
            <Kpi label="Acciones verificadas" value={t.verified_actions} />
            <Kpi label="Hipótesis por verificar" value={t.pending_hypotheses} />
          </div>

          <div className="grid-2">
            <ChartCard title="Accidentes por período" subtitle="Mes de ocurrencia" data={data.by_period} unit="accidentes">
              <Columns data={data.by_period} unit="accidentes" />
            </ChartCard>
            <ChartCard
              title="Accidentes por tipo"
              subtitle="Haga clic en una barra para filtrar el tablero por ese tipo"
              data={data.by_type}
              unit="accidentes"
            >
              <HBar
                data={data.by_type}
                unit="accidentes"
                selected={f.accident_type}
                onSelect={(code) => set('accident_type')(f.accident_type === code ? '' : code)}
              />
            </ChartCard>
            <ChartCard title="Accidentes por área" data={data.by_area} unit="accidentes">
              <HBar data={data.by_area} unit="accidentes" />
            </ChartCard>
            <ChartCard title="Estado de las investigaciones" data={data.by_status} unit="investigaciones">
              <HBar data={data.by_status} unit="investigaciones" labelWidth={120} />
            </ChartCard>
            <ChartCard title="Accidentes por severidad" data={data.by_severity} unit="accidentes">
              <HBar data={data.by_severity} unit="accidentes" />
            </ChartCard>
            <ChartCard title="Causas confirmadas por nivel" subtitle="Solo causas verificadas (no hipótesis)" data={data.causes_by_level} unit="causas">
              <HBar data={data.causes_by_level} unit="causas" labelWidth={220} />
            </ChartCard>
            <ChartCard title="Causas más frecuentes" subtitle="Descripciones de causas confirmadas" data={data.top_causes} unit="ocurrencias">
              <HBar data={data.top_causes} unit="ocurrencias" labelWidth={260} />
            </ChartCard>
            <ChartCard title="Acciones por jerarquía de controles" data={data.actions_by_level} unit="acciones">
              <HBar data={data.actions_by_level} unit="acciones" labelWidth={190} />
            </ChartCard>
          </div>
        </div>
      )}
    </div>
  );
}
