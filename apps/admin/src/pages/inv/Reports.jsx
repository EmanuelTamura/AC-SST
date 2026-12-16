import React, { useState } from 'react';
import { Download, FileText } from 'lucide-react';
import { api } from '../../api';
import { useAuth, useFetch, useToast } from '../../state';
import { Button, Empty, ErrorBox, Spinner, fmtBytes, fmtDateTime } from '../../ui';

const sections = [
  'Datos generales', 'Descripción del accidente', 'Equipo investigador', 'Evidencias', 'Reconstrucción de los hechos',
  'Análisis causal (metodologías aplicadas)', 'Hipótesis evaluadas', 'Causas identificadas', 'Factores contribuyentes',
  'Conclusiones', 'Recomendaciones', 'Plan de acción', 'Firmas de responsables',
];

export default function Reports({ inv, reloadInv }) {
  const { can } = useAuth();
  const toast = useToast();
  const list = useFetch(() => api.get(`/investigations/${inv.id}/reports`), [inv.id]);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState(null);
  const generate = async () => {
    setBusy(true);
    setErr(null);
    try {
      const r = await api.post(`/investigations/${inv.id}/reports`);
      toast.ok(`Informe versión ${r.data?.version ?? ''} generado`);
      list.reload();
      reloadInv();
    } catch (e) {
      setErr(e);
    } finally {
      setBusy(false);
    }
  };
  const download = async (r) => {
    try {
      await api.download(`/reports/${r.id}/file`, `informe-${inv.accident_code}-v${r.version}.pdf`);
    } catch (e) {
      toast.error(e.message);
    }
  };
  const rows = list.data?.data || [];
  return (
    <div className="grid-2" style={{ alignItems: 'start' }}>
      <div className="card">
        <h2>Informe final en PDF</h2>
        <p className="muted small" style={{ marginBottom: 8 }}>
          Cada generación crea una nueva versión inmutable (con huella SHA-256). Las hipótesis no verificadas se presentan por separado y nunca como conclusiones.
        </p>
        <ol style={{ margin: '0 0 12px 20px' }} className="small">
          {sections.map((s) => <li key={s}>{s}</li>)}
        </ol>
        {inv.counts.pending_hypotheses > 0 && (
          <div className="alert alert-warn"><div>Hay {inv.counts.pending_hypotheses} hipótesis pendientes: aparecerán en la sección de hipótesis como «no verificadas».</div></div>
        )}
        <ErrorBox error={err} />
        {can('reports:generate') && (
          <Button icon={FileText} loading={busy} onClick={generate}>Generar nueva versión</Button>
        )}
      </div>
      <div className="card">
        <h2>Versiones generadas</h2>
        <ErrorBox error={list.error} />
        {list.loading && !list.data ? <Spinner /> : rows.length === 0 ? <Empty title="Aún no se ha generado el informe" /> : (
          <div className="table-wrap">
            <table>
              <thead><tr><th>Versión</th><th>Generado</th><th>Tamaño</th><th></th></tr></thead>
              <tbody>
                {rows.map((r) => (
                  <tr key={r.id}>
                    <td><strong>v{r.version}</strong></td>
                    <td className="small">{fmtDateTime(r.generated_at)}<div className="muted">{r.generated_by || 'Sistema (precarga demostrativa)'}</div></td>
                    <td className="small">{fmtBytes(r.size_bytes)}<div className="mono muted" title="SHA-256">{r.sha256.slice(0, 12)}…</div></td>
                    <td><Button variant="secondary" className="btn-sm" icon={Download} onClick={() => download(r)}>PDF</Button></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </div>
  );
}
