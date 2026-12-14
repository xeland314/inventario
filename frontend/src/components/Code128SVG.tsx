import React, { useMemo } from 'react';
import { QUIET, barrasCode128 } from '../lib/code128';

interface Props {
  value: string;
  height: string | number; // alto CSS (ej. '18pt' o 40)
  className?: string;
}

// Code128 vectorial (escala sin perder nitidez), con zona de silencio incluida, solo negro.
export default function Code128SVG({ value, height, className }: Props): React.JSX.Element | null {
  const cod = useMemo(() => {
    try {
      return barrasCode128(value);
    } catch {
      return null;
    }
  }, [value]);
  if (!cod) return null;
  const total = cod.modulos + QUIET * 2;
  return (
    <svg
      viewBox={`0 0 ${total} 10`}
      preserveAspectRatio="none"
      shapeRendering="crispEdges"
      role="img"
      aria-label={`Código de barras ${value}`}
      className={className}
      style={{ width: '100%', height, display: 'block', background: '#fff' }}
    >
      {cod.barras.map(([x, w]) => (
        <rect key={x} x={x + QUIET} y={0} width={w} height={10} fill="#000" />
      ))}
    </svg>
  );
}
