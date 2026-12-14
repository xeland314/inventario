package handlers

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// PNG mínimo válido (1x1) para que DetectContentType diga image/png
var png1x1 = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 13, 'I', 'H', 'D', 'R', 0, 0, 0, 1, 0, 0, 0, 1, 8, 6, 0, 0, 0, 0x1f, 0x15, 0xc4, 0x89}

func multipartFoto(t *testing.T, data []byte) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("foto", "etiqueta.png")
	fw.Write(data)
	mw.Close()
	return &buf, mw.FormDataContentType()
}

func TestLeerEtiqueta_ExtraeCampos(t *testing.T) {
	var promptRecibido string
	vlm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Content string   `json:"content"`
				Images  []string `json:"images"`
			} `json:"messages"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		if len(body.Messages) == 1 && len(body.Messages[0].Images) == 1 {
			promptRecibido = body.Messages[0].Content
		}
		json.NewEncoder(w).Encode(map[string]any{"message": map[string]string{
			"content": "```json\n{\"marca\":\"Logitech\",\"modelo\":\" C920 \",\"numero_serie\":\"2245LZ0ABC\",\"otros\":\"\",\"confianza\":\"alta\"}\n```",
		}})
	}))
	defer vlm.Close()

	h := &IAHandler{VLMURL: vlm.URL, VLMModel: "test", VLMType: "ollama"}
	body, ct := multipartFoto(t, png1x1)
	req := httptest.NewRequest("POST", "/api/ia/leer-etiqueta", body)
	req.Header.Set("Content-Type", ct)
	rec := httptest.NewRecorder()
	h.LeerEtiqueta(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	if out["marca"] != "Logitech" || out["modelo"] != "C920" || out["numero_serie"] != "2245LZ0ABC" {
		t.Fatalf("campos mal extraídos: %+v", out)
	}
	if !strings.Contains(promptRecibido, "numero_serie") {
		t.Fatalf("no se usó el prompt de etiqueta: %q", promptRecibido)
	}
}

func TestLeerEtiqueta_RechazaNoImagen(t *testing.T) {
	h := &IAHandler{VLMURL: "http://127.0.0.1:1", VLMModel: "x"}
	body, ct := multipartFoto(t, []byte("#!/bin/sh\necho hola\n"))
	req := httptest.NewRequest("POST", "/api/ia/leer-etiqueta", body)
	req.Header.Set("Content-Type", ct)
	rec := httptest.NewRecorder()
	h.LeerEtiqueta(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("esperaba 400, hay %d", rec.Code)
	}
}

func TestLeerEtiqueta_SinVLM(t *testing.T) {
	rec := httptest.NewRecorder()
	(&IAHandler{}).LeerEtiqueta(rec, httptest.NewRequest("POST", "/api/ia/leer-etiqueta", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("esperaba 503, hay %d", rec.Code)
	}
}
