import React, { useState } from 'react';
import { ClipboardCheck, ListChecks, Pencil, Plus, Trash2, Upload } from 'lucide-react';
import { api } from '../../api';
import { useAuth, useCatalogs, useFetch, useToast } from '../../state';
import { Badge, Button, Empty, ErrorBox, Spinner, fmtDate, useConfirm } from '../../ui';
import { ActionForm, ActionStatus, FollowupModal, ProgressBar, VerifyModal } from '../actionParts';

export default function Actions({ inv, closed, reloadInv }) {
  const { can } = useAuth();
  const { label } = useCatalogs();
  const toast = useToast();
  const confirm = useConfirm();
  const list = useFetch(() => api.get(`/investigations/${inv.id}/actions`), [inv.id]);
  const causes = useFetch(() => api.get(`/investigations/${inv.id}/causes`), [inv.id]);
  const [form, setForm] = useState(null);
  const [follow, setFollow] = useState(null);
  const [verify, setVerify] = useState(null);
  const writable = can('actions:write') && !closed;
  const rows = list.data?.data || [];
  const advice = list.data?.advice || [];

  const refresh = () => {
    list.reload();
    reloadInv();
  };
  const del = async (a) => {
    if (!(await confirm({ title: 'Eliminar acción', message: `Se eliminará la acción «${a.description}» y su historial de seguimiento.`, confirmLabel: 'Eliminar', danger: true }))) return;
    try {
      await api.del(`/actions/${a.id}`);
      toast.ok('Acción eliminada');
      refresh();
    } catch (e) {
      toast.error(e.message);
    }
  };
  const exportErp = async (a) => {
    if (!(await confirm({ title: 'Enviar a iDempiere', message: `Se registrará la acción como solicitud (R_Request) en el ERP configurado. Cada envío queda en la bitácora de integración.`, confirmLabel: 'Enviar' }))) return;
    try {
      const r = await api.post(`/integrations/idempiere/export/actions/${a.id}`);
      toast.ok(`Enviada al ERP (adaptador ${r.adapter}). ID externo: ${r.external_id}`);
      list.reload();
    } catch (e) {
      toast.error(e.message);
    }
  };

  return (
    <div className="stack">
      <div className="row-between">
        <p className="muted">Medidas correctivas y preventivas ordenadas según la jerarquía de controles, con seguimiento y verificación de eficacia.</p>
        {writable && <Button icon={Plus} onClick={() => setForm({})}>Nueva acción</Button>}
      </div>
      {advice.length > 0 && (
        <div className="alert alert-warn">
          <div>
            <strong>Recomendaciones sobre la jerarquía de controles</strong>
            <ul style={{ margin: '4px 0 0 18px' }}>
              {advice.map((t, i) => <li key={i}>{t}</li>)}
            </ul>
          </div>
        </div>
      )}
      <ErrorBox error={list.error} onRetry={list.reload} />
      {list.loading && !list.data ? <Spinner /> : rows.length === 0 ? (
        <Empty title="Sin acciones">Registre acciones que eliminen o controlen las causas confirmadas.</Empty>
      ) : (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>Acción</th>
                <th>Control</th>
                <th>Responsable</th>
                <th>Plazo</th>
                <th>Avance</th>
                <th>Estado</th>
                <th></th>
              </tr>
            </thead>
            <tbody>
              {rows.map((a) => (
                <tr key={a.id}>
                  <td style={{ maxWidth: 360 }}>
                    <Badge tone={a.action_type === 'correctiva' ? 'info' : 'neutral'}>{a.action_type === 'correctiva' ? 'Correctiva' : 'Preventiva'}</Badge>
                    <div>{a.description}</div>
                    {a.cause_description && <div className="muted small">Causa: {a.cause_description}{a.cause_verification === 'hipotesis' && ' (hipótesis)'}</div>}
                    {a.external_id && <div className="muted small">iDempiere: {a.external_id}</div>}
                  </td>
                  <td className="small">{label('control_level', a.control_level)}</td>
                  <td className="small">{a.responsible_name || '—'}</td>
                  <td className="small">{fmtDate(a.start_date)} → {fmtDate(a.due_date)}</td>
                  <td><ProgressBar value={a.progress} /></td>
                  <td><ActionStatus a={a} /></td>
                  <td>
                    <div className="row" style={{ flexWrap: 'nowrap' }}>
                      <button className="icon-btn" title="Seguimiento" aria-label="Seguimiento" onClick={() => setFollow(a)}><ListChecks size={16} /></button>
                      {can('actions:verify') && a.status === 'implementada' && (
                        <button className="icon-btn" title="Verificar eficacia" aria-label="Verificar eficacia" onClick={() => setVerify(a)}><ClipboardCheck size={16} /></button>
                      )}
                      {writable && !['verificada'].includes(a.status) && (
                        <button className="icon-btn" title="Editar" aria-label="Editar" onClick={() => setForm({ item: a })}><Pencil size={16} /></button>
                      )}
                      {writable && (
                        <button className="icon-btn" title="Eliminar" aria-label="Eliminar" onClick={() => del(a)}><Trash2 size={16} /></button>
                      )}
                      {can('integration:manage') && !a.external_id && (
                        <button className="icon-btn" title="Enviar a iDempiere" aria-label="Enviar a iDempiere" onClick={() => exportErp(a)}><Upload size={16} /></button>
                      )}
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {form && (
        <ActionForm
          inv={inv}
          item={form.item}
          causes={causes.data?.data || []}
          onClose={() => setForm(null)}
          onSaved={() => {
            setForm(null);
            toast.ok('Acción guardada');
            refresh();
          }}
        />
      )}
      {follow && (
        <FollowupModal
          action={follow}
          canFollow={can('actions:followup')}
          onClose={() => setFollow(null)}
          onSaved={() => {
            setFollow(null);
            toast.ok('Avance registrado');
            refresh();
          }}
        />
      )}
      {verify && (
        <VerifyModal
          action={verify}
          onClose={() => setVerify(null)}
          onSaved={() => {
            setVerify(null);
            toast.ok('Verificación registrada');
            refresh();
          }}
        />
      )}
    </div>
  );
}
