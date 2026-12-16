package handlers

import (
	"bytes"
	"database/sql"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	_ "github.com/mattn/go-sqlite3"
)

func setupMantFix(t *testing.T) (chi.Router, *sql.DB, string) {
	t.Helper()
	root := t.TempDir()
	old, _ := os.Getwd()
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(old) })
	db, err := sql.Open("sqlite3", filepath.Join(root, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.Exec(`CREATE TABLE mantenimientos(id TEXT PRIMARY KEY, dispositivo_id TEXT, realizado_por TEXT, descripcion TEXT, nivel TEXT, novedades TEXT, costo REAL, fecha_hora TEXT, url_pdf TEXT, creado_en TEXT)`)
	h := &MantenimientoHandler{DB: db}
	r := chi.NewRouter()
	r.Post("/m", h.Crear)
	r.Delete("/m/{id}", h.Eliminar)
	return r, db, root
}

func postJSON(r chi.Router, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "/m", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func postPDF(r chi.Router, content string) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.WriteField("dispositivo_id", "d1")
	mw.WriteField("realizado_por", "x")
	mw.WriteField("descripcion", "y")
	fw, _ := mw.CreateFormFile("pdf", "../../evil.html")
	fw.Write([]byte(content))
	mw.Close()
	req := httptest.NewRequest("POST", "/m", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestMantFixURLPdf(t *testing.T) {
	r, _, _ := setupMantFix(t)
	base := `{"dispositivo_id":"d1","realizado_por":"x","descripcion":"y","url_pdf":"%s"}`
	for _, u := range []string{"/uploads/../../data/inventario.db", "/uploads/pdf/../x", "javascript:alert(1)", "/uploads/pdf/a/b.pdf", "https://"} {
		if w := postJSON(r, strings.Replace(base, "%s", u, 1)); w.Code != http.StatusBadRequest {
			t.Errorf("url_pdf %q: esperado 400, got %d", u, w.Code)
		}
	}
	if w := postJSON(r, strings.Replace(base, "%s", "https://example.com/a.pdf", 1)); w.Code != http.StatusCreated {
		t.Errorf("https: esperado 201, got %d %s", w.Code, w.Body.String())
	}
}

func TestMantFixUpload(t *testing.T) {
	r, _, root := setupMantFix(t)
	if w := postPDF(r, "<html><script>alert(1)</script></html>"); w.Code != http.StatusBadRequest {
		t.Fatalf("HTML: esperado 400, got %d", w.Code)
	}
	w := postPDF(r, "%PDF-1.4\n1 0 obj\n")
	if w.Code != http.StatusCreated {
		t.Fatalf("PDF: esperado 201, got %d %s", w.Code, w.Body.String())
	}
	files, _ := filepath.Glob(filepath.Join(root, "uploads", "pdf", "*"))
	if len(files) != 1 || !strings.HasSuffix(files[0], ".pdf") || strings.Contains(files[0], "evil") {
		t.Fatalf("archivos inesperados: %v", files)
	}
}

func TestMantFixDeleteNoEscapa(t *testing.T) {
	r, db, root := setupMantFix(t)
	victim := filepath.Join(root, "inventario.db.victim")
	os.WriteFile(victim, []byte("x"), 0600)
	os.MkdirAll(filepath.Join(root, "uploads", "pdf"), 0755)
	for i, u := range []string{"/uploads/../inventario.db.victim", "/uploads/pdf/../../inventario.db.victim", "inventario.db.victim"} {
		id := string(rune('a' + i))
		db.Exec(`INSERT INTO mantenimientos(id,dispositivo_id,realizado_por,descripcion,costo,fecha_hora,url_pdf,creado_en) VALUES(?,?,?,?,?,?,?,?)`, id, "d1", "x", "y", 0, "", u, "")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("DELETE", "/m/"+id, nil))
		if _, err := os.Stat(victim); err != nil {
			t.Fatalf("archivo fuera de uploads/pdf borrado con %q", u)
		}
	}
	// un archivo legítimo sí se borra
	p := filepath.Join(root, "uploads", "pdf", "ok.pdf")
	os.WriteFile(p, []byte("%PDF-"), 0600)
	db.Exec(`INSERT INTO mantenimientos(id,dispositivo_id,realizado_por,descripcion,costo,fecha_hora,url_pdf,creado_en) VALUES('z','d1','x','y',0,'','/uploads/pdf/ok.pdf','')`)
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("DELETE", "/m/z", nil))
	if _, err := os.Stat(p); err == nil {
		t.Error("el PDF local legítimo debía borrarse")
	}
}
