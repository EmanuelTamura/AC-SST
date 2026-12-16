import React, { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { Pencil, Save, Trash2, UserPlus, X } from 'lucide-react';
import { api } from '../../api';
import { useAuth, useCatalogs, useFetch, useToast } from '../../state';
import { Button, ErrorBox, Field, Select, StatusBadge, fmtDate, fmtDateTime, useConfirm, useSubmit } from '../../ui';

const statusActions = {
  abierta: [{ to: 'en_analisis', label: 'Iniciar análisis' }],
  en_analisis: [
    { to: 'en_revision', label: 'Enviar a revisión' },
    { to: 'abierta', label: 'Regresar a abierta' },
  ],
  en_revision: [
    { to: 'cerrada', label: 'Cerrar investigación' },
    { to: 'en_analisis', label: 'Regresar a análisis' },
  ],
  cerrada: [{ to: 'en_revision', label: 'Reabrir investigación', reason: true }],
};

function AccidentData({ a }) {
  const { label } = useCatalogs();
  const w = a.worker;
  return (
    <dl className="kv">
      <dt>Fecha y hora</dt>
      <dd>{fmtDateTime(a.occurred_at)}</dd>
      <dt>Empresa / área</dt>
      <dd>
        {a.company_name} — {a.area_name || 'sin área'}
      </dd>
      <dt>Lugar específico</dt>
      <dd>{a.specific_location || '—'}</dd>
      <dt>Puesto</dt>
      <dd>{a.job_position || '—'}</dd>
      <dt>Trabajador</dt>
      <dd>
        {w ? (
          <>
            {w.full_name} · Doc. {w.document_number}
            {w.restricted && <div className="muted small">Datos personales restringidos para su rol.</div>}
            {!w.restricted && w.hire_date && <div className="muted small">Ingreso: {fmtDate(w.hire_date)}</div>}
          </>
        ) : (
          'No registrado'
        )}
      </dd>
      <dt>Relato</dt>
      <dd className="pre">{a.narrative}</dd>
      <dt>Actividad</dt>
      <dd className="pre">{a.activity || '—'}</dd>
      <dt>Equipos / materiales</dt>
      <dd className="pre">{a.equipment || '—'}</dd>
      <dt>Entorno</dt>
      <dd className="pre">{a.environment_conditions || '—'}</dd>
      <dt>Secuencia</dt>
      <dd className="pre">{a.event_sequence || '—'}</dd>
      <dt>Testigos</dt>
      <dd className="pre">{a.witnesses || '—'}</dd>
      <dt>Tipo</dt>
      <dd>{label('accident_type', a.accident_type)}</dd>
      <dt>Gravedad</dt>
      <dd>{label('severity', a.severity)}</dd>
      <dt>Lesión / parte</dt>
      <dd>
        {label('injury_type', a.injury_type)} · {label('body_part', a.body_part)}
      </dd>
      <dt>Días de descanso</dt>
      <dd>{a.rest_days}</dd>
    </dl>
  );
}

function InvestigationForm({ inv, closed, reloadInv }) {
  const { can } = useAuth();
  const toast = useToast();
  const [edit, setEdit] = useState(false);
  const [users, setUsers] = useState([]);
  const [f, setF] = useState({});
  const s = useSubmit();
  useEffect(() => {
    if (edit) api.get('/users/directory').then((r) => setUsers(r.data.filter((u) => u.role === 'investigator' || u.role === 'admin'))).catch(() => {});
  }, [edit]);
  const start = () => {
    setF({
      lead_investigator_id: inv.lead_investigator_id ? String(inv.lead_investigator_id) : '',
      team: inv.team,
      facts_reconstruction: inv.facts_reconstruction,
      contributing_factors: inv.contributing_factors,
      conclusions: inv.conclusions,
      recommendations: inv.recommendations,
    });
    s.setError(null);
    setEdit(true);
  };
  const save = async () => {
    try {
      await s.run(() =>
        api.put(`/investigations/${inv.id}`, { ...f, lead_investigator_id: f.lead_investigator_id ? Number(f.lead_investigator_id) : null })
      );
      toast.ok('Investigación actualizada');
      setEdit(false);
      reloadInv();
    } catch {
      /* mostrado */
    }
  };
  const ta = (k, rows = 4) => <textarea rows={rows} value={f[k] || ''} onChange={(e) => setF({ ...f, [k]: e.target.value })} />;
  const fields = [
    ['facts_reconstruction', 'Reconstrucción de los hechos'],
    ['contributing_factors', 'Factores contribuyentes'],
    ['conclusions', 'Conclusiones (solo causas verificadas)'],
    ['recommendations', 'Recomendaciones'],
  ];
  return (
    <div className="card">
      <div className="row-between">
        <h2>Desarrollo de la investigación</h2>
        {!edit && can('investigations:write') && !closed && (
          <Button variant="secondary" icon={Pencil} onClick={start}>
            Editar
          </Button>
        )}
      </div>
      {edit ? (
        <div className="stack">
          <ErrorBox error={s.error} />
          <div className="form-grid">
            <Field label="Investigador líder">
              <Select value={f.lead_investigator_id} onChange={(v) => setF({ ...f, lead_investigator_id: v })} placeholder="Sin asignar" options={users.map((u) => ({ value: u.id, label: u.full_name }))} />
            </Field>
            <Field label="Equipo investigador">{ta('team', 2)}</Field>
            {fields.map(([k, l]) => (
              <Field key={k} label={l} wide error={s.fieldError(k)}>
                {ta(k)}
              </Field>
            ))}
          </div>
          <div className="row">
            <Button icon={Save} loading={s.busy} onClick={save}>
              Guardar
            </Button>
            <Button variant="ghost" icon={X} onClick={() => setEdit(false)}>
              Cancelar
            </Button>
          </div>
        </div>
      ) : (
        <dl className="kv">
          <dt>Equipo</dt>
          <dd className="pre">{inv.team || '—'}</dd>
          {fields.map(([k, l]) => (
            <React.Fragment key={k}>
              <dt>{l}</dt>
              <dd className="pre">{inv[k] || <span className="muted">Pendiente</span>}</dd>
            </React.Fragment>
          ))}
        </dl>
      )}
    </div>
  );
}

function StatusPanel({ inv, reloadInv }) {
  const { can } = useAuth();
  const { label } = useCatalogs();
  const toast = useToast();
  const confirm = useConfirm();
  const [busy, setBusy] = useState(null);
  const [err, setErr] = useState(null);
  const c = inv.counts;
  const change = async (t) => {
    const res = await confirm({
      title: t.label,
      message: `El estado pasará de «${label('investigation_status', inv.status)}» a «${label('investigation_status', t.to)}».`,
      confirmLabel: t.label,
      input: t.reason ? { label: 'Motivo de la reapertura', required: true } : undefined,
    });
    if (!res) return;
    setBusy(t.to);
    setErr(null);
    try {
      await api.post(`/investigations/${inv.id}/status`, { status: t.to, reason: typeof res === 'string' ? res : '' });
      toast.ok('Estado actualizado');
      reloadInv();
    } catch (e) {
      setErr(e);
    } finally {
      setBusy(null);
    }
  };
  const checks = [
    [c.analyses > 0, `${c.analyses} análisis causal(es)`],
    [c.confirmed_causes > 0, `${c.confirmed_causes} causa(s) confirmada(s) de ${c.causes}`],
    [Boolean(inv.conclusions?.trim()), 'Conclusiones redactadas'],
    [c.actions > 0, `${c.actions} acción(es) en el plan`],
  ];
  return (
    <div className="card">
      <h2>Estado y requisitos de cierre</h2>
      <div className="row" style={{ marginBottom: 10 }}>
        <StatusBadge code={inv.status} label={label('investigation_status', inv.status)} />
        <span className="muted small">Iniciada {fmtDate(inv.started_at)}</span>
      </div>
      <ul style={{ listStyle: 'none', display: 'flex', flexDirection: 'column', gap: 4, marginBottom: 12 }}>
        {checks.map(([ok, t]) => (
          <li key={t} className="small">
            <StatusBadge code={ok ? 'confirmada' : 'pendiente'} label={ok ? 'Cumple' : 'Pendiente'} /> {t}
          </li>
        ))}
        {c.pending_hypotheses > 0 && (
          <li className="small">
            <StatusBadge code="hipotesis" label="Aviso" /> {c.pending_hypotheses} hipótesis sin verificar: no se incluirán como conclusiones.
          </li>
        )}
      </ul>
      <ErrorBox error={err} />
      {can('investigations:write') && (
        <div className="row">
          {(statusActions[inv.status] || []).map((t) => (
            <Button key={t.to} variant={t.to === 'cerrada' ? 'primary' : 'ghost'} loading={busy === t.to} onClick={() => change(t)}>
              {t.label}
            </Button>
          ))}
        </div>
      )}
    </div>
  );
}

function AccessPanel({ inv }) {
  const toast = useToast();
  const confirm = useConfirm();
  const list = useFetch(() => api.get(`/investigations/${inv.id}/access`), [inv.id]);
  const [users, setUsers] = useState([]);
  const [sel, setSel] = useState('');
  const [err, setErr] = useState(null);
  useEffect(() => {
    api.get('/users/directory').then((r) => setUsers(r.data.filter((u) => u.role === 'supervisor' || u.role === 'auditor'))).catch(() => {});
  }, []);
  const granted = list.data?.data || [];
  const available = users.filter((u) => !granted.some((g) => g.user_id === u.id));
  const grant = async () => {
    setErr(null);
    try {
      await api.post(`/investigations/${inv.id}/access`, { user_id: Number(sel) });
      setSel('');
      toast.ok('Acceso concedido');
      list.reload();
    } catch (e) {
      setErr(e);
    }
  };
  const revoke = async (g) => {
    if (!(await confirm({ title: 'Revocar acceso', message: `${g.full_name} dejará de ver esta investigación.`, confirmLabel: 'Revocar', danger: true }))) return;
    try {
      await api.del(`/investigations/${inv.id}/access/${g.user_id}`);
      toast.ok('Acceso revocado');
      list.reload();
    } catch (e) {
      setErr(e);
    }
  };
  return (
    <div className="card">
      <h2>Acceso de supervisores y auditores</h2>
      <p className="muted small" style={{ marginBottom: 10 }}>
        Administradores e investigadores ven todas las investigaciones. Supervisores y auditores solo las que se les autorizan aquí.
      </p>
      <ErrorBox error={err || list.error} />
      {granted.length === 0 ? (
        <div className="muted small">Ningún supervisor o auditor tiene acceso.</div>
      ) : (
        granted.map((g) => (
          <div key={g.user_id} className="row-between list-item">
            <span>
              {g.full_name} <span className="muted small">({g.email})</span>
            </span>
            <Button variant="ghost" className="btn-sm" icon={Trash2} onClick={() => revoke(g)}>
              Revocar
            </Button>
          </div>
        ))
      )}
      {available.length > 0 && (
        <div className="row" style={{ marginTop: 10 }}>
          <Select value={sel} onChange={setSel} placeholder="Seleccione usuario…" options={available.map((u) => ({ value: u.id, label: `${u.full_name} (${u.role === 'auditor' ? 'auditor' : 'supervisor'})` }))} style={{ maxWidth: 320 }} />
          <Button icon={UserPlus} disabled={!sel} onClick={grant}>
            Conceder acceso
          </Button>
        </div>
      )}
    </div>
  );
}

export default function Summary({ inv, accident, closed, reloadInv }) {
  const { can, user } = useAuth();
  const nav = useNavigate();
  const confirm = useConfirm();
  const toast = useToast();
  const del = async () => {
    const ok = await confirm({
      title: 'Eliminar accidente',
      message: `Se eliminará definitivamente el accidente ${accident.code} con su investigación, análisis, acciones e informes. Esta acción no se puede deshacer.`,
      confirmLabel: 'Eliminar definitivamente',
      danger: true,
    });
    if (!ok) return;
    try {
      await api.del(`/accidents/${accident.id}`);
      toast.ok('Accidente eliminado');
      nav('/accidentes');
    } catch (e) {
      toast.error(e.message);
    }
  };
  return (
    <div className="grid-2" style={{ alignItems: 'start' }}>
      <div>
        <div className="card">
          <div className="row-between">
            <h2>Datos del accidente</h2>
            <div className="row">
              {can('accidents:write') && !closed && (
                <Button variant="secondary" icon={Pencil} onClick={() => nav(`/accidentes/${accident.id}/editar`)}>
                  Editar
                </Button>
              )}
              {user.role === 'admin' && (
                <Button variant="ghost" icon={Trash2} onClick={del}>
                  Eliminar
                </Button>
              )}
            </div>
          </div>
          <AccidentData a={accident} />
        </div>
      </div>
      <div>
        <StatusPanel inv={inv} reloadInv={reloadInv} />
        <InvestigationForm inv={inv} closed={closed} reloadInv={reloadInv} />
        {can('investigations:grant_access') && <AccessPanel inv={inv} />}
      </div>
    </div>
  );
}

