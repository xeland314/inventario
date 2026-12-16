# 03 — Adaptar el sistema de inventario

Hoy: `mantenimientos` es un historial plano (`realizado_por`, `descripcion`, `costo`, `fecha_hora`,
`url_pdf`). `planes_mantenimiento` tiene `cada_dias` y `proxima_fecha NOT NULL` y se recalcula al
registrar un mantenimiento real (plan 03).

## Brechas

1. **Sin nivel.** No se distingue Nivel 1, Nivel 2 ni correctivo. Un Nivel 1 recalcularía también el
   plan del Nivel 2.
2. **Fecha obligatoria.** `proxima_fecha NOT NULL` exige una fecha inicial. El modelo nuevo cuenta
   desde el último mantenimiento del nivel (o desde el alta si nunca tuvo uno).
3. **Categorías ≠ tipos.** La matriz usa 9 categorías; el inventario, 38+ tipos sueltos.
   Faltan tipos: `Televisor`, `Celular`, `Control Remoto`. «Cámaras seguridad» = `Camara IP`;
   «Protección eléctrica» = `UPS` + `Regulador`.
4. **Sin checklist.** El mantenimiento no guarda qué puntos se hicieron ni las mediciones.
5. **Sin órdenes correctivas.** `reportes` (abierto/cancelado/resuelto) se acerca, pero no tiene
   diagnóstico, repuestos ni historial de estados.
6. **Un nivel que cubre a otro.** Un Nivel 2 debe reiniciar también el contador del Nivel 1.

## Propuesta

- `categorias_mantenimiento` (id, nombre, nivel1_dias, nivel2_dias) + `categoria_tipos`
  (categoria_id, tipo). Semilla = la matriz del README. Reemplaza los planes por tipo.
- `mantenimientos`: agregar `nivel` (`revision`, `preventivo`, `correctivo`), `checklist_json`,
  `mediciones_json`, `orden_id` FK nullable.
- Vencimiento calculado al consultar, sin escribir (como `lab/mantenimientos` `OperacionCalendario`):
  `ultimo = max(fecha de mantenimientos del dispositivo con nivel >= N)`, `base = ultimo ?? creado_en`,
  `vence = base + dias_nivel_N`. Estados: al día / por vencer (margen configurable) / vencido.
- `planes_mantenimiento` queda para excepciones por dispositivo (ej. servidor IBM), con
  `proxima_fecha` nullable y el mismo cálculo.
- `ordenes_mantenimiento` (correctivo): numero, dispositivo_id, solicitante, solicitud, diagnostico,
  trabajo, costo_repuestos, costo_mano_obra, estado, origen (`reporte`/`novedad`/`directo`) +
  `orden_estados` (historial append-only: estado, usuario, fecha, nota).
- Vistas: «Pendientes por sede» (qué vence este mes por nivel, sin fechas fijas en el plan),
  ficha del dispositivo con último N1 / N2 y vencimiento, generación de F1 por sede y F2 por equipo en PDF.
- El calendario ICS existente sigue funcionando: muestra la fecha calculada de vencimiento.
- Auditoría: agregar la entidad `orden` al CHECK (migración con rebuild, patrón plan 05).

## Uso real mientras tanto

El inventario se va llenando durante las visitas. El flujo en el celular debe ser:
escanear la etiqueta ET- (o dar de alta con el asistente) → registrar el mantenimiento con su nivel
→ anotar novedades. Lo que se escribió a mano en F1/F2 se pasa al sistema el mismo día.
Por eso el paso 2 (nivel en mantenimientos) es lo más urgente: sin él, lo que se registra ahora
no sirve para calcular vencimientos después.

## Orden sugerido

1. Tipos faltantes + categorías + semilla (bajo riesgo).
2. `nivel` en mantenimientos + cálculo de vencimiento + endpoint `/api/mantenimiento/pendientes?sede=`.
3. Checklist y mediciones (depende de F2 en 02).
4. Órdenes correctivas (depende de F3).
5. PDF de F1/F2 desde el inventario.

Cada paso, con su plan en `docs/planes/07-…` y tests, como los planes 01–06.
