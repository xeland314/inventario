import JsBarcode from 'jsbarcode';

// Zona de silencio a cada lado (en módulos): los lectores láser 1D la necesitan para detectar inicio/fin.
export const QUIET = 10;

// Patrón Code128 como cadena de módulos ('1' barra, '0' espacio), incluidos start, checksum y stop.
export function modulosCode128(texto: string): string {
  const data: { encodings?: { data: string }[] } = {};
  JsBarcode(data, texto, { format: 'CODE128' });
  return (data.encodings || []).map((e) => e.data).join('');
}

// Barras contiguas como [inicio, ancho] en módulos (sin la zona de silencio).
export function barrasCode128(texto: string): { barras: [number, number][]; modulos: number } {
  const bits = modulosCode128(texto);
  const barras: [number, number][] = [];
  for (let i = 0; i < bits.length; ) {
    if (bits[i] === '1') {
      let j = i;
      while (j < bits.length && bits[j] === '1') j++;
      barras.push([i, j - i]);
      i = j;
    } else i++;
  }
  return { barras, modulos: bits.length };
}
