package db

import (
	"database/sql"
	"log"
	"strings"
)

const Schema = `
PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS dispositivos (
    id TEXT PRIMARY KEY,
    codigo_activo TEXT UNIQUE NOT NULL,
    numero_serie TEXT NOT NULL,
    tipo TEXT NOT NULL,
    marca TEXT NOT NULL,
    modelo TEXT NOT NULL,
    especificaciones TEXT,
    valor_compra REAL NOT NULL DEFAULT 0.0,
    proveedor TEXT NOT NULL,
    estado TEXT NOT NULL DEFAULT 'activo' CHECK (estado IN ('activo','disponible','reserva','en_mantenimiento','en_reparacion','averiado','obsoleto','dado_de_baja','extraviado')),
    ubicacion TEXT NOT NULL,
    asignado_a TEXT,
    fecha_compra TEXT NOT NULL,
    fecha_baja TEXT,
    motivo_baja TEXT,
    parent_id TEXT REFERENCES dispositivos(id) ON DELETE SET NULL,
    tipo_componente TEXT,
    sede TEXT,
    creado_en TEXT NOT NULL DEFAULT (datetime('now')),
    actualizado_en TEXT
);

CREATE TABLE IF NOT EXISTS mantenimientos (
    id TEXT PRIMARY KEY,
    dispositivo_id TEXT NOT NULL,
    realizado_por TEXT NOT NULL,
    descripcion TEXT NOT NULL,
    nivel TEXT CHECK (nivel IN ('revision','preventivo','correctivo')),
    novedades TEXT,
    costo REAL DEFAULT 0.0,
    fecha_hora TEXT NOT NULL,
    url_pdf TEXT,
    creado_en TEXT NOT NULL DEFAULT (datetime('now')),
    FOREIGN KEY (dispositivo_id) REFERENCES dispositivos(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS niveles_tinta (
    id TEXT PRIMARY KEY,
    dispositivo_id TEXT NOT NULL,
    color TEXT NOT NULL,
    nivel_porcentaje INTEGER NOT NULL CHECK (nivel_porcentaje BETWEEN 0 AND 100),
    codigo_tinta INTEGER,
    ultima_actualizacion TEXT NOT NULL DEFAULT (datetime('now')),
    FOREIGN KEY (dispositivo_id) REFERENCES dispositivos(id) ON DELETE CASCADE,
    UNIQUE(dispositivo_id, color)
);

CREATE TABLE IF NOT EXISTS fotos_evidencia (
    id TEXT PRIMARY KEY,
    entidad_tipo TEXT NOT NULL,
    entidad_id TEXT NOT NULL,
    ruta_archivo_cifrado TEXT NOT NULL,
    nombre_original TEXT NOT NULL,
    mime_type TEXT NOT NULL,
    tamano_bytes INTEGER NOT NULL,
    cargado_en TEXT NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS movimientos (
    id TEXT PRIMARY KEY,
    dispositivo_id TEXT NOT NULL REFERENCES dispositivos(id) ON DELETE CASCADE,
    origen_parent_id TEXT REFERENCES dispositivos(id) ON DELETE SET NULL,
    destino_parent_id TEXT REFERENCES dispositivos(id) ON DELETE SET NULL,
    tipo_movimiento TEXT NOT NULL CHECK (tipo_movimiento IN ('asignacion','desasignacion','traslado','canibalizacion','instalacion','retiro')),
    descripcion TEXT,
    realizado_por TEXT,
    fecha_movimiento TEXT NOT NULL DEFAULT (datetime('now')),
    creado_en TEXT NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS etiquetas (
    id TEXT PRIMARY KEY,
    version INTEGER NOT NULL CHECK (version IN (4,7)),
    estado TEXT NOT NULL CHECK (estado IN ('disponible','impreso','asignado','anulado')) DEFAULT 'disponible',
    dispositivo_id TEXT UNIQUE REFERENCES dispositivos(id) ON DELETE SET NULL,
    conjunto_id TEXT REFERENCES conjuntos(id) ON DELETE SET NULL,
    codigo_barras TEXT UNIQUE,
    generado_en TEXT NOT NULL DEFAULT (datetime('now')),
    impreso_en TEXT,
    asignado_en TEXT
);

CREATE INDEX IF NOT EXISTS idx_fotos_entidad ON fotos_evidencia(entidad_tipo, entidad_id);
CREATE INDEX IF NOT EXISTS idx_mantenimientos_dispositivo ON mantenimientos(dispositivo_id);
CREATE INDEX IF NOT EXISTS idx_dispositivos_estado ON dispositivos(estado);
CREATE INDEX IF NOT EXISTS idx_dispositivos_ubicacion ON dispositivos(ubicacion);
CREATE INDEX IF NOT EXISTS idx_movimientos_dispositivo ON movimientos(dispositivo_id);
CREATE INDEX IF NOT EXISTS idx_etiquetas_estado ON etiquetas(estado);
CREATE INDEX IF NOT EXISTS idx_etiquetas_dispositivo ON etiquetas(dispositivo_id);

CREATE TABLE IF NOT EXISTS usuarios (
    id TEXT PRIMARY KEY,
    username TEXT UNIQUE NOT NULL,
    password_hash TEXT NOT NULL,
    rol TEXT NOT NULL CHECK (rol IN ('tecnico','lector')),
    creado_en TEXT NOT NULL DEFAULT (datetime('now')),
    activo INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE IF NOT EXISTS sesiones (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES usuarios(id) ON DELETE CASCADE,
    token TEXT UNIQUE NOT NULL,
    creado_en TEXT NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS reportes (
    id TEXT PRIMARY KEY,
    dispositivo_id TEXT REFERENCES dispositivos(id) ON DELETE SET NULL,
    etiqueta_id TEXT REFERENCES etiquetas(id) ON DELETE SET NULL,
    creado_por TEXT NOT NULL REFERENCES usuarios(id) ON DELETE CASCADE,
    descripcion TEXT NOT NULL,
    estado TEXT NOT NULL CHECK (estado IN ('abierto','cancelado','resuelto')) DEFAULT 'abierto',
    creado_en TEXT NOT NULL DEFAULT (datetime('now')),
    cancelado_en TEXT
);

CREATE INDEX IF NOT EXISTS idx_sesiones_token ON sesiones(token);
CREATE INDEX IF NOT EXISTS idx_sesiones_user ON sesiones(user_id);
CREATE INDEX IF NOT EXISTS idx_reportes_dispositivo ON reportes(dispositivo_id);
CREATE INDEX IF NOT EXISTS idx_reportes_creador ON reportes(creado_por);
CREATE INDEX IF NOT EXISTS idx_reportes_etiqueta ON reportes(etiqueta_id);

CREATE TABLE IF NOT EXISTS auditoria (
  id TEXT PRIMARY KEY,
  entidad TEXT NOT NULL CHECK (entidad IN ('dispositivo','movimiento','mantenimiento','etiqueta','reporte','usuario','tinta','evidencia','plan','toma','conjunto','categoria')),
  entidad_id TEXT NOT NULL,
  accion TEXT NOT NULL CHECK (accion IN ('crear','actualizar','eliminar','baja','asociar','desasociar','impreso','anulado','traslado','reportar','cancelar','resolver','generar','cerrar','escanear')),
  campo TEXT,
  valor_anterior TEXT,
  valor_nuevo TEXT,
  usuario_id TEXT REFERENCES usuarios(id) ON DELETE SET NULL,
  username TEXT,
  fecha TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_auditoria_entidad ON auditoria(entidad, entidad_id);
CREATE INDEX IF NOT EXISTS idx_auditoria_fecha ON auditoria(fecha);
CREATE INDEX IF NOT EXISTS idx_auditoria_usuario ON auditoria(usuario_id);
CREATE INDEX IF NOT EXISTS idx_auditoria_entidad_fecha ON auditoria(entidad, fecha);

CREATE TABLE IF NOT EXISTS planes_mantenimiento (
  id TEXT PRIMARY KEY,
  dispositivo_id TEXT REFERENCES dispositivos(id) ON DELETE CASCADE,
  tipo TEXT,
  cada_dias INTEGER NOT NULL CHECK (cada_dias > 0 AND cada_dias <= 3650),
  proxima_fecha TEXT NOT NULL,
  descripcion TEXT NOT NULL,
  activo INTEGER NOT NULL DEFAULT 1,
  creado_en TEXT NOT NULL DEFAULT (datetime('now')),
  actualizado_en TEXT,
  creado_por TEXT REFERENCES usuarios(id) ON DELETE SET NULL
);
CREATE INDEX IF NOT EXISTS idx_planes_dispositivo ON planes_mantenimiento(dispositivo_id);
CREATE INDEX IF NOT EXISTS idx_planes_tipo ON planes_mantenimiento(tipo);
CREATE INDEX IF NOT EXISTS idx_planes_proxima ON planes_mantenimiento(proxima_fecha);
CREATE INDEX IF NOT EXISTS idx_planes_activo ON planes_mantenimiento(activo);

-- Mantenimiento por niveles e intervalos (matriz INTEC). Los vencimientos se
-- calculan al consultar; aquí solo viven los intervalos por categoría y el
-- mapeo tipo→categoría (un tipo pertenece a una sola categoría).
CREATE TABLE IF NOT EXISTS categorias_mantenimiento (
  id TEXT PRIMARY KEY,
  nombre TEXT NOT NULL,
  nivel1_dias INTEGER NOT NULL CHECK (nivel1_dias > 0 AND nivel1_dias <= 3650),
  nivel2_dias INTEGER NOT NULL CHECK (nivel2_dias > 0 AND nivel2_dias <= 3650),
  orden INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS categoria_tipos (
  tipo TEXT PRIMARY KEY,
  categoria_id TEXT NOT NULL REFERENCES categorias_mantenimiento(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_categoria_tipos_cat ON categoria_tipos(categoria_id);

CREATE TABLE IF NOT EXISTS tomas_fisicas (
  id TEXT PRIMARY KEY,
  sede TEXT NOT NULL,
  descripcion TEXT,
  estado TEXT NOT NULL CHECK (estado IN ('abierto','cerrado')) DEFAULT 'abierto',
  creado_por TEXT REFERENCES usuarios(id) ON DELETE SET NULL,
  creado_en TEXT NOT NULL DEFAULT (datetime('now')),
  cerrado_en TEXT,
  cerrado_por TEXT REFERENCES usuarios(id) ON DELETE SET NULL
);
CREATE TABLE IF NOT EXISTS toma_items (
  id TEXT PRIMARY KEY,
  toma_id TEXT NOT NULL REFERENCES tomas_fisicas(id) ON DELETE CASCADE,
  etiqueta_id TEXT REFERENCES etiquetas(id) ON DELETE SET NULL,
  dispositivo_id TEXT REFERENCES dispositivos(id) ON DELETE SET NULL,
  escaneado_en TEXT NOT NULL DEFAULT (datetime('now')),
  escaneado_por TEXT REFERENCES usuarios(id) ON DELETE SET NULL,
  UNIQUE(toma_id, etiqueta_id),
  UNIQUE(toma_id, dispositivo_id)
);
CREATE INDEX IF NOT EXISTS idx_tomas_sede ON tomas_fisicas(sede);
CREATE INDEX IF NOT EXISTS idx_tomas_estado ON tomas_fisicas(estado);
CREATE INDEX IF NOT EXISTS idx_toma_items_toma ON toma_items(toma_id);

CREATE TABLE IF NOT EXISTS frascos (
  id TEXT PRIMARY KEY,
  codigo TEXT UNIQUE NOT NULL,
  marca TEXT NOT NULL,
  modelo_compat TEXT,
  color TEXT NOT NULL CHECK (color IN ('negro','cian','magenta','amarillo','negro_foto','gris','otro')),
  capacidad_ml INTEGER,
  nivel_porcentaje INTEGER NOT NULL DEFAULT 100 CHECK (nivel_porcentaje BETWEEN 0 AND 100),
  cantidad_actual INTEGER NOT NULL DEFAULT 0 CHECK (cantidad_actual >= 0),
  cantidad_minima INTEGER NOT NULL DEFAULT 2 CHECK (cantidad_minima >= 0),
  sede TEXT,
  ubicacion TEXT,
  proveedor TEXT,
  lote TEXT,
  vencimiento TEXT,
  costo_unitario REAL NOT NULL DEFAULT 0,
  creado_en TEXT NOT NULL DEFAULT (datetime('now')),
  actualizado_en TEXT
);
CREATE INDEX IF NOT EXISTS idx_frascos_color ON frascos(color);
CREATE INDEX IF NOT EXISTS idx_frascos_sede ON frascos(sede);
CREATE INDEX IF NOT EXISTS idx_frascos_marca ON frascos(marca);
CREATE TABLE IF NOT EXISTS frasco_movimientos (
  id TEXT PRIMARY KEY,
  frasco_id TEXT NOT NULL REFERENCES frascos(id) ON DELETE CASCADE,
  tipo TEXT NOT NULL CHECK (tipo IN ('ingreso','consumo','ajuste','traslado','baja')),
  cantidad INTEGER NOT NULL CHECK (cantidad != 0),
  cantidad_previa INTEGER NOT NULL,
  cantidad_nueva INTEGER NOT NULL,
  dispositivo_id TEXT REFERENCES dispositivos(id) ON DELETE SET NULL,
  realizado_por TEXT,
  nota TEXT,
  fecha TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_frasco_mov_frasco ON frasco_movimientos(frasco_id);
CREATE INDEX IF NOT EXISTS idx_frasco_mov_fecha ON frasco_movimientos(fecha);

CREATE TABLE IF NOT EXISTS conjuntos (
  id TEXT PRIMARY KEY,
  codigo TEXT UNIQUE NOT NULL,
  nombre TEXT NOT NULL,
  categoria TEXT,
  especificaciones TEXT,
  unidad TEXT NOT NULL DEFAULT 'pieza' CHECK (unidad IN ('pieza','gr','ml','m','paquete')),
  cantidad_actual INTEGER NOT NULL DEFAULT 0 CHECK (cantidad_actual >= 0),
  cantidad_minima INTEGER NOT NULL DEFAULT 0 CHECK (cantidad_minima >= 0),
  ubicacion TEXT,
  sede TEXT,
  proveedor TEXT,
  costo_unitario REAL NOT NULL DEFAULT 0,
  creado_en TEXT NOT NULL DEFAULT (datetime('now')),
  actualizado_en TEXT
);
CREATE INDEX IF NOT EXISTS idx_conjuntos_categoria ON conjuntos(categoria);
CREATE INDEX IF NOT EXISTS idx_conjuntos_sede ON conjuntos(sede);
CREATE INDEX IF NOT EXISTS idx_conjuntos_ubicacion ON conjuntos(ubicacion);
CREATE TABLE IF NOT EXISTS conjunto_movimientos (
  id TEXT PRIMARY KEY,
  conjunto_id TEXT NOT NULL REFERENCES conjuntos(id) ON DELETE CASCADE,
  tipo TEXT NOT NULL CHECK (tipo IN ('ingreso','consumo','ajuste','traslado','baja')),
  cantidad INTEGER NOT NULL CHECK (cantidad != 0),
  cantidad_previa INTEGER NOT NULL,
  cantidad_nueva INTEGER NOT NULL,
  realizado_por TEXT,
  nota TEXT,
  fecha TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_conjunto_mov_conjunto ON conjunto_movimientos(conjunto_id);
CREATE INDEX IF NOT EXISTS idx_conjunto_mov_fecha ON conjunto_movimientos(fecha);
CREATE TABLE IF NOT EXISTS conteos (
  id TEXT PRIMARY KEY,
  conjunto_id TEXT NOT NULL REFERENCES conjuntos(id) ON DELETE CASCADE,
  foto_evidencia_id TEXT REFERENCES fotos_evidencia(id) ON DELETE SET NULL,
  cantidad_detectada INTEGER NOT NULL DEFAULT 0,
  cantidad_confirmada INTEGER NOT NULL CHECK (cantidad_confirmada >= 0),
  modelo TEXT NOT NULL DEFAULT 'manual',
  detecciones_json TEXT,
  nota TEXT,
  creado_por TEXT,
  creado_en TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_conteos_conjunto ON conteos(conjunto_id);
CREATE INDEX IF NOT EXISTS idx_conteos_fecha ON conteos(creado_en);
CREATE UNIQUE INDEX IF NOT EXISTS idx_etiquetas_conjunto ON etiquetas(conjunto_id) WHERE conjunto_id IS NOT NULL;
`

func InitDB(database *sql.DB) error {
	// Si la tabla dispositivos ya existe (BD antigua), no intentar recrearla con Schema completo
	// que incluye parent_id etc y CHECK nuevo; primero migrar.
	var tableExists int
	database.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='dispositivos'`).Scan(&tableExists)
	if tableExists == 0 {
		if _, err := database.Exec(Schema); err != nil {
			return err
		}
	} else {
		// BD existente: asegurar que las tablas nuevas existan (movimientos, etiquetas etc) sin re-crear dispositivos
		database.Exec(`
		CREATE TABLE IF NOT EXISTS movimientos (
			id TEXT PRIMARY KEY,
			dispositivo_id TEXT NOT NULL REFERENCES dispositivos(id) ON DELETE CASCADE,
			origen_parent_id TEXT REFERENCES dispositivos(id) ON DELETE SET NULL,
			destino_parent_id TEXT REFERENCES dispositivos(id) ON DELETE SET NULL,
			tipo_movimiento TEXT NOT NULL CHECK (tipo_movimiento IN ('asignacion','desasignacion','traslado','canibalizacion','instalacion','retiro')),
			descripcion TEXT,
			realizado_por TEXT,
			fecha_movimiento TEXT NOT NULL DEFAULT (datetime('now')),
			creado_en TEXT NOT NULL DEFAULT (datetime('now'))
		);
		`)
		database.Exec(`
		CREATE TABLE IF NOT EXISTS etiquetas (
			id TEXT PRIMARY KEY,
			version INTEGER NOT NULL CHECK (version IN (4,7)),
			estado TEXT NOT NULL CHECK (estado IN ('disponible','impreso','asignado','anulado')) DEFAULT 'disponible',
			dispositivo_id TEXT UNIQUE REFERENCES dispositivos(id) ON DELETE SET NULL,
			codigo_barras TEXT UNIQUE,
			generado_en TEXT NOT NULL DEFAULT (datetime('now')),
			impreso_en TEXT,
			asignado_en TEXT
		);
		`)
		// También asegurar tablas clásicas si faltan
		database.Exec(`CREATE TABLE IF NOT EXISTS fotos_evidencia (id TEXT PRIMARY KEY, entidad_tipo TEXT NOT NULL, entidad_id TEXT NOT NULL, ruta_archivo_cifrado TEXT NOT NULL, nombre_original TEXT NOT NULL, mime_type TEXT NOT NULL, tamano_bytes INTEGER NOT NULL, cargado_en TEXT NOT NULL DEFAULT (datetime('now')));`)
		database.Exec(`CREATE TABLE IF NOT EXISTS niveles_tinta (id TEXT PRIMARY KEY, dispositivo_id TEXT NOT NULL, color TEXT NOT NULL, nivel_porcentaje INTEGER NOT NULL CHECK (nivel_porcentaje BETWEEN 0 AND 100), codigo_tinta INTEGER, ultima_actualizacion TEXT NOT NULL DEFAULT (datetime('now')), FOREIGN KEY (dispositivo_id) REFERENCES dispositivos(id) ON DELETE CASCADE, UNIQUE(dispositivo_id, color));`)
		database.Exec(`CREATE TABLE IF NOT EXISTS mantenimientos (id TEXT PRIMARY KEY, dispositivo_id TEXT NOT NULL, realizado_por TEXT NOT NULL, descripcion TEXT NOT NULL, costo REAL DEFAULT 0.0, fecha_hora TEXT NOT NULL, url_pdf TEXT, creado_en TEXT NOT NULL DEFAULT (datetime('now')), FOREIGN KEY (dispositivo_id) REFERENCES dispositivos(id) ON DELETE CASCADE);`)
	}
	// Migraciones cautelosas para BD existentes (ADD COLUMN es idempotente si ya existe -> ignorar error)
	migrations := []string{
		`ALTER TABLE dispositivos ADD COLUMN parent_id TEXT REFERENCES dispositivos(id) ON DELETE SET NULL`,
		`ALTER TABLE dispositivos ADD COLUMN tipo_componente TEXT`,
		`ALTER TABLE dispositivos ADD COLUMN sede TEXT`,
		`ALTER TABLE dispositivos ADD COLUMN actualizado_en TEXT`,
		`ALTER TABLE niveles_tinta ADD COLUMN codigo_tinta INTEGER`,
		`ALTER TABLE frascos ADD COLUMN nivel_porcentaje INTEGER NOT NULL DEFAULT 100 CHECK (nivel_porcentaje BETWEEN 0 AND 100)`,
		`ALTER TABLE mantenimientos ADD COLUMN nivel TEXT`,
		`ALTER TABLE mantenimientos ADD COLUMN novedades TEXT`,
	}
	for _, m := range migrations {
		database.Exec(m)
	}
	// Crear tablas nuevas si no existen (por si BD vieja sin ellas)
	database.Exec(`
		CREATE TABLE IF NOT EXISTS movimientos (
			id TEXT PRIMARY KEY,
			dispositivo_id TEXT NOT NULL REFERENCES dispositivos(id) ON DELETE CASCADE,
			origen_parent_id TEXT REFERENCES dispositivos(id) ON DELETE SET NULL,
			destino_parent_id TEXT REFERENCES dispositivos(id) ON DELETE SET NULL,
			tipo_movimiento TEXT NOT NULL CHECK (tipo_movimiento IN ('asignacion','desasignacion','traslado','canibalizacion','instalacion','retiro')),
			descripcion TEXT,
			realizado_por TEXT,
			fecha_movimiento TEXT NOT NULL DEFAULT (datetime('now')),
			creado_en TEXT NOT NULL DEFAULT (datetime('now'))
		);
	`)
	database.Exec(`
		CREATE TABLE IF NOT EXISTS etiquetas (
			id TEXT PRIMARY KEY,
			version INTEGER NOT NULL CHECK (version IN (4,7)),
			estado TEXT NOT NULL CHECK (estado IN ('disponible','impreso','asignado','anulado')) DEFAULT 'disponible',
			dispositivo_id TEXT UNIQUE REFERENCES dispositivos(id) ON DELETE SET NULL,
			codigo_barras TEXT UNIQUE,
			generado_en TEXT NOT NULL DEFAULT (datetime('now')),
			impreso_en TEXT,
			asignado_en TEXT
		);
	`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_dispositivos_estado ON dispositivos(estado)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_dispositivos_ubicacion ON dispositivos(ubicacion)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_dispositivos_parent ON dispositivos(parent_id)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_dispositivos_tipo_componente ON dispositivos(tipo_componente)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_fotos_entidad ON fotos_evidencia(entidad_tipo, entidad_id)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_mantenimientos_dispositivo ON mantenimientos(dispositivo_id)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_movimientos_dispositivo ON movimientos(dispositivo_id)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_movimientos_origen ON movimientos(origen_parent_id)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_movimientos_destino ON movimientos(destino_parent_id)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_etiquetas_estado ON etiquetas(estado)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_etiquetas_dispositivo ON etiquetas(dispositivo_id)`)
	// Auth + reportes (token-based)
	database.Exec(`CREATE TABLE IF NOT EXISTS usuarios (id TEXT PRIMARY KEY, username TEXT UNIQUE NOT NULL, password_hash TEXT NOT NULL, rol TEXT NOT NULL CHECK (rol IN ('tecnico','lector')), creado_en TEXT NOT NULL DEFAULT (datetime('now')), activo INTEGER NOT NULL DEFAULT 1)`)
	database.Exec(`CREATE TABLE IF NOT EXISTS sesiones (id TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES usuarios(id) ON DELETE CASCADE, token TEXT UNIQUE NOT NULL, creado_en TEXT NOT NULL DEFAULT (datetime('now')))`)
	database.Exec(`CREATE TABLE IF NOT EXISTS reportes (id TEXT PRIMARY KEY, dispositivo_id TEXT REFERENCES dispositivos(id) ON DELETE SET NULL, etiqueta_id TEXT REFERENCES etiquetas(id) ON DELETE SET NULL, creado_por TEXT NOT NULL REFERENCES usuarios(id) ON DELETE CASCADE, descripcion TEXT NOT NULL, estado TEXT NOT NULL CHECK (estado IN ('abierto','cancelado','resuelto')) DEFAULT 'abierto', creado_en TEXT NOT NULL DEFAULT (datetime('now')), cancelado_en TEXT)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_sesiones_token ON sesiones(token)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_sesiones_user ON sesiones(user_id)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_reportes_dispositivo ON reportes(dispositivo_id)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_reportes_creador ON reportes(creado_por)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_reportes_etiqueta ON reportes(etiqueta_id)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_usuarios_username ON usuarios(username)`)
	database.Exec(`CREATE TABLE IF NOT EXISTS auditoria (id TEXT PRIMARY KEY, entidad TEXT NOT NULL CHECK (entidad IN ('dispositivo','movimiento','mantenimiento','etiqueta','reporte','usuario','tinta','evidencia')), entidad_id TEXT NOT NULL, accion TEXT NOT NULL CHECK (accion IN ('crear','actualizar','eliminar','baja','asociar','desasociar','impreso','anulado','traslado','reportar','cancelar','resolver','generar')), campo TEXT, valor_anterior TEXT, valor_nuevo TEXT, usuario_id TEXT REFERENCES usuarios(id) ON DELETE SET NULL, username TEXT, fecha TEXT NOT NULL DEFAULT (datetime('now')))`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_auditoria_entidad ON auditoria(entidad, entidad_id)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_auditoria_fecha ON auditoria(fecha)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_auditoria_usuario ON auditoria(usuario_id)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_auditoria_entidad_fecha ON auditoria(entidad, fecha)`)
	database.Exec(`CREATE TABLE IF NOT EXISTS planes_mantenimiento (id TEXT PRIMARY KEY, dispositivo_id TEXT REFERENCES dispositivos(id) ON DELETE CASCADE, tipo TEXT, cada_dias INTEGER NOT NULL CHECK (cada_dias > 0 AND cada_dias <= 3650), proxima_fecha TEXT NOT NULL, descripcion TEXT NOT NULL, activo INTEGER NOT NULL DEFAULT 1, creado_en TEXT NOT NULL DEFAULT (datetime('now')), actualizado_en TEXT, creado_por TEXT REFERENCES usuarios(id) ON DELETE SET NULL)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_planes_dispositivo ON planes_mantenimiento(dispositivo_id)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_planes_tipo ON planes_mantenimiento(tipo)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_planes_proxima ON planes_mantenimiento(proxima_fecha)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_planes_activo ON planes_mantenimiento(activo)`)
	// Mantenimiento por niveles: categorías con intervalos + mapeo tipo→categoría
	database.Exec(`CREATE TABLE IF NOT EXISTS categorias_mantenimiento (id TEXT PRIMARY KEY, nombre TEXT NOT NULL, nivel1_dias INTEGER NOT NULL CHECK (nivel1_dias > 0 AND nivel1_dias <= 3650), nivel2_dias INTEGER NOT NULL CHECK (nivel2_dias > 0 AND nivel2_dias <= 3650), orden INTEGER NOT NULL DEFAULT 0)`)
	database.Exec(`CREATE TABLE IF NOT EXISTS categoria_tipos (tipo TEXT PRIMARY KEY, categoria_id TEXT NOT NULL REFERENCES categorias_mantenimiento(id) ON DELETE CASCADE)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_categoria_tipos_cat ON categoria_tipos(categoria_id)`)
	seedCategoriasMantenimiento(database)
	database.Exec(`CREATE TABLE IF NOT EXISTS tomas_fisicas (id TEXT PRIMARY KEY, sede TEXT NOT NULL, descripcion TEXT, estado TEXT NOT NULL CHECK (estado IN ('abierto','cerrado')) DEFAULT 'abierto', creado_por TEXT REFERENCES usuarios(id) ON DELETE SET NULL, creado_en TEXT NOT NULL DEFAULT (datetime('now')), cerrado_en TEXT, cerrado_por TEXT REFERENCES usuarios(id) ON DELETE SET NULL)`)
	database.Exec(`CREATE TABLE IF NOT EXISTS toma_items (id TEXT PRIMARY KEY, toma_id TEXT NOT NULL REFERENCES tomas_fisicas(id) ON DELETE CASCADE, etiqueta_id TEXT REFERENCES etiquetas(id) ON DELETE SET NULL, dispositivo_id TEXT REFERENCES dispositivos(id) ON DELETE SET NULL, escaneado_en TEXT NOT NULL DEFAULT (datetime('now')), escaneado_por TEXT REFERENCES usuarios(id) ON DELETE SET NULL, UNIQUE(toma_id, etiqueta_id), UNIQUE(toma_id, dispositivo_id))`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_tomas_sede ON tomas_fisicas(sede)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_tomas_estado ON tomas_fisicas(estado)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_toma_items_toma ON toma_items(toma_id)`)
	database.Exec(`CREATE TABLE IF NOT EXISTS frascos (id TEXT PRIMARY KEY, codigo TEXT UNIQUE NOT NULL, marca TEXT NOT NULL, modelo_compat TEXT, color TEXT NOT NULL CHECK (color IN ('negro','cian','magenta','amarillo','negro_foto','gris','otro')), capacidad_ml INTEGER, nivel_porcentaje INTEGER NOT NULL DEFAULT 100 CHECK (nivel_porcentaje BETWEEN 0 AND 100), cantidad_actual INTEGER NOT NULL DEFAULT 0 CHECK (cantidad_actual >= 0), cantidad_minima INTEGER NOT NULL DEFAULT 2 CHECK (cantidad_minima >= 0), sede TEXT, ubicacion TEXT, proveedor TEXT, lote TEXT, vencimiento TEXT, costo_unitario REAL NOT NULL DEFAULT 0, creado_en TEXT NOT NULL DEFAULT (datetime('now')), actualizado_en TEXT)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_frascos_color ON frascos(color)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_frascos_sede ON frascos(sede)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_frascos_marca ON frascos(marca)`)
	database.Exec(`CREATE TABLE IF NOT EXISTS frasco_movimientos (id TEXT PRIMARY KEY, frasco_id TEXT NOT NULL REFERENCES frascos(id) ON DELETE CASCADE, tipo TEXT NOT NULL CHECK (tipo IN ('ingreso','consumo','ajuste','traslado','baja')), cantidad INTEGER NOT NULL CHECK (cantidad != 0), cantidad_previa INTEGER NOT NULL, cantidad_nueva INTEGER NOT NULL, dispositivo_id TEXT REFERENCES dispositivos(id) ON DELETE SET NULL, realizado_por TEXT, nota TEXT, fecha TEXT NOT NULL DEFAULT (datetime('now')))`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_frasco_mov_frasco ON frasco_movimientos(frasco_id)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_frasco_mov_fecha ON frasco_movimientos(fecha)`)
	// Conjuntos: stock a granel por caja (tornillos, resistores...) con etiqueta QR en la caja
	database.Exec(`CREATE TABLE IF NOT EXISTS conjuntos (id TEXT PRIMARY KEY, codigo TEXT UNIQUE NOT NULL, nombre TEXT NOT NULL, categoria TEXT, especificaciones TEXT, unidad TEXT NOT NULL DEFAULT 'pieza' CHECK (unidad IN ('pieza','gr','ml','m','paquete')), cantidad_actual INTEGER NOT NULL DEFAULT 0 CHECK (cantidad_actual >= 0), cantidad_minima INTEGER NOT NULL DEFAULT 0 CHECK (cantidad_minima >= 0), ubicacion TEXT, sede TEXT, proveedor TEXT, costo_unitario REAL NOT NULL DEFAULT 0, creado_en TEXT NOT NULL DEFAULT (datetime('now')), actualizado_en TEXT)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_conjuntos_categoria ON conjuntos(categoria)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_conjuntos_sede ON conjuntos(sede)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_conjuntos_ubicacion ON conjuntos(ubicacion)`)
	database.Exec(`CREATE TABLE IF NOT EXISTS conjunto_movimientos (id TEXT PRIMARY KEY, conjunto_id TEXT NOT NULL REFERENCES conjuntos(id) ON DELETE CASCADE, tipo TEXT NOT NULL CHECK (tipo IN ('ingreso','consumo','ajuste','traslado','baja')), cantidad INTEGER NOT NULL CHECK (cantidad != 0), cantidad_previa INTEGER NOT NULL, cantidad_nueva INTEGER NOT NULL, realizado_por TEXT, nota TEXT, fecha TEXT NOT NULL DEFAULT (datetime('now')))`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_conjunto_mov_conjunto ON conjunto_movimientos(conjunto_id)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_conjunto_mov_fecha ON conjunto_movimientos(fecha)`)
	database.Exec(`CREATE TABLE IF NOT EXISTS conteos (id TEXT PRIMARY KEY, conjunto_id TEXT NOT NULL REFERENCES conjuntos(id) ON DELETE CASCADE, foto_evidencia_id TEXT REFERENCES fotos_evidencia(id) ON DELETE SET NULL, cantidad_detectada INTEGER NOT NULL DEFAULT 0, cantidad_confirmada INTEGER NOT NULL CHECK (cantidad_confirmada >= 0), modelo TEXT NOT NULL DEFAULT 'manual', detecciones_json TEXT, nota TEXT, creado_por TEXT, creado_en TEXT NOT NULL DEFAULT (datetime('now')))`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_conteos_conjunto ON conteos(conjunto_id)`)
	database.Exec(`CREATE INDEX IF NOT EXISTS idx_conteos_fecha ON conteos(creado_en)`)
	// Etiquetas del pool reutilizables para cajas: columna conjunto_id + UNIQUE parcial (ADD COLUMN no permite UNIQUE inline)
	database.Exec(`ALTER TABLE etiquetas ADD COLUMN conjunto_id TEXT REFERENCES conjuntos(id) ON DELETE SET NULL`)
	database.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_etiquetas_conjunto ON etiquetas(conjunto_id) WHERE conjunto_id IS NOT NULL`)
	// Migración auditoria para incluir entidad 'toma'/'conjunto'/'categoria' y accion 'cerrar'/'escanear' si tabla vieja existe
	func() {
		var sqlDef string
		if err := database.QueryRow(`SELECT sql FROM sqlite_master WHERE type='table' AND name='auditoria'`).Scan(&sqlDef); err == nil && sqlDef != "" {
			if !strings.Contains(sqlDef, "'toma'") || !strings.Contains(sqlDef, "'cerrar'") || !strings.Contains(sqlDef, "'conjunto'") || !strings.Contains(sqlDef, "'categoria'") {
				database.Exec(`CREATE TABLE IF NOT EXISTS auditoria_new (id TEXT PRIMARY KEY, entidad TEXT NOT NULL CHECK (entidad IN ('dispositivo','movimiento','mantenimiento','etiqueta','reporte','usuario','tinta','evidencia','plan','toma','conjunto','categoria')), entidad_id TEXT NOT NULL, accion TEXT NOT NULL CHECK (accion IN ('crear','actualizar','eliminar','baja','asociar','desasociar','impreso','anulado','traslado','reportar','cancelar','resolver','generar','cerrar','escanear')), campo TEXT, valor_anterior TEXT, valor_nuevo TEXT, usuario_id TEXT REFERENCES usuarios(id) ON DELETE SET NULL, username TEXT, fecha TEXT NOT NULL DEFAULT (datetime('now')))`)
				database.Exec(`INSERT OR IGNORE INTO auditoria_new SELECT id, entidad, entidad_id, accion, campo, valor_anterior, valor_nuevo, usuario_id, username, fecha FROM auditoria`)
				database.Exec(`DROP TABLE auditoria`)
				database.Exec(`ALTER TABLE auditoria_new RENAME TO auditoria`)
				database.Exec(`CREATE INDEX IF NOT EXISTS idx_auditoria_entidad ON auditoria(entidad, entidad_id)`)
				database.Exec(`CREATE INDEX IF NOT EXISTS idx_auditoria_fecha ON auditoria(fecha)`)
				database.Exec(`CREATE INDEX IF NOT EXISTS idx_auditoria_usuario ON auditoria(usuario_id)`)
				database.Exec(`CREATE INDEX IF NOT EXISTS idx_auditoria_entidad_fecha ON auditoria(entidad, fecha)`)
			}
		}
	}()

	// Asegurar foreign_keys activado por conexión
	if _, err := database.Exec(`PRAGMA foreign_keys = ON;`); err != nil {
		log.Printf("WARN: no se pudo activar foreign_keys: %v", err)
	}
	log.Println("✓ Esquema SQLite inicializado (tablas, índices y FKs)")
	return nil
}

// seedCategoriasMantenimiento siembra la matriz INTEC (9 categorías de la hoja
// manuscrita + Radiocomunicación) con INSERT OR IGNORE: idempotente y no
// sobreescribe ajustes hechos vía PUT /api/categorias-mantenimiento.
// Equivalencia: 1 mes = 30d, 2 = 60, 3 = 90, 6 = 180, 12 = 365.
func seedCategoriasMantenimiento(database *sql.DB) {
	cats := [][]interface{}{
		{"cat-escritorio", "Escritorio", 30, 90, 1},
		{"cat-laptop", "Laptop", 30, 90, 2},
		{"cat-pantallas", "Pantallas y proyección", 90, 365, 3},
		{"cat-tabletas", "Tabletas", 60, 180, 4},
		{"cat-moviles", "Móviles y cámaras de seguridad", 60, 180, 5},
		{"cat-perifericos", "Periféricos y controles", 30, 90, 6},
		{"cat-impresoras", "Impresoras", 30, 90, 7},
		{"cat-red", "Infraestructura de red", 90, 365, 8},
		{"cat-proteccion-electrica", "Protección eléctrica", 60, 180, 9},
		{"cat-radiocomunicacion", "Radiocomunicación", 60, 180, 10},
	}
	for _, c := range cats {
		database.Exec(`INSERT OR IGNORE INTO categorias_mantenimiento (id, nombre, nivel1_dias, nivel2_dias, orden) VALUES (?, ?, ?, ?, ?)`, c...)
	}
	tipos := map[string][]string{
		"cat-escritorio":          {"Desktop"},
		"cat-laptop":              {"Laptop"},
		"cat-pantallas":           {"Proyector", "Monitor", "Televisor"},
		"cat-tabletas":            {"Tablet"},
		"cat-moviles":             {"Celular", "Camara IP"},
		"cat-perifericos":         {"Teclado", "Teclados", "Mouse", "Mouses", "Parlante", "Parlantes", "Microfono", "Microfonos", "Control Remoto", "Cargador"},
		"cat-impresoras":          {"Impresora"},
		"cat-red":                 {"Router", "Switch", "Access Point", "Firewall"},
		"cat-proteccion-electrica": {"UPS", "Regulador"},
		"cat-radiocomunicacion":   {"Radio Comunicador"},
	}
	for catID, ts := range tipos {
		for _, t := range ts {
			database.Exec(`INSERT OR IGNORE INTO categoria_tipos (tipo, categoria_id) VALUES (?, ?)`, t, catID)
		}
	}
}
