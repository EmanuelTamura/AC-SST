import React, { useState } from 'react';
import { Download, PlugZap, RefreshCw } from 'lucide-react';
import { api } from '../../api';
import { useFetch, useToast } from '../../state';
import { Badge, Button, Empty, ErrorBox, Field, Modal, Select, Spinner, fmtDateTime, useConfirm } from '../../ui';

export default function Integration() {
  const toast = useToast();
  const confirm = useConfirm();
  const st = useFetch(() => api.get('/integrations/idempiere/status'), []);
  const logs = useFetch(() => api.get('/integrations/idempiere/logs'), []);
  const [busy, setBusy] = useState(null);
  const [err, setErr] = useState(null);
  const [empModal, setEmpModal] = useState(false);
  const [companies, setCompanies] = useState([]);
  const [companyId, setCompanyId] = useState('');
  const [detail, setDetail] = useState(null);
  const s = st.data;
  const mock = s?.mode === 'mock';
  const disabled = s?.mode === 'disabled';

  const run = async (key, fn, msg) => {
    setBusy(key);
    setErr(null);
    try {
      const r = await fn();
      toast.ok(msg(r));
    } catch (e) {
      setErr(e);
    } finally {
      setBusy(null);
      st.reload();
      logs.reload();
    }
  };
  const importOrgs = async () => {
    const ok = await confirm({
      title: 'Importar organizaciones',
      message: mock
        ? 'El adaptador de pruebas devolverá organizaciones SIMULADAS, que se registrarán como datos demostrativos (no se mezclan con los reales).'
        : 'Se consultarán las organizaciones (AD_Org) de iDempiere y se crearán o actualizarán las empresas correspondientes.',
      confirmLabel: 'Importar',
    });
    if (ok) run('orgs', () => api.post('/integrations/idempiere/import/organizations'), (r) => `Recibidas ${r.received}: ${r.created} creadas, ${r.updated} actualizadas`);
  };
  const openEmployees = async () => {
    setCompanyId('');
    try {
      const [real, demo] = await Promise.all([api.get('/companies', { dataset: 'real' }), api.get('/companies', { dataset: 'demo' })]);
      setCompanies(mock ? demo.data : [...real.data, ...demo.data]);
    } catch (e) {
      setErr(e);
    }
    setEmpModal(true);
  };
  const importEmployees = () => {
    setEmpModal(false);
    run('emps', () => api.post('/integrations/idempiere/import/employees', { company_id: Number(companyId) }), (r) => `Recibidos ${r.received}: ${r.created} creados, ${r.updated} actualizados, ${r.skipped_duplicates} duplicados omitidos`);
  };

  return (
    <div>
      <div className="page-head">
        <div>
          <h1>Integración con iDempiere</h1>
          <p>Importación de organizaciones y empleados, y exportación de acciones como solicitudes (R_Request) mediante la API REST de iDempiere. Cada intercambio queda registrado.</p>
        </div>
        <Button variant="ghost" icon={RefreshCw} onClick={() => { st.reload(); logs.reload(); }}>Actualizar</Button>
      </div>
      <ErrorBox error={st.error || err} />
      {st.loading && !s ? <Spinner /> : s && (
        <>
          <div className={`alert ${mock || disabled ? 'alert-warn' : 'alert-info'}`}>
            <PlugZap size={18} />
            <div>
              <strong>Modo: {disabled ? 'Deshabilitado' : mock ? 'Adaptador de pruebas (simulado)' : 'REST'}</strong>
              <div>{s.notice || (disabled ? 'Configure IDEMPIERE_MODE en el servidor para habilitar la integración.' : 'Conexión REST configurada. La compatibilidad debe validarse contra su instancia de iDempiere.')}</div>
            </div>
          </div>
          <div className="grid-2">
            <div className="card" style={{ margin: 0 }}>
              <h3>Configuración (solo lectura)</h3>
              <dl className="kv">
                <dt>URL base</dt><dd className="mono">{s.base_url || '—'}</dd>
                <dt>Usuario configurado</dt><dd>{s.user_configured ? 'Sí (credenciales en variables de entorno)' : 'No'}</dd>
                <dt>Contexto</dt><dd className="small">Cliente {s.context.client_id} · Rol {s.context.role_id} · Org {s.context.org_id} · Tipo de solicitud {s.context.request_type_id}</dd>
                <dt>Tablas</dt><dd className="small">{s.tables.organizations} · {s.tables.employees} · {s.tables.requests}</dd>
                <dt>Intercambios</dt><dd>{s.log.total} registrados · {s.log.errors} con error</dd>
              </dl>
            </div>
            <div className="card" style={{ margin: 0 }}>
              <h3>Operaciones</h3>
              <div className="stack">
                <Button variant="secondary" icon={PlugZap} loading={busy === 'test'} disabled={disabled || Boolean(busy)} onClick={() => run('test', () => api.post('/integrations/idempiere/test'), (r) => `Conexión correcta (adaptador ${r.adapter})`)}>Probar conexión</Button>
                <Button variant="secondary" icon={Download} loading={busy === 'orgs'} disabled={disabled || Boolean(busy)} onClick={importOrgs}>Importar organizaciones</Button>
                <Button variant="secondary" icon={Download} loading={busy === 'emps'} disabled={disabled || Boolean(busy)} onClick={openEmployees}>Importar empleados a una empresa</Button>
                <p className="muted small">La exportación de acciones se realiza desde el plan de acción de cada investigación.</p>
              </div>
            </div>
          </div>
        </>
      )}
      <div className="card" style={{ marginTop: 16 }}>
        <h3>Bitácora de intercambios</h3>
        <ErrorBox error={logs.error} />
        {logs.loading && !logs.data ? <Spinner /> : !(logs.data?.data || []).length ? <Empty title="Sin intercambios registrados" /> : (
          <div className="table-wrap">
            <table>
              <thead><tr><th>Fecha</th><th>Adaptador</th><th>Operación</th><th>Endpoint</th><th>HTTP</th><th>Estado</th><th></th></tr></thead>
              <tbody>
                {logs.data.data.map((l) => (
                  <tr key={l.id}>
                    <td className="small">{fmtDateTime(l.created_at)}</td>
                    <td><Badge tone={l.adapter === 'mock' ? 'warn' : 'info'}>{l.adapter === 'mock' ? 'Simulado' : l.adapter}</Badge></td>
                    <td className="small">{l.direction} · {l.entity}{l.local_id ? ` #${l.local_id}` : ''}</td>
                    <td className="mono">{l.method} {l.endpoint}</td>
                    <td className="num">{l.response_status || '—'}</td>
                    <td><Badge tone={l.status === 'ok' ? 'ok' : l.status === 'duplicado' ? 'warn' : 'danger'}>{l.status}</Badge></td>
                    <td><Button variant="ghost" className="btn-sm" onClick={() => setDetail(l)}>Detalle</Button></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
      {empModal && (
        <Modal
          title="Importar empleados"
          onClose={() => setEmpModal(false)}
          footer={<><Button variant="ghost" onClick={() => setEmpModal(false)}>Cancelar</Button><Button disabled={!companyId} onClick={importEmployees}>Importar</Button></>}
        >
          {mock && <div className="alert alert-warn"><div>Con el adaptador de pruebas solo se puede importar a empresas demostrativas.</div></div>}
          <Field label="Empresa destino" required>
            <Select value={companyId} onChange={setCompanyId} placeholder="Seleccione…" options={companies.map((c) => ({ value: c.id, label: `${c.name}${c.is_demo ? ' (demo)' : ''}` }))} />
          </Field>
        </Modal>
      )}
      {detail && (
        <Modal title={`Intercambio #${detail.id}`} size="lg" onClose={() => setDetail(null)}>
          {detail.error && <div className="alert alert-error"><div>{detail.error}</div></div>}
          <Field label="Solicitud"><pre className="mono pre" style={{ background: 'var(--surface-2)', padding: 8, borderRadius: 8 }}>{detail.request_body || '—'}</pre></Field>
          <Field label="Respuesta"><pre className="mono pre" style={{ background: 'var(--surface-2)', padding: 8, borderRadius: 8 }}>{detail.response_body || '—'}</pre></Field>
        </Modal>
      )}
    </div>
  );
}
