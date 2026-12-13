package handlers

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// arma un sysfs falso: devices/usb1/1-2/{idVendor,...}/1-2:1.0/video4linux/videoN
// y class/video4linux/videoN/device -> interfaz USB
func fakeSysCam(t *testing.T, root, bus, vid, pid, serial string, nodos ...string) {
	t.Helper()
	usb := filepath.Join(root, "devices", "usb1", bus)
	iface := filepath.Join(usb, bus+":1.0")
	if err := os.MkdirAll(iface, 0o755); err != nil {
		t.Fatal(err)
	}
	w := func(p, v string) {
		if err := os.WriteFile(p, []byte(v+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w(filepath.Join(usb, "idVendor"), vid)
	w(filepath.Join(usb, "idProduct"), pid)
	w(filepath.Join(usb, "manufacturer"), "Fab "+vid)
	w(filepath.Join(usb, "product"), "Cam "+pid)
	if serial != "" {
		w(filepath.Join(usb, "serial"), serial)
	}
	for _, n := range nodos {
		cls := filepath.Join(root, "class", "video4linux", n)
		if err := os.MkdirAll(cls, 0o755); err != nil {
			t.Fatal(err)
		}
		w(filepath.Join(cls, "name"), "Cam "+pid+": Cam "+pid)
		if err := os.Symlink(iface, filepath.Join(cls, "device")); err != nil {
			t.Fatal(err)
		}
	}
}

func TestListarCamarasUSB_AgrupaNodosPorDispositivo(t *testing.T) {
	root := t.TempDir()
	fakeSysCam(t, root, "1-2", "046D", "082d", "ABC123", "video0", "video1")
	fakeSysCam(t, root, "1-3", "0c45", "6366", "", "video2", "video3")

	cams := ListarCamarasUSB(root)
	if len(cams) != 2 {
		t.Fatalf("esperaba 2 cámaras, hay %d: %+v", len(cams), cams)
	}
	c := cams[0]
	if c.Bus != "1-2" || c.VendorID != "046d" || c.ProductID != "082d" || c.NumeroSerie != "ABC123" {
		t.Fatalf("cámara 1 mal leída: %+v", c)
	}
	if len(c.Nodos) != 2 || c.Nodos[0] != "/dev/video0" {
		t.Fatalf("nodos mal agrupados: %+v", c.Nodos)
	}
	if cams[1].NumeroSerie != "" || cams[1].Fabricante != "Fab 0c45" {
		t.Fatalf("cámara 2 mal leída: %+v", cams[1])
	}
}

func TestListarCamarasUSB_SinSysfs(t *testing.T) {
	cams := ListarCamarasUSB(filepath.Join(t.TempDir(), "no-existe"))
	if cams == nil || len(cams) != 0 {
		t.Fatalf("esperaba lista vacía no nula, hay %+v", cams)
	}
	rec := httptest.NewRecorder()
	(&UsbHandler{SysRoot: filepath.Join(t.TempDir(), "x")}).Camaras(rec, httptest.NewRequest("GET", "/api/usb/camaras", nil))
	var out []CamaraUSB
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out == nil {
		t.Fatalf("respuesta debe ser [] JSON: %q (%v)", rec.Body.String(), err)
	}
}
