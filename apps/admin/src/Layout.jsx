import React, { useState } from 'react';
import { NavLink, Outlet, useNavigate } from 'react-router-dom';
import {
  BarChart3, Building2, ClipboardList, FileWarning, KeyRound, LogOut, Menu, PlugZap, ScrollText, Users,
} from 'lucide-react';
import { useAuth, useDataset, useToast } from './state';
import { useConfirm } from './ui';

const roleNames = {
  admin: 'Administrador',
  investigator: 'Investigador SST',
  supervisor: 'Supervisor',
  auditor: 'Consultor / Auditor',
};

export function DemoBanner() {
  return <div className="demo-banner">CASO DEMOSTRATIVO — DATOS FICTICIOS</div>;
}

export function DatasetSwitch() {
  const { dataset, setDataset } = useDataset();
  return (
    <div className="dataset-switch" role="group" aria-label="Conjunto de datos">
      <button className={dataset === 'real' ? 'on' : ''} onClick={() => setDataset('real')} aria-pressed={dataset === 'real'}>
        Registros reales
      </button>
      <button
        className={dataset === 'demo' ? 'on demo' : ''}
        onClick={() => setDataset('demo')}
        aria-pressed={dataset === 'demo'}
      >
        Caso demostrativo
      </button>
    </div>
  );
}

export default function Layout() {
  const { user, can, logout } = useAuth();
  const { isDemo } = useDataset();
  const [open, setOpen] = useState(false);
  const confirm = useConfirm();
  const toast = useToast();
  const nav = useNavigate();

  const doLogout = async () => {
    if (!(await confirm({ title: 'Cerrar sesión', message: '¿Desea cerrar su sesión en AC-SST?', confirmLabel: 'Cerrar sesión' }))) return;
    await logout();
    toast.info('Sesión cerrada');
    nav('/login');
  };

  const link = (to, Icon, label, end) => (
    <NavLink to={to} end={end} onClick={() => setOpen(false)}>
      <Icon size={18} aria-hidden="true" />
      {label}
    </NavLink>
  );

  return (
    <div className="layout">
      {open && <div className="scrim" onClick={() => setOpen(false)} />}
      <aside className={`sidebar ${open ? 'open' : ''}`}>
        <div className="brand">
          <div className="brand-title">AC-SST</div>
          <div className="brand-sub">Investigación y análisis causal de accidentes laborales</div>
        </div>
        <nav className="nav" aria-label="Menú principal">
          <div className="nav-section">Gestión</div>
          {can('stats:read') && link('/', BarChart3, 'Tablero', true)}
          {link('/accidentes', FileWarning, 'Accidentes e investigaciones')}
          {link('/acciones', ClipboardList, 'Plan de acción')}
          {(can('users:manage') || can('orgs:read') || can('audit:read') || can('integration:manage')) && (
            <div className="nav-section">Administración</div>
          )}
          {can('orgs:read') && link('/organizaciones', Building2, 'Empresas y trabajadores')}
          {can('users:manage') && link('/usuarios', Users, 'Usuarios y roles')}
          {can('audit:read') && link('/auditoria', ScrollText, 'Auditoría')}
          {can('integration:manage') && link('/integracion', PlugZap, 'Integración iDempiere')}
          <div className="nav-section">Cuenta</div>
          {link('/cuenta', KeyRound, 'Cambiar contraseña')}
        </nav>
        <div className="sidebar-foot">
          <div className="who">{user.full_name}</div>
          <div className="role">{roleNames[user.role] || user.role}</div>
          <button className="btn btn-secondary btn-sm" style={{ marginTop: 8 }} onClick={doLogout}>
            <LogOut size={14} /> Cerrar sesión
          </button>
        </div>
      </aside>
      <div className="main">
        {isDemo && <DemoBanner />}
        <header className="topbar">
          <button className="icon-btn menu-btn" onClick={() => setOpen(true)} aria-label="Abrir menú">
            <Menu size={20} />
          </button>
          <DatasetSwitch />
          <div className="muted small">{user.email}</div>
        </header>
        <main className="content">
          <Outlet />
        </main>
      </div>
    </div>
  );
}
