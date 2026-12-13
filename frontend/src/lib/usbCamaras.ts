// Utilidades para identificar y probar cámaras USB (UVC) desde el navegador.

// VID USB → marca. Ojo: en webcams genéricas el VID es del fabricante del chip
// (Sonix/Microdia, Sunplus...), no de la marca impresa en la carcasa: siempre editable.
const VENDORS: Record<string, string> = {
  '046d': 'Logitech',
  '045e': 'Microsoft',
  '04f2': 'Chicony',
  '5986': 'Acer (Bison)',
  '13d3': 'IMC Networks',
  '0bda': 'Realtek',
  '0458': 'Genius',
  '03f0': 'HP',
  '413c': 'Dell',
  '17ef': 'Lenovo',
  '05ac': 'Apple',
  '04ca': 'Lite-On',
  '0c45': 'Microdia (Sonix)',
  '1bcf': 'Sunplus',
  '0ac8': 'Z-Star',
  '093a': 'Pixart',
  '174f': 'Syntek',
  '1415': 'Nam Tai (PS Eye)',
  '05a3': 'ARC International',
  '32e4': 'Ailipu',
};

export function marcaPorVID(vid?: string | null): string {
  if (!vid) return '';
  return VENDORS[vid.toLowerCase()] || '';
}

export interface IdUSB {
  vid: string | null;
  pid: string | null;
  nombre: string; // etiqueta sin el sufijo (vid:pid)
}

// Chrome/Edge etiquetan las cámaras USB como "HD Pro Webcam C920 (046d:082d)".
// Firefox no incluye VID:PID: entonces solo hay nombre.
export function parsearEtiquetaCamara(label: string): IdUSB {
  const m = label.match(/\s*\(([0-9a-f]{4}):([0-9a-f]{4})\)\s*$/i);
  if (!m) return { vid: null, pid: null, nombre: label.trim() };
  return { vid: m[1].toLowerCase(), pid: m[2].toLowerCase(), nombre: label.slice(0, m.index).trim() };
}

// Cámaras integradas del portátil: se ignoran al autoseleccionar.
export function esIntegrada(label: string): boolean {
  return /integrated|built-?in|facetime|integrada|ir camera/i.test(label);
}

// Muchas webcams genéricas traen una serie USB de relleno ("0001", "SN0001", "200901010001",
// "01.00.00"...), igual en todas las unidades: no sirve como número de serie.
export function serieUSBUtil(serie?: string | null): string {
  const s = (serie || '').trim();
  const limpio = s.replace(/^(sn|s\/n)[:\s-]*/i, '').replace(/[.\-:\s]/g, '');
  if (limpio.length < 6) return '';
  if (/^(.)\1*$/.test(limpio)) return ''; // 000000, FFFFFF
  if (/^0+\d{1,3}$/.test(limpio)) return ''; // 000001
  if (/^(19|20)\d{6}0*\d{1,4}$/.test(limpio)) return ''; // 200901010001 (fecha + contador)
  if (/^(123456|abcdef)/i.test(limpio)) return '';
  return s;
}

export interface StatsFrame {
  brillo: number; // media de luminancia 0..255
  contraste: number; // desviación estándar de luminancia
}

// Estadísticas de un fotograma reducido a 160x120 (barato, suficiente para detectar negro/tapado).
export function statsFrame(video: HTMLVideoElement, canvas: HTMLCanvasElement): StatsFrame | null {
  if (!video.videoWidth) return null;
  canvas.width = 160;
  canvas.height = 120;
  const ctx = canvas.getContext('2d', { willReadFrequently: true });
  if (!ctx) return null;
  ctx.drawImage(video, 0, 0, 160, 120);
  const d = ctx.getImageData(0, 0, 160, 120).data;
  let suma = 0;
  let suma2 = 0;
  const n = d.length / 4;
  for (let i = 0; i < d.length; i += 4) {
    const y = 0.299 * d[i] + 0.587 * d[i + 1] + 0.114 * d[i + 2];
    suma += y;
    suma2 += y * y;
  }
  const media = suma / n;
  return { brillo: Math.round(media), contraste: Math.round(Math.sqrt(Math.max(0, suma2 / n - media * media))) };
}

// Umbrales: imagen negra/lente tapada o señal plana (frame congelado de un solo color).
export function frameValido(s: StatsFrame): boolean {
  return s.brillo >= 18 && s.contraste >= 6;
}

export function capturarJPEG(video: HTMLVideoElement): Promise<Blob | null> {
  const c = document.createElement('canvas');
  c.width = video.videoWidth;
  c.height = video.videoHeight;
  const ctx = c.getContext('2d');
  if (!ctx || !c.width) return Promise.resolve(null);
  ctx.drawImage(video, 0, 0);
  return new Promise((res) => c.toBlob((b) => res(b), 'image/jpeg', 0.85));
}

export interface CamaraServidor {
  vendor_id: string;
  product_id: string;
  fabricante?: string;
  producto?: string;
  numero_serie?: string;
  nombre?: string;
  bus: string;
  nodos: string[];
}
