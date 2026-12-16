import React, { useState } from 'react';
import { Bar, BarChart, CartesianGrid, Cell, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts';
import { Table2, BarChart3 } from 'lucide-react';

// Gráficos del tablero. Cada gráfico muestra una sola serie (magnitud por categoría),
// por lo que usa un único color de la paleta categórica validada y no necesita leyenda.
// Todos tienen tooltip al pasar el cursor y una vista de tabla accesible.
const SERIES = '#257de0';
const SERIES_ACTIVE = '#0b2a5b';
const AXIS = '#6b7a92';
const GRID = '#e8edf4';

function ChartTooltip({ active, payload, unit }) {
  if (!active || !payload?.length) return null;
  const p = payload[0].payload;
  return (
    <div className="chart-tooltip">
      <div style={{ fontWeight: 600 }}>{p.label}</div>
      <div>
        {p.count} {unit}
      </div>
    </div>
  );
}

const truncate = (s, n) => (s.length > n ? s.slice(0, n - 1) + '…' : s);

export function ChartCard({ title, subtitle, data, unit = 'registros', children, empty = 'Sin datos para los filtros seleccionados.' }) {
  const [table, setTable] = useState(false);
  const has = data && data.length > 0;
  return (
    <div className="card chart-card">
      <div className="chart-head">
        <div>
          <h3>{title}</h3>
          {subtitle && <div className="muted small">{subtitle}</div>}
        </div>
        {has && (
          <button
            className="icon-btn"
            onClick={() => setTable((t) => !t)}
            title={table ? 'Ver gráfico' : 'Ver como tabla'}
            aria-label={table ? 'Ver gráfico' : 'Ver como tabla'}
          >
            {table ? <BarChart3 size={18} /> : <Table2 size={18} />}
          </button>
        )}
      </div>
      {!has ? (
        <div className="empty" style={{ flex: 1, justifyContent: 'center' }}>
          {empty}
        </div>
      ) : table ? (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>Categoría</th>
                <th className="num">{unit}</th>
              </tr>
            </thead>
            <tbody>
              {data.map((d) => (
                <tr key={d.code}>
                  <td>{d.label}</td>
                  <td className="num">{d.count}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        children
      )}
    </div>
  );
}

// Barras horizontales: comparación de magnitudes entre categorías con etiquetas largas.
export function HBar({ data, unit, onSelect, selected, labelWidth = 170 }) {
  const height = Math.max(160, data.length * 30 + 30);
  return (
    <ResponsiveContainer width="100%" height={height}>
      <BarChart data={data} layout="vertical" margin={{ top: 4, right: 28, bottom: 4, left: 4 }} barCategoryGap={2}>
        <CartesianGrid horizontal={false} stroke={GRID} />
        <XAxis type="number" allowDecimals={false} tick={{ fill: AXIS, fontSize: 11 }} axisLine={false} tickLine={false} />
        <YAxis
          type="category"
          dataKey="label"
          width={labelWidth}
          tick={{ fill: '#4a5a74', fontSize: 11.5 }}
          tickFormatter={(v) => truncate(v, Math.floor(labelWidth / 6.5))}
          axisLine={false}
          tickLine={false}
        />
        <Tooltip content={<ChartTooltip unit={unit} />} cursor={{ fill: 'rgba(37,125,224,0.08)' }} />
        <Bar
          dataKey="count"
          barSize={16}
          radius={[0, 4, 4, 0]}
          label={{ position: 'right', fill: '#4a5a74', fontSize: 11 }}
          onClick={onSelect ? (d) => onSelect(d.code) : undefined}
          style={onSelect ? { cursor: 'pointer' } : undefined}
          isAnimationActive={false}
        >
          {data.map((d) => (
            <Cell key={d.code} fill={selected && selected === d.code ? SERIES_ACTIVE : SERIES} />
          ))}
        </Bar>
      </BarChart>
    </ResponsiveContainer>
  );
}

// Columnas: evolución por período (mes).
export function Columns({ data, unit }) {
  return (
    <ResponsiveContainer width="100%" height={240}>
      <BarChart data={data} margin={{ top: 16, right: 8, bottom: 4, left: -16 }} barCategoryGap="20%">
        <CartesianGrid vertical={false} stroke={GRID} />
        <XAxis dataKey="label" tick={{ fill: AXIS, fontSize: 11 }} axisLine={{ stroke: GRID }} tickLine={false} />
        <YAxis allowDecimals={false} tick={{ fill: AXIS, fontSize: 11 }} axisLine={false} tickLine={false} />
        <Tooltip content={<ChartTooltip unit={unit} />} cursor={{ fill: 'rgba(37,125,224,0.08)' }} />
        <Bar dataKey="count" fill={SERIES} maxBarSize={36} radius={[4, 4, 0, 0]} isAnimationActive={false} />
      </BarChart>
    </ResponsiveContainer>
  );
}
