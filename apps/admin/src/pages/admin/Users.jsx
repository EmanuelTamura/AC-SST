import React, { useState } from 'react';
import { KeyRound, Pencil, UserPlus } from 'lucide-react';
import { api } from '../../api';
import { useAuth, useFetch, useToast } from '../../state';
import { Badge, Button, ErrorBox, Field, Modal, Select, Spinner, fmtDateTime, useConfirm, useSubmit } from '../../ui';

function UserForm({ item, roles, onClose, onSaved }) {
  const [f, setF] = useState({ email: item?.email || '', full_name: item?.full_name || '', role: item?.role || '', active: item ? item.active : true, password: '' });
  const s = useSubmit();
  const save = async () => {
    try {
      const r = await s.run(() => (item ? api.put(`/users/${item.id}`, f) : api.post('/users', f)));
      onSaved(r);
    } catch {
      /* mostrado */
    }
  };
  const role = roles.find((r) => r.code === f.role);
  return (
    <Modal
      title={item ? 'Editar usuario' : 'Nuevo usuario'}
      onClose={onClose}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>Cancelar</Button>
          <Button loading={s.busy} disabled={!f.full_name.trim() || !f.role || (!item && !f.email.trim())} onClick={save}>Guardar</Button>
        </>
      }
    >
      <ErrorBox error={s.error} />
      <div className="form-grid">
        <Field label="Nombre completo" required error={s.fieldError('full_name')}>
          <input value={f.full_name} onChange={(e) => setF({ ...f, full_name: e.target.value })} />
        </Field>
        <Field label="Correo" required error={s.fieldError('email')}>
          <input type="email" value={f.email} disabled={Boolean(item)} onChange={(e) => setF({ ...f, email: e.target.value })} />
        </Field>
        <Field label="Rol" required error={s.fieldError('role')} hint={role?.description}>
          <Select value={f.role} onChange={(v) => setF({ ...f, role: v })} placeholder="Seleccione…" options={roles.map((r) => ({ code: r.code, label: r.name }))} />
        </Field>
        {item ? (
          <Field label="Estado">
            <label className="check" style={{ marginTop: 8 }}>
              <input type="checkbox" checked={f.active} onChange={(e) => setF({ ...f, active: e.target.checked })} />
              <span>Usuario activo (desactivarlo cierra sus sesiones)</span>
            </label>
          </Field>
        ) : (
          <Field label="Contraseña inicial" error={s.fieldError('password')} hint="Opcional. Si la deja vacía se genera una temporal que se mostrará una sola vez; el usuario deberá cambiarla al ingresar.">
            <input type="password" autoComplete="new-password" value={f.password} onChange={(e) => setF({ ...f, password: e.target.value })} />
          </Field>
        )}
      </div>
    </Modal>
  );
}

function SecretModal({ title, children, onClose }) {
  return (
    <Modal title={title} onClose={onClose} footer={<Button onClick={onClose}>Entendido</Button>}>
      <div className="alert alert-warn"><div>Este dato se muestra una sola vez. Entréguelo al usuario por un canal seguro.</div></div>
      {children}
    </Modal>
  );
}

export default function Users() {
  const { user: me } = useAuth();
  const toast = useToast();
  const confirm = useConfirm();
  const list = useFetch(() => api.get('/users'), []);
  const roles = useFetch(() => api.get('/roles'), []);
  const [form, setForm] = useState(null);
  const [secret, setSecret] = useState(null);

  const resetLink = async (u) => {
    if (!(await confirm({ title: 'Generar enlace de restablecimiento', message: `Se generará un enlace válido por 60 minutos para ${u.full_name}. Los enlaces anteriores quedarán sin efecto.`, confirmLabel: 'Generar' }))) return;
    try {
      const r = await api.post(`/users/${u.id}/reset-link`);
      setSecret({ title: 'Enlace de restablecimiento', value: r.reset_link });
    } catch (e) {
      toast.error(e.message);
    }
  };

  const roleList = roles.data?.data || [];
  return (
    <div>
      <div className="page-head">
        <div>
          <h1>Usuarios y roles</h1>
          <p>Los permisos de cada rol se validan en el servidor. Supervisores y auditores solo ven las investigaciones que se les autorizan.</p>
        </div>
        <Button icon={UserPlus} onClick={() => setForm({})} disabled={!roleList.length}>Nuevo usuario</Button>
      </div>
      <ErrorBox error={list.error || roles.error} onRetry={list.reload} />
      {list.loading && !list.data ? <Spinner /> : (
        <div className="table-wrap">
          <table>
            <thead><tr><th>Nombre</th><th>Correo</th><th>Rol</th><th>Estado</th><th>Último acceso</th><th></th></tr></thead>
            <tbody>
              {(list.data?.data || []).map((u) => (
                <tr key={u.id}>
                  <td>{u.full_name}{u.id === me.id && <span className="muted small"> (usted)</span>}</td>
                  <td className="small">{u.email}</td>
                  <td>{u.role_name}</td>
                  <td>
                    <Badge tone={u.active ? 'ok' : 'muted'}>{u.active ? 'Activo' : 'Inactivo'}</Badge>
                    {u.must_change_password && <Badge tone="warn">Debe cambiar contraseña</Badge>}
                  </td>
                  <td className="small">{fmtDateTime(u.last_login_at)}</td>
                  <td>
                    <div className="row" style={{ flexWrap: 'nowrap' }}>
                      <button className="icon-btn" title="Editar" aria-label="Editar" onClick={() => setForm({ item: u })}><Pencil size={16} /></button>
                      <button className="icon-btn" title="Generar enlace de restablecimiento" aria-label="Generar enlace de restablecimiento" onClick={() => resetLink(u)}><KeyRound size={16} /></button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {roleList.length > 0 && (
        <div className="card" style={{ marginTop: 16 }}>
          <h3>Roles y permisos</h3>
          <div className="grid-2">
            {roleList.map((r) => (
              <div key={r.code} className="list-item">
                <strong>{r.name}</strong>
                <span className="muted small">{r.description}</span>
                <div>{r.permissions.map((p) => <Badge key={p}>{p}</Badge>)}</div>
              </div>
            ))}
          </div>
        </div>
      )}
      {form && (
        <UserForm
          item={form.item}
          roles={roleList}
          onClose={() => setForm(null)}
          onSaved={(r) => {
            setForm(null);
            toast.ok('Usuario guardado');
            list.reload();
            if (r?.temporary_password) setSecret({ title: 'Contraseña temporal', value: r.temporary_password });
          }}
        />
      )}
      {secret && (
        <SecretModal title={secret.title} onClose={() => setSecret(null)}>
          <div className="mono" style={{ padding: 10, background: 'var(--surface-2)', borderRadius: 8, userSelect: 'all' }}>{secret.value}</div>
        </SecretModal>
      )}
    </div>
  );
}
