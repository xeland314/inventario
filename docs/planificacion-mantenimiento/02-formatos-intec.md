# 02 — Formatos INTEC base

**Estado (16/12/2026):** F1, F2 y F3 en blanco generados con
`informes-tecnicos/empresas/intec/generadores/generar_formatos_mantenimiento.py`
→ YAML en `data/intec/formatos/`, PDF en `output/intec/formatos/Formato_INTEC_F*.pdf`.
F1 = 1 página (9 equipos por hoja), F2 y F3 = 2 páginas. F4 queda para cuando el inventario tenga datos.

Viven en `informes-tecnicos` con `meta.marca: intec` (membrete del acta INTEC, A4). Cada formato es
una plantilla YAML en `data/intec/formatos/`, que se puede imprimir en blanco o llenar desde el inventario.

## F1 — Reporte de novedades (Nivel 1, revisión)

La hoja impresa lo nombra («Reporte de novedades FORMATO INTEC»).
- Lo llena el técnico de INTEC en la visita. Solo inspección visual y táctil, nunca remota.
- Encabezado: sede, fecha, técnico, hora de inicio y fin.
- Una fila por equipo: código de activo / etiqueta ET-, tipo, ubicación.
- Casillas: limpieza superficial, estado físico, cables y conexiones, ruidos inusuales, funcionamiento.
  Cada una con OK / Novedad.
- Columna «Novedad» en texto libre, que puede pasar a correctivo (F3).
- Firma de quien revisa y de quien recibe en la sede.

## F2 — Hoja de mantenimiento preventivo técnico (Nivel 2)

Una hoja por equipo. Modelo: el «manual de mantenimiento» de ACV/Indrod (ver 04).
- Datos del equipo: código, tipo, marca, modelo, serie, sede, asignado a; fecha del último Nivel 2.
- Checklist de los 18 puntos de la hoja impresa, con una variante por categoría (una impresora no
  lleva «diagnóstico RAM»). Cada punto: Realizado / No aplica / Novedad + valor medido.
- Mediciones: temperatura CPU en reposo y en uso, salud del disco, % libre, capacidad de batería,
  resultado del test de RAM.
- Evaluación: vida útil restante, ¿repotenciar? ¿reemplazar?, costo estimado → alimenta F4.
- Códigos de tarea (como Indrod): L Limpiar, V Verificar, D Diagnosticar, R Reemplazar, A Actualizar.

## F3 — Orden de mantenimiento correctivo

«Según requerimiento». Modelo: `WorkOrder` + `WorkOrderCompletion` de Indrod, y la orden del taller (ver 04).
- Número de orden, fecha de apertura, solicitante, equipo, sede.
- Solicitud del usuario, diagnóstico, trabajo realizado, repuestos (qty, costo), mano de obra, costo total.
- Estado: abierta → en proceso → esperando repuesto → cerrada / cancelada, cada cambio con fecha y responsable.
- Origen: novedad de F1/F2, reporte del QR (`reportes`), o pedido directo.
- Firma de entrega y de conformidad.

## F4 — Informe de renovación y presupuesto

El cierre de los puntos del Nivel 2 sobre obsolescencia, reemplazo y presupuesto de renovación.
- Tabla: equipo, antigüedad, historial de reparaciones (n.º y costo), estado, recomendación
  (mantener / repotenciar / reemplazar), costo estimado.
- Total por sede. Periodicidad: tras cada ciclo de Nivel 2 de computadoras.

## Pasos

1. ~~Contenido de F1 y quién lo llena~~ → el técnico; visual y táctil.
2. ~~F1–F3 en blanco~~ hechos con `tabla` y celdas vacías (no hizo falta un tipo «checklist»).
3. F4 cuando haya historial en el inventario.
4. Más adelante: el inventario genera F1–F3 llenos (ver 03).
