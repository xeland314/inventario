import React, { useEffect, useMemo, useState } from 'react';
import { AlertTriangle, ClipboardList, RefreshCw } from 'lucide-react';

interface NivelEstado {
  nivel: number;
  dias: number;
  ultimo?: string | null;
  base: string;
  vence: string;
  estado: string;
  dias_restantes: number;
}

interface Pendiente {
  id: string;
  codigo_activo: string;
  tipo: string;
  marca: string;
  modelo: string;
  estado: string;
  ubicacion: string;
  asignado_a?: string | null;
  sede?: string | null;
  categoria_id: string;
  categoria: string;
  peor_estado: string;
  nivel1?: NivelEstado | null;
  nivel2?: NivelEstado | null;
}

interface SedeGrupo {
  sede: string;
  total: number;
  dispositivos: Pendiente[];
}

const badgeNivel = (estado?: string) => {
  if (!estado) return 'bg-slate-100 text-slate-500';
  if (estado === 'al_dia') return 'bg-emerald-100 text-emerald-700';
  if (estado === 'por_vencer') return 'bg-amber-100 text-amber-700';
  return 'bg-rose-100 text-rose-700';
};

function NivelBadge({ etiqueta, n }: { etiqueta: string; n?: NivelEstado | null }) {
  if (!n) return null;
  const detalle =
    n.estado === 'vencido'
      ? `vencido hace ${Math.abs(n.dias_restantes)} d`
      : n.estado === 'por_vencer'
        ? `vence en ${n.dias_restantes} d`
        : `al día · vence ${n.vence}`;
  return (
    <span className={`text-[10px] font-bold px-2 py-1 rounded-full ${badgeNivel(n.estado)}`}>
      {etiqueta} {n.estado === 'vencido' ? '⚠' : n.estado === 'por_vencer' ? '◔' : '✓'} · {detalle}
    </span>
  );
}

export default function PendientesNiveles() {
  const [sedes, setSedes] = useState<SedeGrupo[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [sedeFiltro, setSedeFiltro] = useState('');
  const [nivelFiltro, setNivelFiltro] = useState<'ambos' | '1' | '2'>('ambos');
  const [estadoFiltro, setEstadoFiltro] = useState<'toca' | 'todos' | 'vencido' | 'por_vencer' | 'al_dia'>('toca');

  const fetchAll = () => {
    setLoading(true);
    // margen=30 → «por vencer» cubre lo que toca este mes
    fetch('/api/mantenimiento/pendientes?estado=todos&margen=30')
      .then((r) => (r.ok ? r.json() : Promise.reject(new Error(`Error ${r.status}`))))
      .then((d) => {
        setSedes(d.sedes || []);
        setError(null);
      })
      .catch((e) => setError(e.message))
      .finally(() => setLoading(false));
  };

  useEffect(() => { fetchAll(); }, []);

  const filtrados = useMemo(() => {
    const out: SedeGrupo[] = [];
    for (const s of sedes) {
      if (sedeFiltro && s.sede !== sedeFiltro) continue;
      const dispositivos = (s.dispositivos || []).filter((d) => {
        const n1 = nivelFiltro === '2' ? null : d.nivel1;
        const n2 = nivelFiltro === '1' ? null : d.nivel2;
        if (!n1 && !n2) return false;
        if (estadoFiltro === 'todos') return true;
        if (estadoFiltro === 'toca') {
          return (n1 && n1.estado !== 'al_dia') || (n2 && n2.estado !== 'al_dia');
        }
        return (n1 && n1.estado === estadoFiltro) || (n2 && n2.estado === estadoFiltro);
      });
      if (dispositivos.length > 0) out.push({ ...s, dispositivos, total: dispositivos.length });
    }
    return out;
  }, [sedes, sedeFiltro, nivelFiltro, estadoFiltro]);

  const total = filtrados.reduce((acc, s) => acc + s.total, 0);
  const sedesOpciones = sedes.map((s) => s.sede);

  if (loading) return <div className="text-center py-12 text-slate-400">Cargando pendientes...</div>;
  if (error)
    return (
      <div className="bg-amber-50 border border-amber-200 text-amber-800 px-4 py-3 rounded-xl inline-flex items-center gap-2">
        <AlertTriangle className="w-4 h-4" /> {error}
      </div>
    );

  return (
    <div className="space-y-4">
      {/* Filtros */}
      <div className="bg-white border border-slate-200 rounded-2xl p-3 flex flex-wrap gap-2 items-center">
        <select value={sedeFiltro} onChange={(e) => setSedeFiltro(e.target.value)} className="border border-slate-200 rounded-full px-3 py-1.5 text-xs font-semibold">
          <option value="">Todas las sedes</option>
          {sedesOpciones.map((s) => (
            <option key={s} value={s}>{s}</option>
          ))}
        </select>
        <select value={nivelFiltro} onChange={(e) => setNivelFiltro(e.target.value as any)} className="border border-slate-200 rounded-full px-3 py-1.5 text-xs font-semibold">
          <option value="ambos">N1 y N2</option>
          <option value="1">Solo N1 (revisión)</option>
          <option value="2">Solo N2 (preventivo)</option>
        </select>
        <select value={estadoFiltro} onChange={(e) => setEstadoFiltro(e.target.value as any)} className="border border-slate-200 rounded-full px-3 py-1.5 text-xs font-semibold">
          <option value="toca">Lo que toca (vencido o por vencer)</option>
          <option value="vencido">Solo vencidos</option>
          <option value="por_vencer">Solo por vencer</option>
          <option value="al_dia">Solo al día</option>
          <option value="todos">Todo</option>
        </select>
        <button onClick={fetchAll} className="text-xs bg-white border border-slate-200 px-3 py-1.5 rounded-full hover:bg-slate-50 inline-flex items-center gap-1.5">
          <RefreshCw className="w-3.5 h-3.5" /> Recargar
        </button>
        <span className="text-xs text-slate-500 ml-auto">
          <ClipboardList className="w-3.5 h-3.5 inline-block mr-1" />
          {total} equipo{total !== 1 ? 's' : ''} · ventana de 30 días
        </span>
      </div>

      {/* Lista por sede */}
      {filtrados.length === 0 ? (
        <div className="bg-white border border-slate-200 rounded-2xl p-8 text-center text-sm text-slate-400">
          Nada pendiente con estos filtros. 🎉
        </div>
      ) : (
        filtrados.map((s) => (
          <section key={s.sede} className="bg-white border border-slate-200 rounded-2xl overflow-hidden">
            <header className="bg-slate-50 border-b border-slate-200 px-4 py-2.5 flex justify-between items-center">
              <h2 className="font-black text-slate-900 text-sm uppercase tracking-wide">{s.sede}</h2>
              <span className="text-xs font-bold bg-slate-900 text-white px-2.5 py-1 rounded-full">{s.total}</span>
            </header>
            <div className="divide-y divide-slate-100">
              {s.dispositivos.map((d) => (
                <a key={d.id} href={`/dispositivos/${d.id}`} className="block px-4 py-3 hover:bg-sky-50/50 transition">
                  <div className="flex justify-between items-start gap-2">
                    <div className="min-w-0">
                      <p className="text-sm font-bold text-slate-900 truncate">
                        <span className="font-mono text-xs bg-slate-100 px-1.5 py-0.5 rounded mr-1.5">{d.codigo_activo}</span>
                        {d.tipo} · {d.marca} {d.modelo}
                      </p>
                      <p className="text-[11px] text-slate-500 mt-0.5 truncate">
                        {d.categoria}
                        {d.ubicacion ? ` · ${d.ubicacion}` : ''}
                        {d.asignado_a ? ` · ${d.asignado_a}` : ''}
                      </p>
                    </div>
                    <div className="shrink-0 flex flex-col items-end gap-1">
                      <NivelBadge etiqueta="N1" n={nivelFiltro === '2' ? undefined : d.nivel1} />
                      <NivelBadge etiqueta="N2" n={nivelFiltro === '1' ? undefined : d.nivel2} />
                    </div>
                  </div>
                </a>
              ))}
            </div>
          </section>
        ))
      )}
      <p className="text-xs text-slate-400 text-center">
        Los vencimientos se calculan desde el último mantenimiento de cada nivel (o del alta del equipo); no hay fechas fijas en la base.
        Desde el celular: abre la ficha y registra la visita en el mismo recorrido.
      </p>
    </div>
  );
}
