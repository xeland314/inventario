import React, { useState, useEffect } from 'react';
import { QRCodeSVG } from 'qrcode.react';
import Code128SVG from './Code128SVG';
import { QUIET, barrasCode128 } from '../lib/code128';
import Escaner from './Escaner';
import DeviceSearchCombobox from './DeviceSearchCombobox';
import ConjuntoSearchCombobox from './ConjuntoSearchCombobox';
import { FileText, Link2, Printer, Tag } from 'lucide-react';

interface Etiqueta {
  id: string;
  version: number;
  estado: string;
  dispositivo_id?: string | null;
  codigo_barras: string;
  generado_en: string;
}

export default function EtiquetasManager(): React.JSX.Element {
  const [etiquetas, setEtiquetas] = useState<Etiqueta[]>([]);
  const [filtro, setFiltro] = useState<string>('disponible');
  const [cantidad, setCantidad] = useState<number>(10);
  const [version, setVersion] = useState<number>(7);
  const [loading, setLoading] = useState<boolean>(false);
  const [pdfGenerando, setPdfGenerando] = useState<boolean>(false);
  const [scanned, setScanned] = useState<Record<string, unknown> | null>(null);
  const [asociarId, setAsociarId] = useState<string>('');
  const [dispositivoId, setDispositivoId] = useState<string>('');
  const [conjuntoId, setConjuntoId] = useState<string>('');
  const [objetivo, setObjetivo] = useState<'dispositivo' | 'conjunto'>('dispositivo');

  const fetchEtiquetas = async (estado: string = filtro): Promise<void> => {
    setLoading(true);
    const res = await fetch(`/api/etiquetas?estado=${estado}`);
    const data = (await res.json().catch(() => ({ etiquetas: [] }))) as { etiquetas: Etiqueta[] };
    setEtiquetas(data.etiquetas || []);
    setLoading(false);
  };

  useEffect(() => {
    void fetchEtiquetas(filtro);
  }, [filtro]);

  const handleGenerar = async (e: React.FormEvent): Promise<void> => {
    e.preventDefault();
    setLoading(true);
    const res = await fetch('/api/etiquetas/generar', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ cantidad: cantidad, version: version }),
    });
    if (res.ok) {
      await fetchEtiquetas('disponible');
      setFiltro('disponible');
    } else {
      alert('Error al generar: ' + (await res.text()));
    }
    setLoading(false);
  };

  const handleAsociar = async (e: React.FormEvent): Promise<void> => {
    e.preventDefault();
    if (!asociarId) return alert('Falta el ID de la etiqueta');
    if (objetivo === 'dispositivo' && !dispositivoId) return alert('Falta el dispositivo');
    if (objetivo === 'conjunto' && !conjuntoId) return alert('Falta el conjunto (caja)');
    const body = objetivo === 'dispositivo' ? { dispositivo_id: dispositivoId } : { conjunto_id: conjuntoId };
    const res = await fetch(`/api/etiquetas/${asociarId}/asociar`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    });
    if (res.ok) {
      alert('✓ Etiqueta asociada');
      void fetchEtiquetas(filtro);
    } else alert('Error: ' + (await res.text()));
  };

  const handleImpreso = async (id: string): Promise<void> => {
    const res = await fetch(`/api/etiquetas/${id}/impreso`, { method: 'POST' });
    if (res.ok) void fetchEtiquetas(filtro);
  };

  const handleAnular = async (id: string): Promise<void> => {
    if (!confirm('¿Anular etiqueta?')) return;
    const res = await fetch(`/api/etiquetas/${id}/anular`, { method: 'POST' });
    if (res.ok) void fetchEtiquetas(filtro);
  };

  const handleDesasociar = async (id: string): Promise<void> => {
    if (!confirm('¿Desasociar etiqueta? Queda libre para reutilizar.')) return;
    const res = await fetch(`/api/etiquetas/${id}/desasociar`, { method: 'POST' });
    if (res.ok) void fetchEtiquetas(filtro);
  };

  const handleImprimirNavegador = (): void => {
    window.print();
  };

  // PDF con pdf-lib + qrcode
  // A4 595x842pt, margen 1cm = 28.35pt, cards cuadradas sin gap, QR solo negro
  const handleGenerarPDF = async (): Promise<void> => {
    if (!etiquetas.length) return alert('No hay etiquetas para exportar');
    setPdfGenerando(true);
    try {
      const { PDFDocument, StandardFonts, rgb } = await import('pdf-lib');
      const QRCode = (await import('qrcode')).default;

      const pdf = await PDFDocument.create();
      const font = await pdf.embedFont(StandardFonts.Helvetica);
      const fontBold = await pdf.embedFont(StandardFonts.HelveticaBold);

      // A4 en puntos (72 DPI)
      const pageW = 595.28;
      const pageH = 841.89;
      const margin = 28.35; // 1cm
      const cols = 4;
      const rows = 7; // 28 etiquetas por hoja (4x7), ~39mm alto c/u
      const cardW = (pageW - margin * 2) / cols; // ~134.6pt (~47.5mm)
      const cardH = (pageH - margin * 2) / rows; // ~112.2pt (~39.6mm)
      // QR (móvil) arriba + Code128 de ET-XXXX (lector láser 1D) debajo, misma grilla 4x7.
      // Alto: 5 + QR 58 + 4 + barras 24 + textos ~16 ≈ 107pt de 112pt.
      const qrSize = 58; // ~20.5mm: cómodo para cámara de móvil
      const barH = 24; // ~8.5mm

      let page = pdf.addPage([pageW, pageH]);
      let col = 0;
      let row = 0;

      for (let idx = 0; idx < etiquetas.length; idx++) {
        const et = etiquetas[idx];
        if (row >= rows) {
          page = pdf.addPage([pageW, pageH]);
          col = 0;
          row = 0;
        }
        const x = margin + col * cardW;
        const y = pageH - margin - (row + 1) * cardH; // origen inferior

        // Borde cuadrangular negro, sin radius, solo tinta negra
        page.drawRectangle({
          x,
          y,
          width: cardW,
          height: cardH,
          borderWidth: 0.5,
          borderColor: rgb(0, 0, 0),
        });

        // QR solo negro sobre blanco, errorCorrection M, margin 1 (quiet zone)
        const qrDataUrl = await QRCode.toDataURL(et.id, {
          width: 400,
          margin: 1,
          errorCorrectionLevel: 'M',
          color: { dark: '#000000', light: '#FFFFFF' },
        } as unknown as Record<string, unknown>) as string;
        const qrBytes = Uint8Array.from(atob(qrDataUrl.split(',')[1]), (c) => c.charCodeAt(0));
        const qrImage = await pdf.embedPng(qrBytes);
        const qrX = x + (cardW - qrSize) / 2;
        const qrY = y + cardH - qrSize - 5;
        page.drawImage(qrImage, { x: qrX, y: qrY, width: qrSize, height: qrSize });

        // Code128 vectorial del código ET-XXXX (mismo identificador que resuelve el backend)
        const etText = et.codigo_barras;
        const barTop = qrY - 4;
        const cod = barrasCode128(etText);
        const modulo = (cardW - 8) / (cod.modulos + QUIET * 2); // ~0.7pt ≈ 0.25mm
        const barX = x + 4 + QUIET * modulo;
        for (const [bx, bw] of cod.barras) {
          page.drawRectangle({ x: barX + bx * modulo, y: barTop - barH, width: bw * modulo, height: barH, color: rgb(0, 0, 0) });
        }

        // Texto ET y UUID, centrado, negro
        const uuidText = et.id;
        const etWidth = fontBold.widthOfTextAtSize(etText, 8);
        page.drawText(etText, {
          x: x + (cardW - etWidth) / 2,
          y: barTop - barH - 9,
          size: 8,
          font: fontBold,
          color: rgb(0, 0, 0),
        });
        const uuidFontSize = 4.5;
        const uuidW = font.widthOfTextAtSize(uuidText, uuidFontSize);
        let fs = uuidFontSize;
        let w = uuidW;
        while (w > cardW - 6 && fs > 4) {
          fs -= 0.2;
          w = font.widthOfTextAtSize(uuidText, fs);
        }
        page.drawText(uuidText, {
          x: x + (cardW - w) / 2,
          y: barTop - barH - 16,
          size: fs,
          font,
          color: rgb(0, 0, 0),
        });

        col++;
        if (col >= cols) {
          col = 0;
          row++;
        }
      }

      const pdfBytes = await pdf.save();
      const blob = new Blob([pdfBytes as unknown as BlobPart], { type: 'application/pdf' });
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `etiquetas-${filtro || 'todas'}-${new Date().toISOString().slice(0, 10)}.pdf`;
      a.click();
      URL.revokeObjectURL(url);
    } catch (e) {
      console.error(e);
      alert('Error generando PDF: ' + (e as Error).message);
    } finally {
      setPdfGenerando(false);
    }
  };

  return (
    <div className="space-y-6">
      <div className="bg-white p-4 sm:p-6 rounded-2xl border border-slate-200 shadow-sm print:hidden">
        <h2 className="font-bold text-base sm:text-lg mb-2 inline-flex items-center gap-2"><Tag className="w-5 h-5" /> Generar Etiquetas UUID</h2>
        <p className="text-xs sm:text-sm text-slate-500 mb-4">Genera UUIDs sin asignar, imprímelos y pégalos. Luego escanea para asociar al item. v7 ordenable por tiempo. QR mínimo legible ~15mm (recomendado 20-25mm a 300 DPI).</p>
        <form onSubmit={handleGenerar} className="flex flex-col sm:flex-row flex-wrap gap-3 sm:items-end">
          <div className="flex gap-3">
            <div className="flex-1">
              <label className="text-xs font-semibold">Cantidad (1-500)</label>
              <input type="number" min="1" max="500" value={cantidad} onChange={(e) => setCantidad(parseInt(e.target.value, 10) || 1)} className="block w-full border border-slate-200 rounded-xl px-3 py-3 min-h-[44px] text-sm mt-1" />
            </div>
            <div className="flex-1">
              <label className="text-xs font-semibold">Versión</label>
              <select value={version} onChange={(e) => setVersion(parseInt(e.target.value, 10))} className="block w-full border border-slate-200 rounded-xl px-3 py-3 min-h-[44px] text-sm mt-1">
                <option value={7}>UUIDv7 (recomendado)</option>
                <option value={4}>UUIDv4</option>
              </select>
            </div>
          </div>
          <div className="flex gap-2">
            <button type="submit" disabled={loading} className="flex-1 sm:flex-none bg-slate-900 text-white px-6 py-3 min-h-[44px] rounded-full text-sm hover:bg-slate-800 disabled:opacity-50 touch-manipulation">
              {loading ? 'Generando...' : '+ Generar'}
            </button>
            <button type="button" onClick={handleImprimirNavegador} className="flex-1 sm:flex-none border border-slate-200 px-4 py-3 min-h-[44px] rounded-full text-sm hover:bg-slate-50 touch-manipulation inline-flex items-center justify-center gap-1.5">
              <Printer className="w-4 h-4" /> Print
            </button>
            <button type="button" onClick={handleGenerarPDF} disabled={pdfGenerando || !etiquetas.length} className="flex-1 sm:flex-none bg-black text-white px-4 py-3 min-h-[44px] rounded-full text-sm hover:bg-zinc-800 disabled:opacity-50 touch-manipulation">
              {pdfGenerando ? 'Generando PDF...' : <span className="inline-flex items-center gap-1"><FileText className="w-4 h-4" /> PDF 1cm</span>}
            </button>
          </div>
        </form>
        <p className="text-[11px] text-slate-400 mt-2">PDF: A4 1cm, 4×7 (28/hoja) borde 0.5pt, QR ~31mm al límite (antes 22mm). Mín 15mm M, rec. 20-25mm.</p>
      </div>

      <div className="flex gap-2 flex-wrap overflow-x-auto pb-1 -mx-4 px-4 sm:mx-0 sm:px-0 print:hidden">
        {['disponible', 'impreso', 'asignado', 'anulado', ''].map((e) => (
          <button key={e || 'todos'} type="button" onClick={() => setFiltro(e)} className={`px-4 py-2.5 min-h-[44px] rounded-full text-xs font-medium border touch-manipulation ${filtro === e ? 'bg-slate-900 text-white border-slate-900' : 'bg-white border-slate-200 hover:bg-slate-50'}`}>
            {e || 'todos'}
          </button>
        ))}
        <span className="text-xs text-slate-400 self-center ml-2">{etiquetas.length} etiquetas</span>
      </div>

      <Escaner
        onScan={(uuid: string) => setAsociarId(uuid)}
        onDeviceFound={(data: Record<string, unknown>) => setScanned(data)}
      />
      {scanned && (
        <div className="bg-white p-4 rounded-xl border border-slate-200 print:hidden">
          <h4 className="font-bold text-sm mb-2">Resultado escaneo</h4>
          <pre className="text-xs bg-slate-50 p-3 rounded-lg overflow-auto max-h-64">{JSON.stringify(scanned, null, 2)}</pre>
          {(scanned as { dispositivo?: { id: string; codigo_activo: string } }).dispositivo && (
            <a href={`/dispositivos/${(scanned as { dispositivo: { id: string } }).dispositivo.id}`} className="text-sky-600 underline text-sm mt-2 inline-block">
              Ver dispositivo {(scanned as { dispositivo: { codigo_activo: string } }).dispositivo.codigo_activo} →
            </a>
          )}
        </div>
      )}

      <div className="bg-white p-4 sm:p-5 rounded-2xl border border-slate-200 print:hidden">
        <h3 className="font-bold mb-3 text-sm sm:text-base inline-flex items-center gap-2"><Link2 className="w-4 h-4" /> Asociar etiqueta a dispositivo o conjunto</h3>
        <div className="flex gap-1.5 mb-3 bg-slate-100 rounded-full p-1 w-fit">
          {(['dispositivo', 'conjunto'] as const).map((t) => (
            <button
              key={t}
              type="button"
              onClick={() => setObjetivo(t)}
              className={`px-4 py-1.5 rounded-full text-xs font-semibold ${objetivo === t ? 'bg-slate-900 text-white' : 'text-slate-500 hover:text-slate-700'}`}
            >
              {t === 'dispositivo' ? 'Dispositivo (activo único)' : 'Conjunto (caja con stock)'}
            </button>
          ))}
        </div>
        <form onSubmit={handleAsociar} className="grid grid-cols-1 sm:grid-cols-3 gap-3">
          <input value={asociarId} onChange={(e) => setAsociarId(e.target.value)} placeholder="UUID etiqueta (escaneado)" className="border border-slate-200 rounded-xl px-3 py-3 min-h-[44px] text-sm font-mono focus:border-sky-500 focus:outline-none" />
          {objetivo === 'dispositivo' ? (
            <DeviceSearchCombobox value={dispositivoId} onChange={(id) => setDispositivoId(id)} placeholder="Buscar compu, disco, ORG-... o pegar UUID" label="" />
          ) : (
            <ConjuntoSearchCombobox value={conjuntoId} onChange={(id) => setConjuntoId(id)} placeholder="Buscar tornillos, CJ-... o pegar UUID" label="" />
          )}
          <button type="submit" className="bg-sky-600 text-white rounded-full px-5 py-3 min-h-[44px] text-sm hover:bg-sky-500 touch-manipulation">
            Asociar
          </button>
        </form>
        <p className="text-xs text-slate-400 mt-2">
          {objetivo === 'dispositivo'
            ? 'Busca escribiendo “compu”, “disco”, “ORG-COM” o pega el UUID. También funciona con ID completo.'
            : 'Busca escribiendo “tornillos”, “CJ-” o pega el UUID. La etiqueta se pega en la caja física: al escanearla verás el stock del conjunto.'}
        </p>
      </div>

      {/* Vista pantalla */}
      <div className="bg-white p-4 sm:p-6 rounded-2xl border border-slate-200 print:hidden">
        <h3 className="font-bold mb-4 text-sm sm:text-base">Etiquetas {filtro || 'todas'} — vista previa (pantalla)</h3>
        {loading ? (
          <p className="text-sm text-slate-400">Cargando...</p>
        ) : etiquetas.length === 0 ? (
          <p className="text-sm text-slate-400">Sin etiquetas en este estado. Genera un lote.</p>
        ) : (
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3 sm:gap-4">
            {etiquetas.map((e) => (
              <div key={e.id} className="border border-slate-200 rounded-xl p-3 sm:p-4 bg-white flex flex-col items-center text-center break-all">
                <QRCodeSVG value={e.id} size={112} bgColor="#FFFFFF" fgColor="#000000" level="M" includeMargin={false} className="w-28 h-28 sm:w-[112px] sm:h-[112px]" />
                <div className="w-full max-w-[200px] mt-2"><Code128SVG value={e.codigo_barras} height={36} /></div>
                <p className="font-mono text-[11px] mt-1 font-bold">{e.codigo_barras}</p>
                <p className="font-mono text-[9px] text-slate-500 break-all px-1">{e.id}</p>
                <div className="flex flex-wrap justify-center gap-1.5 mt-3">
                  {e.estado === 'disponible' && (
                    <button type="button" onClick={() => handleImpreso(e.id)} className="text-xs bg-slate-900 text-white px-3 py-2 min-h-[36px] rounded-full touch-manipulation">
                      Impreso
                    </button>
                  )}
                  {e.estado === 'asignado' && (
                    <button type="button" onClick={() => handleDesasociar(e.id)} className="text-xs bg-amber-50 border border-amber-200 px-3 py-2 min-h-[36px] rounded-full touch-manipulation">
                      Desasociar
                    </button>
                  )}
                  {(e.estado === 'disponible' || e.estado === 'impreso') && (
                    <button type="button" onClick={() => handleAnular(e.id)} className="text-xs bg-red-50 border border-red-200 px-3 py-2 min-h-[36px] rounded-full touch-manipulation">
                      Anular
                    </button>
                  )}
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      {/* Vista impresión: cuadrada, sin gaps, solo negro: QR (UUID) + Code128 (ET) + textos */}
      <div className="hidden print:block">
        <div className="grid" style={{ gridTemplateColumns: 'repeat(4, 1fr)', gap: 0 }}>
          {etiquetas.map((e) => (
            <div key={e.id} className="border border-black flex flex-col items-center justify-center text-center p-2" style={{ aspectRatio: '1 / 1.18', borderWidth: '0.5pt' }}>
              <QRCodeSVG value={e.id} size={64} bgColor="#FFFFFF" fgColor="#000000" level="M" includeMargin={false} />
              <div style={{ width: '100%', marginTop: '3pt' }}><Code128SVG value={e.codigo_barras} height="22pt" /></div>
              <p style={{ fontFamily: 'monospace', fontSize: '8pt', fontWeight: 700, marginTop: '2pt' }}>{e.codigo_barras}</p>
              <p style={{ fontFamily: 'monospace', fontSize: '5pt', color: '#000', wordBreak: 'break-all', lineHeight: 1.1 }}>{e.id}</p>
            </div>
          ))}
        </div>
      </div>

      <style>{`@page { margin: 1cm; size: A4; } @media print { nav, footer { display: none !important; } .print\\:hidden { display: none !important; } }`}</style>
    </div>
  );
}
