import React, { useCallback, useEffect, useRef, useState } from 'react';
import { CheckCircle2, Loader2, RefreshCw, Usb, VideoOff, AlertTriangle } from 'lucide-react';
import {
  type CamaraServidor,
  type StatsFrame,
  capturarJPEG,
  esIntegrada,
  frameValido,
  marcaPorVID,
  parsearEtiquetaCamara,
  serieUSBUtil,
  statsFrame,
} from '../lib/usbCamaras';

export type EstadoPrueba = 'esperando' | 'probando' | 'ok' | 'oscura' | 'sin_senal';

export interface ResultadoPrueba {
  estado: EstadoPrueba;
  mensaje: string;
  label: string;
  vid: string | null;
  pid: string | null;
  marca: string; // sugerida
  modelo: string; // sugerido
  serie: string; // del descriptor USB (solo si está conectada al servidor)
  resolucion: string;
  stats: StatsFrame | null;
  foto: Blob | null;
}

interface Props {
  onResultado: (r: ResultadoPrueba) => void;
  // Cambia al pasar a la siguiente cámara del lote: la ya probada no se vuelve a elegir
  // hasta que se desconecte (evita registrar dos veces la misma si no se cambió).
  ronda: number;
}

const VACIO: Omit<ResultadoPrueba, 'estado' | 'mensaje'> = {
  label: '', vid: null, pid: null, marca: '', modelo: '', serie: '', resolucion: '', stats: null, foto: null,
};

const esperar = (ms: number) => new Promise((r) => setTimeout(r, ms));

// Detecta la cámara USB conectada, la abre, comprueba que entrega imagen real y saca los datos de identificación.
export default function PruebaCamara({ onResultado, ronda }: Props): React.JSX.Element {
  const [camaras, setCamaras] = useState<MediaDeviceInfo[]>([]);
  const [sel, setSel] = useState<string>('');
  const [res, setRes] = useState<ResultadoPrueba>({ ...VACIO, estado: 'esperando', mensaje: 'Conecta la cámara USB…' });
  const [errorGlobal, setErrorGlobal] = useState<string>('');
  const videoRef = useRef<HTMLVideoElement>(null);
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const streamRef = useRef<MediaStream | null>(null);
  const corridaRef = useRef(0);
  const idsPreviosRef = useRef<Set<string>>(new Set());
  const inicializadoRef = useRef(false);
  const yaProbadasRef = useRef<Set<string>>(new Set());
  const selRef = useRef('');
  const onResultadoRef = useRef(onResultado);
  onResultadoRef.current = onResultado;

  const publicar = useCallback((r: ResultadoPrueba) => {
    setRes(r);
    onResultadoRef.current(r);
  }, []);

  const parar = () => {
    streamRef.current?.getTracks().forEach((t) => t.stop());
    streamRef.current = null;
    if (videoRef.current) videoRef.current.srcObject = null;
  };

  const enumerar = useCallback(async () => {
    const todos = await navigator.mediaDevices.enumerateDevices();
    const vids = todos.filter((d) => d.kind === 'videoinput' && d.deviceId);
    const ids = new Set(vids.map((d) => d.deviceId));
    const primera = !inicializadoRef.current;
    inicializadoRef.current = true;
    const previos = idsPreviosRef.current;
    idsPreviosRef.current = ids;
    // una cámara desconectada deja de estar "ya probada": si vuelve a entrar es otra unidad
    for (const id of [...yaProbadasRef.current]) if (!ids.has(id)) yaProbadasRef.current.delete(id);
    const nuevas = primera ? [] : vids.filter((d) => !previos.has(d.deviceId) && !esIntegrada(d.label));
    const actual = selRef.current;
    let siguiente = '';
    if (nuevas.length > 0) siguiente = nuevas[nuevas.length - 1].deviceId; // recién enchufada
    else if (actual && ids.has(actual)) siguiente = actual;
    else {
      const libres = vids.filter((d) => !yaProbadasRef.current.has(d.deviceId));
      const externas = libres.filter((d) => !esIntegrada(d.label));
      siguiente = (externas[0] || (primera ? libres[0] : undefined))?.deviceId || '';
    }
    setCamaras(vids);
    selRef.current = siguiente;
    setSel(siguiente);
  }, []);

  // Siguiente cámara del lote: soltar la actual y esperar a que conecten otra
  const rondaRef = useRef(ronda);
  useEffect(() => {
    if (rondaRef.current === ronda) return;
    rondaRef.current = ronda;
    if (selRef.current) yaProbadasRef.current.add(selRef.current);
    selRef.current = '';
    setSel('');
    if (navigator.mediaDevices?.enumerateDevices) void enumerar();
  }, [ronda, enumerar]);

  // Permiso inicial (sin él, enumerateDevices no da nombres) + escucha de conexión/desconexión
  useEffect(() => {
    if (!navigator.mediaDevices?.getUserMedia) {
      setErrorGlobal('El navegador no permite usar cámaras en esta página. Ábrela por HTTPS o desde localhost en la PC donde enchufas la cámara.');
      return;
    }
    let vivo = true;
    (async () => {
      try {
        const s = await navigator.mediaDevices.getUserMedia({ video: true, audio: false });
        s.getTracks().forEach((t) => t.stop());
      } catch (e) {
        const err = e as DOMException;
        if (err.name === 'NotAllowedError') {
          setErrorGlobal('Permiso de cámara denegado. Habilítalo en el candado de la barra de direcciones.');
          return;
        }
        // NotFoundError: aún no hay cámara conectada; se detectará con devicechange
      }
      if (vivo) await enumerar();
    })();
    const onChange = () => void enumerar();
    navigator.mediaDevices.addEventListener('devicechange', onChange);
    return () => {
      vivo = false;
      navigator.mediaDevices.removeEventListener('devicechange', onChange);
      corridaRef.current++;
      parar();
    };
  }, [enumerar]);

  const probar = useCallback(async (deviceId: string) => {
    const corrida = ++corridaRef.current;
    parar();
    const info = camaras.find((d) => d.deviceId === deviceId);
    const id = parsearEtiquetaCamara(info?.label || '');
    const base = {
      ...VACIO,
      label: info?.label || '',
      vid: id.vid,
      pid: id.pid,
      marca: marcaPorVID(id.vid),
      modelo: id.nombre,
    };
    publicar({ ...base, estado: 'probando', mensaje: 'Abriendo cámara…' });

    let stream: MediaStream;
    try {
      stream = await navigator.mediaDevices.getUserMedia({
        video: { deviceId: { exact: deviceId }, width: { ideal: 1920 }, height: { ideal: 1080 } },
        audio: false,
      });
    } catch (e) {
      if (corrida !== corridaRef.current) return;
      const err = e as DOMException;
      const mensaje =
        err.name === 'NotReadableError'
          ? 'La cámara no entrega video: está en uso por otro programa o está dañada.'
          : err.name === 'OverconstrainedError' || err.name === 'NotFoundError'
            ? 'La cámara se desconectó.'
            : `No se pudo abrir la cámara (${err.name}).`;
      publicar({ ...base, estado: 'sin_senal', mensaje });
      return;
    }
    if (corrida !== corridaRef.current) {
      stream.getTracks().forEach((t) => t.stop());
      return;
    }
    streamRef.current = stream;
    const video = videoRef.current!;
    video.srcObject = stream;
    await video.play().catch(() => {});

    // Muestrear hasta 5 s: la autoexposición tarda ~1 s en estabilizar
    let mejor: StatsFrame | null = null;
    let validos = 0;
    const t0 = Date.now();
    await esperar(700);
    while (Date.now() - t0 < 5000 && corrida === corridaRef.current) {
      const s = canvasRef.current ? statsFrame(video, canvasRef.current) : null;
      if (s) {
        if (!mejor || s.contraste > mejor.contraste) mejor = s;
        validos = frameValido(s) ? validos + 1 : 0;
        if (validos >= 2) break;
      }
      await esperar(250);
    }
    if (corrida !== corridaRef.current) return;

    const track = stream.getVideoTracks()[0];
    const caps = (track.getCapabilities?.() || {}) as MediaTrackCapabilities;
    const set = track.getSettings();
    const ancho = caps.width?.max || set.width;
    const alto = caps.height?.max || set.height;
    const resolucion = ancho && alto ? `${ancho}x${alto}` : '';

    // Datos del descriptor USB si la cámara está enchufada al servidor (aporta número de serie)
    let serie = '';
    let marca = base.marca;
    let modelo = base.modelo;
    if (id.vid && id.pid) {
      try {
        const r = await fetch('/api/usb/camaras');
        if (r.ok) {
          const lista = (await r.json()) as CamaraServidor[];
          const iguales = lista.filter((c) => c.vendor_id === id.vid && c.product_id === id.pid);
          if (iguales.length === 1) {
            serie = serieUSBUtil(iguales[0].numero_serie);
            if (!marca && iguales[0].fabricante) marca = iguales[0].fabricante;
            if (iguales[0].producto && !modelo) modelo = iguales[0].producto;
          }
        }
      } catch {}
    }
    if (corrida !== corridaRef.current) return;

    const foto = video.videoWidth ? await capturarJPEG(video) : null;
    const comun = { ...base, marca, modelo, serie, resolucion, stats: mejor, foto };
    if (!mejor) {
      publicar({ ...comun, estado: 'sin_senal', mensaje: 'La cámara abrió pero no llegaron fotogramas.' });
    } else if (validos >= 2 || frameValido(mejor)) {
      publicar({ ...comun, estado: 'ok', mensaje: `Funciona · ${resolucion || 'resolución desconocida'}` });
    } else {
      publicar({ ...comun, estado: 'oscura', mensaje: 'Imagen negra o plana. ¿Tiene la tapa del lente puesta? Destápala y pulsa Repetir.' });
    }
  }, [camaras, publicar]);

  useEffect(() => {
    if (sel) void probar(sel);
    else {
      corridaRef.current++;
      parar();
      publicar({ ...VACIO, estado: 'esperando', mensaje: 'Conecta la cámara USB…' });
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [sel]);

  if (errorGlobal) {
    return (
      <div className="rounded-xl border border-rose-200 bg-rose-50 p-4 text-sm text-rose-700 flex gap-2">
        <AlertTriangle className="w-5 h-5 shrink-0" /> {errorGlobal}
      </div>
    );
  }

  const color =
    res.estado === 'ok' ? 'border-emerald-300 bg-emerald-50 text-emerald-800'
    : res.estado === 'probando' || res.estado === 'esperando' ? 'border-slate-200 bg-slate-50 text-slate-600'
    : 'border-rose-300 bg-rose-50 text-rose-800';
  const Icono =
    res.estado === 'ok' ? CheckCircle2 : res.estado === 'probando' ? Loader2 : res.estado === 'esperando' ? Usb : VideoOff;

  return (
    <div className="space-y-3">
      <div className="relative aspect-video bg-slate-900 rounded-xl overflow-hidden">
        <video ref={videoRef} playsInline muted className="w-full h-full object-contain" />
        {!sel && (
          <div className="absolute inset-0 flex flex-col items-center justify-center text-slate-400 gap-2">
            <Usb className="w-10 h-10" />
            <span className="text-sm">{ronda > 0 ? 'Desconecta la anterior y conecta la siguiente cámara' : 'Conecta la cámara USB: se detecta sola'}</span>
          </div>
        )}
      </div>
      <canvas ref={canvasRef} className="hidden" />

      <div className={`rounded-xl border p-3 text-sm flex items-center gap-2 ${color}`}>
        <Icono className={`w-5 h-5 shrink-0 ${res.estado === 'probando' ? 'animate-spin' : ''}`} />
        <span className="flex-1">{res.mensaje}</span>
        {sel && res.estado !== 'probando' && (
          <button type="button" onClick={() => void probar(sel)} className="inline-flex items-center gap-1 text-xs font-semibold px-3 py-2 rounded-lg bg-white border border-current/20 hover:bg-white/70">
            <RefreshCw className="w-3.5 h-3.5" /> Repetir
          </button>
        )}
      </div>

      {camaras.length > 1 && (
        <label className="block text-xs text-slate-500">
          Cámara a probar
          <select value={sel} onChange={(e) => { selRef.current = e.target.value; setSel(e.target.value); }} className="w-full mt-1 border border-slate-200 rounded-lg px-3 py-2 text-sm text-slate-800">
            <option value="">— Elegir —</option>
            {camaras.map((c) => (
              <option key={c.deviceId} value={c.deviceId}>{c.label || 'Cámara sin nombre'}{esIntegrada(c.label) ? ' (integrada)' : ''}</option>
            ))}
          </select>
        </label>
      )}
      {res.label && (
        <p className="text-xs text-slate-400 font-mono">
          {res.label}{res.stats ? ` · brillo ${res.stats.brillo} · contraste ${res.stats.contraste}` : ''}
        </p>
      )}
    </div>
  );
}
