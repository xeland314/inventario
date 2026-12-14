package handlers

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// UsbHandler expone las cámaras USB (UVC) conectadas a la máquina donde corre el backend.
// Lee /sys/class/video4linux (solo Linux; en otros SO devuelve lista vacía).
// El navegador ya da marca/modelo por VID:PID; esto aporta fabricante, producto y
// número de serie del descriptor USB cuando la cámara está enchufada al servidor.
type UsbHandler struct {
	SysRoot string // raíz de sysfs; "" = "/sys" (los tests usan un árbol falso)
}

type CamaraUSB struct {
	VendorID    string   `json:"vendor_id"`
	ProductID   string   `json:"product_id"`
	Fabricante  string   `json:"fabricante,omitempty"`
	Producto    string   `json:"producto,omitempty"`
	NumeroSerie string   `json:"numero_serie,omitempty"`
	Nombre      string   `json:"nombre,omitempty"` // nombre V4L2 (lo que ve el navegador)
	Bus         string   `json:"bus"`              // p.ej. "1-2.3": identifica el puerto físico
	Nodos       []string `json:"nodos"`            // /dev/videoN (una cámara suele exponer 2)
}

func leerSys(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// ListarCamarasUSB recorre <root>/class/video4linux/* y agrupa los nodos por dispositivo USB.
func ListarCamarasUSB(root string) []CamaraUSB {
	if root == "" {
		root = "/sys"
	}
	base := filepath.Join(root, "class", "video4linux")
	entries, err := os.ReadDir(base)
	if err != nil {
		return []CamaraUSB{}
	}
	porBus := map[string]*CamaraUSB{}
	for _, e := range entries {
		nodo := e.Name()
		if !strings.HasPrefix(nodo, "video") {
			continue
		}
		devDir, err := filepath.EvalSymlinks(filepath.Join(base, nodo, "device"))
		if err != nil {
			continue
		}
		// subir desde la interfaz USB hasta el dispositivo (el que tiene idVendor)
		usbDir := ""
		for d, i := devDir, 0; i < 4 && d != "/" && d != "."; d, i = filepath.Dir(d), i+1 {
			if leerSys(filepath.Join(d, "idVendor")) != "" {
				usbDir = d
				break
			}
		}
		if usbDir == "" {
			continue // cámara no USB (p.ej. integrada por MIPI)
		}
		bus := filepath.Base(usbDir)
		c, ok := porBus[bus]
		if !ok {
			c = &CamaraUSB{
				VendorID:    strings.ToLower(leerSys(filepath.Join(usbDir, "idVendor"))),
				ProductID:   strings.ToLower(leerSys(filepath.Join(usbDir, "idProduct"))),
				Fabricante:  leerSys(filepath.Join(usbDir, "manufacturer")),
				Producto:    leerSys(filepath.Join(usbDir, "product")),
				NumeroSerie: leerSys(filepath.Join(usbDir, "serial")),
				Nombre:      leerSys(filepath.Join(base, nodo, "name")),
				Bus:         bus,
			}
			porBus[bus] = c
		}
		c.Nodos = append(c.Nodos, "/dev/"+nodo)
	}
	out := make([]CamaraUSB, 0, len(porBus))
	for _, c := range porBus {
		sort.Strings(c.Nodos)
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Bus < out[j].Bus })
	return out
}

// Camaras GET /api/usb/camaras → [{vendor_id, product_id, fabricante, producto, numero_serie, nombre, bus, nodos}]
func (h *UsbHandler) Camaras(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(ListarCamarasUSB(h.SysRoot))
}
