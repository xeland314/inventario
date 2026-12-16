# Plan 07 — Mantenimiento por niveles e intervalos

> Origen: `docs/planificacion-mantenimiento/` (matriz INTEC de la hoja manuscrita,
> 16/12/2026). Regla del usuario: **sin fechas fijas, solo intervalos**; los vencimientos
> se calculan al consultar y nunca se escriben en la BD.

Rama `feat/mantenimiento-niveles`. Sigue el patrón de los planes 01–06: migraciones
idempotentes, tests y auditoría.

## Decisiones cerradas (revisión del plan)

- **Margen «por vencer»: 7 días** como default de la API (`?margen=` configurable);
  la vista de pendientes usa `margen=30` («qué vence este mes», doc 03 de requisitos).
- **Un correctivo NO reinicia el N1** (ni el N2): la revisión N1 es visual y táctil del
  equipo completo; si en un arreglo se hace la revisión completa, se registra aparte.
- **Cargador → Periféricos y controles (30/90)** (21 equipos en el inventario real).
- **Radio Comunicador → categoría nueva «Radiocomunicación» (60/180)**, alineada con la
  fila «Celulares, cámaras de seguridad»; ajustable con PUT sin tocar código.
- **PUT de categorías auditado** (entidad `categoria`, migración rebuild del CHECK,
  patrón del plan 05).
- **Endpoint de recategorización** `PUT /api/categorias-mantenimiento/tipos/{tipo}`
  para mover tipos entre categorías sin redeploy.

## 1. Tipos y categorías (backend)

- `Televisor`, `Celular` y `Control Remoto` agregados a `TiposValidos` (`models.go`) **y**
  a las listas del frontend (`DispositivoDetail.tsx`, `RegistroWizard.tsx`) — sin esto no
  se podían elegir desde la UI.
- Tabla `categorias_mantenimiento` (id, nombre, nivel1_dias, nivel2_dias, orden).
- Tabla `categoria_tipos`: `tipo` PK + FK a la categoría → cada tipo vive en una sola.
- Semilla `INSERT OR IGNORE` en `InitDB` (idempotente; no pisa ajustes hechos vía PUT):

| id | Categoría | N1/N2 (días) | Tipos |
|---|---|---|---|
| cat-escritorio | Escritorio | 30/90 | Desktop |
| cat-laptop | Laptop | 30/90 | Laptop |
| cat-pantallas | Pantallas y proyección | 90/365 | Proyector, Monitor, Televisor |
| cat-tabletas | Tabletas | 60/180 | Tablet |
| cat-moviles | Móviles y cámaras de seguridad | 60/180 | Celular, Camara IP |
| cat-perifericos | Periféricos y controles | 30/90 | Teclado(s), Mouse(s), Parlante(s), Micrófono(s), Control Remoto, Cargador |
| cat-impresoras | Impresoras | 30/90 | Impresora |
| cat-red | Infraestructura de red | 90/365 | Router, Switch, Access Point, Firewall |
| cat-proteccion-electrica | Protección eléctrica | 60/180 | UPS, Regulador |
| cat-radiocomunicacion | Radiocomunicación | 60/180 | Radio Comunicador |

- Sin categoría (sin niveles, no aparecen como pendientes): Servidor, NAS, Scanner,
  Telefono IP, Disco Externo, cables, componentes internos, accesorios, `Otro`.
  El IBM queda cubierto por su plan por dispositivo (plan 03).

## 2. Nivel en mantenimientos

- Migración `ALTER TABLE mantenimientos ADD COLUMN nivel TEXT` (valores `revision`,
  `preventivo`, `correctivo`; CHECK en BDs nuevas) y `novedades TEXT` (lo que hoy va
  mezclado en `descripcion`). Las filas antiguas quedan NULL = «sin nivel».
- `Crear`/`Actualizar` aceptan `nivel` y `novedades` en JSON y multipart; nivel inválido → 400.
  El nivel es opcional hacia atrás (clientes viejos siguen funcionando).
- `Listar`/`Obtener` devuelven ambos; filtro `?nivel=` (400 si es inválido).
- Cambiar el `nivel` de un mantenimiento queda en auditoría (campo `nivel`), porque de él
  dependen todos los vencimientos.
- `RecalcularProxima` (planes por dispositivo) sigue igual: excepciones como el IBM.

## 3. Vencimientos calculados (sin fechas fijas, sin escribir en la BD)

`CalcularNivelesDispositivo` (`niveles.go`):

- **N1**: el último mantenimiento es el más reciente con nivel `revision` **o** `preventivo`
  (un Nivel 2 reinicia también el N1). **N2**: el más reciente `preventivo`.
  El `correctivo` nunca entra al cálculo.
- Base = ese último mantenimiento; si nunca hubo, `creado_en` del dispositivo.
- `vence = base + días`. Estados: `al_dia`, `por_vencer` (`vence <= hoy + margen`),
  `vencido` (`hoy > vence` — el día del vencimiento aún cuenta como válido).
- Tipos sin categoría → `niveles: null` (omitido en JSON).

| Método | Ruta | Rol | Descripción |
|---|---|---|---|
| GET | /api/mantenimiento/pendientes | lector | `?sede=&nivel=1|2&estado=&margen=`. Dispositivos con categoría agrupados por sede (vencidos primero, luego por vence). Excluye `dado_de_baja`, `extraviado`, `obsoleto`. Default: lo que toca (algún nivel por_vencer/vencido); `estado=todos` devuelve todo. |
| GET | /api/dispositivos/{id} | lector | Agrega bloque `niveles`: categoría, último N1/N2, base, vence, estado, días restantes. `?margen=`. |
| GET | /api/categorias-mantenimiento | lector | Lista con sus tipos. |
| PUT | /api/categorias-mantenimiento/{id} | técnico | Ajusta nombre/orden/días (1..3650), auditado. |
| PUT | /api/categorias-mantenimiento/tipos/{tipo} | técnico | `{categoria_id}` mueve el tipo de categoría; vacío quita el mapeo. Auditado. |

## 4. Frontend

- `DispositivoDetail`: selector de nivel (Revisión por defecto) + campo novedades al
  registrar y al editar (con «— sin cambiar —» para filas viejas); en Revisión se muestra
  el checklist visual y táctil del F1 como ayuda, sin guardarlo aún; tarjeta de niveles en
  la ficha (badges verde/ámbar/rojo para N1 y N2); badge de nivel y novedades en el historial.
- Página nueva `/pendientes` (`pendientes.astro` + `PendientesNiveles.tsx`): filtros por
  sede/nivel/estado con margen de 30 días, lista por sede pensada para el celular:
  se abre la ficha y se registra en la misma visita.
- `CalendarioMantenimiento`: los vencimientos calculados aparecen como eventos
  (N1/N2, color según estado) con filtro «Solo vencimientos».
- Nav «Pendientes» en `Layout.astro` (desktop y móvil).

## 5. Tests (`niveles_test.go`)

- `TestCategoriasSembradasIdempotentes` — InitDB dos veces → 10 categorías sin duplicar,
  días correctos (30/90, 90/365, 60/180), Cargador/Control Remoto en periféricos,
  Radiocomunicación 60/180 con Radio Comunicador.
- `TestMantenimientoNivelValidoEInvalido` — nivel válido se guarda y filtra; inválido → 400;
  fila vieja lee nivel NULL sin error.
- `TestNivel2ReiniciaN1YN2` — preventivo reinicia N1 y N2; revisión solo N1; correctivo nada.
- `TestEquipoSinMantenimientosVenceDesdeCreadoEn` — vence desde `creado_en`, `ultimo: null`.
- `TestPendientesFiltraSedeEstadoYExcluye` — agrupa por sede, filtra por estado/nivel,
  excluye baja y tipos sin categoría.
- `TestCategoriasRoles` — lector GET 200, PUT (días y tipos) 403.
- `TestActualizarCategoriaYRecategorizarTipo` — días fuera de rango 400, inexistente 404,
  cambio auditado, recategorización visible y auditada.

## Fuera de este plan

- Checklist y mediciones guardados (F2), órdenes correctivas (F3) y PDF de F1/F2 desde el
  inventario: planes 08–10.

## Commit

`feat(niveles): mantenimiento por niveles e intervalos + pendientes por sede`

Archivos: `backend/internal/db/schema.go`, `backend/internal/models/models.go`,
`backend/internal/handlers/niveles.go`, `backend/internal/handlers/mantenimientos.go`,
`backend/internal/handlers/dispositivos.go`, `backend/main.go`,
`backend/internal/handlers/niveles_test.go`, `frontend/src/components/DispositivoDetail.tsx`,
`frontend/src/components/CalendarioMantenimiento.tsx`, `frontend/src/components/PendientesNiveles.tsx`,
`frontend/src/components/RegistroWizard.tsx`, `frontend/src/pages/pendientes.astro`,
`frontend/src/layouts/Layout.astro`, `docs/planes/07-mantenimiento-niveles.md`
