import React, { useEffect, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { Plus, RotateCcw, Search } from 'lucide-react';
import { api } from '../api';
import { useAuth, useCatalogs, useDataset, useFetch } from '../state';
import { Badge, Button, Empty, ErrorBox, Field, Select, Spinner, StatusBadge, fmtDateTime } from '../ui';

const empty = { q: '', company_id: '', accident_type: '', status: '', from: '', to: '' };

export default function Accidents() {
  const { can } = useAuth();
  const { dataset } = useDataset();
  const { label, options } = useCatalogs();
  const nav = useNavigate();
  const [f, setF] = useState(empty);
  const [q, setQ] = useState('');
  const [companies, setCompanies] = useState([]);

  useEffect(() => {
    setF(empty);
    setQ('');
    api.get('/companies', { dataset }).then((r) => setCompanies(r.data)).catch(() => setCompanies([]));
  }, [dataset]);
  // Búsqueda de texto con retardo para no consultar en cada tecla.
  useEffect(() => {
    const t = setTimeout(() => setF((x) => ({ ...x, q })), 350);
    return () => clearTimeout(t);
  }, [q]);

  const { data, loading, error, reload } = useFetch(() => api.get('/accidents', { dataset, ...f }), [dataset, JSON.stringify(f)]);
  const set = (k) => (v) => setF((x) => ({ ...x, [k]: v }));
  const rows = data?.data || [];

  return (
    <div>
      <div className="page-head">
        <div>
          <h1>Accidentes e investigaciones</h1>
          <p>Cada accidente registrado abre automáticamente su expediente de investigación.</p>
        </div>
        {can('accidents:write') && (
          <Button icon={Plus} onClick={() => nav('/accidentes/nuevo')}>
            Registrar accidente
          </Button>
        )}
      </div>

      <div className="filters card" style={{ padding: 12 }}>
        <Field label="Buscar">
          <div style={{ position: 'relative' }}>
            <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="Código, relato, lugar…" style={{ paddingLeft: 30 }} />
            <Search size={15} style={{ position: 'absolute', left: 9, top: 11, color: 'var(--muted)' }} aria-hidden="true" />
          </div>
        </Field>
        <Field label="Empresa">
          <Select value={f.company_id} onChange={set('company_id')} placeholder="Todas" options={companies.map((c) => ({ value: c.id, label: c.name }))} />
        </Field>
        <Field label="Tipo">
          <Select value={f.accident_type} onChange={set('accident_type')} placeholder="Todos" options={options('accident_type')} />
        </Field>
        <Field label="Estado de investigación">
          <Select value={f.status} onChange={set('status')} placeholder="Todos" options={options('investigation_status')} />
        </Field>
        <Field label="Desde">
          <input type="date" value={f.from} onChange={(e) => set('from')(e.target.value)} />
        </Field>
        <Field label="Hasta">
          <input type="date" value={f.to} min={f.from || undefined} onChange={(e) => set('to')(e.target.value)} />
        </Field>
        <Button
          variant="ghost"
          icon={RotateCcw}
          onClick={() => {
            setF(empty);
            setQ('');
          }}
          disabled={!Object.values(f).some(Boolean)}
        >
          Limpiar
        </Button>
      </div>

      <ErrorBox error={error} onRetry={reload} />
      {loading && !data ? (
        <Spinner />
      ) : rows.length === 0 ? (
        <Empty title="No hay accidentes para mostrar">
          {dataset === 'real'
            ? 'Aún no se registran accidentes reales o ninguno coincide con los filtros. Puede revisar el caso demostrativo con el selector superior.'
            : 'Ningún registro coincide con los filtros.'}
        </Empty>
      ) : (
        <div className="table-wrap" style={{ opacity: loading ? 0.6 : 1 }}>
          <table>
            <thead>
              <tr>
                <th>Código</th>
                <th>Fecha y hora</th>
                <th>Empresa / área</th>
                <th>Tipo</th>
                <th>Gravedad</th>
                <th className="num">Días</th>
                <th>Investigación</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((a) => (
                <tr key={a.id} className="clickable" onClick={() => nav(`/investigaciones/${a.investigation_id}`)}>
                  <td>
                    <Link to={`/investigaciones/${a.investigation_id}`} onClick={(e) => e.stopPropagation()}>
                      <strong>{a.code}</strong>
                    </Link>
                    {a.is_demo && (
                      <div>
                        <Badge tone="demo">DEMO</Badge>
                      </div>
                    )}
                  </td>
                  <td>{fmtDateTime(a.occurred_at)}</td>
                  <td>
                    {a.company_name}
                    <div className="muted small">{a.area_name || 'Sin área'}</div>
                  </td>
                  <td>{label('accident_type', a.accident_type)}</td>
                  <td>{label('severity', a.severity)}</td>
                  <td className="num">{a.rest_days}</td>
                  <td>
                    <StatusBadge code={a.investigation_status} label={label('investigation_status', a.investigation_status)} />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {rows.length >= 500 && <div className="muted small" style={{ marginTop: 8 }}>Se muestran los 500 registros más recientes. Use los filtros para acotar.</div>}
    </div>
  );
}
