import React, { useCallback, useEffect, useState } from 'react';
import { api, setUnauthorizedHandler } from './api';

// AC-SST Campo: registro rápido de accidentes y captura de evidencias desde el lugar del suceso.
// El análisis causal completo se realiza en la aplicación web (/admin/).

const fmt = (s) => (s ? new Date(s).toLocaleString('es-PE', { dateStyle: 'short', timeStyle: 'short' }) : '—');
const localNow = () => {
  const d = new Date();
  const p = (n) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`;
};

function ErrorMsg({ error }) {
  if (!error) return null;
  return (
    <div className="msg msg-error" role="alert">
      {error.message}
      {error.fields && (
        <ul>
          {Object.values(error.fields).map((v) => (
            <li key={v}>{v}</li>
          ))}
        </ul>
      )}
    </div>
  );
}

function Login({ onDone }) {
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState(null);
  const submit = async (e) => {
    e.preventDefault();
    setBusy(true);
    setErr(null);
    try {
      await api.post('/auth/login', { email: email.trim(), password });
      onDone();
    } catch (x) {
      setErr(x);
    } finally {
      setBusy(false);
    }
  };
  return (
    <form className="screen login" onSubmit={submit}>
      <div className="logo">AC-SST</div>
      <p className="muted">Registro en campo de accidentes laborales</p>
      <ErrorMsg error={err} />
      <label>
        Correo electrónico
        <input type="email" autoComplete="username" value={email} onChange={(e) => setEmail(e.target.value)} required />
      </label>
      <label>
        Contraseña
        <input type="password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} required />
      </label>
      <button className="btn" disabled={busy || !email || !password}>{busy ? 'Ingresando…' : 'Ingresar'}</button>
      <a className="small" href="/admin/recuperar">¿Olvidó su contraseña?</a>
    </form>
  );
}

function NewAccident({ dataset, catalogs, onCancel, onCreated }) {
  const [companies, setCompanies] = useState([]);
  const [areas, setAreas] = useState([]);
  const [f, setF] = useState({ occurred_at: localNow(), company_id: '', area_id: '', specific_location: '', narrative: '', accident_type: '', severity: '', rest_days: 0 });
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState(null);
  useEffect(() => {
    api.get('/companies', { dataset }).then((r) => {
      setCompanies(r.data);
      if (r.data.length === 1) setF((x) => ({ ...x, company_id: String(r.data[0].id) }));
    }).catch(setErr);
  }, [dataset]);
  useEffect(() => {
    setAreas([]);
    if (f.company_id) api.get(`/companies/${f.company_id}/areas`).then((r) => setAreas(r.data)).catch(() => {});
  }, [f.company_id]);
  const set = (k) => (e) => setF({ ...f, [k]: e.target.value });
  const valid = f.company_id && f.accident_type && f.severity && f.narrative.trim().length >= 30;
  const submit = async (e) => {
    e.preventDefault();
    setBusy(true);
    setErr(null);
    try {
      const r = await api.post('/accidents', {
        ...f,
        occurred_at: new Date(f.occurred_at).toISOString(),
        company_id: Number(f.company_id),
        area_id: f.area_id ? Number(f.area_id) : null,
        rest_days: Number(f.rest_days) || 0,
      });
      onCreated(r.data.investigation_id);
    } catch (x) {
      setErr(x);
    } finally {
      setBusy(false);
    }
  };
  const opts = (cat) => (catalogs?.[cat] || []).map((o) => <option key={o.code} value={o.code}>{o.label}</option>);
  return (
    <form className="screen" onSubmit={submit}>
      <div className="bar">
        <button type="button" className="link" onClick={onCancel}>← Volver</button>
        <h1>Registrar accidente</h1>
      </div>
      {dataset === 'demo' && <div className="msg msg-warn">Se registrará en el conjunto DEMOSTRATIVO (datos ficticios).</div>}
      <ErrorMsg error={err} />
      {!companies.length && <div className="msg msg-warn">No hay empresas registradas en este conjunto de datos.</div>}
      <label>Fecha y hora *<input type="datetime-local" value={f.occurred_at} max={localNow()} onChange={set('occurred_at')} required /></label>
      <label>Empresa *
        <select value={f.company_id} onChange={(e) => setF({ ...f, company_id: e.target.value, area_id: '' })} required>
          <option value="">Seleccione…</option>
          {companies.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
        </select>
      </label>
      <label>Área
        <select value={f.area_id} onChange={set('area_id')}>
          <option value="">Sin área específica</option>
          {areas.map((a) => <option key={a.id} value={a.id}>{a.name}</option>)}
        </select>
      </label>
      <label>Lugar específico<input value={f.specific_location} onChange={set('specific_location')} /></label>
      <label>Tipo de accidente *<select value={f.accident_type} onChange={set('accident_type')} required><option value="">Seleccione…</option>{opts('accident_type')}</select></label>
      <label>Gravedad *<select value={f.severity} onChange={set('severity')} required><option value="">Seleccione…</option>{opts('severity')}</select></label>
      <label>Días de descanso médico<input type="number" min="0" max="3650" value={f.rest_days} onChange={set('rest_days')} /></label>
      <label>¿Qué ocurrió? * <span className="hint">Mínimo 30 caracteres. Describa los hechos sin atribuir culpas.</span>
        <textarea rows="5" value={f.narrative} onChange={set('narrative')} required />
        <span className="hint">{f.narrative.trim().length} caracteres</span>
      </label>
      <button className="btn" disabled={busy || !valid}>{busy ? 'Guardando…' : 'Guardar y abrir investigación'}</button>
    </form>
  );
}

function Detail({ id, catalogs, canUpload, onBack, globalBanner }) {
  const [inv, setInv] = useState(null);
  const [ev, setEv] = useState([]);
  const [err, setErr] = useState(null);
  const [file, setFile] = useState(null);
  const [kind, setKind] = useState('fotografia');
  const [title, setTitle] = useState('');
  const [busy, setBusy] = useState(false);
  const [ok, setOk] = useState('');
  const load = useCallback(() => {
    api.get(`/investigations/${id}`).then((r) => setInv(r.data)).catch(setErr);
    api.get(`/investigations/${id}/evidence`).then((r) => setEv(r.data)).catch(() => setEv([]));
  }, [id]);
  useEffect(load, [load]);
  const upload = async (e) => {
    e.preventDefault();
    if (!file) return;
    setBusy(true);
    setErr(null);
    setOk('');
    try {
      const fd = new FormData();
      fd.append('file', file);
      fd.append('kind', kind);
      fd.append('title', title.trim() || file.name);
      fd.append('collected_at', new Date().toISOString().slice(0, 10));
      await api.upload(`/investigations/${id}/evidence`, fd);
      setOk('Evidencia cargada correctamente.');
      setFile(null);
      setTitle('');
      e.target.reset();
      load();
    } catch (x) {
      setErr(x);
    } finally {
      setBusy(false);
    }
  };
  const label = (cat, code) => catalogs?.[cat]?.find((x) => x.code === code)?.label || code;
  return (
    <div className="screen">
      <div className="bar">
        <button className="link" onClick={onBack}>← Volver</button>
        <h1>{inv ? inv.accident_code : 'Investigación'}</h1>
      </div>
      {inv?.is_demo && !globalBanner && <div className="demo">CASO DEMOSTRATIVO — DATOS FICTICIOS</div>}
      <ErrorMsg error={err} />
      {inv && (
        <div className="card">
          <div><strong>{inv.company_name}</strong></div>
          <div className="muted small">{fmt(inv.occurred_at)} · {label('investigation_status', inv.status)}</div>
          <div className="small">{inv.counts.evidence} evidencias · {inv.counts.analyses} análisis · {inv.counts.actions} acciones</div>
          <a className="small" href={`/admin/investigaciones/${id}`}>Abrir el expediente completo en la aplicación web →</a>
        </div>
      )}
      {canUpload && inv && inv.status !== 'cerrada' && (
        <form className="card" onSubmit={upload}>
          <h2>Agregar evidencia</h2>
          {ok && <div className="msg msg-ok">{ok}</div>}
          <label>Fotografía o archivo *
            <input type="file" accept="image/*,.pdf,.txt,.mp4,.mp3,.m4a,.wav,.doc,.docx" capture="environment" onChange={(e) => setFile(e.target.files?.[0] || null)} />
          </label>
          <label>Tipo<select value={kind} onChange={(e) => setKind(e.target.value)}>{(catalogs?.evidence_kind || []).map((o) => <option key={o.code} value={o.code}>{o.label}</option>)}</select></label>
          <label>Título<input value={title} onChange={(e) => setTitle(e.target.value)} placeholder="Ej.: vista general del lugar" /></label>
          <button className="btn" disabled={!file || busy}>{busy ? 'Cargando…' : 'Cargar evidencia'}</button>
        </form>
      )}
      <h2>Evidencias</h2>
      {ev.length === 0 ? <div className="muted small">Sin evidencias.</div> : ev.map((e) => (
        <div key={e.id} className="item">
          <strong>{e.title}</strong>
          <span className="muted small">{label('evidence_kind', e.kind)} · {e.file_name}</span>
        </div>
      ))}
    </div>
  );
}

export default function App() {
  const [me, setMe] = useState(undefined);
  const [catalogs, setCatalogs] = useState(null);
  const [dataset, setDatasetState] = useState(() => localStorage.getItem('acsst.dataset') || 'real');
  const [view, setView] = useState({ name: 'list' });
  const [list, setList] = useState(null);
  const [err, setErr] = useState(null);
  const [q, setQ] = useState('');

  const loadMe = useCallback(() => {
    api.get('/auth/me').then(setMe).catch(() => setMe(null));
  }, []);
  useEffect(() => {
    setUnauthorizedHandler(() => setMe(null));
    loadMe();
  }, [loadMe]);
  useEffect(() => {
    if (!me) return;
    api.get('/catalogs').then(setCatalogs).catch(() => {});
  }, [me]);
  useEffect(() => {
    if (!me || view.name !== 'list') return;
    setErr(null);
    api.get('/investigations', { dataset }).then((r) => setList(r.data)).catch(setErr);
  }, [me, dataset, view]);

  const setDataset = (d) => {
    localStorage.setItem('acsst.dataset', d);
    setDatasetState(d);
  };
  const can = (p) => me?.permissions?.includes(p);
  const logout = async () => {
    if (!window.confirm('¿Cerrar sesión?')) return;
    try {
      await api.post('/auth/logout');
    } finally {
      setMe(null);
    }
  };

  if (me === undefined) return <div className="screen muted">Cargando…</div>;
  if (!me) return <Login onDone={loadMe} />;
  if (me.user.must_change_password)
    return (
      <div className="screen">
        <div className="msg msg-warn">Debe cambiar su contraseña antes de continuar.</div>
        <a className="btn" href="/admin/cuenta">Cambiar contraseña</a>
      </div>
    );

  const content =
    view.name === 'new' ? (
      <NewAccident dataset={dataset} catalogs={catalogs} onCancel={() => setView({ name: 'list' })} onCreated={(id) => setView({ name: 'detail', id })} />
    ) : view.name === 'detail' ? (
      <Detail id={view.id} globalBanner={dataset === 'demo'} catalogs={catalogs} canUpload={can('evidence:write')} onBack={() => setView({ name: 'list' })} />
    ) : (
      <div className="screen">
        <div className="bar">
          <h1>Investigaciones</h1>
          <button className="link" onClick={logout}>Salir</button>
        </div>
        <div className="switch" role="group" aria-label="Conjunto de datos">
          <button className={dataset === 'real' ? 'on' : ''} onClick={() => setDataset('real')}>Reales</button>
          <button className={dataset === 'demo' ? 'on demo-on' : ''} onClick={() => setDataset('demo')}>Caso demostrativo</button>
        </div>
        {can('accidents:write') && <button className="btn" onClick={() => setView({ name: 'new' })}>+ Registrar accidente</button>}
        <input placeholder="Buscar por código o empresa…" value={q} onChange={(e) => setQ(e.target.value)} />
        <ErrorMsg error={err} />
        {list === null ? (
          <div className="muted">Cargando…</div>
        ) : list.length === 0 ? (
          <div className="muted small">No hay investigaciones en este conjunto de datos.</div>
        ) : (
          list
            .filter((i) => !q || `${i.accident_code} ${i.company_name}`.toLowerCase().includes(q.toLowerCase()))
            .map((i) => (
              <button key={i.id} className="item" onClick={() => setView({ name: 'detail', id: i.id })}>
                <strong>{i.accident_code}</strong>
                <span className="muted small">{i.company_name} · {fmt(i.occurred_at)}</span>
                <span className="small">{catalogs?.investigation_status?.find((s) => s.code === i.status)?.label || i.status} · {i.counts.evidence} evidencias</span>
              </button>
            ))
        )}
        <p className="muted small">Sesión: {me.user.full_name}</p>
      </div>
    );
  return (
    <>
      {dataset === 'demo' && <div className="demo">CASO DEMOSTRATIVO — DATOS FICTICIOS</div>}
      {content}
    </>
  );
}
