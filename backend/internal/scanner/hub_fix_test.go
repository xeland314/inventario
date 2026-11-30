package scanner

import (
	"bytes"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestBroadcastConcurrente(t *testing.T) {
	h := NewHub(nil)
	t.Cleanup(h.Close)
	up := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		h.RegisterClient(c)
	}))
	defer srv.Close()

	const nClients, nGor, nMsg = 2, 5, 20
	var conns []*websocket.Conn
	for i := 0; i < nClients; i++ {
		c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		conns = append(conns, c)
	}
	time.Sleep(100 * time.Millisecond)

	var wg sync.WaitGroup
	for g := 0; g < nGor; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < nMsg; i++ {
				h.Broadcast(map[string]string{"type": "t"})
			}
		}()
	}
	wg.Wait()

	for i, c := range conns {
		got := 0
		for got < nGor*nMsg+1 { // +1 por el mensaje init
			_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
			var m map[string]interface{}
			if err := c.ReadJSON(&m); err != nil {
				t.Fatalf("cliente %d: recibió %d, error: %v", i, got, err)
			}
			got++
		}
	}
}

func TestDedupSePoda(t *testing.T) {
	h := NewHub(nil)
	t.Cleanup(h.Close)
	h.mu.Lock()
	h.lastScanDedup["viejo"] = time.Now().UnixMilli() - 10000
	h.mu.Unlock()
	_, _ = h.ProcessScan("nuevo", 10, "test")
	h.mu.RLock()
	defer h.mu.RUnlock()
	if _, ok := h.lastScanDedup["viejo"]; ok {
		t.Fatal("entrada vieja no podada")
	}
}

func TestBarcodeClampYEscape(t *testing.T) {
	b, err := GeneratePNG("code128", "ABC123", 100000, 100000)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() > MaxBarcodeDim || img.Bounds().Dy() > MaxBarcodeDim {
		t.Fatalf("no recortado: %v", img.Bounds())
	}
	svg, err := GenerateSVG("code128", "<b>")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(svg, "<b>") || !strings.Contains(svg, "&lt;b&gt;") {
		t.Fatal("SVG sin escapar")
	}
	if _, err := GeneratePNG("code128", strings.Repeat("A", 300), 0, 0); err == nil {
		t.Fatal("código largo aceptado")
	}
}
