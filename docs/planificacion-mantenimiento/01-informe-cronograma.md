# 01 — Informe del cronograma de mantenimiento (corregido)

**Estado:** hecho el 16/12/2026.

- YAML: `informes-tecnicos/data/intec/CRONOGRAMA-MANTENIMIENTO-PREVENTIVO-SEDES-20261216.yaml`
- PDF: `informes-tecnicos/output/intec/Informe_Tecnico_CRONOGRAMA-MANTENIMIENTO-PREVENTIVO-SEDES-20261216.pdf` (+ `.firma.json`), 3 páginas.
- Versión anterior con fechas: `informes-tecnicos/temp/respaldos/*.con-fechas.{yaml,pdf}`.

## Qué cambió

- Fuera: las dos rondas con fechas (21/12/2026–07/01/2027, 21/06–09/07/2027), los feriados y las
  fechas de la revisión remota mensual.
- Dentro: tabla de frecuencias Nivel 1 / Nivel 2 por tipo de equipo; el correctivo, «según
  requerimiento», va en el texto porque es igual para todos.
- Dentro: listas de actividades del Nivel 1 y del Nivel 2 (hoja impresa), sin cambios de texto.
- Se conservan: los criterios técnicos (umbrales de temperatura, disco, batería…) como «Criterios
  técnicos del Nivel 2», y las computadoras por sede con los días por visita.
- Regla nueva en el informe: el intervalo se cuenta desde el último mantenimiento registrado en el
  inventario (la misma lógica que `planes_mantenimiento`).

## Pendiente

- Cuando se respondan las preguntas abiertas del README, regenerar el PDF:
  `uv run informes-tecnicos --datos data/intec/CRONOGRAMA-MANTENIMIENTO-PREVENTIVO-SEDES-20261216.yaml`
- Agregar conteos de las demás categorías por sede cuando existan.
