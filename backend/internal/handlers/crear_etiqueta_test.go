package handlers

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"
)

// Alta con etiqueta: la etiqueta se valida antes del INSERT (sin huérfanos) y se acepta por ET-XXXX.
func TestCrearDispositivo_EtiquetaPorCodigoYSinHuerfanos(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	r := newRouter(db)

	var etiID, codigo string
	body, _ := json.Marshal(map[string]interface{}{"cantidad": 1, "version": 7})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("POST", "/api/etiquetas/generar", bytes.NewReader(body)))
	if w.Code != 201 {
		t.Fatalf("generar etiqueta: %d %s", w.Code, w.Body.String())
	}
	if err := db.QueryRow(`SELECT id, codigo_barras FROM etiquetas LIMIT 1`).Scan(&etiID, &codigo); err != nil {
		t.Fatal(err)
	}

	base := func(cod string) map[string]interface{} {
		return map[string]interface{}{"codigo_activo": cod, "numero_serie": "", "tipo": "Camara", "marca": "Logitech", "modelo": "C920", "etiqueta_id": codigo}
	}
	id := createDispositivo(t, r, base("CAM-001"))
	var asignada string
	db.QueryRow(`SELECT COALESCE(dispositivo_id,'') FROM etiquetas WHERE id = ?`, etiID).Scan(&asignada)
	if asignada != id {
		t.Fatalf("la etiqueta %s (enviada como %s) no quedó asociada: %q", etiID, codigo, asignada)
	}

	// Segunda alta con la misma etiqueta: 409 y NO debe quedar CAM-002 creado
	b2, _ := json.Marshal(base("CAM-002"))
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("POST", "/api/dispositivos", bytes.NewReader(b2)))
	if w.Code != 409 {
		t.Fatalf("esperaba 409, hay %d %s", w.Code, w.Body.String())
	}
	var n int
	db.QueryRow(`SELECT COUNT(*) FROM dispositivos WHERE codigo_activo = 'CAM-002'`).Scan(&n)
	if n != 0 {
		t.Fatalf("quedó un dispositivo huérfano CAM-002 tras rechazar la etiqueta")
	}
}
