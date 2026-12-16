package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	_ "github.com/mattn/go-sqlite3"
	dbpkg "inventario-backend/internal/db"
)

func newNivelesRouter(db *sql.DB) chi.Router {
	r := chi.NewRouter()
	dh := &DispositivoHandler{DB: db}
	ah := &AuthHandler{DB: db}
	mh := &MantenimientoHandler{DB: db}
	ch := &CategoriaMantenimientoHandler{DB: db}
	aud := &AuditoriaHandler{DB: db}
	r.Post("/api/auth/register", ah.Register)
	r.Post("/api/auth/login", ah.Login)
	r.Group(func(r chi.Router) {
		r.Use(ah.Middleware)
		r.Get("/api/auditoria", aud.Listar)
		r.Get("/api/dispositivos/{id}", dh.Obtener)
		r.Get("/api/mantenimientos", mh.Listar)
		r.Get("/api/mantenimientos/{id}", mh.Obtener)
		r.Get("/api/mantenimiento/pendientes", mh.Pendientes)
		r.Get("/api/categorias-mantenimiento", ch.Listar)
		r.Group(func(r chi.Router) {
			r.Use(RequireRole("tecnico"))
			r.Post("/api/dispositivos", dh.Crear)
			r.Post("/api/mantenimientos", mh.Crear)
			r.Put("/api/mantenimientos/{id}", mh.Actualizar)
			r.Put("/api/categorias-mantenimiento/{id}", ch.Actualizar)
			r.Put("/api/categorias-mantenimiento/tipos/{tipo}", ch.AsignarTipo)
		})
	})
	return r
}

// crearDispNiveles da de alta un dispositivo y devuelve su id.
func crearDispNiveles(t *testing.T, r chi.Router, tok, tipo, sede string) string {
	t.Helper()
	body := map[string]interface{}{"codigo_activo": "NIV-" + tipo + "-" + sede + "-" + fmt.Sprint(time.Now().UnixNano()), "numero_serie": "SN", "tipo": tipo, "marca": "M", "modelo": "X"}
	if sede != "" {
		body["sede"] = sede
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, authReq("POST", "/api/dispositivos", tok, body))
	if w.Code != 201 {
		t.Fatalf("crear dispositivo %d %s", w.Code, w.Body.String())
	}
	var res map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &res)
	return res["id"].(string)
}

// nivelesDeDisp consulta la ficha y devuelve el bloque niveles.
func nivelesDeDisp(t *testing.T, r chi.Router, tok, did string) map[string]interface{} {
	t.Helper()
	w := httptest.NewRecorder()
	r.ServeHTTP(w, authReq("GET", "/api/dispositivos/"+did, tok, nil))
	if w.Code != 200 {
		t.Fatalf("GET dispositivo %d %s", w.Code, w.Body.String())
	}
	var disp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &disp)
	niv, _ := disp["niveles"].(map[string]interface{})
	return niv
}

func nivelDe(t *testing.T, niveles map[string]interface{}, clave string) map[string]interface{} {
	t.Helper()
	n, ok := niveles[clave].(map[string]interface{})
	if !ok {
		t.Fatalf("niveles.%s ausente: %v", clave, niveles)
	}
	return n
}

// TestCategoriasSembradasIdempotentes: InitDB dos veces → 10 categorías sin
// duplicar y con el mapeo tipo→categoría correcto (matriz + decisiones).
func TestCategoriasSembradasIdempotentes(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	// segunda pasada de InitDB no debe duplicar ni sobreescribir
	if err := dbpkg.InitDB(db); err != nil {
		t.Fatal(err)
	}
	r := newNivelesRouter(db)
	registerUser(t, r, "admin", "Admin123!", "tecnico", "")
	tok := loginUser(t, r, "admin", "Admin123!")

	var n int
	db.QueryRow(`SELECT count(*) FROM categorias_mantenimiento`).Scan(&n)
	if n != 10 {
		t.Fatalf("categorías sembradas expected 10 got %d", n)
	}
	db.QueryRow(`SELECT count(*) FROM categoria_tipos`).Scan(&n)
	if n < 25 {
		t.Fatalf("mapeos tipo→categoría inesperado: %d", n)
	}

	w := httptest.NewRecorder()
	r.ServeHTTP(w, authReq("GET", "/api/categorias-mantenimiento", tok, nil))
	if w.Code != 200 {
		t.Fatalf("GET categorías %d %s", w.Code, w.Body.String())
	}
	var res map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &res)
	cats := res["categorias"].([]interface{})
	if len(cats) != 10 {
		t.Fatalf("API devuelve %d categorías, esperaba 10", len(cats))
	}
	porID := map[string]map[string]interface{}{}
	for _, c := range cats {
		cm := c.(map[string]interface{})
		porID[cm["id"].(string)] = cm
	}
	// matriz: Escritorio 30/90, Red 90/365, Protección eléctrica 60/180
	if int(porID["cat-escritorio"]["nivel1_dias"].(float64)) != 30 || int(porID["cat-escritorio"]["nivel2_dias"].(float64)) != 90 {
		t.Fatalf("escritorio días mal: %v", porID["cat-escritorio"])
	}
	if int(porID["cat-red"]["nivel1_dias"].(float64)) != 90 || int(porID["cat-red"]["nivel2_dias"].(float64)) != 365 {
		t.Fatalf("red días mal: %v", porID["cat-red"])
	}
	if int(porID["cat-proteccion-electrica"]["nivel1_dias"].(float64)) != 60 || int(porID["cat-proteccion-electrica"]["nivel2_dias"].(float64)) != 180 {
		t.Fatalf("protección eléctrica días mal: %v", porID["cat-proteccion-electrica"])
	}
	// decisiones del plan 07: Cargador → Periféricos; Radio Comunicador → Radiocomunicación 60/180
	tiposPerif := porID["cat-perifericos"]["tipos"].([]interface{})
	encontrado := false
	for _, tp := range tiposPerif {
		if tp == "Cargador" || tp == "Control Remoto" {
			encontrado = true
		}
	}
	if !encontrado {
		t.Fatalf("Cargador/Control Remoto no está en periféricos: %v", tiposPerif)
	}
	radio := porID["cat-radiocomunicacion"]
	if int(radio["nivel1_dias"].(float64)) != 60 || int(radio["nivel2_dias"].(float64)) != 180 {
		t.Fatalf("radiocomunicación días mal: %v", radio)
	}
	tiposRadio := radio["tipos"].([]interface{})
	if len(tiposRadio) != 1 || tiposRadio[0] != "Radio Comunicador" {
		t.Fatalf("radiocomunicación tipos mal: %v", tiposRadio)
	}
}

// TestMantenimientoNivelValidoEInvalido: nivel válido se guarda, inválido → 400,
// filas viejas leen nivel NULL sin error.
func TestMantenimientoNivelValidoEInvalido(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	r := newNivelesRouter(db)
	registerUser(t, r, "admin", "Admin123!", "tecnico", "")
	tok := loginUser(t, r, "admin", "Admin123!")
	did := crearDispNiveles(t, r, tok, "Desktop", "S1")

	// válido
	w := httptest.NewRecorder()
	r.ServeHTTP(w, authReq("POST", "/api/mantenimientos", tok, map[string]interface{}{
		"dispositivo_id": did, "realizado_por": "tec", "descripcion": "revisión general", "nivel": "revision", "novedades": "todo ok",
	}))
	if w.Code != 201 {
		t.Fatalf("crear con nivel %d %s", w.Code, w.Body.String())
	}
	// visible en listar y obtener
	w = httptest.NewRecorder()
	r.ServeHTTP(w, authReq("GET", "/api/mantenimientos?dispositivo_id="+did+"&nivel=revision", tok, nil))
	var list map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &list)
	ms := list["mantenimientos"].([]interface{})
	if len(ms) != 1 {
		t.Fatalf("filtro por nivel esperaba 1, got %d", len(ms))
	}
	m1 := ms[0].(map[string]interface{})
	if m1["nivel"] != "revision" || m1["novedades"] != "todo ok" {
		t.Fatalf("nivel/novedades no devueltos: %v", m1)
	}
	var mid string
	db.QueryRow(`SELECT id FROM mantenimientos WHERE dispositivo_id = ?`, did).Scan(&mid)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, authReq("GET", "/api/mantenimientos/"+mid, tok, nil))
	if w.Code != 200 {
		t.Fatalf("obtener %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), `"nivel":"revision"`) {
		t.Fatalf("obtener sin nivel: %s", w.Body.String())
	}

	// inválido → 400
	w = httptest.NewRecorder()
	r.ServeHTTP(w, authReq("POST", "/api/mantenimientos", tok, map[string]interface{}{
		"dispositivo_id": did, "realizado_por": "tec", "descripcion": "x", "nivel": "urgente",
	}))
	if w.Code != 400 {
		t.Fatalf("nivel inválido esperaba 400 got %d", w.Code)
	}

	// fila vieja (sin nivel) lee NULL sin error
	_, err := db.Exec(`INSERT INTO mantenimientos (id, dispositivo_id, realizado_por, descripcion, costo, fecha_hora, creado_en) VALUES ('mant-viejo', ?, 'tec', 'histórico', 0, '2026-01-01 10:00:00', '2026-01-01T10:00:00Z')`, did)
	if err != nil {
		t.Fatal(err)
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, authReq("GET", "/api/mantenimientos/mant-viejo", tok, nil))
	if w.Code != 200 {
		t.Fatalf("fila vieja %d %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"nivel":null`) {
		t.Fatalf("fila vieja debería tener nivel null: %s", w.Body.String())
	}
}

// TestNivel2ReiniciaN1YN2: un preventivo reinicia ambos niveles; una revisión
// solo el N1; un correctivo no reinicia nada.
func TestNivel2ReiniciaN1YN2(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	r := newNivelesRouter(db)
	registerUser(t, r, "admin", "Admin123!", "tecnico", "")
	tok := loginUser(t, r, "admin", "Admin123!")
	did := crearDispNiveles(t, r, tok, "Desktop", "S1") // Escritorio: 30/90

	registrar := func(nivel, fecha string) {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, authReq("POST", "/api/mantenimientos", tok, map[string]interface{}{
			"dispositivo_id": did, "realizado_por": "tec", "descripcion": "trabajo " + nivel, "nivel": nivel, "fecha_hora": fecha,
		}))
		if w.Code != 201 {
			t.Fatalf("registrar %s %d %s", nivel, w.Code, w.Body.String())
		}
	}
	fh := func(dias int) string { return time.Now().AddDate(0, 0, dias).Format("2006-01-02 15:04:05") }
	fecha := func(dias int) string { return time.Now().AddDate(0, 0, dias).Format("2006-01-02") }

	// 1) preventivo hace 40 días: N1 vence -10d (vencido), N2 vence +50d (al día)
	registrar("preventivo", fh(-40))
	niveles := nivelesDeDisp(t, r, tok, did)
	n1 := nivelDe(t, niveles, "nivel1")
	n2 := nivelDe(t, niveles, "nivel2")
	if n1["estado"] != "vencido" || n1["vence"] != fecha(-10) {
		t.Fatalf("tras preventivo -40: N1 %v", n1)
	}
	if n2["estado"] != "al_dia" || n2["vence"] != fecha(50) {
		t.Fatalf("tras preventivo -40: N2 %v", n2)
	}

	// 2) revisión hace 5 días: N1 se reinicia (vence +25d); N2 sigue del preventivo
	registrar("revision", fh(-5))
	niveles = nivelesDeDisp(t, r, tok, did)
	n1 = nivelDe(t, niveles, "nivel1")
	n2 = nivelDe(t, niveles, "nivel2")
	if n1["estado"] != "al_dia" || n1["vence"] != fecha(25) {
		t.Fatalf("tras revisión -5: N1 %v", n1)
	}
	if n2["vence"] != fecha(50) {
		t.Fatalf("la revisión no debe mover el N2: %v", n2)
	}

	// 3) correctivo hoy: no reinicia nada
	registrar("correctivo", fh(0))
	niveles = nivelesDeDisp(t, r, tok, did)
	n1 = nivelDe(t, niveles, "nivel1")
	n2 = nivelDe(t, niveles, "nivel2")
	if n1["vence"] != fecha(25) {
		t.Fatalf("correctivo movió el N1: %v", n1)
	}
	if n2["vence"] != fecha(50) {
		t.Fatalf("correctivo movió el N2: %v", n2)
	}

	// 4) otro preventivo hace 2 días: reinicia N1 y N2
	registrar("preventivo", fh(-2))
	niveles = nivelesDeDisp(t, r, tok, did)
	n1 = nivelDe(t, niveles, "nivel1")
	n2 = nivelDe(t, niveles, "nivel2")
	if n1["vence"] != fecha(28) {
		t.Fatalf("tras preventivo -2: N1 %v", n1)
	}
	if n2["vence"] != fecha(88) {
		t.Fatalf("tras preventivo -2: N2 %v", n2)
	}
}

// TestEquipoSinMantenimientosVenceDesdeCreadoEn: sin historial, la base es creado_en.
func TestEquipoSinMantenimientosVenceDesdeCreadoEn(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	r := newNivelesRouter(db)
	registerUser(t, r, "admin", "Admin123!", "tecnico", "")
	tok := loginUser(t, r, "admin", "Admin123!")
	did := crearDispNiveles(t, r, tok, "Impresora", "S1") // Impresoras: 30/90

	creadoViejo := time.Now().AddDate(0, 0, -100).Format("2006-01-02 15:04:05")
	if _, err := db.Exec(`UPDATE dispositivos SET creado_en = ? WHERE id = ?`, creadoViejo, did); err != nil {
		t.Fatal(err)
	}
	niveles := nivelesDeDisp(t, r, tok, did)
	n1 := nivelDe(t, niveles, "nivel1")
	n2 := nivelDe(t, niveles, "nivel2")
	if n1["base"] != creadoViejo[:10] || n1["vence"] != time.Now().AddDate(0, 0, -70).Format("2006-01-02") || n1["estado"] != "vencido" {
		t.Fatalf("N1 desde creado_en: %v", n1)
	}
	if n2["vence"] != time.Now().AddDate(0, 0, -10).Format("2006-01-02") || n2["estado"] != "vencido" {
		t.Fatalf("N2 desde creado_en: %v", n2)
	}
	if n1["ultimo"] != nil {
		t.Fatalf("sin mantenimientos ultimo debe ser null: %v", n1["ultimo"])
	}
}

// TestPendientesFiltraSedeEstadoYExcluye: agrupa por sede, filtra por estado,
// excluye dados de baja y tipos sin categoría.
func TestPendientesFiltraSedeEstadoYExcluye(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	r := newNivelesRouter(db)
	registerUser(t, r, "admin", "Admin123!", "tecnico", "")
	tok := loginUser(t, r, "admin", "Admin123!")

	devA := crearDispNiveles(t, r, tok, "Desktop", "S1")   // vencido (creado_en -100d)
	devB := crearDispNiveles(t, r, tok, "Desktop", "S1")   // al día (recién creado)
	devC := crearDispNiveles(t, r, tok, "Desktop", "S2")   // baja: no debe aparecer
	devD := crearDispNiveles(t, r, tok, "Cable USB", "S1") // sin categoría: no aparece
	_ = devD
	creadoViejo := time.Now().AddDate(0, 0, -100).Format("2006-01-02 15:04:05")
	db.Exec(`UPDATE dispositivos SET creado_en = ? WHERE id IN (?, ?)`, creadoViejo, devA, devC)
	db.Exec(`UPDATE dispositivos SET estado = 'dado_de_baja' WHERE id = ?`, devC)

	pendientes := func(query string) []map[string]interface{} {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, authReq("GET", "/api/mantenimiento/pendientes"+query, tok, nil))
		if w.Code != 200 {
			t.Fatalf("pendientes %s → %d %s", query, w.Code, w.Body.String())
		}
		var res map[string]interface{}
		json.Unmarshal(w.Body.Bytes(), &res)
		out := []map[string]interface{}{}
		for _, s := range res["sedes"].([]interface{}) {
			sm := s.(map[string]interface{})
			for _, d := range sm["dispositivos"].([]interface{}) {
				dm := d.(map[string]interface{})
				dm["_sede"] = sm["sede"]
				out = append(out, dm)
			}
		}
		return out
	}

	// default: lo que toca → solo devA (vencido); devB al día y devC baja quedan fuera
	items := pendientes("")
	if len(items) != 1 || items[0]["id"] != devA {
		t.Fatalf("default esperaba solo devA, got %d", len(items))
	}
	if items[0]["_sede"] != "S1" || items[0]["peor_estado"] != "vencido" {
		t.Fatalf("devA mal agrupado: %v", items[0])
	}

	// filtro sede: S2 vacío porque devC está dado de baja
	items = pendientes("?sede=S2")
	if len(items) != 0 {
		t.Fatalf("S2 debería estar vacío (devC es baja), got %d", len(items))
	}

	// estado al_dia → devB
	items = pendientes("?estado=al_dia")
	if len(items) != 1 || items[0]["id"] != devB {
		t.Fatalf("estado=al_dia esperaba devB, got %d", len(items))
	}

	// todos → devA y devB
	items = pendientes("?estado=todos")
	if len(items) != 2 {
		t.Fatalf("estado=todos esperaba 2, got %d", len(items))
	}

	// nivel 1 vencido en S1 → devA
	items = pendientes("?nivel=1&estado=vencido&sede=S1")
	if len(items) != 1 || items[0]["id"] != devA {
		t.Fatalf("nivel=1 vencido S1 esperaba devA, got %d", len(items))
	}
}

// TestCategoriasRoles: lector lee categorías (200) pero no puede ajustar días (403).
func TestCategoriasRoles(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	r := newNivelesRouter(db)
	registerUser(t, r, "admin", "Admin123!", "tecnico", "")
	tokAdmin := loginUser(t, r, "admin", "Admin123!")
	registerUser(t, r, "lector1", "Lector123!", "lector", tokAdmin)
	tokLector := loginUser(t, r, "lector1", "Lector123!")

	w := httptest.NewRecorder()
	r.ServeHTTP(w, authReq("GET", "/api/categorias-mantenimiento", tokLector, nil))
	if w.Code != 200 {
		t.Fatalf("lector GET categorías 200 got %d", w.Code)
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, authReq("PUT", "/api/categorias-mantenimiento/cat-escritorio", tokLector, map[string]interface{}{"nivel1_dias": 15}))
	if w.Code != 403 {
		t.Fatalf("lector PUT categorías 403 got %d", w.Code)
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, authReq("PUT", "/api/categorias-mantenimiento/tipos/Mouse", tokLector, map[string]interface{}{"categoria_id": "cat-red"}))
	if w.Code != 403 {
		t.Fatalf("lector PUT tipos 403 got %d", w.Code)
	}
}

// TestActualizarCategoriaYRecategorizarTipo: técnico ajusta días (auditado) y
// mueve un tipo de categoría sin tocar código.
func TestActualizarCategoriaYRecategorizarTipo(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	r := newNivelesRouter(db)
	registerUser(t, r, "admin", "Admin123!", "tecnico", "")
	tok := loginUser(t, r, "admin", "Admin123!")

	// días fuera de rango → 400
	w := httptest.NewRecorder()
	r.ServeHTTP(w, authReq("PUT", "/api/categorias-mantenimiento/cat-escritorio", tok, map[string]interface{}{"nivel1_dias": 0}))
	if w.Code != 400 {
		t.Fatalf("nivel1_dias 0 esperaba 400 got %d", w.Code)
	}
	// inexistente → 404
	w = httptest.NewRecorder()
	r.ServeHTTP(w, authReq("PUT", "/api/categorias-mantenimiento/no-existe", tok, map[string]interface{}{"nivel1_dias": 45}))
	if w.Code != 404 {
		t.Fatalf("categoría inexistente 404 got %d", w.Code)
	}

	// ajuste válido: 30 → 45, devuelto y auditado
	w = httptest.NewRecorder()
	r.ServeHTTP(w, authReq("PUT", "/api/categorias-mantenimiento/cat-escritorio", tok, map[string]interface{}{"nivel1_dias": 45}))
	if w.Code != 200 {
		t.Fatalf("PUT categorías %d %s", w.Code, w.Body.String())
	}
	var cat map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &cat)
	if int(cat["nivel1_dias"].(float64)) != 45 {
		t.Fatalf("nivel1_dias no actualizado: %v", cat)
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, authReq("GET", "/api/auditoria?entidad=categoria&entidad_id=cat-escritorio&campo=nivel1_dias", tok, nil))
	var aud map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &aud)
	if int(aud["total"].(float64)) == 0 {
		t.Fatalf("auditoria del cambio de días no registrada")
	}

	// recategorizar un tipo (Camara → Móviles y cámaras), auditado
	w = httptest.NewRecorder()
	r.ServeHTTP(w, authReq("PUT", "/api/categorias-mantenimiento/tipos/Camara", tok, map[string]interface{}{"categoria_id": "cat-moviles"}))
	if w.Code != 200 {
		t.Fatalf("PUT tipo %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, authReq("GET", "/api/categorias-mantenimiento", tok, nil))
	var res map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &res)
	for _, c := range res["categorias"].([]interface{}) {
		cm := c.(map[string]interface{})
		if cm["id"] == "cat-moviles" {
			for _, tp := range cm["tipos"].([]interface{}) {
				if tp == "Camara" {
					return // ok
				}
			}
			t.Fatalf("Camara no quedó en cat-moviles: %v", cm["tipos"])
		}
	}
	t.Fatalf("cat-moviles no encontrada")
}
