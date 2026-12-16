package main

import (
	"crypto/rand"
	"database/sql"
	"log"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/google/uuid"
	_ "github.com/mattn/go-sqlite3"
	"golang.org/x/crypto/bcrypt"

	dbpkg "inventario-backend/internal/db"
	"inventario-backend/internal/handlers"
	"inventario-backend/internal/scanner"
)

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// claveInsegura es la clave pública antigua por defecto; nunca debe usarse en producción.
const claveInsegura = "0123456789abcdef0123456789abcdef"

// generarPassword devuelve una contraseña aleatoria (crypto/rand) de n caracteres.
func generarPassword(n int) (string, error) {
	const alfabeto = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	out := make([]byte, n)
	for i := range out {
		idx, err := rand.Int(rand.Reader, big.NewInt(int64(len(alfabeto))))
		if err != nil {
			return "", err
		}
		out[i] = alfabeto[idx.Int64()]
	}
	return string(out), nil
}

// securityHeaders añade cabeceras de seguridad básicas a todas las respuestas.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

// limitBody limita el tamaño del cuerpo: 40MB multipart, 2MB el resto.
func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil && r.Body != http.NoBody {
			max := int64(2 << 20)
			if strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data") {
				max = 40 << 20
			}
			r.Body = http.MaxBytesReader(w, r.Body, max)
		}
		next.ServeHTTP(w, r)
	})
}

// safeUploads sirve ./uploads como descarga, sin listado de directorios y sin ejecutar contenido.
func safeUploads(dir string) http.Handler {
	fs := http.StripPrefix("/uploads/", http.FileServer(http.Dir(dir)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		rel := strings.TrimPrefix(r.URL.Path, "/uploads/")
		if st, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err == nil && st.IsDir() {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Disposition", "attachment")
		w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
		fs.ServeHTTP(w, r)
	})
}

func seedDefaultAdmin(db *sql.DB) {
	var cnt int
	if err := db.QueryRow(`SELECT COUNT(*) FROM usuarios`).Scan(&cnt); err != nil {
		log.Printf("WARN seed check: %v", err)
		return
	}
	if cnt > 0 {
		return
	}
	password := os.Getenv("ADMIN_PASSWORD")
	generada := false
	if password == "" {
		p, err := generarPassword(20)
		if err != nil {
			log.Printf("WARN seed password: %v", err)
			return
		}
		password, generada = p, true
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		log.Printf("WARN seed hash: %v", err)
		return
	}
	id := uuid.NewString()
	_, err = db.Exec(`INSERT INTO usuarios (id, username, password_hash, rol, activo) VALUES (?, ?, ?, 'tecnico', 1)`, id, "admin", string(hash))
	if err != nil {
		log.Printf("WARN seed insert: %v", err)
		return
	}
	if generada {
		log.Printf("✓ Usuario admin creado (username: admin, rol: tecnico). Contraseña generada (se muestra UNA sola vez, cámbiala): %s", password)
	} else {
		log.Printf("✓ Usuario admin creado (username: admin, rol: tecnico) con la contraseña de ADMIN_PASSWORD")
	}
}

func main() {
	// --- Config ---
	dbPath := getEnv("DB_PATH", "")
	if dbPath == "" {
		candidates := []string{"./backend/inventario.db", "../backend/inventario.db", "./inventario.db"}
		for _, c := range candidates {
			if st, err := os.Stat(c); err == nil && st.Size() > 0 {
				dbPath = c
				break
			}
		}
		if dbPath == "" {
			dbPath = "./inventario.db"
		}
	}

	storageFolder := getEnv("STORAGE_PATH", "")
	if storageFolder == "" {
		candidates := []string{"./backend/encrypted_storage", "../backend/encrypted_storage", "./encrypted_storage"}
		for _, c := range candidates {
			if st, err := os.Stat(c); err == nil && st.IsDir() {
				storageFolder = c
				break
			}
		}
		if storageFolder == "" {
			storageFolder = "./encrypted_storage"
		}
	}
	encryptionKey := os.Getenv("ENCRYPTION_KEY")
	if encryptionKey == "" || encryptionKey == claveInsegura {
		if os.Getenv("INVENTARIO_DEV") == "1" {
			log.Printf("⚠⚠⚠ INVENTARIO_DEV=1: usando clave de cifrado INSEGURA por defecto. NO usar en producción ⚠⚠⚠")
			encryptionKey = claveInsegura
		} else {
			log.Fatal("ENCRYPTION_KEY no está definida o es la clave pública por defecto. Define una clave aleatoria de 32 caracteres (openssl rand -hex 16), o usa INVENTARIO_DEV=1 solo en desarrollo.")
		}
	}
	port := getEnv("PORT", "8099")

	if len(encryptionKey) != 32 {
		log.Fatalf("ENCRYPTION_KEY debe tener 32 bytes, tiene %d", len(encryptionKey))
	}

	// --- DB ---
	database, err := sql.Open("sqlite3", dbPath+"?_fk=1&_journal_mode=WAL")
	if err != nil {
		log.Fatal(err)
	}
	defer database.Close()

	if err := dbpkg.InitDB(database); err != nil {
		log.Fatal(err)
	}
	seedDefaultAdmin(database)

	os.MkdirAll(storageFolder, 0700)
	os.MkdirAll("./uploads/pdf", 0755)

	// --- Handlers ---
	dispHandler := &handlers.DispositivoHandler{DB: database}
	mantHandler := &handlers.MantenimientoHandler{DB: database}
	tintaHandler := &handlers.TintaHandler{DB: database}
	evHandler := &handlers.EvidenciaHandler{DB: database, MasterKey: []byte(encryptionKey), StorageFolder: storageFolder}
	movHandler := &handlers.MovimientoHandler{DB: database}
	etiquetaHandler := &handlers.EtiquetaHandler{DB: database}
	authHandler := &handlers.AuthHandler{DB: database}
	reporteHandler := &handlers.ReporteHandler{DB: database}
	auditHandler := &handlers.AuditoriaHandler{DB: database}
	planHandler := &handlers.PlanHandler{DB: database}
	dashHandler := &handlers.DashboardHandler{DB: database}
	tomaHandler := &handlers.TomaHandler{DB: database}
	frascoHandler := &handlers.FrascoHandler{DB: database}
	conjuntoHandler := &handlers.ConjuntoHandler{DB: database}
	catMantHandler := &handlers.CategoriaMantenimientoHandler{DB: database}
	iaHandler := &handlers.IAHandler{
		DB:            database,
		MasterKey:     []byte(encryptionKey),
		StorageFolder: storageFolder,
		VLMURL:        getEnv("VLM_URL", ""),
		VLMModel:      getEnv("VLM_MODEL", ""),
		VLMType:       getEnv("VLM_TYPE", "ollama"),
	}

	// Escáner Symbol USB & WebSocket Hub
	scannerHub := scanner.NewHub(database)
	defer scannerHub.Close()
	scannerHandler := &handlers.ScannerHandler{DB: database, Hub: scannerHub, Auth: authHandler}
	usbHandler := &handlers.UsbHandler{}

	// --- Router ---
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.RequestID)
	r.Use(securityHeaders)
	r.Use(limitBody)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token", "X-Auth-Token"},
		ExposedHeaders:   []string{"Link"},
		AllowCredentials: false,
		MaxAge:           300,
	}))

	// Health
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok","service":"inventario-backend"}`))
	})

	// WebSocket raíz (compatibilidad directa)
	r.HandleFunc("/ws", scannerHandler.WebSocketEndpoint)

	// API
	r.Route("/api", func(r chi.Router) {
		// Públicos
		r.Post("/auth/register", authHandler.Register)
		r.Post("/auth/login", authHandler.Login)

		// Escáner: solo la generación de códigos de barras es pública (función pura del
		// texto recibido, usada por <img>, que no puede enviar cabeceras). El WebSocket se
		// autentica con un primer mensaje {"type":"auth","token":...}, no por URL.
		r.Get("/barcode/{format}/{code}", scannerHandler.BarcodePNG)
		r.Get("/barcode/{format}/{code}.png", scannerHandler.BarcodePNG)
		r.Get("/barcode/{format}/{code}.svg", scannerHandler.BarcodeSVG)
		r.HandleFunc("/ws", scannerHandler.WebSocketEndpoint)

		// Protegidos — requieren token
		r.Group(func(r chi.Router) {
			r.Use(authHandler.Middleware)

			// Auth propias
			r.Get("/auth/me", authHandler.Me)
			r.Post("/auth/logout", authHandler.Logout)
			r.Group(func(r chi.Router) {
				r.Use(handlers.RequireRole("tecnico"))
				r.Get("/usuarios", authHandler.ListarUsuarios)
				r.Delete("/usuarios/{id}", authHandler.EliminarUsuario)
				r.Delete("/scanner/scans", scannerHandler.ClearScans)
				r.Delete("/scans", scannerHandler.ClearScans)
			})

			// Reportes — lector puede crear y cancelar propio
			r.Get("/reportes", reporteHandler.Listar)
			r.Get("/reportes/{id}", reporteHandler.Obtener)
			r.Post("/reportes", reporteHandler.Crear)
			r.Post("/reportes/{id}/cancelar", reporteHandler.Cancelar)
			r.Post("/reportes/{id}/resolver", reporteHandler.Resolver)

			// Dispositivos — GET para todos, escritura solo tecnico
			r.Get("/dispositivos", dispHandler.Listar)
			r.Get("/dispositivos/{id}", dispHandler.Obtener)
			r.Get("/dispositivos/{id}/componentes", dispHandler.ListarComponentes)
			r.Get("/dispositivos/etiqueta/{id}", func(w http.ResponseWriter, req *http.Request) {
				etiquetaHandler.Escanear(w, req)
			})
			// tecnico only
			r.Group(func(r chi.Router) {
				r.Use(handlers.RequireRole("tecnico"))
				r.Post("/dispositivos", dispHandler.Crear)
				r.Put("/dispositivos/{id}", dispHandler.Actualizar)
				r.Patch("/dispositivos/{id}", dispHandler.Actualizar)
				r.Patch("/dispositivos/{id}/baja", dispHandler.DarDeBaja)
				r.Delete("/dispositivos/{id}", dispHandler.Eliminar)

				// Movimientos escritura
				r.Post("/movimientos", movHandler.Crear)
				r.Delete("/movimientos/{id}", movHandler.Eliminar)

				// Etiquetas escritura
				r.Post("/etiquetas/generar", etiquetaHandler.Generar)
				r.Post("/etiquetas/{id}/asociar", etiquetaHandler.Asociar)
				r.Post("/etiquetas/{id}/desasociar", etiquetaHandler.Desasociar)
				r.Post("/etiquetas/{id}/impreso", etiquetaHandler.MarcarImpreso)
				r.Post("/etiquetas/{id}/anular", etiquetaHandler.Anular)
				r.Delete("/etiquetas/{id}", etiquetaHandler.Eliminar)

				// Mantenimientos escritura
				r.Post("/mantenimientos", mantHandler.Crear)
				r.Handle("/mantenimiento", http.HandlerFunc(mantHandler.Crear))
				r.Put("/mantenimientos/{id}", mantHandler.Actualizar)
				r.Patch("/mantenimientos/{id}", mantHandler.Actualizar)
				r.Delete("/mantenimientos/{id}", mantHandler.Eliminar)

				// Categorías de mantenimiento (intervalos por nivel)
				r.Put("/categorias-mantenimiento/{id}", catMantHandler.Actualizar)
				r.Put("/categorias-mantenimiento/tipos/{tipo}", catMantHandler.AsignarTipo)

				// Tintas escritura (nivel en impresora)
				r.Put("/impresoras/{id}/tintas", tintaHandler.Actualizar)
				r.Put("/dispositivos/{id}/tintas", tintaHandler.Actualizar)

				// Frascos escritura (stock separado, sin QR)
				r.Post("/frascos", frascoHandler.Crear)
				r.Put("/frascos/{id}", frascoHandler.Actualizar)
				r.Patch("/frascos/{id}", frascoHandler.Actualizar)
				r.Delete("/frascos/{id}", frascoHandler.Eliminar)
				r.Post("/frascos/{id}/movimiento", frascoHandler.Movimiento)

				// Conjuntos escritura (stock por caja con QR del pool)
				r.Post("/conjuntos", conjuntoHandler.Crear)
				r.Put("/conjuntos/{id}", conjuntoHandler.Actualizar)
				r.Patch("/conjuntos/{id}", conjuntoHandler.Actualizar)
				r.Delete("/conjuntos/{id}", conjuntoHandler.Eliminar)
				r.Post("/conjuntos/{id}/movimiento", conjuntoHandler.Movimiento)
				r.Post("/conjuntos/{id}/conteos", conjuntoHandler.CrearConteo)

				// Evidencia escritura
				r.Post("/evidencia/upload", evHandler.Upload)
				r.Delete("/evidencia/{id}", evHandler.Eliminar)
			})

			// Lectura permitida a lector y tecnico
			r.Get("/movimientos", movHandler.Listar)
			r.Get("/movimientos/{id}", movHandler.Obtener)

			r.Get("/etiquetas", etiquetaHandler.Listar)
			r.Get("/etiquetas/{id}", etiquetaHandler.Obtener)
			r.Get("/etiquetas/scan/{id}", etiquetaHandler.Escanear)
			r.Get("/escaner/{id}", etiquetaHandler.Escanear)

			r.Get("/mantenimientos", mantHandler.Listar)
			r.Get("/mantenimientos/{id}", mantHandler.Obtener)
			r.Get("/mantenimiento/pendientes", mantHandler.Pendientes)
			r.Get("/categorias-mantenimiento", catMantHandler.Listar)

			r.Get("/impresoras/{id}/tintas", tintaHandler.Obtener)
			r.Get("/dispositivos/{id}/tintas", tintaHandler.Obtener)

			// Frascos lectura (stock)
			r.Get("/frascos", frascoHandler.Listar)
			r.Get("/frascos/{id}", frascoHandler.Obtener)
			r.Get("/frascos/{id}/movimientos", frascoHandler.ListarMovimientos)

			// Escáner Symbol USB (requiere token)
			r.Get("/scanner/device", scannerHandler.DeviceInfo)

			// Cámaras USB conectadas al servidor (sysfs) para el alta rápida
			r.Get("/usb/camaras", usbHandler.Camaras)
			r.Get("/device", scannerHandler.DeviceInfo)
			r.Post("/scanner/scan", scannerHandler.RecordScan)
			r.Post("/scan", scannerHandler.RecordScan)
			r.Get("/scanner/scans", scannerHandler.ListScans)
			r.Get("/scans", scannerHandler.ListScans)
			r.Get("/scanner/catalog", scannerHandler.Catalog)
			r.Get("/catalog", scannerHandler.Catalog)
			r.Get("/scanner/lookup/{code}", scannerHandler.Lookup)

			// Conjuntos lectura (stock por caja, con QR)
			r.Get("/conjuntos", conjuntoHandler.Listar)
			r.Get("/conjuntos/{id}", conjuntoHandler.Obtener)
			r.Get("/conjuntos/{id}/movimientos", conjuntoHandler.ListarMovimientos)
			r.Get("/conjuntos/{id}/conteos", conjuntoHandler.ListarConteos)

			// IA local: config (navegador + VLM proxy)
			r.Get("/ia/config", iaHandler.Config)
			r.Post("/ia/identificar", iaHandler.Identificar)
			r.Post("/ia/leer-etiqueta", iaHandler.LeerEtiqueta)

			r.Get("/evidencia/galeria", evHandler.Galeria)
			r.Get("/galeria", evHandler.Galeria)
			r.Get("/evidencia/{id}/raw", evHandler.ServirRaw)
			r.Get("/evidencia/{id}", evHandler.ServirRaw)

			// Auditoria — lectura para lector y tecnico
			r.Get("/auditoria", auditHandler.Listar)
			r.Get("/auditoria/{id}", auditHandler.Obtener)
			r.Get("/dispositivos/{id}/historial", func(w http.ResponseWriter, req *http.Request) {
				q := req.URL.Query()
				q.Set("entidad", "dispositivo")
				q.Set("entidad_id", chi.URLParam(req, "id"))
				req.URL.RawQuery = q.Encode()
				auditHandler.Listar(w, req)
			})

			// Planes mantenimiento — lectura para todos (específicas antes de {id})
			r.Get("/planes", planHandler.Listar)
			r.Get("/planes/proximos", planHandler.Proximos)
			r.Get("/planes/vencidos", planHandler.Vencidos)
			r.Get("/planes/calendario.ics", planHandler.CalendarioICS)
			r.Get("/planes/{id}", planHandler.Obtener)
			// Dashboard / Estadísticas
			r.Get("/dashboard", dashHandler.Resumen)
			r.Get("/estadisticas", dashHandler.Resumen)
			// Toma física por sede
			r.Get("/tomas", tomaHandler.Listar)
			r.Post("/tomas/{id}/escanear", tomaHandler.Escanear)
			r.Get("/tomas/{id}", tomaHandler.Obtener)
			r.Group(func(r chi.Router) {
				r.Use(handlers.RequireRole("tecnico"))
				r.Post("/tomas", tomaHandler.Crear)
				r.Post("/tomas/{id}/cerrar", tomaHandler.Cerrar)
				r.Delete("/tomas/{id}", tomaHandler.Eliminar)
			})
			// escritura solo tecnico (dentro ya hay grupo tecnico, pero explicitamos)
			r.Group(func(r chi.Router) {
				r.Use(handlers.RequireRole("tecnico"))
				r.Post("/planes", planHandler.Crear)
				r.Put("/planes/{id}", planHandler.Actualizar)
				r.Patch("/planes/{id}", planHandler.Actualizar)
				r.Delete("/planes/{id}", planHandler.Eliminar)
			})
		})
	})

	// Servir PDFs (solo lectura, sin cifrado) — requiere auth? público para PDF reportes, dejamos público
	r.Handle("/uploads/*", safeUploads("./uploads"))

	// --- Frontend estático servido por Go ---
	candidates := []string{
		getEnv("FRONTEND_DIST", ""),
		"../frontend/dist",
		"./frontend/dist",
		"frontend/dist",
		filepath.Join(".", "dist"),
	}
	frontendDist := ""
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			frontendDist, _ = filepath.Abs(c)
			break
		}
		if st, err := os.Stat(filepath.Join(".", c)); err == nil && st.IsDir() {
			frontendDist, _ = filepath.Abs(filepath.Join(".", c))
			break
		}
	}
	if frontendDist == "" {
		frontendDist, _ = filepath.Abs("../frontend/dist")
	}
	if st, err := os.Stat(frontendDist); err == nil && st.IsDir() {
		log.Printf("✓ Frontend estático: %s", frontendDist)
		fileServer := http.FileServer(http.Dir(frontendDist))
		r.Get("/*", func(w http.ResponseWriter, req *http.Request) {
			path := req.URL.Path
			fullPath := filepath.Join(frontendDist, filepath.FromSlash(path))
			if info, err := os.Stat(fullPath); err == nil && !info.IsDir() {
				fileServer.ServeHTTP(w, req)
				return
			}
			if info, err := os.Stat(fullPath); err == nil && info.IsDir() {
				if _, err := os.Stat(filepath.Join(fullPath, "index.html")); err == nil {
					http.ServeFile(w, req, filepath.Join(fullPath, "index.html"))
					return
				}
			}
			if strings.HasPrefix(path, "/dispositivos/") {
				placeholder := filepath.Join(frontendDist, "dispositivos", "placeholder", "index.html")
				if _, err := os.Stat(placeholder); err == nil {
					http.ServeFile(w, req, placeholder)
					return
				}
			}
			index := filepath.Join(frontendDist, "index.html")
			if _, err := os.Stat(index); err == nil {
				http.ServeFile(w, req, index)
				return
			}
			http.NotFound(w, req)
		})
	} else {
		log.Printf("⚠ Frontend no encontrado en %s — ejecuta 'npm run build' en frontend/", frontendDist)
		r.Get("/", func(w http.ResponseWriter, req *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write([]byte(`<h1>Frontend no compilado</h1><p>Ejecuta <code>npm run build</code> en <code>frontend/</code> y reinicia Go.</p><p><a href="/api/dispositivos">Probar API</a> | <a href="/health">health</a></p>`))
		})
	}

	log.Printf("✓ Servidor Go iniciado")
	log.Printf("  DB: %s", dbPath)
	log.Printf("  Storage cifrado: %s", storageFolder)
	log.Printf("  Puerto: :%s", port)
	if frontendDist != "" {
		log.Printf("  Frontend: http://localhost:%s/ (servido por Go)", port)
	}
	log.Printf("  API: http://localhost:%s/api/dispositivos", port)

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      120 * time.Second, // el WebSocket hace hijack y no se ve afectado
		IdleTimeout:       120 * time.Second,
	}
	if err := srv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
