package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"inventario-backend/internal/models"
)

type MantenimientoHandler struct {
	DB *sql.DB
}

// urlPdfValida acepta solo vacío, URL http(s) con host, o /uploads/pdf/<nombre> sin traversal.
func urlPdfValida(v string) bool {
	if v == "" {
		return true
	}
	if strings.HasPrefix(v, "/uploads/pdf/") {
		name := strings.TrimPrefix(v, "/uploads/pdf/")
		return name != "" && name == filepath.Base(name) && name != "." && name != ".." &&
			!strings.Contains(name, "..") && !strings.ContainsAny(name, `/\`)
	}
	u, err := url.Parse(v)
	if err != nil || u.Host == "" {
		return false
	}
	return u.Scheme == "http" || u.Scheme == "https"
}

// safeUploadPath devuelve la ruta física solo para valores "/uploads/pdf/<nombre>";
// siempre dentro de uploads/pdf.
func safeUploadPath(urlPdf string) (string, bool) {
	if !strings.HasPrefix(urlPdf, "/uploads/pdf/") {
		return "", false
	}
	base := filepath.Base(strings.TrimPrefix(urlPdf, "/uploads/pdf/"))
	if base == "." || base == ".." || base == string(filepath.Separator) || base == "" {
		return "", false
	}
	return filepath.Join("uploads", "pdf", base), true
}

// removerPDFLocal borra el archivo local asociado a url_pdf (si es válido).
func removerPDFLocal(urlPdf string) {
	if p, ok := safeUploadPath(urlPdf); ok {
		os.Remove(p)
	}
}

// guardarPDF valida que el archivo sea un PDF y lo guarda como <uuid>.pdf.
// Devuelve la URL pública, el código HTTP de error (0 si ok) y el mensaje.
func guardarPDF(file multipart.File) (string, int, string) {
	head := make([]byte, 5)
	n, _ := io.ReadFull(file, head)
	if n < 5 || string(head) != "%PDF-" {
		return "", http.StatusBadRequest, "El archivo debe ser un PDF válido"
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", http.StatusInternalServerError, "Error al leer el archivo"
	}
	if err := os.MkdirAll("./uploads/pdf", 0755); err != nil {
		return "", http.StatusInternalServerError, "Error al guardar el archivo"
	}
	filename := uuid.New().String() + ".pdf"
	dest := filepath.Join("./uploads/pdf", filename)
	dst, err := os.Create(dest)
	if err != nil {
		return "", http.StatusInternalServerError, "Error al guardar el archivo"
	}
	if _, err := io.Copy(dst, file); err != nil {
		dst.Close()
		os.Remove(dest)
		return "", http.StatusInternalServerError, "Error al guardar el archivo"
	}
	if err := dst.Close(); err != nil {
		os.Remove(dest)
		return "", http.StatusInternalServerError, "Error al guardar el archivo"
	}
	return "/uploads/pdf/" + filename, 0, ""
}

func (h *MantenimientoHandler) Listar(w http.ResponseWriter, r *http.Request) {
	dispositivoID := r.URL.Query().Get("dispositivo_id")
	nivel := r.URL.Query().Get("nivel")
	if nivel != "" && !models.EsNivelMantenimientoValido(nivel) {
		http.Error(w, "nivel inválido: revision|preventivo|correctivo", http.StatusBadRequest)
		return
	}
	query := `SELECT id, dispositivo_id, realizado_por, descripcion, nivel, novedades, costo, fecha_hora, url_pdf, creado_en FROM mantenimientos`
	args := []interface{}{}
	conds := []string{}
	if dispositivoID != "" {
		conds = append(conds, "dispositivo_id = ?")
		args = append(args, dispositivoID)
	}
	if nivel != "" {
		conds = append(conds, "nivel = ?")
		args = append(args, nivel)
	}
	if len(conds) > 0 {
		query += ` WHERE ` + strings.Join(conds, " AND ")
	}
	query += ` ORDER BY fecha_hora DESC`

	rows, err := h.DB.Query(query, args...)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var list []map[string]interface{}
	for rows.Next() {
		var id, dispID, realizadoPor, descripcion, fechaHora, creadoEn string
		var costo float64
		var urlPdf, nivelDev, novedades *string
		rows.Scan(&id, &dispID, &realizadoPor, &descripcion, &nivelDev, &novedades, &costo, &fechaHora, &urlPdf, &creadoEn)
		list = append(list, map[string]interface{}{
			"id": id, "dispositivo_id": dispID, "realizado_por": realizadoPor,
			"descripcion": descripcion, "nivel": nivelDev, "novedades": novedades,
			"costo": costo, "fecha_hora": fechaHora, "url_pdf": urlPdf, "creado_en": creadoEn,
		})
	}
	if list == nil {
		list = []map[string]interface{}{}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"mantenimientos": list})
}

func (h *MantenimientoHandler) Crear(w http.ResponseWriter, r *http.Request) {
	// Soporta JSON y multipart/form-data (con PDF)
	contentType := r.Header.Get("Content-Type")

	var dispositivoID, realizadoPor, descripcion, fechaHora string
	var nivel, novedades string
	var costo float64
	var urlPdf *string

	if len(contentType) >= 19 && contentType[:19] == "multipart/form-data" {
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			http.Error(w, "Error al parsear form: "+err.Error(), http.StatusBadRequest)
			return
		}
		dispositivoID = r.FormValue("dispositivo_id")
		realizadoPor = r.FormValue("realizado_por")
		descripcion = r.FormValue("descripcion")
		fechaHora = r.FormValue("fecha_hora")
		nivel = r.FormValue("nivel")
		novedades = r.FormValue("novedades")
		fmt.Sscanf(r.FormValue("costo"), "%f", &costo)

		file, _, err := r.FormFile("pdf")
		if err == nil {
			defer file.Close()
			p, code, msg := guardarPDF(file)
			if code != 0 {
				http.Error(w, msg, code)
				return
			}
			urlPdf = &p
		} else if v := strings.TrimSpace(r.FormValue("url_pdf")); v != "" {
			// Permitir URL externa si no se subió archivo
			if !urlPdfValida(v) {
				http.Error(w, "url_pdf inválida", http.StatusBadRequest)
				return
			}
			urlPdf = &v
		}
	} else {
		var req struct {
			DispositivoID string  `json:"dispositivo_id"`
			RealizadoPor  string  `json:"realizado_por"`
			Descripcion   string  `json:"descripcion"`
			Nivel         string  `json:"nivel"`
			Novedades     string  `json:"novedades"`
			Costo         float64 `json:"costo"`
			FechaHora     string  `json:"fecha_hora"`
			UrlPdf        *string `json:"url_pdf"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "JSON inválido: "+err.Error(), http.StatusBadRequest)
			return
		}
		dispositivoID = req.DispositivoID
		realizadoPor = req.RealizadoPor
		descripcion = req.Descripcion
		nivel = req.Nivel
		novedades = req.Novedades
		costo = req.Costo
		fechaHora = req.FechaHora
		if req.UrlPdf != nil && strings.TrimSpace(*req.UrlPdf) != "" {
			v := strings.TrimSpace(*req.UrlPdf)
			if !urlPdfValida(v) {
				http.Error(w, "url_pdf inválida", http.StatusBadRequest)
				return
			}
			urlPdf = &v
		}
	}

	if dispositivoID == "" || realizadoPor == "" || descripcion == "" {
		http.Error(w, "dispositivo_id, realizado_por y descripcion son obligatorios", http.StatusBadRequest)
		return
	}
	if !models.EsNivelMantenimientoValido(nivel) {
		http.Error(w, "nivel inválido: revision|preventivo|correctivo", http.StatusBadRequest)
		return
	}
	if fechaHora == "" {
		fechaHora = time.Now().Format("2006-01-02 15:04:05")
	}

	var nivelPtr, novedadesPtr *string
	if nivel != "" {
		nivelPtr = &nivel
	}
	if novedades != "" {
		novedadesPtr = &novedades
	}

	id := uuid.New().String()
	creadoEn := time.Now().Format(time.RFC3339)
	_, err := h.DB.Exec(`INSERT INTO mantenimientos (id, dispositivo_id, realizado_por, descripcion, nivel, novedades, costo, fecha_hora, url_pdf, creado_en) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, dispositivoID, realizadoPor, descripcion, nivelPtr, novedadesPtr, costo, fechaHora, urlPdf, creadoEn)
	if err != nil {
		http.Error(w, "Error al insertar mantenimiento: "+err.Error(), http.StatusInternalServerError)
		return
	}
	RegistrarAuditoria(h.DB, r, "mantenimiento", id, "crear", "", "", "")
	if nivel != "" {
		RegistrarAuditoria(h.DB, r, "mantenimiento", id, "actualizar", "nivel", "", nivel)
	}
	// Recalcular planes que aplican a este dispositivo/tipo (fecha_real + cada_dias)
	RecalcularProxima(h.DB, r, dispositivoID, fechaHora)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{"id": id, "message": "Mantenimiento registrado", "url_pdf": urlPdf, "nivel": nivelPtr})
}

func (h *MantenimientoHandler) Obtener(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var mID, dispID, realizadoPor, descripcion, fechaHora, creadoEn string
	var costo float64
	var urlPdf, nivel, novedades *string
	err := h.DB.QueryRow(`SELECT id, dispositivo_id, realizado_por, descripcion, nivel, novedades, costo, fecha_hora, url_pdf, creado_en FROM mantenimientos WHERE id = ?`, id).
		Scan(&mID, &dispID, &realizadoPor, &descripcion, &nivel, &novedades, &costo, &fechaHora, &urlPdf, &creadoEn)
	if err == sql.ErrNoRows {
		http.Error(w, "Mantenimiento no encontrado", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"id": mID, "dispositivo_id": dispID, "realizado_por": realizadoPor,
		"descripcion": descripcion, "nivel": nivel, "novedades": novedades,
		"costo": costo, "fecha_hora": fechaHora, "url_pdf": urlPdf, "creado_en": creadoEn,
	})
}

func (h *MantenimientoHandler) Eliminar(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	// Opcional: borrar archivo PDF local si existe
	var urlPdf *string
	h.DB.QueryRow(`SELECT url_pdf FROM mantenimientos WHERE id = ?`, id).Scan(&urlPdf)
	res, err := h.DB.Exec(`DELETE FROM mantenimientos WHERE id = ?`, id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		http.Error(w, "Mantenimiento no encontrado", http.StatusNotFound)
		return
	}
	if urlPdf != nil {
		// intentar borrar archivo físico (no crítico si falla)
		removerPDFLocal(*urlPdf)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"message": "Mantenimiento eliminado"})
}

func (h *MantenimientoHandler) Actualizar(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	// Verificar existe y obtener url actual para fallback
	var currentUrl *string
	var exists string
	if err := h.DB.QueryRow(`SELECT id, url_pdf FROM mantenimientos WHERE id = ?`, id).Scan(&exists, &currentUrl); err == sql.ErrNoRows {
		http.Error(w, "Mantenimiento no encontrado", http.StatusNotFound)
		return
	} else if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	contentType := r.Header.Get("Content-Type")
	var realizadoPor, descripcion, fechaHora, nivel, novedades *string
	var costo *float64
	var urlPdf *string
	var urlPdfProvided bool // para distinguir no enviado vs vacío (borrar)

	if len(contentType) >= 19 && contentType[:19] == "multipart/form-data" {
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			http.Error(w, "Error al parsear form: "+err.Error(), http.StatusBadRequest)
			return
		}
		if v := r.FormValue("realizado_por"); v != "" {
			realizadoPor = &v
		}
		if v := r.FormValue("descripcion"); v != "" {
			descripcion = &v
		}
		if v := r.FormValue("fecha_hora"); v != "" {
			fechaHora = &v
		}
		if v := r.FormValue("nivel"); v != "" {
			nivel = &v
		}
		if v := r.FormValue("novedades"); v != "" {
			novedades = &v
		}
		if v := r.FormValue("costo"); v != "" {
			var c float64
			fmt.Sscanf(v, "%f", &c)
			costo = &c
		}
		// url_pdf puede venir aunque haya archivo
		if _, ok := r.MultipartForm.Value["url_pdf"]; ok {
			urlPdfProvided = true
			v := strings.TrimSpace(r.FormValue("url_pdf"))
			if v == "" {
				urlPdf = nil // borrar
			} else {
				if !urlPdfValida(v) {
					http.Error(w, "url_pdf inválida", http.StatusBadRequest)
					return
				}
				urlPdf = &v
			}
		}
		// Si se sube nuevo PDF, tiene prioridad sobre url_pdf
		if file, _, err := r.FormFile("pdf"); err == nil {
			defer file.Close()
			p, code, msg := guardarPDF(file)
			if code != 0 {
				http.Error(w, msg, code)
				return
			}
			urlPdf = &p
			urlPdfProvided = true
			// borrar archivo anterior si era local
			if currentUrl != nil {
				removerPDFLocal(*currentUrl)
			}
		}
	} else {
		var req struct {
			RealizadoPor *string  `json:"realizado_por"`
			Descripcion  *string  `json:"descripcion"`
			Nivel        *string  `json:"nivel"`
			Novedades    *string  `json:"novedades"`
			Costo        *float64 `json:"costo"`
			FechaHora    *string  `json:"fecha_hora"`
			UrlPdf       *string  `json:"url_pdf"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "JSON inválido: "+err.Error(), http.StatusBadRequest)
			return
		}
		realizadoPor = req.RealizadoPor
		descripcion = req.Descripcion
		costo = req.Costo
		fechaHora = req.FechaHora
		novedades = req.Novedades
		if req.Nivel != nil && strings.TrimSpace(*req.Nivel) != "" {
			nivel = req.Nivel
		}
		if req.UrlPdf != nil {
			urlPdfProvided = true
			v := strings.TrimSpace(*req.UrlPdf)
			if !urlPdfValida(v) {
				http.Error(w, "url_pdf inválida", http.StatusBadRequest)
				return
			}
			if v == "" {
				urlPdf = nil
			} else {
				urlPdf = &v
			}
			// si cambia de archivo local a otra cosa, borrar archivo viejo
			if currentUrl != nil && (urlPdf == nil || *urlPdf != *currentUrl) {
				removerPDFLocal(*currentUrl)
			}
		}
	}
	if nivel != nil && !models.EsNivelMantenimientoValido(*nivel) {
		http.Error(w, "nivel inválido: revision|preventivo|correctivo", http.StatusBadRequest)
		return
	}

	// Construir UPDATE dinámico
	sets := []string{}
	args := []interface{}{}
	if realizadoPor != nil {
		sets = append(sets, "realizado_por = ?")
		args = append(args, *realizadoPor)
	}
	if descripcion != nil {
		sets = append(sets, "descripcion = ?")
		args = append(args, *descripcion)
	}
	if nivel != nil {
		sets = append(sets, "nivel = ?")
		args = append(args, *nivel)
		// auditar el cambio de nivel (los vencimientos se calculan desde él)
		var anterior *string
		h.DB.QueryRow(`SELECT nivel FROM mantenimientos WHERE id = ?`, id).Scan(&anterior)
		antStr := ""
		if anterior != nil {
			antStr = *anterior
		}
		if antStr != *nivel {
			RegistrarAuditoria(h.DB, r, "mantenimiento", id, "actualizar", "nivel", antStr, *nivel)
		}
	}
	if novedades != nil {
		sets = append(sets, "novedades = ?")
		args = append(args, *novedades)
	}
	if costo != nil {
		sets = append(sets, "costo = ?")
		args = append(args, *costo)
	}
	if fechaHora != nil {
		sets = append(sets, "fecha_hora = ?")
		args = append(args, *fechaHora)
	}
	if urlPdfProvided {
		sets = append(sets, "url_pdf = ?")
		args = append(args, urlPdf)
	}
	if len(sets) == 0 {
		http.Error(w, "Nada para actualizar", http.StatusBadRequest)
		return
	}
	args = append(args, id)
	query := fmt.Sprintf(`UPDATE mantenimientos SET %s WHERE id = ?`, strings.Join(sets, ", "))
	if _, err := h.DB.Exec(query, args...); err != nil {
		http.Error(w, "Error al actualizar: "+err.Error(), http.StatusInternalServerError)
		return
	}
	// Devolver actualizado
	h.Obtener(w, r)
}
