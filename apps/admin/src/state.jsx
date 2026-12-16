import React, { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react';
import { api, setUnauthorizedHandler } from './api';

// ---------------------------------------------------------------------------
// Sesión y permisos (los permisos se validan en el backend; aquí solo se usan
// para no mostrar acciones que el usuario no puede ejecutar).
// ---------------------------------------------------------------------------
const AuthCtx = createContext(null);

export function AuthProvider({ children }) {
  const [state, setState] = useState({ loading: true, user: null, permissions: [] });

  const refresh = useCallback(async () => {
    try {
      const me = await api.get('/auth/me');
      setState({ loading: false, user: me.user, permissions: me.permissions || [] });
    } catch {
      setState({ loading: false, user: null, permissions: [] });
    }
  }, []);

  useEffect(() => {
    setUnauthorizedHandler(() => setState({ loading: false, user: null, permissions: [] }));
    refresh();
  }, [refresh]);

  const login = async (email, password) => {
    await api.post('/auth/login', { email, password });
    await refresh();
  };
  const logout = async () => {
    try {
      await api.post('/auth/logout');
    } finally {
      setState({ loading: false, user: null, permissions: [] });
    }
  };
  const can = useCallback((perm) => state.permissions.includes(perm), [state.permissions]);

  return (
    <AuthCtx.Provider value={{ ...state, refresh, login, logout, can }}>{children}</AuthCtx.Provider>
  );
}
export const useAuth = () => useContext(AuthCtx);

// ---------------------------------------------------------------------------
// Conjunto de datos activo: registros reales o caso demostrativo. Nunca se mezclan.
// ---------------------------------------------------------------------------
const DatasetCtx = createContext(null);
export function DatasetProvider({ children }) {
  const [dataset, setDatasetState] = useState(() => localStorage.getItem('acsst.dataset') || 'real');
  const setDataset = (d) => {
    localStorage.setItem('acsst.dataset', d);
    setDatasetState(d);
  };
  return <DatasetCtx.Provider value={{ dataset, setDataset, isDemo: dataset === 'demo' }}>{children}</DatasetCtx.Provider>;
}
export const useDataset = () => useContext(DatasetCtx);

// ---------------------------------------------------------------------------
// Catálogos (tipos de accidente, severidad, niveles de control, etc.)
// ---------------------------------------------------------------------------
const CatalogCtx = createContext(null);
export function CatalogProvider({ children }) {
  const { user } = useAuth();
  const [cats, setCats] = useState(null);
  useEffect(() => {
    if (!user) return;
    api.get('/catalogs').then(setCats).catch(() => setCats({}));
  }, [user]);
  const label = useCallback(
    (cat, code) => {
      if (!code) return '—';
      const item = cats?.[cat]?.find((x) => x.code === code);
      return item ? item.label : code;
    },
    [cats]
  );
  const options = useCallback((cat) => cats?.[cat] || [], [cats]);
  return <CatalogCtx.Provider value={{ cats, label, options }}>{children}</CatalogCtx.Provider>;
}
export const useCatalogs = () => useContext(CatalogCtx);

// ---------------------------------------------------------------------------
// Notificaciones
// ---------------------------------------------------------------------------
const ToastCtx = createContext(null);
export function ToastProvider({ children }) {
  const [toasts, setToasts] = useState([]);
  const idRef = useRef(0);
  const push = useCallback((text, kind = 'ok') => {
    const id = ++idRef.current;
    setToasts((t) => [...t, { id, text, kind }]);
    setTimeout(() => setToasts((t) => t.filter((x) => x.id !== id)), kind === 'error' ? 7000 : 3500);
  }, []);
  const value = useMemo(
    () => ({ ok: (t) => push(t, 'ok'), error: (t) => push(t, 'error'), info: (t) => push(t, 'info') }),
    [push]
  );
  return (
    <ToastCtx.Provider value={value}>
      {children}
      <div className="toasts" role="status" aria-live="polite">
        {toasts.map((t) => (
          <div key={t.id} className={`toast toast-${t.kind}`}>
            {t.text}
          </div>
        ))}
      </div>
    </ToastCtx.Provider>
  );
}
export const useToast = () => useContext(ToastCtx);

// ---------------------------------------------------------------------------
// Carga de datos con estado de carga/error y recarga explícita.
// ---------------------------------------------------------------------------
export function useFetch(fn, deps) {
  const [state, setState] = useState({ loading: true, data: null, error: null });
  const [tick, setTick] = useState(0);
  useEffect(() => {
    let alive = true;
    setState((s) => ({ ...s, loading: true, error: null }));
    fn()
      .then((data) => alive && setState({ loading: false, data, error: null }))
      .catch((error) => alive && setState({ loading: false, data: null, error }));
    return () => {
      alive = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [...deps, tick]);
  return { ...state, reload: () => setTick((t) => t + 1) };
}
