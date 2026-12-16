import React, { useEffect, useState } from 'react';
import { Pencil, Plus, Trash2 } from 'lucide-react';
import { api } from '../../api';
import { useAuth, useDataset, useFetch, useToast } from '../../state';
import { Badge, Button, Empty, ErrorBox, Field, Modal, Select, Spinner, fmtDate, isoDate, useConfirm, useSubmit } from '../../ui';

// Formulario genérico para entidades simples.
function EntityForm({ title, fields, initial, onClose, onSubmit }) {
  const [f, setF] = useState(initial);
  const s = useSubmit();
  const missing = fields.some((x) => x.required && !String(f[x.key] ?? '').trim());
  const save = async () => {
    try {
      await s.run(() => onSubmit(f));
    } catch {
      /* mostrado */
    }
  };
  return (
    <Modal
      title={title}
      onClose={onClose}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>Cancelar</Button>
          <Button loading={s.busy} disabled={missing} onClick={save}>Guardar</Button>
        </>
      }
    >
      <ErrorBox error={s.error} />
      <div className="form-grid">
        {fields.map((x) => (
          <Field key={x.key} label={x.label} required={x.required} wide={x.wide} error={s.fieldError(x.key)} hint={x.hint}>
            {x.options ? (
              <Select value={f[x.key]} onChange={(v) => setF({ ...f, [x.key]: v })} placeholder={x.placeholder ?? 'Seleccione…'} options={x.options} />
            ) : x.type === 'textarea' ? (
              <textarea rows={2} value={f[x.key]} onChange={(e) => setF({ ...f, [x.key]: e.target.value })} />
            ) : (
              <input type={x.type || 'text'} value={f[x.key]} onChange={(e) => setF({ ...f, [x.key]: e.target.value })} />
            )}
          </Field>
        ))}
      </div>
    </Modal>
  );
}

export default function Organizations() {
  const { can } = useAuth();
  const { dataset, isDemo } = useDataset();
  const toast = useToast();
  const confirm = useConfirm();
  const companies = useFetch(() => api.get('/companies', { dataset }), [dataset]);
  const [sel, setSel] = useState(null);
  const [form, setForm] = useState(null);
  const list = companies.data?.data || [];
  const company = list.find((c) => c.id === sel) || null;
  useEffect(() => {
    if (list.length && !list.some((c) => c.id === sel)) setSel(list[0].id);
    if (!list.length) setSel(null);
  }, [companies.data]); // eslint-disable-line react-hooks/exhaustive-deps

  const areas = useFetch(() => (sel ? api.get(`/companies/${sel}/areas`) : Promise.resolve({ data: [] })), [sel]);
  const workers = useFetch(() => (sel ? api.get(`/companies/${sel}/workers`) : Promise.resolve({ data: [] })), [sel]);
  const manageOrgs = can('orgs:manage');
  const manageWorkers = can('workers:manage');

  const remove = async (what, path, name, reload) => {
    if (!(await confirm({ title: `Eliminar ${what}`, message: `Se eliminará «${name}». Esta acción no se puede deshacer.`, confirmLabel: 'Eliminar', danger: true }))) return;
    try {
      await api.del(path);
      toast.ok('Eliminado');
      reload();
    } catch (e) {
      toast.error(e.message);
    }
  };

  const companyFields = [
    { key: 'name', label: 'Razón social', required: true },
    { key: 'tax_id', label: 'Identificador tributario (RUC/NIT)' },
    { key: 'sector', label: 'Sector económico' },
    { key: 'address', label: 'Dirección', wide: true },
  ];
  const areaFields = [
    { key: 'name', label: 'Nombre del área', required: true },
    { key: 'description', label: 'Descripción', type: 'textarea', wide: true },
  ];
  const workerFields = [
    { key: 'full_name', label: 'Nombre completo', required: true },
    { key: 'document_number', label: 'Documento de identidad', required: true },
    { key: 'job_title', label: 'Cargo' },
    { key: 'area_id', label: 'Área', options: (areas.data?.data || []).map((a) => ({ value: a.id, label: a.name })), placeholder: 'Sin área' },
    { key: 'birth_date', label: 'Fecha de nacimiento', type: 'date' },
    { key: 'hire_date', label: 'Fecha de ingreso', type: 'date' },
    { key: 'phone', label: 'Teléfono' },
  ];

  const submitWorker = (item) => async (f) => {
    const body = { ...f, area_id: f.area_id ? Number(f.area_id) : null };
    await (item ? api.put(`/workers/${item.id}`, body) : api.post(`/companies/${sel}/workers`, body));
    setForm(null);
    toast.ok('Trabajador guardado');
    workers.reload();
  };

  return (
    <div>
      <div className="page-head">
        <div>
          <h1>Empresas, áreas y trabajadores</h1>
          <p>
            Los datos personales de los trabajadores solo son visibles para roles autorizados.
            {isDemo && ' Está viendo la empresa FICTICIA del caso demostrativo (no puede eliminarse).'}
          </p>
        </div>
        {manageOrgs && !isDemo && (
          <Button icon={Plus} onClick={() => setForm({ kind: 'company' })}>Nueva empresa</Button>
        )}
      </div>
      <ErrorBox error={companies.error} onRetry={companies.reload} />
      {companies.loading && !companies.data ? <Spinner /> : list.length === 0 ? (
        <Empty title="No hay empresas registradas">{manageOrgs ? 'Registre una empresa o impórtela desde iDempiere.' : 'Solicite a un administrador que registre las empresas.'}</Empty>
      ) : (
        <>
          <div className="row" style={{ marginBottom: 14 }}>
            <Field label="Empresa">
              <Select value={sel ?? ''} onChange={(v) => setSel(Number(v))} options={list.map((c) => ({ value: c.id, label: c.name }))} />
            </Field>
          </div>
          {company && (
            <div className="card">
              <div className="row-between">
                <h2>{company.name} {company.is_demo && <Badge tone="demo">FICTICIA</Badge>}</h2>
                {manageOrgs && (
                  <div className="row">
                    <Button variant="secondary" icon={Pencil} onClick={() => setForm({ kind: 'company', item: company })}>Editar</Button>
                    {!company.is_demo && (
                      <Button variant="ghost" icon={Trash2} onClick={() => remove('empresa', `/companies/${company.id}`, company.name, companies.reload)}>Eliminar</Button>
                    )}
                  </div>
                )}
              </div>
              <dl className="kv">
                <dt>Identificador tributario</dt><dd>{company.tax_id || '—'}</dd>
                <dt>Sector</dt><dd>{company.sector || '—'}</dd>
                <dt>Dirección</dt><dd>{company.address || '—'}</dd>
                {company.external_id && (<><dt>ID iDempiere</dt><dd>{company.external_id}</dd></>)}
              </dl>
            </div>
          )}
          <div className="grid-2" style={{ alignItems: 'start', marginTop: 16 }}>
            <div className="card" style={{ margin: 0 }}>
              <div className="row-between">
                <h2>Áreas</h2>
                {manageOrgs && <Button variant="secondary" icon={Plus} onClick={() => setForm({ kind: 'area' })}>Nueva área</Button>}
              </div>
              <ErrorBox error={areas.error} />
              {(areas.data?.data || []).length === 0 ? <div className="muted small">Sin áreas.</div> : areas.data.data.map((a) => (
                <div key={a.id} className="list-item row-between">
                  <span><strong>{a.name}</strong>{a.description && <div className="muted small">{a.description}</div>}</span>
                  {manageOrgs && (
                    <div className="row">
                      <button className="icon-btn" aria-label="Editar" title="Editar" onClick={() => setForm({ kind: 'area', item: a })}><Pencil size={15} /></button>
                      <button className="icon-btn" aria-label="Eliminar" title="Eliminar" onClick={() => remove('área', `/areas/${a.id}`, a.name, areas.reload)}><Trash2 size={15} /></button>
                    </div>
                  )}
                </div>
              ))}
            </div>
            <div className="card" style={{ margin: 0 }}>
              <div className="row-between">
                <h2>Trabajadores</h2>
                {manageWorkers && <Button variant="secondary" icon={Plus} onClick={() => setForm({ kind: 'worker' })}>Nuevo trabajador</Button>}
              </div>
              <ErrorBox error={workers.error} />
              {(workers.data?.data || []).length === 0 ? <div className="muted small">Sin trabajadores.</div> : (
                <div className="table-wrap">
                  <table>
                    <thead><tr><th>Nombre</th><th>Documento</th><th>Cargo / área</th><th>Ingreso</th><th></th></tr></thead>
                    <tbody>
                      {workers.data.data.map((w) => (
                        <tr key={w.id}>
                          <td>{w.full_name}{w.restricted && <div className="muted small">Datos restringidos</div>}</td>
                          <td className="small">{w.document_number}</td>
                          <td className="small">{w.job_title || '—'}<div className="muted">{w.area_name || ''}</div></td>
                          <td className="small">{fmtDate(w.hire_date)}</td>
                          <td>
                            {manageWorkers && !w.restricted && (
                              <div className="row" style={{ flexWrap: 'nowrap' }}>
                                <button className="icon-btn" aria-label="Editar" title="Editar" onClick={() => setForm({ kind: 'worker', item: w })}><Pencil size={15} /></button>
                                <button className="icon-btn" aria-label="Eliminar" title="Eliminar" onClick={() => remove('trabajador', `/workers/${w.id}`, w.full_name, workers.reload)}><Trash2 size={15} /></button>
                              </div>
                            )}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
          </div>
        </>
      )}

      {form?.kind === 'company' && (
        <EntityForm
          title={form.item ? 'Editar empresa' : 'Nueva empresa'}
          fields={companyFields}
          initial={{ name: form.item?.name || '', tax_id: form.item?.tax_id || '', sector: form.item?.sector || '', address: form.item?.address || '' }}
          onClose={() => setForm(null)}
          onSubmit={async (f) => {
            const r = form.item ? await api.put(`/companies/${form.item.id}`, f) : await api.post('/companies', f);
            setForm(null);
            toast.ok('Empresa guardada');
            companies.reload();
            if (r?.data?.id) setSel(r.data.id);
          }}
        />
      )}
      {form?.kind === 'area' && (
        <EntityForm
          title={form.item ? 'Editar área' : 'Nueva área'}
          fields={areaFields}
          initial={{ name: form.item?.name || '', description: form.item?.description || '' }}
          onClose={() => setForm(null)}
          onSubmit={async (f) => {
            await (form.item ? api.put(`/areas/${form.item.id}`, f) : api.post(`/companies/${sel}/areas`, f));
            setForm(null);
            toast.ok('Área guardada');
            areas.reload();
          }}
        />
      )}
      {form?.kind === 'worker' && (
        <EntityForm
          title={form.item ? 'Editar trabajador' : 'Nuevo trabajador'}
          fields={workerFields}
          initial={{
            full_name: form.item?.full_name || '',
            document_number: form.item?.document_number || '',
            job_title: form.item?.job_title || '',
            area_id: form.item?.area_id ? String(form.item.area_id) : '',
            birth_date: isoDate(form.item?.birth_date),
            hire_date: isoDate(form.item?.hire_date),
            phone: form.item?.phone || '',
          }}
          onClose={() => setForm(null)}
          onSubmit={submitWorker(form.item)}
        />
      )}
    </div>
  );
}
