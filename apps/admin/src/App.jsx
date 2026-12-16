import React from 'react';
import { Navigate, Route, Routes, useLocation } from 'react-router-dom';
import { useAuth } from './state';
import { Spinner } from './ui';
import Layout from './Layout';
import { ChangePassword, ForgotPassword, Login, ResetPassword } from './pages/Auth';
import Dashboard from './pages/Dashboard';
import Accidents from './pages/Accidents';
import AccidentForm from './pages/AccidentForm';
import Investigation from './pages/Investigation';
import ActionsTracking from './pages/ActionsTracking';
import Users from './pages/admin/Users';
import Organizations from './pages/admin/Organizations';
import Audit from './pages/admin/Audit';
import Integration from './pages/admin/Integration';

function Protected({ perm, children }) {
  const { user, loading, can } = useAuth();
  const loc = useLocation();
  if (loading) return <Spinner label="Verificando sesión…" />;
  if (!user) return <Navigate to="/login" replace state={{ from: loc.pathname + loc.search }} />;
  if (user.must_change_password && loc.pathname !== '/cuenta') return <Navigate to="/cuenta" replace />;
  if (perm && !can(perm))
    return (
      <div className="alert alert-error" role="alert">
        <div>
          <strong>Acceso denegado</strong>
          <div>Su rol no tiene permiso para acceder a esta sección.</div>
        </div>
      </div>
    );
  return children;
}

export default function App() {
  const { user, loading } = useAuth();
  if (loading) return <Spinner label="Cargando AC-SST…" />;
  return (
    <Routes>
      <Route path="/login" element={user ? <Navigate to="/" replace /> : <Login />} />
      <Route path="/recuperar" element={<ForgotPassword />} />
      <Route path="/restablecer" element={<ResetPassword />} />
      <Route
        element={
          <Protected>
            <Layout />
          </Protected>
        }
      >
        <Route index element={<Protected perm="stats:read"><Dashboard /></Protected>} />
        <Route path="accidentes" element={<Accidents />} />
        <Route path="accidentes/nuevo" element={<Protected perm="accidents:write"><AccidentForm /></Protected>} />
        <Route path="accidentes/:id/editar" element={<Protected perm="accidents:write"><AccidentForm /></Protected>} />
        <Route path="investigaciones/:id" element={<Investigation />} />
        <Route path="acciones" element={<ActionsTracking />} />
        <Route path="usuarios" element={<Protected perm="users:manage"><Users /></Protected>} />
        <Route path="organizaciones" element={<Protected perm="orgs:read"><Organizations /></Protected>} />
        <Route path="auditoria" element={<Protected perm="audit:read"><Audit /></Protected>} />
        <Route path="integracion" element={<Protected perm="integration:manage"><Integration /></Protected>} />
        <Route path="cuenta" element={<ChangePassword />} />
        <Route path="*" element={<div className="empty"><strong>Página no encontrada</strong></div>} />
      </Route>
    </Routes>
  );
}
