import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  AlertTriangle, ArrowLeft, ArrowRight, Camera, Check, ChevronDown, Loader2, QrCode, ScanText, SkipForward, Trash2,
} from 'lucide-react';
import PruebaCamara, { type ResultadoPrueba } from './PruebaCamara';

// ---------- Tipos y constantes ----------

const TIPOS_RAPIDOS: { tipo: string; texto: string }[] = [
  { tipo: 'Camara', texto: 'Cámara USB' },
  { tipo: 'Desktop', texto: 'Desktop' },
  { tipo: 'Laptop', texto: 'Laptop' },
  { tipo: 'Monitor', texto: 'Monitor' },
  { tipo: 'Impresora', texto: 'Impresora' },
  { tipo: 'Mouse', texto: 'Mouse' },
  { tipo: 'Teclado', texto: 'Teclado' },
  { tipo: 'Parlante', texto: 'Parlante' },
];
const TIPOS_TODOS = [
  'Desktop', 'Laptop', 'Servidor', 'Tablet', 'Monitor', 'Proyector', 'Impresora', 'Scanner', 'Router', 'Switch',
  'Access Point', 'Firewall', 'NAS', 'UPS', 'Regulador', 'Telefono IP', 'Radio Comunicador', 'Camara IP',
  'Televisor', 'Celular', 'Control Remoto',
  'Disco Externo', 'Mouse', 'Teclado', 'Parlante', 'Microfono', 'Camara', 'Pantalla', 'Audifono', 'Auricular',
  'Cargador', 'Cable USB', 'Cable HDMI', 'Adaptador', 'Otro',
];
const TIPOS_COMPONENTE = [
  'Ventilador', 'SSD', 'HDD', 'NVMe', 'RAM', 'Bateria', 'Fuente', 'Placa', 'CPU', 'GPU', 'Teclado', 'Pantalla',
  'Cargador', 'Disco', 'Disco Externo', 'Cable Poder', 'Cable HDMI', 'Cable VGA', 'Cable DisplayPort',
  'Cable Ethernet', 'Cable USB', 'Cable SATA', 'Patch Cord', 'Adaptador', 'Regulador', 'UPS', 'Bateria UPS',
  'Fusible', 'Tarjeta Red', 'Mouse', 'Parlante', 'Microfono', 'Camara', 'Disipador', 'Otro',
];
const ESTADOS = [
  { v: 'disponible', t: 'Disponible' },
  { v: 'activo', t: 'Activo (en uso)' },
  { v: 'averiado', t: 'Averiado' },
  { v: 'en_reparacion', t: 'En reparación' },
];

const esCamaraUSB = (tipo: string) => tipo === 'Camara' || tipo === 'Camaras';

interface Lote {
  tipo: string;
  sede: string;
  ubicacion: string;
  estado: string;
  codigoModo: 'etiqueta' | 'correlativo';
  prefijo: string;
  proveedor: string;
  fecha_compra: string;
  valor_compra: string;
}
const LOTE_DEFECTO: Lote = {
  tipo: 'Camara', sede: '', ubicacion: '', estado: 'disponible', codigoModo: 'etiqueta', prefijo: 'CAM-',
  proveedor: '', fecha_compra: '', valor_compra: '',
};

interface Item {
  etiquetaId: string;
  etiquetaCodigo: string;
  marca: string;
  modelo: string;
  numero_serie: string;
  codigo_activo: string;
  estado: string;
  asignado_a: string;
  notas: string;
  tipo_componente: string;
  parent_id: string;
}
const itemVacio = (estado: string): Item => ({
  etiquetaId: '', etiquetaCodigo: '', marca: '', modelo: '', numero_serie: '', codigo_activo: '', estado,
  asignado_a: '', notas: '', tipo_componente: '', parent_id: '',
});

interface Registrado {
  id: string;
  codigo: string;
  descripcion: string;
  serie: string;
  estado: string;
  aviso?: string;
}

const LS_LOTE = 'registro:lote';
const LS_SESION = 'registro:sesion';

function leerLS<T>(k: string, def: T): T {
  try {
    const v = localStorage.getItem(k);
    return v ? { ...def, ...JSON.parse(v) } : def;
  } catch {
    return def;
  }
}

async function textoError(r: Response): Promise<string> {
  const t = (await r.text()).trim();
  try {
    const j = JSON.parse(t);
    return j.error || j.message || t;
  } catch {
    return t || `Error ${r.status}`;
  }
}

const pareceEtiqueta = (c: string) =>
  /^ET-[0-9A-F]{8}$/i.test(c) || /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(c);

// Siguiente correlativo libre para un prefijo (CAM-001, CAM-002…)
async function siguienteCorrelativo(prefijo: string): Promise<string> {
  const r = await fetch(`/api/dispositivos?q=${encodeURIComponent(prefijo)}`);
  if (!r.ok) throw new Error(await textoError(r));
  const { dispositivos } = (await r.json()) as { dispositivos: { codigo_activo: string }[] };
  const esc = prefijo.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const re = new RegExp(`^${esc}(\\d+)$`, 'i');
  let max = 0;
  let ancho = 3;
  for (const d of dispositivos) {
    const m = d.codigo_activo.match(re);
    if (m) {
      max = Math.max(max, parseInt(m[1], 10));
      ancho = Math.max(ancho, m[1].length);
    }
  }
  return prefijo + String(max + 1).padStart(ancho, '0');
}

// ---------- Escaneos (Symbol en modo evdev → WebSocket) ----------

function useEscaneos(onCodigo: (c: string) => void) {
  const cb = useRef(onCodigo);
  cb.current = onCodigo;
  useEffect(() => {
    let ws: WebSocket | null = null;
    let timer: ReturnType<typeof setTimeout>;
    let cerrado = false;
    const conectar = () => {
      const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
      try {
        ws = new WebSocket(`${proto}//${location.host}/ws`);
      } catch {
        return;
      }
      ws.onopen = () => ws?.send(JSON.stringify({ type: 'auth', token: localStorage.getItem('token') || '' }));
      ws.onmessage = (ev) => {
        try {
          const msg = JSON.parse(ev.data);
          if (msg.type === 'scan_event' && msg.data?.code) cb.current(String(msg.data.code));
        } catch {}
      };
      ws.onclose = () => {
        if (!cerrado) timer = setTimeout(conectar, 3000);
      };
    };
    conectar();
    return () => {
      cerrado = true;
      clearTimeout(timer);
      ws?.close();
    };
  }, []);
}

// ---------- UI auxiliar ----------

const inputCls = 'w-full mt-1 border border-slate-200 rounded-lg px-3 py-2.5 text-base sm:text-sm focus:outline-none focus:ring-2 focus:ring-sky-400';
const btnPrim = 'inline-flex items-center justify-center gap-2 min-h-11 px-5 rounded-xl bg-sky-600 hover:bg-sky-500 text-white font-semibold disabled:opacity-50 transition';
const btnSec = 'inline-flex items-center justify-center gap-2 min-h-11 px-4 rounded-xl border border-slate-200 bg-white hover:bg-slate-50 text-slate-700 font-medium transition';

function Campo({ label, children, hint }: { label: string; children: React.ReactNode; hint?: React.ReactNode }) {
  return (
    <label className="block">
      <span className="text-xs font-semibold text-slate-600">{label}</span>
      {children}
      {hint && <span className="block text-xs text-slate-400 mt-1">{hint}</span>}
    </label>
  );
}

// ---------- Componente principal ----------

export default function RegistroWizard(): React.JSX.Element {
  const [lote, setLote] = useState<Lote>(LOTE_DEFECTO);
  const [paso, setPaso] = useState(0);
  const [item, setItem] = useState<Item>(itemVacio(LOTE_DEFECTO.estado));
  const tocados = useRef<Set<keyof Item>>(new Set());
  const [prueba, setPrueba] = useState<ResultadoPrueba | null>(null);
  const [ronda, setRonda] = useState(0);
  const [fotoEtiqueta, setFotoEtiqueta] = useState<Blob | null>(null);
  const [leyendo, setLeyendo] = useState(false);
  const [msgEtiqueta, setMsgEtiqueta] = useState<{ tipo: 'error' | 'ok' | 'info'; texto: React.ReactNode } | null>(null);
  const [msgIA, setMsgIA] = useState('');
  const [duplicado, setDuplicado] = useState<{ id: string; codigo: string } | null>(null);
  const [guardando, setGuardando] = useState(false);
  const [errorGuardar, setErrorGuardar] = useState('');
  const [sesion, setSesion] = useState<Registrado[]>([]);
  const [masDatos, setMasDatos] = useState(false);
  const [cargado, setCargado] = useState(false);
  const [codigoEscrito, setCodigoEscrito] = useState('');
  const etiquetaInput = useRef<HTMLInputElement>(null);
  const serieInput = useRef<HTMLInputElement>(null);
  const ultimoEscaneo = useRef({ c: '', t: 0 });

  const camara = esCamaraUSB(lote.tipo);
  const PASOS = ['Lote', 'Etiqueta', camara ? 'Probar e identificar' : 'Identificar', 'Confirmar'];

  // Restaurar lote y sesión (si hay lote guardado se empieza directo en Etiqueta)
  useEffect(() => {
    const l = leerLS(LS_LOTE, LOTE_DEFECTO);
    setLote(l);
    setItem(itemVacio(l.estado));
    try {
      setSesion(JSON.parse(localStorage.getItem(LS_SESION) || '[]'));
    } catch {}
    if (localStorage.getItem(LS_LOTE)) setPaso(1);
    setCargado(true);
  }, []);
  useEffect(() => {
    if (cargado) localStorage.setItem(LS_LOTE, JSON.stringify(lote));
  }, [lote, cargado]);
  useEffect(() => {
    if (cargado) localStorage.setItem(LS_SESION, JSON.stringify(sesion.slice(0, 300)));
  }, [sesion, cargado]);

  // Foco automático para que el lector Symbol (modo teclado) escriba en el campo correcto
  useEffect(() => {
    const t = setTimeout(() => {
      if (paso === 1) etiquetaInput.current?.focus();
      if (paso === 2) serieInput.current?.focus();
    }, 50);
    return () => clearTimeout(t);
  }, [paso]);

  const setCampo = (k: keyof Item, v: string, manual = true) => {
    if (manual) tocados.current.add(k);
    setItem((p) => ({ ...p, [k]: v }));
  };
  // Prellenar solo lo que el usuario no ha escrito a mano
  const sugerir = useCallback((datos: Partial<Item>) => {
    setItem((p) => {
      const n = { ...p };
      for (const [k, v] of Object.entries(datos) as [keyof Item, string][]) {
        if (v && !tocados.current.has(k)) n[k] = v;
      }
      return n;
    });
  }, []);

  // ---- Paso 2 (cámara): resultado de la prueba → sugerencias ----
  const onPrueba = useCallback((r: ResultadoPrueba) => {
    setPrueba(r);
    if (r.estado === 'probando' || r.estado === 'esperando') return;
    sugerir({ marca: r.marca, modelo: r.modelo, numero_serie: r.serie });
    if (!tocados.current.has('estado')) {
      setItem((p) => ({ ...p, estado: r.estado === 'ok' ? lote.estado : 'averiado' }));
    }
  }, [sugerir, lote.estado]);

  // ---- Paso 1: resolver etiqueta ----
  const resolverEtiqueta = useCallback(async (codigoCrudo: string) => {
    const codigo = codigoCrudo.trim();
    if (!codigo) return;
    setMsgEtiqueta({ tipo: 'info', texto: 'Buscando etiqueta…' });
    try {
      const r = await fetch(`/api/etiquetas/scan/${encodeURIComponent(codigo)}`);
      if (r.status === 404) {
        setMsgEtiqueta({ tipo: 'error', texto: `"${codigo}" no es una etiqueta del sistema. Genera/imprime etiquetas en Etiquetas.` });
        return;
      }
      if (!r.ok) throw new Error(await textoError(r));
      const d = await r.json();
      const et = d.etiqueta;
      if (!et) {
        const dev = d.dispositivo;
        setMsgEtiqueta({
          tipo: 'error',
          texto: dev ? <>Ese código ya pertenece a <a className="underline font-semibold" href={`/dispositivos/${dev.id}`}>{dev.codigo_activo}</a>.</> : 'El código corresponde a una caja de conjuntos, no a una etiqueta libre.',
        });
        return;
      }
      if (et.estado === 'asignado' || et.dispositivo_id || et.conjunto_id) {
        const dev = d.dispositivo;
        setMsgEtiqueta({
          tipo: 'error',
          texto: dev
            ? <>Esta etiqueta ya está registrada: <a className="underline font-semibold" href={`/dispositivos/${dev.id}`}>{dev.codigo_activo} · {dev.marca} {dev.modelo}</a>. Usa otra.</>
            : 'Esta etiqueta ya está asignada. Usa otra.',
        });
        return;
      }
      if (et.estado === 'anulado') {
        setMsgEtiqueta({ tipo: 'error', texto: 'Etiqueta anulada. Usa otra.' });
        return;
      }
      setItem((p) => ({ ...p, etiquetaId: et.id, etiquetaCodigo: et.codigo_barras || '' }));
      setMsgEtiqueta({ tipo: 'ok', texto: `Etiqueta ${et.codigo_barras || et.id.slice(0, 8)} lista` });
      setPaso(2);
    } catch (e) {
      setMsgEtiqueta({ tipo: 'error', texto: `No se pudo consultar la etiqueta: ${(e as Error).message}` });
    }
  }, []);

  // ---- Escaneos por WebSocket (lector en modo evdev) ----
  useEscaneos((code) => {
    const ahora = Date.now();
    if (ultimoEscaneo.current.c === code && ahora - ultimoEscaneo.current.t < 1500) return; // eco wedge+WS
    ultimoEscaneo.current = { c: code, t: ahora };
    if (paso === 1) void resolverEtiqueta(code);
    else if (paso === 2 && !pareceEtiqueta(code)) setCampo('numero_serie', code);
  });

  // ---- Paso 2: leer etiqueta del equipo con IA ----
  const leerConIA = async (f: File) => {
    setFotoEtiqueta(f);
    setLeyendo(true);
    setMsgIA('');
    try {
      const fd = new FormData();
      fd.append('foto', f);
      const r = await fetch('/api/ia/leer-etiqueta', { method: 'POST', body: fd });
      if (r.status === 503) {
        setMsgIA('IA no configurada en el servidor (VLM_URL). La foto se guardará igual como evidencia.');
        return;
      }
      if (!r.ok) throw new Error(await textoError(r));
      const d = await r.json();
      const leidos = [d.marca && 'marca', d.modelo && 'modelo', d.numero_serie && 'serie'].filter(Boolean);
      // La IA manda sobre lo detectado por USB (lo impreso es la marca real), pero no sobre lo escrito a mano
      sugerir({ marca: d.marca, modelo: d.modelo, numero_serie: d.numero_serie });
      if (d.otros && !tocados.current.has('notas')) setItem((p) => ({ ...p, notas: p.notas || d.otros }));
      setMsgIA(leidos.length ? `Leído: ${leidos.join(', ')} (confianza ${d.confianza || '?'}). Revísalo.` : 'No se pudo leer texto útil. Prueba con más luz y de frente.');
    } catch (e) {
      setMsgIA(`Error leyendo la etiqueta: ${(e as Error).message}`);
    } finally {
      setLeyendo(false);
    }
  };

  // ---- Paso 2: aviso de serie duplicada ----
  useEffect(() => {
    const s = item.numero_serie.trim();
    setDuplicado(null);
    if (s.length < 4) return;
    const t = setTimeout(async () => {
      try {
        const r = await fetch(`/api/dispositivos?q=${encodeURIComponent(s)}&limit=10`);
        if (!r.ok) return;
        const { dispositivos } = await r.json();
        const m = (dispositivos as { id: string; codigo_activo: string; numero_serie: string }[])
          .find((d) => d.numero_serie?.toLowerCase() === s.toLowerCase());
        if (m) setDuplicado({ id: m.id, codigo: m.codigo_activo });
      } catch {}
    }, 500);
    return () => clearTimeout(t);
  }, [item.numero_serie]);

  // ---- Paso 3: código de activo propuesto ----
  const proponerCodigo = useCallback(async () => {
    if (tocados.current.has('codigo_activo')) return;
    let codigo = '';
    if (lote.codigoModo === 'correlativo' && lote.prefijo.trim()) {
      try {
        codigo = await siguienteCorrelativo(lote.prefijo.trim());
      } catch {}
    }
    if (!codigo) codigo = item.etiquetaCodigo || `${lote.prefijo.trim() || 'INV-'}${Date.now().toString(36).toUpperCase()}`;
    setItem((p) => ({ ...p, codigo_activo: codigo }));
  }, [lote.codigoModo, lote.prefijo, item.etiquetaCodigo]);

  useEffect(() => {
    if (paso === 3) void proponerCodigo();
  }, [paso, proponerCodigo]);

  // ---- Guardar ----
  const especificaciones = useMemo(() => {
    if (!camara || !prueba || prueba.estado === 'esperando') return item.notas;
    const spec: Record<string, unknown> = {
      usb: prueba.vid && prueba.pid ? `${prueba.vid}:${prueba.pid}` : undefined,
      nombre_usb: prueba.label || undefined,
      resolucion_max: prueba.resolucion || undefined,
      prueba: {
        resultado: prueba.estado,
        brillo: prueba.stats?.brillo,
        contraste: prueba.stats?.contraste,
        fecha: new Date().toISOString(),
      },
      notas: item.notas || undefined,
    };
    return JSON.stringify(spec);
  }, [camara, prueba, item.notas]);

  const guardar = async (verFicha: boolean) => {
    setGuardando(true);
    setErrorGuardar('');
    const payload: Record<string, unknown> = {
      codigo_activo: item.codigo_activo.trim(),
      numero_serie: item.numero_serie.trim(),
      tipo: lote.tipo,
      marca: item.marca.trim() || 'Genérica',
      modelo: item.modelo.trim() || 'Sin modelo',
      especificaciones,
      estado: item.estado,
      valor_compra: parseFloat(lote.valor_compra) || 0,
      proveedor: lote.proveedor.trim(),
      ubicacion: lote.ubicacion.trim(),
      fecha_compra: lote.fecha_compra,
      asignado_a: item.asignado_a.trim() || null,
    };
    if (lote.sede.trim()) payload.sede = lote.sede.trim();
    if (item.etiquetaId) payload.etiqueta_id = item.etiquetaId;
    if (item.tipo_componente) payload.tipo_componente = item.tipo_componente;
    if (item.parent_id.trim()) payload.parent_id = item.parent_id.trim();

    try {
      let id = '';
      for (let intento = 0; intento < 3 && !id; intento++) {
        const r = await fetch('/api/dispositivos', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(payload),
        });
        if (r.ok) {
          id = (await r.json()).id;
          break;
        }
        const err = await textoError(r);
        // Correlativo ocupado (otra persona registró a la vez): recalcular y reintentar
        if (r.status === 409 && /UNIQUE.*codigo_activo/i.test(err) && lote.codigoModo === 'correlativo' && !tocados.current.has('codigo_activo')) {
          payload.codigo_activo = await siguienteCorrelativo(lote.prefijo.trim());
          continue;
        }
        throw new Error(/UNIQUE.*codigo_activo/i.test(err) ? `El código "${payload.codigo_activo}" ya existe. Cámbialo en "Más datos".` : err);
      }
      if (!id) throw new Error('No se pudo obtener un código libre; edítalo en "Más datos".');

      // Evidencias: fotograma de la prueba + foto de la etiqueta del equipo
      let aviso = '';
      const fotos: [Blob, string][] = [];
      if (prueba?.foto && camara) fotos.push([prueba.foto, 'prueba_camara.jpg']);
      if (fotoEtiqueta) fotos.push([fotoEtiqueta, 'etiqueta_equipo.jpg']);
      for (const [blob, nombre] of fotos) {
        const fd = new FormData();
        fd.append('entidad_tipo', 'dispositivo');
        fd.append('entidad_id', id);
        fd.append('fotos', new File([blob], nombre, { type: blob.type || 'image/jpeg' }));
        try {
          const fr = await fetch('/api/evidencia/upload', { method: 'POST', body: fd });
          if (!fr.ok) aviso = `fotos no subidas: ${await textoError(fr)}`;
        } catch (e) {
          aviso = `fotos no subidas: ${(e as Error).message}`;
        }
      }

      setSesion((s) => [{
        id,
        codigo: String(payload.codigo_activo),
        descripcion: `${payload.marca} ${payload.modelo}`,
        serie: String(payload.numero_serie || ''),
        estado: item.estado,
        aviso: aviso || undefined,
      }, ...s]);

      if (verFicha) {
        location.href = `/dispositivos/${id}`;
        return;
      }
      siguienteItem();
      setMsgEtiqueta({ tipo: 'ok', texto: `✓ ${payload.codigo_activo} guardado${aviso ? ` (${aviso})` : ''}. Escanea la siguiente etiqueta.` });
    } catch (e) {
      setErrorGuardar((e as Error).message);
    } finally {
      setGuardando(false);
    }
  };

  const siguienteItem = () => {
    tocados.current = new Set();
    setItem(itemVacio(lote.estado));
    setPrueba(null);
    setFotoEtiqueta(null);
    setMsgIA('');
    setDuplicado(null);
    setMasDatos(false);
    setRonda((r) => r + 1);
    setPaso(1);
  };

  // ---------- Render por paso ----------

  const pasoLote = (
    <form className="space-y-5" onSubmit={(e) => { e.preventDefault(); setItem(itemVacio(lote.estado)); setPaso(1); }}>
      <div>
        <p className="text-xs font-semibold text-slate-600 mb-2">¿Qué vas a registrar?</p>
        <div className="grid grid-cols-2 sm:grid-cols-4 gap-2">
          {TIPOS_RAPIDOS.map((t) => (
            <button
              key={t.tipo}
              type="button"
              onClick={() => setLote((l) => ({ ...l, tipo: t.tipo, prefijo: t.tipo === 'Camara' && !l.prefijo ? 'CAM-' : l.prefijo }))}
              className={`min-h-12 rounded-xl border text-sm font-medium transition ${lote.tipo === t.tipo ? 'border-sky-500 bg-sky-50 text-sky-800 ring-2 ring-sky-200' : 'border-slate-200 bg-white hover:bg-slate-50'}`}
            >
              {t.tipo === 'Camara' && <Camera className="inline w-4 h-4 mr-1 -mt-0.5" />}{t.texto}
            </button>
          ))}
        </div>
        <select
          value={TIPOS_RAPIDOS.some((t) => t.tipo === lote.tipo) ? '' : lote.tipo}
          onChange={(e) => e.target.value && setLote((l) => ({ ...l, tipo: e.target.value }))}
          className={`${inputCls} text-slate-600`}
        >
          <option value="">Otro tipo…</option>
          {TIPOS_TODOS.map((t) => <option key={t} value={t}>{t}</option>)}
        </select>
      </div>

      <div className="grid sm:grid-cols-2 gap-4">
        <Campo label="Sede"><input value={lote.sede} onChange={(e) => setLote({ ...lote, sede: e.target.value })} placeholder="Sede A" className={inputCls} /></Campo>
        <Campo label="Ubicación"><input value={lote.ubicacion} onChange={(e) => setLote({ ...lote, ubicacion: e.target.value })} placeholder="Bodega, Aula 3…" className={inputCls} /></Campo>
      </div>

      <details className="group rounded-xl border border-slate-200 p-3">
        <summary className="cursor-pointer text-sm font-medium text-slate-600 flex items-center gap-1 list-none">
          <ChevronDown className="w-4 h-4 group-open:rotate-180 transition" /> Más datos del lote (opcional)
        </summary>
        <div className="grid sm:grid-cols-2 gap-4 mt-3">
          <Campo label="Código de activo" hint={lote.codigoModo === 'etiqueta' ? 'Se usa el código impreso de la etiqueta (ET-…)' : `Ej.: ${lote.prefijo || 'CAM-'}001, ${lote.prefijo || 'CAM-'}002…`}>
            <div className="flex gap-2">
              <select value={lote.codigoModo} onChange={(e) => setLote({ ...lote, codigoModo: e.target.value as Lote['codigoModo'] })} className={inputCls}>
                <option value="etiqueta">Código de la etiqueta</option>
                <option value="correlativo">Correlativo</option>
              </select>
              {lote.codigoModo === 'correlativo' && (
                <input value={lote.prefijo} onChange={(e) => setLote({ ...lote, prefijo: e.target.value.toUpperCase() })} placeholder="CAM-" className={`${inputCls} font-mono`} />
              )}
            </div>
          </Campo>
          <Campo label="Estado si la prueba sale bien">
            <select value={lote.estado} onChange={(e) => setLote({ ...lote, estado: e.target.value })} className={inputCls}>
              {ESTADOS.filter((s) => s.v === 'disponible' || s.v === 'activo').map((s) => <option key={s.v} value={s.v}>{s.t}</option>)}
            </select>
          </Campo>
          <Campo label="Proveedor"><input value={lote.proveedor} onChange={(e) => setLote({ ...lote, proveedor: e.target.value })} className={inputCls} /></Campo>
          <Campo label="Fecha de compra"><input type="date" value={lote.fecha_compra} onChange={(e) => setLote({ ...lote, fecha_compra: e.target.value })} className={inputCls} /></Campo>
          <Campo label="Valor unitario"><input type="number" step="0.01" value={lote.valor_compra} onChange={(e) => setLote({ ...lote, valor_compra: e.target.value })} placeholder="0.00" className={inputCls} /></Campo>
        </div>
      </details>

      <div className="flex justify-end">
        <button type="submit" className={btnPrim}>Empezar <ArrowRight className="w-4 h-4" /></button>
      </div>
    </form>
  );

  const pasoEtiqueta = (
    <div className="space-y-4">
      <div className="text-center py-4">
        <QrCode className="w-12 h-12 mx-auto text-sky-600" />
        <p className="mt-2 font-semibold text-slate-800">Pega una etiqueta al equipo y escanéala</p>
        <p className="text-sm text-slate-500">Con el lector USB o escribiendo el código ET-…</p>
      </div>
      <form onSubmit={(e) => { e.preventDefault(); void resolverEtiqueta(codigoEscrito); setCodigoEscrito(''); }} className="flex gap-2">
        <input
          ref={etiquetaInput}
          value={codigoEscrito}
          onChange={(e) => setCodigoEscrito(e.target.value)}
          placeholder="ET-XXXXXXXX o UUID"
          autoComplete="off"
          className={`${inputCls} mt-0 font-mono`}
        />
        <button type="submit" className={btnPrim}>OK</button>
      </form>
      {msgEtiqueta && (
        <div className={`rounded-xl p-3 text-sm ${msgEtiqueta.tipo === 'error' ? 'bg-rose-50 text-rose-700 border border-rose-200' : msgEtiqueta.tipo === 'ok' ? 'bg-emerald-50 text-emerald-700 border border-emerald-200' : 'bg-slate-50 text-slate-600 border border-slate-200'}`}>
          {msgEtiqueta.texto}
        </div>
      )}
      <div className="flex justify-between">
        <button type="button" onClick={() => setPaso(0)} className={btnSec}><ArrowLeft className="w-4 h-4" /> Lote</button>
        <button type="button" onClick={() => { setItem((p) => ({ ...p, etiquetaId: '', etiquetaCodigo: '' })); setMsgEtiqueta(null); setPaso(2); }} className={btnSec}>
          Sin etiqueta <SkipForward className="w-4 h-4" />
        </button>
      </div>
    </div>
  );

  const pasoIdentificar = (
    <form className="space-y-4" onSubmit={(e) => { e.preventDefault(); setPaso(3); }}>
      {/* la prueba de cámara está montada fuera (persistente); aquí solo los datos */}
      <div className="grid sm:grid-cols-2 gap-4">
        <Campo label="Marca"><input value={item.marca} onChange={(e) => setCampo('marca', e.target.value)} placeholder={camara ? 'Se detecta al conectar' : 'Logitech, HP…'} className={inputCls} /></Campo>
        <Campo label="Modelo"><input value={item.modelo} onChange={(e) => setCampo('modelo', e.target.value)} placeholder={camara ? 'Se detecta al conectar' : ''} className={inputCls} /></Campo>
      </div>
      <Campo
        label="Número de serie"
        hint={duplicado
          ? <span className="text-amber-600 font-medium">⚠ Ya existe un equipo con esta serie: <a className="underline" href={`/dispositivos/${duplicado.id}`}>{duplicado.codigo}</a></span>
          : 'Escanea el código de barras S/N de la etiqueta del equipo, o léela con foto'}
      >
        <input
          ref={serieInput}
          value={item.numero_serie}
          onChange={(e) => setCampo('numero_serie', e.target.value)}
          onKeyDown={(e) => { if (e.key === 'Enter') e.preventDefault(); }}
          placeholder="S/N"
          autoComplete="off"
          className={`${inputCls} font-mono`}
        />
      </Campo>

      <div className="flex flex-wrap items-center gap-2">
        <label className={`${btnSec} cursor-pointer`}>
          {leyendo ? <Loader2 className="w-4 h-4 animate-spin" /> : <ScanText className="w-4 h-4" />}
          {leyendo ? 'Leyendo…' : fotoEtiqueta ? 'Otra foto de la etiqueta' : 'Leer etiqueta con foto'}
          <input
            type="file"
            accept="image/*"
            capture="environment"
            className="hidden"
            disabled={leyendo}
            onChange={(e) => { const f = e.target.files?.[0]; e.target.value = ''; if (f) void leerConIA(f); }}
          />
        </label>
        {fotoEtiqueta && <span className="text-xs text-slate-500">📎 foto adjunta</span>}
      </div>
      {msgIA && <p className="text-xs text-slate-600 bg-slate-50 border border-slate-200 rounded-lg p-2">{msgIA}</p>}

      <div className="flex justify-between">
        <button type="button" onClick={() => setPaso(1)} className={btnSec}><ArrowLeft className="w-4 h-4" /> Etiqueta</button>
        <button type="submit" className={btnPrim} disabled={camara && prueba?.estado === 'probando'}>
          Continuar <ArrowRight className="w-4 h-4" />
        </button>
      </div>
    </form>
  );

  const resumen: [string, string][] = [
    ['Tipo', lote.tipo],
    ['Equipo', `${item.marca || 'Genérica'} ${item.modelo || ''}`.trim()],
    ['Serie', item.numero_serie || '—'],
    ['Etiqueta', item.etiquetaCodigo || (item.etiquetaId ? item.etiquetaId.slice(0, 8) : 'sin etiqueta')],
    ['Lugar', [lote.sede, lote.ubicacion].filter(Boolean).join(' · ') || 'Almacén'],
  ];
  if (camara) {
    resumen.push(['Prueba', prueba ? (prueba.estado === 'ok' ? `✓ ${prueba.mensaje}` : prueba.estado === 'esperando' ? 'no probada' : `✗ ${prueba.mensaje}`) : 'no probada']);
  }

  const pasoConfirmar = (
    <form className="space-y-4" onSubmit={(e) => { e.preventDefault(); if (!guardando) void guardar(false); }}>
      <dl className="grid grid-cols-[auto,1fr] gap-x-4 gap-y-1.5 text-sm bg-slate-50 rounded-xl p-4">
        {resumen.map(([k, v]) => (
          <React.Fragment key={k}>
            <dt className="text-slate-500">{k}</dt>
            <dd className={`font-medium text-slate-800 break-words ${k === 'Prueba' && prueba?.estado !== 'ok' ? 'text-rose-700' : ''}`}>{v}</dd>
          </React.Fragment>
        ))}
        <dt className="text-slate-500">Código</dt>
        <dd className="font-mono font-semibold text-slate-900">{item.codigo_activo || '…'}</dd>
      </dl>

      <div>
        <p className="text-xs font-semibold text-slate-600 mb-2">Estado</p>
        <div className="grid grid-cols-2 sm:grid-cols-4 gap-2">
          {ESTADOS.map((s) => (
            <button
              key={s.v}
              type="button"
              onClick={() => setCampo('estado', s.v)}
              className={`min-h-11 rounded-xl border text-sm font-medium ${item.estado === s.v ? (s.v === 'averiado' || s.v === 'en_reparacion' ? 'border-rose-400 bg-rose-50 text-rose-800' : 'border-emerald-400 bg-emerald-50 text-emerald-800') : 'border-slate-200 bg-white hover:bg-slate-50'}`}
            >{s.t}</button>
          ))}
        </div>
      </div>

      <div className="rounded-xl border border-slate-200">
        <button type="button" onClick={() => setMasDatos((v) => !v)} className="w-full p-3 text-sm font-medium text-slate-600 flex items-center gap-1">
          <ChevronDown className={`w-4 h-4 transition ${masDatos ? 'rotate-180' : ''}`} /> Más datos (opcional)
        </button>
        {masDatos && (
          <div className="grid sm:grid-cols-2 gap-4 p-3 pt-0">
            <Campo label="Código de activo"><input value={item.codigo_activo} onChange={(e) => setCampo('codigo_activo', e.target.value)} className={`${inputCls} font-mono`} /></Campo>
            <Campo label="Asignado a"><input value={item.asignado_a} onChange={(e) => setCampo('asignado_a', e.target.value)} placeholder="Persona o área" className={inputCls} /></Campo>
            <Campo label="Notas"><input value={item.notas} onChange={(e) => setCampo('notas', e.target.value)} className={inputCls} /></Campo>
            <Campo label="Es componente de otro equipo" hint="UUID del equipo o código de su etiqueta">
              <div className="flex gap-2">
                <select value={item.tipo_componente} onChange={(e) => setCampo('tipo_componente', e.target.value)} className={inputCls}>
                  <option value="">No</option>
                  {TIPOS_COMPONENTE.map((t) => <option key={t}>{t}</option>)}
                </select>
                {item.tipo_componente && <input value={item.parent_id} onChange={(e) => setCampo('parent_id', e.target.value)} placeholder="Equipo padre" className={`${inputCls} font-mono`} />}
              </div>
            </Campo>
          </div>
        )}
      </div>

      {errorGuardar && <div className="rounded-xl p-3 text-sm bg-rose-50 text-rose-700 border border-rose-200 flex gap-2"><AlertTriangle className="w-4 h-4 shrink-0 mt-0.5" />{errorGuardar}</div>}

      <div className="flex flex-col-reverse sm:flex-row sm:justify-between gap-2">
        <button type="button" onClick={() => setPaso(2)} className={btnSec}><ArrowLeft className="w-4 h-4" /> Atrás</button>
        <div className="flex flex-col sm:flex-row gap-2">
          <button type="button" disabled={guardando || !item.codigo_activo} onClick={() => void guardar(true)} className={btnSec}>Guardar y ver ficha</button>
          <button type="submit" disabled={guardando || !item.codigo_activo} className={btnPrim}>
            {guardando ? <Loader2 className="w-4 h-4 animate-spin" /> : <Check className="w-4 h-4" />} Guardar y siguiente
          </button>
        </div>
      </div>
    </form>
  );

  return (
    <div className="space-y-6">
      {/* Indicador de pasos */}
      <ol className="flex items-center gap-1 sm:gap-2 text-xs sm:text-sm">
        {PASOS.map((nombre, i) => (
          <li key={nombre} className="flex-1 flex items-center gap-1 sm:gap-2 min-w-0">
            <button
              type="button"
              disabled={i >= paso}
              onClick={() => setPaso(i)}
              className={`shrink-0 w-7 h-7 sm:w-8 sm:h-8 rounded-full flex items-center justify-center font-bold ${i < paso ? 'bg-emerald-500 text-white' : i === paso ? 'bg-sky-600 text-white ring-4 ring-sky-100' : 'bg-slate-200 text-slate-500'}`}
            >{i < paso ? <Check className="w-4 h-4" /> : i + 1}</button>
            <span className={`truncate ${i === paso ? 'font-semibold text-slate-900' : 'text-slate-500 hidden sm:inline'}`}>{nombre}</span>
            {i < PASOS.length - 1 && <span className="flex-1 h-px bg-slate-200 min-w-2" />}
          </li>
        ))}
      </ol>

      {paso > 0 && (
        <p className="text-xs text-slate-500 -mt-3">
          Lote: <b>{lote.tipo === 'Camara' ? 'Cámara USB' : lote.tipo}</b>{lote.sede && ` · ${lote.sede}`}{lote.ubicacion && ` · ${lote.ubicacion}`}
          {' · '}<button type="button" onClick={() => setPaso(0)} className="underline">cambiar</button>
        </p>
      )}

      <div className="bg-white border border-slate-200 rounded-2xl p-4 sm:p-6 shadow-sm space-y-4">
        {/* Prueba de cámara siempre montada durante el lote: detecta la conexión aunque estés en otro paso */}
        {camara && paso > 0 && (
          <div className={paso === 2 ? '' : 'hidden'}>
            <PruebaCamara onResultado={onPrueba} ronda={ronda} />
          </div>
        )}
        {paso === 0 && pasoLote}
        {paso === 1 && pasoEtiqueta}
        {paso === 2 && pasoIdentificar}
        {paso === 3 && pasoConfirmar}
      </div>

      {sesion.length > 0 && (
        <div className="bg-white border border-slate-200 rounded-2xl p-4 shadow-sm">
          <div className="flex justify-between items-center mb-2">
            <h2 className="font-semibold text-slate-800">Registrados en esta sesión: {sesion.length}</h2>
            <button type="button" onClick={() => confirm('¿Vaciar la lista? (los equipos siguen registrados)') && setSesion([])} className="text-xs text-slate-500 inline-flex items-center gap-1 hover:text-rose-600">
              <Trash2 className="w-3.5 h-3.5" /> Vaciar lista
            </button>
          </div>
          <ul className="divide-y divide-slate-100 text-sm max-h-80 overflow-auto">
            {sesion.map((r) => (
              <li key={r.id} className="py-2 flex items-center gap-3">
                <a href={`/dispositivos/${r.id}`} className="font-mono font-semibold text-sky-700 hover:underline">{r.codigo}</a>
                <span className="flex-1 truncate text-slate-600">{r.descripcion}{r.serie && <span className="text-slate-400 font-mono"> · {r.serie}</span>}</span>
                {r.aviso && <AlertTriangle className="w-4 h-4 text-amber-500" aria-label={r.aviso} />}
                <span className={`text-xs px-2 py-0.5 rounded-full ${r.estado === 'averiado' || r.estado === 'en_reparacion' ? 'bg-rose-100 text-rose-700' : 'bg-emerald-100 text-emerald-700'}`}>{r.estado}</span>
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}
