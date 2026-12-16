import React, { createContext, useContext, useEffect, useRef, useState } from 'react';
import { AlertTriangle, Loader2, X } from 'lucide-react';

export const fmtDate = (s) => {
  if (!s) return '—';
  const d = new Date(s);
  if (isNaN(d)) return s;
  return d.toLocaleDateString('es-PE', { year: 'numeric', month: '2-digit', day: '2-digit', timeZone: 'UTC' });
};
export const fmtDateTime = (s) => {
  if (!s) return '—';
  const d = new Date(s);
  if (isNaN(d)) return s;
  return d.toLocaleString('es-PE', { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' });
};
// Fecha ISO (YYYY-MM-DD) para inputs de tipo date.
export const isoDate = (s) => (s ? String(s).slice(0, 10) : '');
// Fecha-hora local para inputs datetime-local.
export const localDateTime = (s) => {
  if (!s) return '';
  const d = new Date(s);
  const pad = (n) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
};
export const fmtBytes = (n) => (n < 1024 ? `${n} B` : n < 1048576 ? `${(n / 1024).toFixed(1)} KB` : `${(n / 1048576).toFixed(1)} MB`);

export function Spinner({ label = 'Cargando…' }) {
  return (
    <div className="spinner" role="status">
      <Loader2 className="spin" size={20} aria-hidden="true" />
      <span>{label}</span>
    </div>
  );
}

export function Button({ variant = 'primary', loading, children, icon: Icon, className = '', ...props }) {
  return (
    <button className={`btn btn-${variant} ${className}`} disabled={loading || props.disabled} {...props}>
      {loading ? <Loader2 className="spin" size={16} aria-hidden="true" /> : Icon ? <Icon size={16} aria-hidden="true" /> : null}
      {children && <span>{children}</span>}
    </button>
  );
}

export function ErrorBox({ error, onRetry }) {
  if (!error) return null;
  return (
    <div className="alert alert-error" role="alert">
      <AlertTriangle size={18} aria-hidden="true" />
      <div>
        <strong>{error.status === 403 ? 'Acceso denegado' : 'Ocurrió un error'}</strong>
        <div>{error.message}</div>
        {error.fields && (
          <ul className="field-errors">
            {Object.entries(error.fields).map(([k, v]) => (
              <li key={k}>{v}</li>
            ))}
          </ul>
        )}
      </div>
      {onRetry && (
        <Button variant="ghost" onClick={onRetry}>
          Reintentar
        </Button>
      )}
    </div>
  );
}

export function Empty({ title, children }) {
  return (
    <div className="empty">
      <strong>{title}</strong>
      {children && <div className="muted">{children}</div>}
    </div>
  );
}

export function Badge({ tone = 'neutral', children, title }) {
  return (
    <span className={`badge badge-${tone}`} title={title}>
      {children}
    </span>
  );
}

const statusTone = {
  abierta: 'info',
  en_analisis: 'warn',
  en_revision: 'accent',
  cerrada: 'ok',
  planificada: 'neutral',
  en_progreso: 'info',
  implementada: 'accent',
  verificada: 'ok',
  cancelada: 'muted',
  pendiente: 'warn',
  aceptada: 'info',
  modificada: 'accent',
  rechazada: 'muted',
  confirmada: 'ok',
  hipotesis: 'warn',
  descartada: 'muted',
  pendiente_verificacion: 'warn',
  hecho_comprobado: 'ok',
  descartado: 'muted',
  eficaz: 'ok',
  no_eficaz: 'danger',
};
export function StatusBadge({ code, label }) {
  return <Badge tone={statusTone[code] || 'neutral'}>{label || code}</Badge>;
}

export function Field({ label, error, hint, required, children, wide }) {
  return (
    <label className={`field ${wide ? 'field-wide' : ''} ${error ? 'has-error' : ''}`}>
      <span className="field-label">
        {label}
        {required && <span className="req" aria-hidden="true"> *</span>}
      </span>
      {children}
      {hint && !error && <span className="field-hint">{hint}</span>}
      {error && <span className="field-error">{error}</span>}
    </label>
  );
}

export function Select({ options, value, onChange, placeholder, ...props }) {
  return (
    <select value={value ?? ''} onChange={(e) => onChange(e.target.value)} {...props}>
      {placeholder !== undefined && <option value="">{placeholder}</option>}
      {options.map((o) => (
        <option key={o.code ?? o.value} value={o.code ?? o.value}>
          {o.label}
        </option>
      ))}
    </select>
  );
}

export function Modal({ title, onClose, children, footer, size = 'md' }) {
  const ref = useRef(null);
  useEffect(() => {
    const onKey = (e) => e.key === 'Escape' && onClose?.();
    document.addEventListener('keydown', onKey);
    ref.current?.querySelector('input,textarea,select,button')?.focus();
    return () => document.removeEventListener('keydown', onKey);
  }, [onClose]);
  return (
    <div className="modal-backdrop" onMouseDown={(e) => e.target === e.currentTarget && onClose?.()}>
      <div className={`modal modal-${size}`} role="dialog" aria-modal="true" aria-label={title} ref={ref}>
        <div className="modal-head">
          <h3>{title}</h3>
          <button className="icon-btn" onClick={onClose} aria-label="Cerrar">
            <X size={18} />
          </button>
        </div>
        <div className="modal-body">{children}</div>
        {footer && <div className="modal-foot">{footer}</div>}
      </div>
    </div>
  );
}

// Confirmación modal basada en promesas: const ok = await confirm({...})
const ConfirmCtx = createContext(null);
export function ConfirmProvider({ children }) {
  const [req, setReq] = useState(null);
  const [text, setText] = useState('');
  const confirm = (opts) =>
    new Promise((resolve) => {
      setText('');
      setReq({ ...opts, resolve });
    });
  const close = (val) => {
    req?.resolve(val);
    setReq(null);
  };
  return (
    <ConfirmCtx.Provider value={confirm}>
      {children}
      {req && (
        <Modal
          title={req.title || 'Confirmar'}
          onClose={() => close(false)}
          size="sm"
          footer={
            <>
              <Button variant="ghost" onClick={() => close(false)}>
                Cancelar
              </Button>
              <Button
                variant={req.danger ? 'danger' : 'primary'}
                disabled={req.input?.required && !text.trim()}
                onClick={() => close(req.input ? text.trim() || true : true)}
              >
                {req.confirmLabel || 'Confirmar'}
              </Button>
            </>
          }
        >
          <p>{req.message}</p>
          {req.input && (
            <Field label={req.input.label} required={req.input.required}>
              <textarea rows={3} value={text} onChange={(e) => setText(e.target.value)} />
            </Field>
          )}
        </Modal>
      )}
    </ConfirmCtx.Provider>
  );
}
export const useConfirm = () => useContext(ConfirmCtx);

export function Tabs({ tabs, active, onChange }) {
  return (
    <div className="tabs" role="tablist">
      {tabs.map((t) => (
        <button
          key={t.id}
          role="tab"
          aria-selected={active === t.id}
          className={`tab ${active === t.id ? 'active' : ''}`}
          onClick={() => onChange(t.id)}
        >
          {t.label}
          {t.count !== undefined && t.count !== null && <span className="tab-count">{t.count}</span>}
        </button>
      ))}
    </div>
  );
}

// Selector de evidencias (para sustentar hipótesis, nodos, porqués, sugerencias).
export function EvidencePicker({ evidence, value = [], onChange }) {
  if (!evidence?.length) return <div className="muted small">No hay evidencias registradas en la investigación.</div>;
  const toggle = (id) => onChange(value.includes(id) ? value.filter((x) => x !== id) : [...value, id]);
  return (
    <div className="evidence-picker">
      {evidence.map((e) => (
        <label key={e.id} className="check">
          <input type="checkbox" checked={value.includes(e.id)} onChange={() => toggle(e.id)} />
          <span>
            <strong>E{e.id}</strong> · {e.title}
          </span>
        </label>
      ))}
    </div>
  );
}

export function EvidenceRefs({ ids }) {
  if (!ids?.length) return <span className="muted small">Sin evidencia vinculada</span>;
  return (
    <span className="small">
      {ids.map((id) => (
        <Badge key={id} tone="neutral" title={`Evidencia #${id}`}>
          E{id}
        </Badge>
      ))}
    </span>
  );
}

// Envoltorio de formularios: maneja estado de envío y errores de validación (422).
export function useSubmit() {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState(null);
  const run = async (fn) => {
    setBusy(true);
    setError(null);
    try {
      return await fn();
    } catch (e) {
      setError(e);
      throw e;
    } finally {
      setBusy(false);
    }
  };
  return { busy, error, setError, run, fieldError: (k) => error?.fields?.[k] };
}
