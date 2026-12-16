# 04 — Referencias en otros proyectos (órdenes y hojas de mantenimiento)

Búsqueda del 16/12/2026 en `~/workspace` y `~/archive`. No se encontraron plantillas xlsx/docx/pdf.

## Más útiles

1. **Indrod `maintenance_manuals`** — `~/workspace/clients/indrod/indrod-group/alarms_web/api/maintenance_manuals/`
   Un manual por **tipo** de vehículo (= categoría de equipo). Operaciones con system/subsystem,
   task, description, `frequency`, `help_me`. Frecuencia sin fechas: `"-,-,3m"`
   (`TIME_VALIDATOR = r"(\d{1,4}(h|d|w|m|y)|\-)"`). Códigos de tarea: I, A, R, T, L, C (Clean),
   CK (Check), TS (Test), SV (Service). → Base de F2 y de `categorias_mantenimiento`.
2. **Indrod `WorkOrder` + `WorkOrderCompletion`** — `.../alarms_web/api/work_orders/models.py`
   Orden + historial de estados append-only (pending/completed/not_completed, quién, cuándo, notas).
   → Base de F3 y `ordenes_mantenimiento` + `orden_estados`.
3. **`lab/mantenimientos`** (FastAPI) — `~/workspace/lab/mantenimientos/maintenances/`
   `OperacionCalendario` (intervalo_dias + umbral_dias, cuenta desde el último realizado o desde la
   instalación), `RegistroMantenimiento`, `evaluar_fin_de_vida()`, alertas INFO/ADVERTENCIA/CRITICO/FIN_DE_VIDA.
   → Lógica de vencimiento sin fechas fijas y la parte de vida útil del Nivel 2.

## Secundarias

- **ACV** (`~/workspace/clients/acv/acv-sys-backend/`): `OrdenTrabajo` con `tipo_mantenimiento`
  (PREVENTIVO_CONSERVATIVO, PREVENTIVO_PREDICTIVO, CORRECTIVO, RESTAURATIVO), `cumplimiento`,
  `costo_mantenimiento`. `manual_de_mantenimiento`: Manual → Sistema → Subsistema → Operación
  («{tarea} cada {frecuencia} {unidad}», unidades km/días/semanas/meses).
  `ordenes_de_mantenimiento` son en realidad órdenes de movimiento (apertura/cierre), útiles para
  préstamos o salidas a reparación.
- **`lab/app-mantenimientos`** (Go + React): `docs/requerimientos.md` (RF01–RF12) incluye equipos de
  cómputo; `TriggerCondition` (Interval, AlertMargin, Severity); `próximo = ((V/I)+1)*I`.
  Mismo stack que el inventario (Go).
- **`~/archive/legacy-code/assetmanagement/`** (Java): mismo modelo que app-mantenimientos.
- **Taller `~/workspace/personal/apps/inventario/`**: `WorkOrder` con diagnosis, customerRequest,
  status OPEN/IN_PROGRESS/WAITING_PARTS/READY/CLOSED/CANCELLED, items con costo;
  `vehicle_checklist.go` = checklist de recepción → modelo para la recepción de equipos en F3.
