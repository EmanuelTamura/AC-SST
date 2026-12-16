// Cliente HTTP de la API Go de AC-SST.
// - Usa la cookie HttpOnly de sesión (credentials: 'include').
// - Envía X-ACSST-Client en todas las peticiones: el backend lo exige para
//   operaciones que modifican datos autenticadas por cookie (mitigación CSRF).

export class ApiError extends Error {
  constructor(status, body) {
    super(body?.error || `Error ${status}`);
    this.status = status;
    this.code = body?.code;
    this.fields = body?.fields || null;
  }
}

let onUnauthorized = () => {};
export function setUnauthorizedHandler(fn) {
  onUnauthorized = fn;
}

async function request(method, path, { body, form, query, raw } = {}) {
  let url = '/api' + path;
  if (query) {
    const qs = new URLSearchParams();
    Object.entries(query).forEach(([k, v]) => {
      if (v !== undefined && v !== null && v !== '') qs.set(k, v);
    });
    const s = qs.toString();
    if (s) url += (url.includes('?') ? '&' : '?') + s;
  }
  const headers = { 'X-ACSST-Client': 'web' };
  let payload;
  if (form) {
    payload = form;
  } else if (body !== undefined) {
    headers['Content-Type'] = 'application/json';
    payload = JSON.stringify(body);
  }
  let res;
  try {
    res = await fetch(url, { method, headers, body: payload, credentials: 'include' });
  } catch {
    throw new ApiError(0, { error: 'No se pudo conectar con el servidor. Verifique su conexión.' });
  }
  if (raw && res.ok) return res;
  if (res.status === 204) return null;
  let data = null;
  const ct = res.headers.get('content-type') || '';
  if (ct.includes('application/json')) data = await res.json().catch(() => null);
  if (!res.ok) {
    if (res.status === 401 && !path.startsWith('/auth/login')) onUnauthorized();
    throw new ApiError(res.status, data);
  }
  return data;
}

export const api = {
  get: (p, query) => request('GET', p, { query }),
  post: (p, body) => request('POST', p, { body: body ?? {} }),
  put: (p, body) => request('PUT', p, { body }),
  patch: (p, body) => request('PATCH', p, { body }),
  del: (p) => request('DELETE', p),
  upload: (p, form) => request('POST', p, { form }),
  // Descarga un archivo protegido (requiere sesión) y lo entrega al navegador.
  async download(p, fallbackName) {
    const res = await request('GET', p, { raw: true });
    const blob = await res.blob();
    const cd = res.headers.get('content-disposition') || '';
    const m = /filename\*?=(?:UTF-8'')?"?([^";]+)"?/i.exec(cd);
    const name = m ? decodeURIComponent(m[1]) : fallbackName;
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = name;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 2000);
  },
  // Devuelve una URL local (blob) para previsualizar imágenes protegidas.
  async blobUrl(p) {
    const res = await request('GET', p, { raw: true });
    return URL.createObjectURL(await res.blob());
  },
};
