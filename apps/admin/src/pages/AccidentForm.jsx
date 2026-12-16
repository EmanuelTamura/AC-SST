import React, { useEffect, useState } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { Save } from 'lucide-react';
import { api } from '../api';
import { useAuth, useCatalogs, useDataset, useToast } from '../state';
import { Button, ErrorBox, Field, Select, Spinner, localDateTime } from '../ui';

const blank = {
  occurred_at: '',
  company_id: '',
  area_id: '',
  specific_location: '',
  job_position: '',
  worker_id: '',
  narrative: '',
  activity: '',
  equipment: '',
  environment_conditions: '',
  event_sequence: '',
  witnesses: '',
  accident_type: '',
  injury_type: '',
  body_part: '',
  severity: '',
  rest_days: 0,
};

// Validación en el cliente (la validación definitiva la hace el backend).
function validate(f) {
  const e = {};
  if (!f.occurred_at) e.occurred_at = 'Indique la fecha y hora del accidente';
  else if (new Date(f.occurred_at) > new Date()) e.occurred_at = 'La fecha no puede estar en el futuro';
  if (!f.company_id) e.company_id = 'Seleccione la empresa';
  if (!f.accident_type) e.accident_type = 'Seleccione el tipo de accidente';
  if (!f.severity) e.severity = 'Seleccione la gravedad';
  if (f.narrative.trim().length < 30) e.narrative = 'El relato debe ser detallado (mínimo 30 caracteres)';
  const rd = Number(f.rest_days);
  if (!Number.isInteger(rd) || rd < 0 || rd > 3650) e.rest_days = 'Ingrese un número entero entre 0 y 3650';
  if (f.severity.startsWith('incidente') && rd > 0) e.rest_days = 'Un incidente sin lesión no registra días de descanso';
  return e;
}

export default function AccidentForm() {
  const { id } = useParams();
  const editing = Boolean(id);
  const nav = useNavigate();
  const toast = useToast();
  const { can } = useAuth();
  const { dataset } = useDataset();
  const { options } = useCatalogs();
  const [f, setF] = useState(blank);
  const [loaded, setLoaded] = useState(!editing);
  const [loadErr, setLoadErr] = useState(null);
  const [companies, setCompanies] = useState([]);
  const [areas, setAreas] = useState([]);
  const [workers, setWorkers] = useState([]);
  const [errors, setErrors] = useState({});
  const [serverErr, setServerErr] = useState(null);
  const [busy, setBusy] = useState(false);
  const [code, setCode] = useState('');
  const [isDemo, setIsDemo] = useState(dataset === 'demo');

  useEffect(() => {
    if (!editing) return;
    api
      .get(`/accidents/${id}`)
      .then(({ data: a }) => {
        setCode(a.code);
        setIsDemo(a.is_demo);
        setF({
          ...blank,
          ...Object.fromEntries(Object.keys(blank).map((k) => [k, a[k] ?? ''])),
          occurred_at: localDateTime(a.occurred_at),
          company_id: String(a.company_id),
          area_id: a.area_id ? String(a.area_id) : '',
          worker_id: a.worker_id ? String(a.worker_id) : '',
        });
        setLoaded(true);
      })
      .catch(setLoadErr);
  }, [id, editing]);

  useEffect(() => {
    api.get('/companies', { dataset: isDemo ? 'demo' : 'real' }).then((r) => setCompanies(r.data)).catch(() => {});
  }, [isDemo]);
  useEffect(() => {
    setAreas([]);
    setWorkers([]);
    if (!f.company_id) return;
    api.get(`/companies/${f.company_id}/areas`).then((r) => setAreas(r.data)).catch(() => {});
    api.get(`/companies/${f.company_id}/workers`).then((r) => setWorkers(r.data)).catch(() => {});
  }, [f.company_id]);

  const set = (k) => (v) => {
    setF((x) => ({ ...x, [k]: v, ...(k === 'company_id' ? { area_id: '', worker_id: '' } : {}) }));
    setErrors((e) => ({ ...e, [k]: undefined }));
  };
  const inp = (k) => ({ value: f[k], onChange: (e) => set(k)(e.target.value) });
  const err = (k) => errors[k] || serverErr?.fields?.[k];

  const submit = async (e) => {
    e.preventDefault();
    const v = validate(f);
    setErrors(v);
    if (Object.keys(v).length) {
      toast.error('Revise los campos marcados');
      return;
    }
    const body = {
      ...f,
      occurred_at: new Date(f.occurred_at).toISOString(),
      company_id: Number(f.company_id),
      area_id: f.area_id ? Number(f.area_id) : null,
      worker_id: f.worker_id ? Number(f.worker_id) : null,
      rest_days: Number(f.rest_days),
    };
    if (editing) body.code = code;
    setBusy(true);
    setServerErr(null);
    try {
      const r = editing ? await api.put(`/accidents/${id}`, body) : await api.post('/accidents', body);
      toast.ok(editing ? 'Accidente actualizado' : `Accidente ${r.data.code} registrado. Se abrió su investigación.`);
      nav(`/investigaciones/${r.data.investigation_id}`);
    } catch (ex) {
      setServerErr(ex);
    } finally {
      setBusy(false);
    }
  };

  if (loadErr) return <ErrorBox error={loadErr} />;
  if (!loaded) return <Spinner />;

  return (
    <form onSubmit={submit} noValidate>
      <div className="page-head">
        <div>
          <h1>{editing ? `Editar accidente ${code}` : 'Registrar accidente'}</h1>
          <p>
            {isDemo
              ? 'Este registro pertenece al conjunto DEMOSTRATIVO (datos ficticios).'
              : 'Registro real. El código se asigna automáticamente (AC-AAAA-NNNN).'}{' '}
            Las evidencias se cargan en el expediente de investigación después de guardar.
          </p>
        </div>
        <div className="row">
          <Button type="button" variant="ghost" onClick={() => nav(-1)}>
            Cancelar
          </Button>
          <Button type="submit" icon={Save} loading={busy}>
            Guardar
          </Button>
        </div>
      </div>
      <ErrorBox error={serverErr} />

      <div className="card">
        <h2>Información general</h2>
        <div className="form-grid">
          <Field label="Fecha y hora del accidente" required error={err('occurred_at')}>
            <input type="datetime-local" max={localDateTime(new Date())} {...inp('occurred_at')} />
          </Field>
          <Field label="Empresa" required error={err('company_id')} hint={!companies.length ? 'Registre primero una empresa en «Empresas y trabajadores».' : undefined}>
            <Select value={f.company_id} onChange={set('company_id')} placeholder="Seleccione…" disabled={editing} options={companies.map((c) => ({ value: c.id, label: c.name }))} />
          </Field>
          <Field label="Área" error={err('area_id')}>
            <Select value={f.area_id} onChange={set('area_id')} placeholder="Sin área específica" options={areas.map((a) => ({ value: a.id, label: a.name }))} />
          </Field>
          <Field label="Lugar específico" error={err('specific_location')}>
            <input maxLength={2000} {...inp('specific_location')} />
          </Field>
          <Field label="Puesto de trabajo" error={err('job_position')}>
            <input maxLength={2000} {...inp('job_position')} />
          </Field>
          <Field
            label="Trabajador involucrado"
            error={err('worker_id')}
            hint={can('workers:read_sensitive') ? undefined : 'Su rol no ve los datos personales completos.'}
          >
            <Select
              value={f.worker_id}
              onChange={set('worker_id')}
              placeholder="No registrado"
              options={workers.map((w) => ({ value: w.id, label: `${w.full_name} — ${w.document_number}` }))}
            />
          </Field>
        </div>
      </div>

      <div className="card">
        <h2>Descripción del suceso</h2>
        <div className="form-grid">
          <Field label="Relato de los hechos" required wide error={err('narrative')} hint="Describa qué ocurrió, sin juicios ni atribución de culpas.">
            <textarea rows={5} {...inp('narrative')} />
          </Field>
          <Field label="Actividad que se realizaba" error={err('activity')}>
            <textarea rows={2} {...inp('activity')} />
          </Field>
          <Field label="Equipos, herramientas o materiales" error={err('equipment')}>
            <textarea rows={2} {...inp('equipment')} />
          </Field>
          <Field label="Condiciones del entorno" error={err('environment_conditions')}>
            <textarea rows={2} {...inp('environment_conditions')} />
          </Field>
          <Field label="Testigos" error={err('witnesses')}>
            <textarea rows={2} {...inp('witnesses')} />
          </Field>
          <Field label="Secuencia de eventos" wide error={err('event_sequence')}>
            <textarea rows={3} {...inp('event_sequence')} />
          </Field>
        </div>
      </div>

      <div className="card">
        <h2>Consecuencias</h2>
        <div className="form-grid">
          <Field label="Tipo de accidente" required error={err('accident_type')}>
            <Select value={f.accident_type} onChange={set('accident_type')} placeholder="Seleccione…" options={options('accident_type')} />
          </Field>
          <Field label="Gravedad / consecuencia" required error={err('severity')}>
            <Select value={f.severity} onChange={set('severity')} placeholder="Seleccione…" options={options('severity')} />
          </Field>
          <Field label="Tipo de lesión" error={err('injury_type')}>
            <Select value={f.injury_type} onChange={set('injury_type')} placeholder="Sin lesión / no aplica" options={options('injury_type')} />
          </Field>
          <Field label="Parte del cuerpo afectada" error={err('body_part')}>
            <Select value={f.body_part} onChange={set('body_part')} placeholder="No aplica" options={options('body_part')} />
          </Field>
          <Field label="Días de descanso médico" error={err('rest_days')}>
            <input type="number" min={0} max={3650} step={1} {...inp('rest_days')} />
          </Field>
        </div>
      </div>
    </form>
  );
}
