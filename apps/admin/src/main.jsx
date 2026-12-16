import React from 'react';
import ReactDOM from 'react-dom/client';
import { BrowserRouter } from 'react-router-dom';
import App from './App';
import { AuthProvider, CatalogProvider, DatasetProvider, ToastProvider } from './state';
import { ConfirmProvider } from './ui';
import './index.css';

ReactDOM.createRoot(document.getElementById('root')).render(
  <React.StrictMode>
    <BrowserRouter basename="/admin">
      <ToastProvider>
        <ConfirmProvider>
          <AuthProvider>
            <DatasetProvider>
              <CatalogProvider>
                <App />
              </CatalogProvider>
            </DatasetProvider>
          </AuthProvider>
        </ConfirmProvider>
      </ToastProvider>
    </BrowserRouter>
  </React.StrictMode>
);
