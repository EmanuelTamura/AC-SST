import React, { useEffect, useRef, useState } from 'react';
import { Download, Eye, Pencil, Trash2, Upload } from 'lucide-react';
import { api } from '../../api';
import { useAuth, useCatalogs, useToast } from '../../state';
import { Badge, Button, Empty, ErrorBox, Field, Modal, Select, fmtBytes, fmtDate, isoDate, useConfirm, useSubmit } from '../../ui';

export const ACCEPT = '.jpg,.jpeg,.png,.webp,.gif,.pdf,.txt,.csv,.doc,.docx,.xls,.xlsx,.odt,.mp4,.webm,.mov,.mp3,.m4a,.wav';

function EvidenceForm({ inv, item, onClose, onSaved }) {
  const { options } = useCatalogs();
  const toast = useToast();
  const fileRef = useRef(null);
  const [file, setFile] = useState(null);
  const [f, setF] = useState({
    kind: item?.kind || '',
    title: item?.title || '',
    description: item?.description || '',
    collected_at: isoDate(item?.collected_at),
    collected_by: item?.collected_by || '',
  });
  const [errors, setErrors] = useState({});
  const s = useSubmit();
  const save = async () => {
    const e = {};
    if (!item && !file) e.file = 'Seleccione un archivo';
    if (!f.kind) e.kind = 'Seleccione el tipo de evidencia';
    if (!f.title.trim()) e.title = 'Ingrese un título descriptivo';
    setErrors(e);
    if (Object.keys(e).length) return;
    try {
      if (item) {
        await s.run(() => api.put(`/evidence/${item.id}`, f));
      } else {
        const fd = new FormData();
        fd.append('file', file);
        Object.entries(f).forEach(([k, v]) => fd.append(k, v));
        await s.run(() => api.upload(`/investigations/${inv.id}/evidence`, fd));
      }
      toast.ok(item ? 'Evidencia actualizada' : 'Evidencia cargada');
      onSaved();
    } catch {
      /* mostrado */
    }
  };
  return (
    <Modal
      title={item ? 'Editar evidencia' : 'Cargar evidencia'}
      onClose={onClose}
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Cancelar
          </Button>
          <Button icon={item ? undefined : Upload} loading={s.busy} onClick={save}>
            {item ? 'Guardar' : 'Cargar'}
          </Button>
        </>
      }
    >
      <ErrorBox error={s.error} />
      {!item && (
        <Field label="Archivo" required error={errors.file} hint="Imágenes, PDF, documentos, hojas de cálculo, audio o video. El archivo se guarda fuera de la base de datos con su huella SHA-256.">
          <input ref={fileRef} type="file" accept={ACCEPT} capture={undefined} onChange={(e) => setFile(e.target.files?.[0] || null)} />
        </Field>
      )}
      <div className="form-grid">
        <Field label="Tipo" required error={errors.kind || s.fieldError('kind')}>
          <Select value={f.kind} onChange={(v) => setF({ ...f, kind: v })} placeholder="Seleccione…" options={options('evidence_kind')} />
        </Field>
        <Field label="Título" required error={errors.title || s.fieldError('title')}>
          <input value={f.title} maxLength={300} onChange={(e) => setF({ ...f, title: e.target.value })} />
        </Field>
        <Field label="Fecha de obtención" error={s.fieldError('collected_at')}>
          <input type="date" value={f.collected_at} max={isoDate(new Date().toISOString())} onChange={(e) => setF({ ...f, collected_at: e.target.value })} />
        </Field>
        <Field label="Obtenida por">
          <input value={f.collected_by} maxLength={200} onChange={(e) => setF({ ...f, collected_by: e.target.value })} />
        </Field>
        <Field label="Descripción" wide>
          <textarea rows={3} value={f.description} onChange={(e) => setF({ ...f, description: e.target.value })} />
        </Field>
      </div>
    </Modal>
  );
}

function Preview({ item, onClose }) {
  const [url, setUrl] = useState(null);
  const [err, setErr] = useState(null);
  useEffect(() => {
    let u;
    api
      .blobUrl(`/evidence/${item.id}/file`)
      .then((x) => {
        u = x;
        setUrl(x);
      })
      .catch(setErr);
    return () => u && URL.revokeObjectURL(u);
  }, [item.id]);
  return (
    <Modal title={item.title} onClose={onClose} size="lg">
      <ErrorBox error={err} />
      {url && <img src={url} alt={item.title} className="preview-img" style={{ alignSelf: 'center' }} />}
      <div className="muted small">{item.description}</div>
    </Modal>
  );
}

export default function Evidence({ inv, evidence, reloadEvidence, reloadInv, closed }) {
  const { can } = useAuth();
  const { label } = useCatalogs();
  const toast = useToast();
  const confirm = useConfirm();
  const [form, setForm] = useState(null);
  const [preview, setPreview] = useState(null);
  const writable = can('evidence:write') && !closed;

  const download = async (e) => {
    try {
      await api.download(`/evidence/${e.id}/file`, e.file_name);
    } catch (x) {
      toast.error(x.message);
    }
  };
  const del = async (e) => {
    const ok = await confirm({
      title: 'Eliminar evidencia',
      message: `Se eliminará «${e.title}» y su archivo. Se quitarán sus vínculos con hipótesis y análisis. Esta acción no se puede deshacer.`,
      confirmLabel: 'Eliminar',
      danger: true,
    });
    if (!ok) return;
    try {
      await api.del(`/evidence/${e.id}`);
      toast.ok('Evidencia eliminada');
      reloadEvidence();
      reloadInv();
    } catch (x) {
      toast.error(x.message);
    }
  };
  const saved = () => {
    setForm(null);
    reloadEvidence();
    reloadInv();
  };

  return (
    <div>
      <div className="row-between" style={{ marginBottom: 12 }}>
        <p className="muted">Las evidencias sustentan hechos, hipótesis y causas. Cada archivo conserva su huella SHA-256 para garantizar su integridad.</p>
        {writable && (
          <Button icon={Upload} onClick={() => setForm({})}>
            Cargar evidencia
          </Button>
        )}
      </div>
      {evidence.length === 0 ? (
        <Empty title="Sin evidencias">Cargue fotografías, declaraciones, registros o documentos relacionados con el accidente.</Empty>
      ) : (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>Ref.</th>
                <th>Evidencia</th>
                <th>Tipo</th>
                <th>Obtención</th>
                <th>Archivo</th>
                <th></th>
              </tr>
            </thead>
            <tbody>
              {evidence.map((e) => (
                <tr key={e.id}>
                  <td>
                    <Badge>E{e.id}</Badge>
                  </td>
                  <td>
                    <strong>{e.title}</strong>
                    {e.description && <div className="muted small">{e.description}</div>}
                  </td>
                  <td>{label('evidence_kind', e.kind)}</td>
                  <td className="small">
                    {fmtDate(e.collected_at)}
                    <div className="muted">{e.collected_by}</div>
                  </td>
                  <td className="small">
                    {e.file_name}
                    <div className="muted">{fmtBytes(e.size_bytes)}</div>
                    <div className="mono muted" title="SHA-256">
                      {e.sha256.slice(0, 16)}…
                    </div>
                  </td>
                  <td>
                    <div className="row" style={{ flexWrap: 'nowrap' }}>
                      {e.mime_type.startsWith('image/') && (
                        <button className="icon-btn" title="Previsualizar" aria-label="Previsualizar" onClick={() => setPreview(e)}>
                          <Eye size={16} />
                        </button>
                      )}
                      <button className="icon-btn" title="Descargar" aria-label="Descargar" onClick={() => download(e)}>
                        <Download size={16} />
                      </button>
                      {writable && (
                        <>
                          <button className="icon-btn" title="Editar" aria-label="Editar" onClick={() => setForm({ item: e })}>
                            <Pencil size={16} />
                          </button>
                          <button className="icon-btn" title="Eliminar" aria-label="Eliminar" onClick={() => del(e)}>
                            <Trash2 size={16} />
                          </button>
                        </>
                      )}
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {form && <EvidenceForm inv={inv} item={form.item} onClose={() => setForm(null)} onSaved={saved} />}
      {preview && <Preview item={preview} onClose={() => setPreview(null)} />}
    </div>
  );
}
