package handlers

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

// Replica el agrupamiento de main.go para /usuarios.
func newUsuariosRouter(db interface{ Close() error }, ah *AuthHandler) chi.Router {
	r := chi.NewRouter()
	r.Post("/api/auth/register", ah.Register)
	r.Post("/api/auth/login", ah.Login)
	r.Group(func(r chi.Router) {
		r.Use(ah.Middleware)
		r.Group(func(r chi.Router) {
			r.Use(RequireRole("tecnico"))
			r.Get("/api/usuarios", ah.ListarUsuarios)
			r.Delete("/api/usuarios/{id}", ah.EliminarUsuario)
		})
	})
	return r
}

func TestUsuariosSoloTecnico(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	ah := &AuthHandler{DB: db}
	r := newUsuariosRouter(db, ah)
	registerUser(t, r, "admin", "Admin123!", "tecnico", "")
	tecTok := loginUser(t, r, "admin", "Admin123!")
	lecID := registerUser(t, r, "lector1", "Lector123!", "lector", tecTok)
	lecTok := loginUser(t, r, "lector1", "Lector123!")

	for _, c := range []struct{ m, p string }{{"GET", "/api/usuarios"}, {"DELETE", "/api/usuarios/" + lecID}} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, authReq(c.m, c.p, lecTok, nil))
		if w.Code != 403 {
			t.Fatalf("lector %s %s esperaba 403, got %d", c.m, c.p, w.Code)
		}
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, authReq("GET", "/api/usuarios", tecTok, nil))
	if w.Code != 200 {
		t.Fatalf("tecnico GET esperaba 200, got %d", w.Code)
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, authReq("DELETE", "/api/usuarios/"+lecID, tecTok, nil))
	if w.Code != 200 {
		t.Fatalf("tecnico DELETE lector esperaba 200, got %d %s", w.Code, w.Body.String())
	}
}

func TestEliminarUltimoTecnico409(t *testing.T) {
	db := setupTestDB(t)
	defer db.Close()
	ah := &AuthHandler{DB: db}
	r := newUsuariosRouter(db, ah)
	adminID := registerUser(t, r, "admin", "Admin123!", "tecnico", "")

	// Llamada directa con un usuario técnico "externo" (p. ej. carrera con otra eliminación).
	req := authReq("DELETE", "/api/usuarios/"+adminID, "", nil)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", adminID)
	ctx := context.WithValue(req.Context(), chi.RouteCtxKey, rctx)
	ctx = context.WithValue(ctx, ctxUserKey, &AuthUser{ID: "otro", Username: "otro", Rol: "tecnico"})
	w := httptest.NewRecorder()
	ah.EliminarUsuario(w, req.WithContext(ctx))
	if w.Code != 409 {
		t.Fatalf("esperaba 409 al borrar el último técnico, got %d %s", w.Code, w.Body.String())
	}
	var n int
	db.QueryRow(`SELECT COUNT(*) FROM usuarios WHERE id = ?`, adminID).Scan(&n)
	if n != 1 {
		t.Fatalf("el técnico no debía borrarse")
	}
}
