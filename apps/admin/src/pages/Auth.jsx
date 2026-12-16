import React, { useState } from 'react';
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import { api } from '../api';
import { useAuth, useToast } from '../state';
import { Button, ErrorBox, Field, useSubmit } from '../ui';

function AuthShell({ children }) {
  return (
    <div className="auth-page">
      <div className="auth-side">
        <div className="brand-sub" style={{ color: '#8fd0f2', fontWeight: 700, letterSpacing: '0.08em' }}>AC-SST</div>
        <h1>Investigación y análisis causal de accidentes laborales</h1>
        <p>
          Registre accidentes, gestione evidencias, aplique el Modelo de Causalidad de Pérdidas, el Árbol de Causas y los
          Cinco Porqués, y haga seguimiento a las acciones correctivas y preventivas.
        </p>
      </div>
      <div className="auth-form">{children}</div>
    </div>
  );
}

const passwordHint = 'Mínimo 10 caracteres, con letras y números.';

export function Login() {
  const { login } = useAuth();
  const nav = useNavigate();
  const loc = useLocation();
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const s = useSubmit();
  const submit = async (e) => {
    e.preventDefault();
    try {
      await s.run(() => login(email.trim(), password));
      nav(loc.state?.from || '/', { replace: true });
    } catch {
      /* el error se muestra en el formulario */
    }
  };
  return (
    <AuthShell>
      <form onSubmit={submit} noValidate>
        <h2 style={{ color: 'var(--primary)' }}>Iniciar sesión</h2>
        <ErrorBox error={s.error} />
        <Field label="Correo electrónico" required>
          <input type="email" autoComplete="username" value={email} onChange={(e) => setEmail(e.target.value)} required />
        </Field>
        <Field label="Contraseña" required>
          <input type="password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} required />
        </Field>
        <Button type="submit" loading={s.busy} disabled={!email || !password}>
          Ingresar
        </Button>
        <Link to="/recuperar" className="small">
          ¿Olvidó su contraseña?
        </Link>
      </form>
    </AuthShell>
  );
}

export function ForgotPassword() {
  const [email, setEmail] = useState('');
  const [done, setDone] = useState(null);
  const s = useSubmit();
  const submit = async (e) => {
    e.preventDefault();
    try {
      const r = await s.run(() => api.post('/auth/forgot-password', { email: email.trim() }));
      setDone(r?.message || 'Si el correo está registrado, se generó un enlace de restablecimiento.');
    } catch {
      /* mostrado */
    }
  };
  return (
    <AuthShell>
      <form onSubmit={submit}>
        <h2 style={{ color: 'var(--primary)' }}>Recuperar contraseña</h2>
        <ErrorBox error={s.error} />
        {done ? (
          <div className="alert alert-info">
            <div>{done}</div>
          </div>
        ) : (
          <>
            <p className="muted small">
              Ingrese su correo. Si está registrado, se generará un enlace de restablecimiento válido por 60 minutos. El envío
              por correo requiere configurar un servicio SMTP; mientras tanto, el administrador puede generar el enlace desde
              «Usuarios y roles».
            </p>
            <Field label="Correo electrónico" required>
              <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} required />
            </Field>
            <Button type="submit" loading={s.busy} disabled={!email}>
              Solicitar enlace
            </Button>
          </>
        )}
        <Link to="/login" className="small">
          Volver al inicio de sesión
        </Link>
      </form>
    </AuthShell>
  );
}

export function ResetPassword() {
  const [params] = useSearchParams();
  const token = params.get('token') || '';
  const [pw, setPw] = useState('');
  const [pw2, setPw2] = useState('');
  const [done, setDone] = useState(false);
  const s = useSubmit();
  const mismatch = pw2 && pw !== pw2;
  const submit = async (e) => {
    e.preventDefault();
    try {
      await s.run(() => api.post('/auth/reset-password', { token, password: pw }));
      setDone(true);
    } catch {
      /* mostrado */
    }
  };
  return (
    <AuthShell>
      <form onSubmit={submit}>
        <h2 style={{ color: 'var(--primary)' }}>Restablecer contraseña</h2>
        {!token && <div className="alert alert-error"><div>El enlace no contiene un token válido.</div></div>}
        <ErrorBox error={s.error} />
        {done ? (
          <div className="alert alert-info">
            <div>Contraseña actualizada. Ya puede iniciar sesión.</div>
          </div>
        ) : (
          <>
            <Field label="Nueva contraseña" required hint={passwordHint}>
              <input type="password" autoComplete="new-password" value={pw} onChange={(e) => setPw(e.target.value)} />
            </Field>
            <Field label="Repita la contraseña" required error={mismatch ? 'Las contraseñas no coinciden' : null}>
              <input type="password" autoComplete="new-password" value={pw2} onChange={(e) => setPw2(e.target.value)} />
            </Field>
            <Button type="submit" loading={s.busy} disabled={!token || !pw || pw !== pw2}>
              Guardar contraseña
            </Button>
          </>
        )}
        <Link to="/login" className="small">
          Ir al inicio de sesión
        </Link>
      </form>
    </AuthShell>
  );
}

export function ChangePassword() {
  const { user, refresh } = useAuth();
  const toast = useToast();
  const nav = useNavigate();
  const [cur, setCur] = useState('');
  const [pw, setPw] = useState('');
  const [pw2, setPw2] = useState('');
  const s = useSubmit();
  const submit = async (e) => {
    e.preventDefault();
    try {
      await s.run(() => api.post('/auth/change-password', { current_password: cur, new_password: pw }));
      toast.ok('Contraseña actualizada. Las demás sesiones fueron cerradas.');
      setCur('');
      setPw('');
      setPw2('');
      await refresh();
      nav('/');
    } catch {
      /* mostrado */
    }
  };
  return (
    <div className="card" style={{ maxWidth: 520 }}>
      <h2>Cambiar contraseña</h2>
      {user.must_change_password && (
        <div className="alert alert-warn">
          <div>Debe cambiar la contraseña asignada antes de continuar.</div>
        </div>
      )}
      <form className="stack" onSubmit={submit}>
        <ErrorBox error={s.error} />
        <Field label="Contraseña actual" required>
          <input type="password" autoComplete="current-password" value={cur} onChange={(e) => setCur(e.target.value)} />
        </Field>
        <Field label="Nueva contraseña" required hint={passwordHint}>
          <input type="password" autoComplete="new-password" value={pw} onChange={(e) => setPw(e.target.value)} />
        </Field>
        <Field label="Repita la nueva contraseña" required error={pw2 && pw !== pw2 ? 'Las contraseñas no coinciden' : null}>
          <input type="password" autoComplete="new-password" value={pw2} onChange={(e) => setPw2(e.target.value)} />
        </Field>
        <div>
          <Button type="submit" loading={s.busy} disabled={!cur || !pw || pw !== pw2}>
            Guardar
          </Button>
        </div>
      </form>
    </div>
  );
}
