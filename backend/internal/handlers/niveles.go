package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"inventario-backend/internal/models"
)

// MargenPorVencerDefault: días antes del vencimiento para considerar un nivel
// «por_vencer» (configurable con ?margen= en los endpoints de niveles).
const MargenPorVencerDefault = 7

// estadosNivelValidos son los estados calculados de un nivel.
var estadosNivelValidos = map[string]bool{
	"al_dia":     true,
	"por_vencer": true,
	"vencido":    true,
}

// parseFechaFlexible acepta los formatos que guarda el sistema
// ("YYYY-MM-DD", "YYYY-MM-DD HH:MM:SS", RFC3339) y devuelve la fecha a medianoche UTC.
func parseFechaFlexible(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if len(s) >= 10 {
		if t, err := time.Parse("2006-01-02", s[:10]); err == nil {
			return t, true
		}
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, true
	}
	return time.Time{}, false
}

// hoyUTC devuelve la fecha actual a medianoche UTC (para aritmética de días exacta).
func hoyUTC() time.Time {
	n := time.Now()
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

// masReciente devuelve el puntero con la fecha más reciente (comparación léxica
// válida porque todos los formatos empiezan con YYYY-MM-DD).
func masReciente(a, b *string) *string {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	if *b > *a {
		return b
	}
	return a
}

// construirEstadoNivel calcula el estado de un nivel desde su base.
// Regla (matriz INTEC, sin fechas fijas): vence = base + dias.
//   - vencido:    hoy > vence
//   - por_vencer: vence <= hoy + margen
//   - al_dia:     el resto
//
// ultimo es el mantenimiento que reinicia el nivel (nil = nunca hubo);
// si no hay, la base es creado_en del dispositivo.
func construirEstadoNivel(nivel, dias int, ultimo *string, creadoEn string, hoy time.Time, margen int) *models.EstadoNivelMantenimiento {
	baseStr := ""
	var base time.Time
	if ultimo != nil {
		baseStr = *ultimo
	}
	if t, ok := parseFechaFlexible(baseStr); ok {
		base = t
	} else if t, ok := parseFechaFlexible(creadoEn); ok {
		base = t
		baseStr = t.Format("2006-01-02")
	} else {
		// creado_en ilegible (no debería pasar): no fabricar datos
		return nil
	}
	vence := base.AddDate(0, 0, dias)
	estado := "al_dia"
	switch {
	case hoy.After(vence):
		estado = "vencido"
	case !vence.After(hoy.AddDate(0, 0, margen)):
		estado = "por_vencer"
	}
	var ultPtr *string
	if ultimo != nil {
		u := *ultimo
		ultPtr = &u
	}
	return &models.EstadoNivelMantenimiento{
		Nivel:         nivel,
		Dias:          dias,
		Ultimo:        ultPtr,
		Base:          baseStr,
		Vence:         vence.Format("2006-01-02"),
		Estado:        estado,
		DiasRestantes: int(vence.Sub(hoy).Hours() / 24),
	}
}

// ultimosPorNivel devuelve el último mantenimiento revision y preventivo del
// dispositivo (MAX(fecha_hora)). Un correctivo no aparece: no reinicia nada.
func ultimosPorNivel(db *sql.DB, dispositivoID string) (ultimaRevision, ultimoPreventivo *string, err error) {
	rows, err := db.Query(`SELECT nivel, MAX(fecha_hora) FROM mantenimientos WHERE dispositivo_id = ? AND nivel IN ('revision','preventivo') GROUP BY nivel`, dispositivoID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var nivel, fecha string
		if err := rows.Scan(&nivel, &fecha); err != nil {
			return nil, nil, err
		}
		f := fecha
		switch nivel {
		case "revision":
			ultimaRevision = &f
		case "preventivo":
			ultimoPreventivo = &f
		}
	}
	return ultimaRevision, ultimoPreventivo, nil
}

// CalcularNivelesDispositivo calcula el estado N1/N2 de un dispositivo.
// Devuelve (nil, nil) si el tipo no tiene categoría (sin niveles, p. ej. cables,
// componentes, Servidor). Nunca escribe en la BD.
func CalcularNivelesDispositivo(db *sql.DB, dispID, tipo, creadoEn string, margen int) (*models.NivelesMantenimiento, error) {
	var catID, catNombre string
	var n1, n2 int
	err := db.QueryRow(`SELECT c.id, c.nombre, c.nivel1_dias, c.nivel2_dias FROM categoria_tipos ct JOIN categorias_mantenimiento c ON c.id = ct.categoria_id WHERE ct.tipo = ?`, tipo).
		Scan(&catID, &catNombre, &n1, &n2)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	ultimaRevision, ultimoPreventivo, err := ultimosPorNivel(db, dispID)
	if err != nil {
		return nil, err
	}
	hoy := hoyUTC()
	// N1 se reinicia con revisión O preventivo (un Nivel 2 cubre al Nivel 1);
	// N2 solo con preventivo. Nunca con correctivo.
	baseN1 := masReciente(ultimaRevision, ultimoPreventivo)
	return &models.NivelesMantenimiento{
		CategoriaID: &catID,
		Categoria:   &catNombre,
		Nivel1:      construirEstadoNivel(1, n1, baseN1, creadoEn, hoy, margen),
		Nivel2:      construirEstadoNivel(2, n2, ultimoPreventivo, creadoEn, hoy, margen),
	}, nil
}

// margenDesdeRequest lee ?margen= con saneo (default 7, 0..365).
func margenDesdeRequest(r *http.Request) int {
	margen := MargenPorVencerDefault
	if m := r.URL.Query().Get("margen"); m != "" {
		if v, err := strconv.Atoi(m); err == nil && v >= 0 && v <= 365 {
			margen = v
		}
	}
	return margen
}

// peorEstado ordena la gravedad: vencido > por_vencer > al_dia.
func peorEstado(estados ...string) string {
	for _, e := range []string{"vencido", "por_vencer", "al_dia"} {
		for _, s := range estados {
			if s == e {
				return e
			}
		}
	}
	return "al_dia"
}

// Pendientes: GET /api/mantenimiento/pendientes?sede=&nivel=&estado=&margen=
// Devuelve los dispositivos con categoría agrupados por sede y el estado
// calculado de sus niveles. Ignora dado_de_baja, extraviado y obsoleto.
//   - ?nivel=1|2 restringe el cálculo a ese nivel
//   - ?estado=al_dia|por_vencer|vencido filtra («todos» = sin filtro)
//   - por defecto devuelve «lo que toca»: algún nivel por_vencer o vencido
func (h *MantenimientoHandler) Pendientes(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	sede := q.Get("sede")
	estadoQ := q.Get("estado")
	if estadoQ != "" && estadoQ != "todos" && !estadosNivelValidos[estadoQ] {
		http.Error(w, "estado inválido: al_dia|por_vencer|vencido|todos", http.StatusBadRequest)
		return
	}
	nivel := 0
	if nv := q.Get("nivel"); nv != "" {
		if nv != "1" && nv != "2" {
			http.Error(w, "nivel inválido: 1|2", http.StatusBadRequest)
			return
		}
		nivel, _ = strconv.Atoi(nv)
	}
	margen := margenDesdeRequest(r)
	hoy := hoyUTC()

	// Categoría por tipo (una sola pasada)
	type catInfo struct {
		ID, Nombre string
		N1, N2     int
	}
	cats := map[string]catInfo{}
	rowsC, err := h.DB.Query(`SELECT ct.tipo, c.id, c.nombre, c.nivel1_dias, c.nivel2_dias FROM categoria_tipos ct JOIN categorias_mantenimiento c ON c.id = ct.categoria_id`)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	for rowsC.Next() {
		var tipo string
		var c catInfo
		if err := rowsC.Scan(&tipo, &c.ID, &c.Nombre, &c.N1, &c.N2); err != nil {
			rowsC.Close()
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		cats[tipo] = c
	}
	rowsC.Close()

	// Último revision/preventivo por dispositivo (una sola pasada)
	type ult struct{ revision, preventivo *string }
	ultimos := map[string]ult{}
	rowsM, err := h.DB.Query(`SELECT dispositivo_id, nivel, MAX(fecha_hora) FROM mantenimientos WHERE nivel IN ('revision','preventivo') GROUP BY dispositivo_id, nivel`)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	for rowsM.Next() {
		var dispID, nivel, fecha string
		if err := rowsM.Scan(&dispID, &nivel, &fecha); err != nil {
			rowsM.Close()
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		u := ultimos[dispID]
		f := fecha
		if nivel == "revision" {
			u.revision = &f
		} else {
			u.preventivo = &f
		}
		ultimos[dispID] = u
	}
	rowsM.Close()

	query := `SELECT id, codigo_activo, tipo, marca, modelo, estado, ubicacion, asignado_a, sede, creado_en FROM dispositivos WHERE estado NOT IN ('dado_de_baja','extraviado','obsoleto')`
	args := []interface{}{}
	if sede != "" {
		query += ` AND sede = ?`
		args = append(args, sede)
	}
	rows, err := h.DB.Query(query, args...)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	type entrada struct {
		item   map[string]interface{}
		niv1   *models.EstadoNivelMantenimiento
		niv2   *models.EstadoNivelMantenimiento
		peor   string
		vence1 string
	}
	porSede := map[string][]entrada{}
	total := 0
	for rows.Next() {
		var id, codigo, tipo, marca, modelo, estado, ubicacion, creadoEn string
		var asignadoA, sedeDev *string
		if err := rows.Scan(&id, &codigo, &tipo, &marca, &modelo, &estado, &ubicacion, &asignadoA, &sedeDev, &creadoEn); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		cat, ok := cats[tipo]
		if !ok {
			continue // tipo sin categoría: sin niveles, no es pendiente
		}
		u := ultimos[id]
		// N1: revisión o preventivo (un N2 cubre al N1); N2: preventivo
		baseN1 := masReciente(u.revision, u.preventivo)
		var niv1, niv2 *models.EstadoNivelMantenimiento
		if nivel == 0 || nivel == 1 {
			niv1 = construirEstadoNivel(1, cat.N1, baseN1, creadoEn, hoy, margen)
		}
		if nivel == 0 || nivel == 2 {
			niv2 = construirEstadoNivel(2, cat.N2, u.preventivo, creadoEn, hoy, margen)
		}
		estados := []string{}
		if niv1 != nil {
			estados = append(estados, niv1.Estado)
		}
		if niv2 != nil {
			estados = append(estados, niv2.Estado)
		}
		if len(estados) == 0 {
			continue
		}
		peor := peorEstado(estados...)
		if estadoQ == "" {
			if peor == "al_dia" {
				continue // default: solo lo que toca
			}
		} else if estadoQ != "todos" {
			if niv1 != nil && niv1.Estado == estadoQ {
				// coincide en algún nivel evaluado
			} else if niv2 != nil && niv2.Estado == estadoQ {
				// coincide
			} else {
				continue
			}
		}
		sedeKey := ""
		if sedeDev != nil {
			sedeKey = *sedeDev
		}
		item := map[string]interface{}{
			"id": id, "codigo_activo": codigo, "tipo": tipo, "marca": marca, "modelo": modelo,
			"estado": estado, "ubicacion": ubicacion, "asignado_a": asignadoA, "sede": sedeDev,
			"categoria_id": cat.ID, "categoria": cat.Nombre,
			"nivel1": niv1, "nivel2": niv2, "peor_estado": peor,
		}
		e := entrada{item: item, niv1: niv1, niv2: niv2, peor: peor}
		if niv1 != nil {
			e.vence1 = niv1.Vence
		} else if niv2 != nil {
			e.vence1 = niv2.Vence
		}
		porSede[sedeKey] = append(porSede[sedeKey], e)
		total++
	}

	sedesOrden := make([]string, 0, len(porSede))
	for s := range porSede {
		sedesOrden = append(sedesOrden, s)
	}
	sort.Slice(sedesOrden, func(i, j int) bool {
		if (sedesOrden[i] == "") != (sedesOrden[j] == "") {
			return sedesOrden[i] != "" // «sin sede» al final
		}
		return sedesOrden[i] < sedesOrden[j]
	})
	ordenEstado := map[string]int{"vencido": 0, "por_vencer": 1, "al_dia": 2}
	sedesList := make([]map[string]interface{}, 0, len(sedesOrden))
	for _, s := range sedesOrden {
		entradas := porSede[s]
		sort.SliceStable(entradas, func(i, j int) bool {
			if ordenEstado[entradas[i].peor] != ordenEstado[entradas[j].peor] {
				return ordenEstado[entradas[i].peor] < ordenEstado[entradas[j].peor]
			}
			return entradas[i].vence1 < entradas[j].vence1
		})
		items := make([]map[string]interface{}, len(entradas))
		for i, e := range entradas {
			items[i] = e.item
		}
		nombre := s
		if nombre == "" {
			nombre = "(sin sede)"
		}
		sedesList = append(sedesList, map[string]interface{}{"sede": nombre, "total": len(items), "dispositivos": items})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"hoy":    hoy.Format("2006-01-02"),
		"margen": margen,
		"nivel":  nivel,
		"total":  total,
		"sedes":  sedesList,
	})
}

// --- Categorías de mantenimiento ---

type CategoriaMantenimientoHandler struct {
	DB *sql.DB
}

// Listar: GET /api/categorias-mantenimiento (lector y técnico).
func (h *CategoriaMantenimientoHandler) Listar(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query(`SELECT id, nombre, nivel1_dias, nivel2_dias, orden FROM categorias_mantenimiento ORDER BY orden, nombre`)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	cats := []models.CategoriaMantenimiento{}
	for rows.Next() {
		var c models.CategoriaMantenimiento
		if err := rows.Scan(&c.ID, &c.Nombre, &c.Nivel1Dias, &c.Nivel2Dias, &c.Orden); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		cats = append(cats, c)
	}
	tiposPorCat := map[string][]string{}
	rowsT, err := h.DB.Query(`SELECT categoria_id, tipo FROM categoria_tipos ORDER BY tipo`)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rowsT.Close()
	for rowsT.Next() {
		var catID, tipo string
		if err := rowsT.Scan(&catID, &tipo); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		tiposPorCat[catID] = append(tiposPorCat[catID], tipo)
	}
	for i := range cats {
		cats[i].Tipos = tiposPorCat[cats[i].ID]
		if cats[i].Tipos == nil {
			cats[i].Tipos = []string{}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"categorias": cats})
}

// Actualizar: PUT /api/categorias-mantenimiento/{id} (técnico).
// Ajusta nombre, orden o los días de los niveles sin tocar código.
// Cada cambio queda en auditoría (entidad categoria).
func (h *CategoriaMantenimientoHandler) Actualizar(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req struct {
		Nombre     *string `json:"nombre"`
		Nivel1Dias *int    `json:"nivel1_dias"`
		Nivel2Dias *int    `json:"nivel2_dias"`
		Orden      *int    `json:"orden"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "JSON inválido: "+err.Error(), http.StatusBadRequest)
		return
	}
	var actual models.CategoriaMantenimiento
	err := h.DB.QueryRow(`SELECT id, nombre, nivel1_dias, nivel2_dias, orden FROM categorias_mantenimiento WHERE id = ?`, id).
		Scan(&actual.ID, &actual.Nombre, &actual.Nivel1Dias, &actual.Nivel2Dias, &actual.Orden)
	if err == sql.ErrNoRows {
		http.Error(w, "Categoría no encontrada", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	sets := []string{}
	args := []interface{}{}
	auditar := func(campo string, anterior interface{}, nuevo interface{}) {
		RegistrarAuditoria(h.DB, r, "categoria", id, "actualizar", campo, fmt.Sprint(anterior), fmt.Sprint(nuevo))
	}
	if req.Nombre != nil && strings.TrimSpace(*req.Nombre) != "" {
		n := strings.TrimSpace(*req.Nombre)
		if n != actual.Nombre {
			auditar("nombre", actual.Nombre, n)
			sets = append(sets, "nombre = ?")
			args = append(args, n)
		}
	}
	for _, par := range []struct {
		campo    string
		ptr      *int
		actual   int
		columna  string
	}{
		{"nivel1_dias", req.Nivel1Dias, actual.Nivel1Dias, "nivel1_dias"},
		{"nivel2_dias", req.Nivel2Dias, actual.Nivel2Dias, "nivel2_dias"},
		{"orden", req.Orden, actual.Orden, "orden"},
	} {
		if par.ptr != nil {
			if *par.ptr < 1 || *par.ptr > 3650 {
				http.Error(w, par.campo+" debe estar entre 1 y 3650 días", http.StatusBadRequest)
				return
			}
			if *par.ptr != par.actual {
				auditar(par.campo, par.actual, *par.ptr)
				sets = append(sets, par.columna+" = ?")
				args = append(args, *par.ptr)
			}
		}
	}
	if len(sets) > 0 {
		args = append(args, id)
		if _, err := h.DB.Exec(`UPDATE categorias_mantenimiento SET `+strings.Join(sets, ", ")+` WHERE id = ?`, args...); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	// Devolver la categoría actualizada
	h.Obtener(w, r)
}

// Obtener: GET interno (reutilizado por Actualizar) — devuelve una categoría con sus tipos.
func (h *CategoriaMantenimientoHandler) Obtener(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var c models.CategoriaMantenimiento
	err := h.DB.QueryRow(`SELECT id, nombre, nivel1_dias, nivel2_dias, orden FROM categorias_mantenimiento WHERE id = ?`, id).
		Scan(&c.ID, &c.Nombre, &c.Nivel1Dias, &c.Nivel2Dias, &c.Orden)
	if err == sql.ErrNoRows {
		http.Error(w, "Categoría no encontrada", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	c.Tipos = []string{}
	rows, err := h.DB.Query(`SELECT tipo FROM categoria_tipos WHERE categoria_id = ? ORDER BY tipo`, id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err == nil {
			c.Tipos = append(c.Tipos, t)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(c)
}

// AsignarTipo: PUT /api/categorias-mantenimiento/tipos/{tipo} (técnico).
// Body {categoria_id}: mueve el tipo a otra categoría (un tipo vive en una sola).
// categoria_id vacía o null quita el mapeo (el tipo deja de tener niveles).
func (h *CategoriaMantenimientoHandler) AsignarTipo(w http.ResponseWriter, r *http.Request) {
	tipo := chi.URLParam(r, "tipo")
	if tipo == "" || !models.EsTipoValido(tipo) {
		http.Error(w, "Tipo inválido", http.StatusBadRequest)
		return
	}
	var req struct {
		CategoriaID *string `json:"categoria_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "JSON inválido: "+err.Error(), http.StatusBadRequest)
		return
	}
	var actual *string
	h.DB.QueryRow(`SELECT categoria_id FROM categoria_tipos WHERE tipo = ?`, tipo).Scan(&actual)

	if req.CategoriaID == nil || strings.TrimSpace(*req.CategoriaID) == "" {
		// quitar mapeo
		if actual != nil {
			if _, err := h.DB.Exec(`DELETE FROM categoria_tipos WHERE tipo = ?`, tipo); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			RegistrarAuditoria(h.DB, r, "categoria", *actual, "actualizar", "tipo:"+tipo, *actual, "")
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"tipo": tipo, "categoria_id": nil, "message": "Tipo sin categoría"})
		return
	}
	catID := strings.TrimSpace(*req.CategoriaID)
	var existe string
	if err := h.DB.QueryRow(`SELECT id FROM categorias_mantenimiento WHERE id = ?`, catID).Scan(&existe); err == sql.ErrNoRows {
		http.Error(w, "Categoría no encontrada", http.StatusNotFound)
		return
	} else if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if actual == nil {
		if _, err := h.DB.Exec(`INSERT INTO categoria_tipos (tipo, categoria_id) VALUES (?, ?)`, tipo, catID); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	} else if *actual != catID {
		if _, err := h.DB.Exec(`UPDATE categoria_tipos SET categoria_id = ? WHERE tipo = ?`, catID, tipo); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	if actual == nil || *actual != catID {
		anterior := ""
		if actual != nil {
			anterior = *actual
		}
		RegistrarAuditoria(h.DB, r, "categoria", catID, "actualizar", "tipo:"+tipo, anterior, catID)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"tipo": tipo, "categoria_id": catID})
}
