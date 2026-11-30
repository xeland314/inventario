#!/usr/bin/env python3
# Loader de inventario desde informes técnicos (YAML/PDF) hacia la API.
#
# Variables de entorno:
#   INVENTARIO_API       URL base de la API (default http://localhost:8080/api)
#   INVENTARIO_USER      usuario para autenticarse (default "admin")
#   INVENTARIO_PASSWORD  contraseña (obligatoria)
#   INFORMES_DIR         carpeta de informes técnicos (default ./informes); PDFs en <INFORMES_DIR>/output
#   UPLOAD_DST           carpeta destino de los PDFs servidos (default ./uploads/pdf)
import os, sys, json, pathlib, requests, shutil, time

API = os.environ.get("INVENTARIO_API", "http://localhost:8080/api")
INVENTARIO_USER = os.environ.get("INVENTARIO_USER", "admin")
INVENTARIO_PASSWORD = os.environ.get("INVENTARIO_PASSWORD")
BASE = pathlib.Path(os.environ.get("INFORMES_DIR", "./informes"))
OUTPUT = BASE / "output"
UPLOAD_DST = pathlib.Path(os.environ.get("UPLOAD_DST", "./uploads/pdf"))
UPLOAD_DST.mkdir(parents=True, exist_ok=True)

# Auth token cache
_TOKEN = None
def get_token():
    global _TOKEN
    if _TOKEN:
        return _TOKEN
    try:
        r = requests.post(f"{API}/auth/login", json={"username": INVENTARIO_USER, "password": INVENTARIO_PASSWORD}, timeout=10)
        if r.ok:
            _TOKEN = r.json().get("token")
            print("Auth OK")
            return _TOKEN
    except Exception as e:
        print(f"Auth warn: {e}")
    return None

def auth_headers():
    t = get_token()
    if t:
        return {"Authorization": f"Bearer {t}"}
    return {}

# Definicion dispositivos deseados
dispositivos = [
    {
        "codigo_activo": "ORG-COM-014",
        "numero_serie": "PC-0001",
        "tipo": "Desktop",
        "marca": "Biostar",
        "modelo": "i3-4160 8GB DDR3 - Hikvision HS-SSD-E100 128GB + Samsung HD322HJ 320GB",
        "especificaciones": "SSD Hikvision HS-SSD-E100 128GB falla controladora CM_PROB_PHANTOM (35->46 phantom). Kernel-Power 41, Event 6008, Kernel-Boot 29 0xC00000D4. Probado todos puertos SATA + cambio ramal alimentacion sin exito. En frio revive, warm reboot falla. Validacion cruzada otra placa exoneró Biostar. Dictamen: falla controladora definitiva. Usuario en PC respaldo.",
        "valor_compra": 0,
        "proveedor": "No especificado",
        "ubicacion": "Sede A",
        "asignado_a": "Sede A",
        "fecha_compra": "2026-09-10",
        "estado": "en_mantenimiento",
        "pdf": OUTPUT / "Informe_Tecnico_Final_ORG-COM-014_Dictamen_SSD_2026-09-15.pdf",
        "mant_desc": "Diagnóstico completo ORG-COM-014: desconexion bus SATA SSD Hikvision tras conectar HDD Samsung. Intervencion: todos puertos SATA con cables distintos + cambio alimentacion a otro ramal. Sede A verificacion + evidencia fotografica (5 fotos temp/assets/ssd). Dictamen: falla controladora SSD. Recomendacion: reemplazo 240-256GB con DRAM, recuperacion en frio (problema controlador).",
        "fecha_hora": "2026-09-15 15:15:39",
    },
    {
        "codigo_activo": "ORG-COM-025",
        "numero_serie": "PC-0002",
        "tipo": "Desktop",
        "marca": "Intel",
        "modelo": "i5-14400 8GB DDR4 SSD 256GB - Realtek PCIe GbE #2 MAC 00:00:5E:00:53:01",
        "especificaciones": "Windows 11 Pro 64b. Ethernet Realtek 1168.27.50.920 sin enlace (LEDs apagados) por plug RJ45 funda gris desprendida y traccion pares. Tarjeta OK (test con cable bueno levanta enlace). Mitigacion Wi-Fi TP-Link MU-MIMO USB operativa. Pendiente re-ponchado T568B.",
        "valor_compra": 0,
        "proveedor": "No especificado",
        "ubicacion": "ORG Aula Híbrida",
        "asignado_a": "Área Académica",
        "fecha_compra": "2026-09-07",
        "estado": "activo",
        "pdf": OUTPUT / "Informe_Tecnico_ORG-COM-025_Ethernet.pdf",
        "mant_desc": "Falla enlace Ethernet ORG-COM-025: diagnostico plug RJ45 dañado, descarte tarjeta Realtek operativa, evidencia 5 fotos, plan re-ponchado pendiente por falta conector/ponchadora, mitigacion Wi-Fi TP-Link.",
        "fecha_hora": "2026-09-07 12:00:00",
    },
    {
        "codigo_activo": "ORG-LAP-020",
        "numero_serie": "PC-0003",
        "tipo": "Laptop",
        "marca": "Dell",
        "modelo": "Latitude 7390 2-in-1 i7-8650U 16GB NVMe 256GB",
        "especificaciones": "Bateria DELL N18GG65 60Wh: design 60002 mWh, actual 3792 mWh (6.3% salud, degradacion 93.7%). Apagado abrupto al 30%. Contingencia AC exclusivo + hibernacion al 35% + respaldo OneDrive. Requiere reemplazo bateria N18GG65 60Wh (no 42Wh).",
        "valor_compra": 0,
        "proveedor": "No especificado",
        "ubicacion": "Sede A - Gerencia",
        "asignado_a": "Gerencia",
        "fecha_compra": "2026-09-04",
        "estado": "en_mantenimiento",
        "pdf": OUTPUT / "Informe_Tecnico_ORG-LAP-020_Contingencia.pdf",
        "mant_desc": "Contingencia bateria ORG-LAP-020: powercfg batteryreport 3792/60002 mWh, protocolo AC exclusivo, hibernacion 35%, respaldo nube. Requerimiento bateria N18GG65.",
        "fecha_hora": "2026-09-04 10:00:00",
    },
    {
        "codigo_activo": "PC-0004",
        "numero_serie": "PC-0004",
        "tipo": "Desktop",
        "marca": "Intel",
        "modelo": "i3-4170 12GB (4+8) HS-SSD-E100 128GB + Hitachi 931GB",
        "especificaciones": "Windows 10 Pro 10.0.19045. Incidencia corto 5V USB teclado AKL-520 YL PCB V1.2_CWJ_20181023 (OCP Kernel-Power 41 + 6008 09:38). 58 CM_PROB_PHANTOM HID. Tras limpieza/retoque y reemplazo teclado: 47min uptime estable CPU 6% RAM 30% SMART Healthy.",
        "valor_compra": 0,
        "proveedor": "No especificado",
        "ubicacion": "Sede A",
        "asignado_a": "Sede A",
        "fecha_compra": "2026-09-07",
        "estado": "activo",
        "pdf": OUTPUT / "Informe_Tecnico_ORG-Teclado-PC-0004.pdf",
        "mant_desc": "Incidencia teclado AKL-520 cortocircuito 5V en PC-0004: limpieza PCB, retoque soldaduras VCC/D-/D+/GND, descarte (solo funciona en ciertos equipos, etiquetado defectuoso), reemplazo teclado compatible, 47min estable.",
        "fecha_hora": "2026-09-07 09:38:00",
    },
    {
        "codigo_activo": "CARGADOR-COM-01",
        "numero_serie": "SN-0001",
        "tipo": "Cargador",
        "marca": "Generico",
        "modelo": "USB-A 5V nominal (medido 1.6V DC)",
        "especificaciones": "Verificacion multimetro V-DC en 2 tomas 110V AC. Cargador #1 Comunicacion entrega 1.6V vs >=5.0V requerido (-68%). Falla regulacion no reparable. Dar de baja y etiquetar FUERA DE SERVICIO 1.6V. Evidencia Fig1.",
        "valor_compra": 0,
        "proveedor": "No especificado",
        "ubicacion": "Comunicacion",
        "asignado_a": "Comunicacion",
        "fecha_compra": "2026-09-10",
        "estado": "dado_de_baja",
        "motivo_baja": "Falla regulacion 1.6V DC (68% caida) - dar de baja",
        "pdf": OUTPUT / "Informe_Tecnico_Cargadores_Comunicacion.pdf",
        "mant_desc": "Verificacion voltaje Cargador #1 Comunicacion: 1.6V DC, no operativo, testigo >=5V valida instrumento. Dar de baja.",
        "fecha_hora": "2026-09-10 12:00:00",
    },
    {
        "codigo_activo": "CARGADOR-COM-02",
        "numero_serie": "SN-0002",
        "tipo": "Cargador",
        "marca": "Generico",
        "modelo": "USB-A 5V nominal (medido 1.6V DC)",
        "especificaciones": "Cargador #2 mismo fallo 1.6V estable, no handshake. Requiere reemplazo 2 unidades >=5V/2A marca certificada. Evidencia Fig2.",
        "valor_compra": 0,
        "proveedor": "No especificado",
        "ubicacion": "Comunicacion",
        "asignado_a": "Comunicacion",
        "fecha_compra": "2026-09-10",
        "estado": "dado_de_baja",
        "motivo_baja": "Falla regulacion 1.6V DC - dar de baja",
        "pdf": OUTPUT / "Informe_Tecnico_Cargadores_Comunicacion.pdf",
        "mant_desc": "Verificacion Cargador #2: 1.6V DC, mismo fallo que #1, fuera de servicio.",
        "fecha_hora": "2026-09-10 12:00:00",
    },
    {
        "codigo_activo": "CARGADOR-TESTIGO-OK",
        "numero_serie": "SN-0003",
        "tipo": "Cargador",
        "marca": "Generico",
        "modelo": "USB-A >=5V DC control",
        "especificaciones": "Cargador testigo que si vale >=5V DC dentro spec 5.0-5.25V. Valida instrumento y toma AC. Conservar como respaldo temporal hasta reposicion 2 unidades. Evidencia Fig3 ampliada.",
        "valor_compra": 0,
        "proveedor": "No especificado",
        "ubicacion": "Comunicacion",
        "asignado_a": "Soporte Tecnico",
        "fecha_compra": "2026-09-10",
        "estado": "activo",
        "pdf": OUTPUT / "Informe_Tecnico_Cargadores_Comunicacion.pdf",
        "mant_desc": "Cargador testigo OK >=5V DC, control validacion instrumento/toma, conservar como respaldo.",
        "fecha_hora": "2026-09-10 12:00:00",
    },
    {
        "codigo_activo": "IMPRESORA-SEDE-C",
        "numero_serie": "SN-0004",
        "tipo": "Impresora",
        "marca": "Epson",
        "modelo": "EcoTank L3250",
        "especificaciones": "Hostname IMPRESORA-SEDE-C, SSID WIFI-SEDE-B, DHCP ping OK, pagina estado impresa. Renombrado via Epson Web Config, instalacion por hostname/WSD. Etiquetado fisico. Reserva DHCP recomendada.",
        "valor_compra": 0,
        "proveedor": "No especificado",
        "ubicacion": "Sede C",
        "asignado_a": "Sede C",
        "fecha_compra": "2026-09-10",
        "estado": "activo",
        "pdf": OUTPUT / "Informe_Tecnico_Impresoras_Renombrado_Red.pdf",
        "mant_desc": "Renombrado y reconfiguracion Wi-Fi IMPRESORA-SEDE-C L3250 a WIFI-SEDE-B, validacion hostname/SSID/impresion, etiquetado.",
        "fecha_hora": "2026-09-10 10:00:00",
    },
    {
        "codigo_activo": "IMPRESORA-SEDE-B",
        "numero_serie": "SN-0005",
        "tipo": "Impresora",
        "marca": "Epson",
        "modelo": "EcoTank L3250",
        "especificaciones": "Hostname IMPRESORA-SEDE-B (Sede B), SSID WIFI-SEDE-C, MainPad previo 6354/6346 (ya reseteado), ahora operativa tras renombrado. Misma fisica que SN-0005 de mantenimiento almohadillas. Reserva DHCP recomendada.",
        "valor_compra": 0,
        "proveedor": "No especificado",
        "ubicacion": "Sede B",
        "asignado_a": "Sede B",
        "fecha_compra": "2026-09-04",
        "estado": "activo",
        "pdf": OUTPUT / "Informe_Tecnico_Impresoras_Renombrado_Red.pdf",
        "mant_desc": "Renombrado IMPRESORA-SEDE-B L3250 a WIFI-SEDE-C (ya con almohadillas reemplazadas y MainPad 6354->0). Operativa.",
        "fecha_hora": "2026-09-10 10:00:00",
    },
    {
        "codigo_activo": "IMPRESORA-ADM",
        "numero_serie": "SN-0006",
        "tipo": "Impresora",
        "marca": "Epson",
        "modelo": "EcoTank L1250",
        "especificaciones": "IMPRESORA-ADM L1250 nueva, hostname IMPRESORA-ADM, SSID WIFI-SEDE-C, uso exclusivo administrativo (OU Administración), no compartir con Sede B/Sede D/Sede C. Alta nueva etiquetada.",
        "valor_compra": 0,
        "proveedor": "No especificado",
        "ubicacion": "Administración",
        "asignado_a": "Dirección",
        "fecha_compra": "2026-09-10",
        "estado": "activo",
        "pdf": OUTPUT / "Informe_Tecnico_Impresoras_Renombrado_Red.pdf",
        "mant_desc": "Alta nueva IMPRESORA-ADM L1250 en WIFI-SEDE-C, uso exclusivo administrativo, etiquetado y registro inventario.",
        "fecha_hora": "2026-09-10 10:00:00",
    },
    {
        "codigo_activo": "USUARIO1-3501",
        "numero_serie": "SN-0007",
        "tipo": "Laptop",
        "marca": "Dell",
        "modelo": "Inspiron 3501 i3-1115G4 12GB SSD",
        "especificaciones": "Resource Hijacking FAHConsole.exe C:\\Program Files\\WinZip\\FAHConsole.exe SHA256 CD0AE... persistencia HKLM Run WinZip FAH. CPU 45% throttling 1.54GHz -> tras desinfeccion 3.28-4.10GHz. Remediacion Remove-ItemProperty + desinstal WinZip.",
        "valor_compra": 0,
        "proveedor": "No especificado",
        "ubicacion": "Personal - Usuario 1",
        "asignado_a": "Usuario 1",
        "fecha_compra": "2026-09-04",
        "estado": "activo",
        "pdf": OUTPUT / "Informe_Tecnico_USUARIO1-3501_Seguridad.pdf",
        "mant_desc": "Desinfeccion USUARIO1-3501: FAHConsole resource hijacking, purge HKLM Run, desinstalacion WinZip, CPU desbloqueada 1.54->3.28GHz.",
        "fecha_hora": "2026-09-04 12:00:00",
    },
    # --- NUEVOS 2026-09-18/16/17 (sin modificar existentes) ---
    {
        "codigo_activo": "PC-0005",
        "numero_serie": "PC-0005",
        "tipo": "Desktop",
        "marca": "Intel",
        "modelo": "i7-12700 16GB (2x8GB Kingston 3200MHz) - ADATA SU650 1TB + WD Green SN3000 500GB + VendorCo 53GB",
        "especificaciones": "Windows 11 Pro 10.0.26200. CPU i7-12700 12gen uso 0% sin throttling uptime 1min. RAM 16GB (2x8GB Kingston 3200MHz dual-channel) 45% uso disp 8.65GB sin WHEA. Almacenamiento ADATA SU650 953GB + WD Green 465GB + VendorCo 53GB SMART Healthy. GPU Intel UHD 770 1920x1080 60Hz VRAM 2048MB. Red 2x TP-Link USB Wi-Fi 390Mbps (192.0.2.10) + 866Mbps (192.0.2.11) ping 1.1.1.1/8.8.8.8 OK. Defender 4.18.26080.4 firmas 2026-09-18. Verificacion preventiva 18/09 17:00 sin incidencias, C: 9.7% libre.",
        "valor_compra": 0,
        "proveedor": "No especificado",
        "ubicacion": "Comunicacion",
        "asignado_a": "Comunicacion",
        "fecha_compra": "2026-09-18",
        "estado": "activo",
        "pdf": OUTPUT / "Informe_Tecnico_Comunicacion_PC-0005_2026-09-18.pdf",
        "mant_desc": "Verificacion preventiva PC-0005 18/09/2026: i7-12700 16GB dual, doble SSD Healthy, red dual-band OK, Defender vigente, 0 WHEA. C: 9.7% libre, D Respaldos 90.9% libre. Apto uso continuo.",
        "fecha_hora": "2026-09-18 17:00:00",
    },
    {
        "codigo_activo": "PC-0006",
        "numero_serie": "PC-0006",
        "tipo": "Desktop",
        "marca": "Intel",
        "modelo": "i5-14400 16GB (1x16GB Mushkin 3200MHz) - KINGSTON SNV2S500G 500GB NVMe + VendorCo 53GB",
        "especificaciones": "Windows 11 Pro 10.0.26200. CPU i5-14400 6P+4E uso 1% perf 67% sin throttling. RAM 16GB 1x16GB Mushkin 38.6% uso disp 9.7GB sin WHEA. Storage KINGSTON SNV2S500G 464GB + VendorCo 53GB SMART Healthy C: 1.4% libre (6.39GB). GPU Intel UHD 730 1600x900 60Hz VRAM 1024MB. Red TP-Link Wi-Fi 2 585Mbps MAC 00:00:5E:00:53:02 IP 192.0.2.12 ping OK. Defender 4.18.26080.4 firmas 2026-09-18. 23 eventos menores. Auditoria preventiva 16:55 sin fallas criticas.",
        "valor_compra": 0,
        "proveedor": "No especificado",
        "ubicacion": "Comunicacion",
        "asignado_a": "Comunicacion",
        "fecha_compra": "2026-09-18",
        "estado": "activo",
        "pdf": OUTPUT / "Informe_Tecnico_Comunicacion_PC-0006_2026-09-18.pdf",
        "mant_desc": "Verificacion preventiva PC-0006 18/09/2026: i5-14400 16GB, NVMe Healthy, Wi-Fi 585Mbps OK, Defender vigente, 0 WHEA. C: 1.4% libre requiere liberar espacio, 2 updates pendientes. Buenas condiciones.",
        "fecha_hora": "2026-09-18 16:55:00",
    },
    {
        "codigo_activo": "PC-0007",
        "numero_serie": "PC-0007",
        "tipo": "Desktop",
        "marca": "Intel",
        "modelo": "Core2 Duo E7500 4GB (2x2GB DDR2 800MHz) - SSD 119GB + MAXTOR 232GB + VendorCo 53GB",
        "especificaciones": "Windows 10 Pro 22H2 19045 G41 Express + Intel HD GMA. CPU E7500 2.93GHz perf 91% OK. RAM 4GB 59.3% uso disp 1.61GB sin WHEA. SMART Healthy: SSD 119GB C:71.7% libre + MAXTOR 232GB D:99.9% libre + VendorCo 53GB. GPU G41 1024x768 60Hz driver 8.15.10.2702. Red TP-Link 300Mbps IP 192.0.2.13 ping 1.1.1.1/8.8.8.8 OK. Mantenimiento preventivo Sede E 16/09/2026 limpieza polvo conductos/ventilador, Wi-Fi recolocado. 2 mismatch autoarranque + 1 WMI sospechosa sin IOC.",
        "valor_compra": 0,
        "proveedor": "No especificado",
        "ubicacion": "Sede E",
        "asignado_a": "Sede E",
        "fecha_compra": "2026-09-16",
        "estado": "activo",
        "pdf": OUTPUT / "Informe_Tecnico_Sede_E_2026-09-16.pdf",
        "mant_desc": "Mantenimiento preventivo Sede E PC-0007 16/09/2026 16:05: recien reiniciado 2min, limpieza fisico conductos/ventilador, Wi-Fi 300Mbps OK, SMART Healthy, 2 mismatch corregibles. Operativo.",
        "fecha_hora": "2026-09-16 16:05:00",
    },
    {
        "codigo_activo": "PC-0008",
        "numero_serie": "PC-0008",
        "tipo": "Desktop",
        "marca": "Intel",
        "modelo": "Core2 Duo E7500 4GB DDR2 800MHz - SSD 119GB + SAMSUNG 298GB",
        "especificaciones": "Windows 10 Pro 22H2 G41. CPU E7500 perf 56% THROTTLING - revisar pasta termica/ventilador (polvo). RAM 71.7% uso disp 1.07GB. SSD 119GB C:72.3% + SAMSUNG 298GB G:99.9% Healthy. Red TP-Link IP 192.0.2.14 ping OK. Uptime 89d 4h reinicio pendiente. Seguridad: puertos 445/135 expuestos, Defender firma 2026-06-09 (99d) desactualizada, ScreenSaver sin secure, Equipo Soporte sin password. 22 phantom. Sede E 15:46.",
        "valor_compra": 0,
        "proveedor": "No especificado",
        "ubicacion": "Sede E",
        "asignado_a": "Sede E",
        "fecha_compra": "2026-09-16",
        "estado": "en_mantenimiento",
        "pdf": OUTPUT / "Informe_Tecnico_Sede_E_2026-09-16.pdf",
        "mant_desc": "Mant. preventivo Sede E PC-0008 15:46: E7500 throttling 56% por polvo, 89d uptime, 3 puertos criticos 445/135, Defender 99d desactualizado, bloqueo pantalla sin GPO. Requiere pasta termica + hardening.",
        "fecha_hora": "2026-09-16 15:46:00",
    },
    {
        "codigo_activo": "PC-0009",
        "numero_serie": "PC-0009",
        "tipo": "Desktop",
        "marca": "Intel",
        "modelo": "Core2 Duo E7500 4GB DDR2 667MHz - VendorCo 53GB + MAXTOR 232GB + SSD 119GB",
        "especificaciones": "Windows 10 Pro 22H2 G41. CPU E7500 perf 92% OK. RAM 4GB 667MHz 81.3% uso disp 0.79GB presion. SMART Healthy VendorCo 53 + MAXTOR 232 D:99.9% + SSD 119 C:70.6%. Red TP-Link 144.4Mbps ping OK. GPU G41 1024x768. Seguridad puertos 445/135, Defender 97d desactualizado 2026-06-11, cuenta Equipo Soporte sin pwd. Sede E 15:56.",
        "valor_compra": 0,
        "proveedor": "No especificado",
        "ubicacion": "Sede E",
        "asignado_a": "Sede E",
        "fecha_compra": "2026-09-16",
        "estado": "activo",
        "pdf": OUTPUT / "Informe_Tecnico_Sede_E_2026-09-16.pdf",
        "mant_desc": "Mant. preventivo Sede E PC-0009 15:56: RAM 81.3% presion 0.79GB libre, 3 puertos criticos, Defender 97d. Limpieza fisico OK, Smart Healthy. Cerrar apps/evaluar RAM.",
        "fecha_hora": "2026-09-16 15:56:00",
    },
    {
        "codigo_activo": "PC-0010",
        "numero_serie": "PC-0010",
        "tipo": "Desktop",
        "marca": "Intel",
        "modelo": "Core2 Quad Q8400 4GB DDR2 800MHz - SSD 119GB + VendorCo 53GB + SAMSUNG 465GB",
        "especificaciones": "Windows 10 Pro 22H2 G41. CPU Q8400 Quad 2.66GHz perf 91% uso 25% OK unico quad. RAM 4GB 61.1% uso disp 1.52GB sin WHEA. SSD 119 C:72.7% + VendorCo 53 + SAMSUNG 465 D:99.9% Healthy. GPU G41 1366x768 59Hz unica HD. Red TP-Link 300Mbps 192.0.2.15 ping OK. Seguridad 3 puertos, firma 99d, 13-24 phantom. Auditoria linea base 13/08 incluida en Sede E 16/09.",
        "valor_compra": 0,
        "proveedor": "No especificado",
        "ubicacion": "Sede E",
        "asignado_a": "Sede E",
        "fecha_compra": "2026-08-13",
        "estado": "activo",
        "pdf": OUTPUT / "Informe_Tecnico_Sede_E_2026-09-16.pdf",
        "mant_desc": "Mant. preventivo Sede E PC-0010 (base 13/08): Q8400 Quad perf 91% OK, 4GB, triple disco Healthy, Wi-Fi 300Mbps OK, 3 puertos criticos, firma 99d. Re-auditar 16/09 para homogenizar.",
        "fecha_hora": "2026-08-13 13:41:00",
    },
    {
        "codigo_activo": "PC-0011",
        "numero_serie": "PC-0011",
        "tipo": "Laptop",
        "marca": "Intel",
        "modelo": "KINGSTON SA400S37480G 447GB - 8GB DDR4 2400MHz - Intel UHD 620 + AMD R7 M460",
        "especificaciones": "Windows 11 Finanzas Sede C 17/09/2026 16:02. Laptop (codigo PC-0011) KINGSTON SA400S37480G 447GB SMART Healthy C:292GB 58.7% E:88GB 76.8%. RAM 8GB DDR4 2400MHz OK. GPU Intel UHD 620 + AMD R7 M460 1920x1080. Red TP-Link Nano 433Mbps. Office 16.0.14334.20906 LTSC actualizado. Sin WHEA sin updates. Falla portapapeles: EXCEL PID 19036 vacia clipboard 0.9-1.3s tras copia por hook Kaspersky Safe Money / PDFMaker COM activo.",
        "valor_compra": 0,
        "proveedor": "No especificado",
        "ubicacion": "Sede C",
        "asignado_a": "Finanzas",
        "fecha_compra": "2026-09-17",
        "estado": "en_mantenimiento",
        "pdf": OUTPUT / "Informe_Tecnico_Sede_C_PC-0011_2026-09-17.pdf",
        "mant_desc": "Diagnostico portapapeles Sede C PC-0011 17/09/2026: EXCEL vacia portapapeles 1.25s tras copia (Monitor-Portapapeles ps1), causa probable Kaspersky Safe Money hook + PDFMaker LoadBehavior 3. Equipo operativo resto OK.",
        "fecha_hora": "2026-09-17 16:00:00",
    },
    {
        "codigo_activo": "ORG-SEDE-A-L4150",
        "numero_serie": "SN-0008",
        "tipo": "Impresora",
        "marca": "Epson",
        "modelo": "EcoTank L4150",
        "especificaciones": "Sede A - Epson L4150 Wi-Fi. Falla post-atasco desconexion total red todos PCs Sede A. Restablecida 18/09 09:30-10:45 via Epson Checker + cambio host/mDNS + reinstalacion 1x1 eliminando driver defectuoso (Administrador dispositivos). Tinta cian 3/5 60% consumo diploma gramaje alto 5min/hoja, resto 4/5. Almohadillas revision agendada.",
        "valor_compra": 0,
        "proveedor": "No especificado",
        "ubicacion": "Sede A",
        "asignado_a": "Sede A",
        "fecha_compra": "2026-09-18",
        "estado": "activo",
        "pdf": OUTPUT / "Informe_Tecnico_ORG-SEDE-A-L4150_2026-09-18.pdf",
        "mant_desc": "Soporte correctivo L4150 Sede A 18/09 09:30-10:45: atasco -> desconexion masiva, diagnostic Epson Checker, renombrado host/mDNS, reinstalacion por PC, validacion diploma 5min/hoja. Cian 3/5 agendar recarga + almohadillas.",
        "fecha_hora": "2026-09-18 09:30:00",
    },
]

def get_dispositivos():
    r = requests.get(f"{API}/dispositivos", headers=auth_headers(), timeout=10)
    r.raise_for_status()
    return r.json().get("dispositivos", [])

def ensure_pdf_copied(src: pathlib.Path):
    if not src.exists():
        print(f"WARN pdf no existe: {src}")
        return None
    dst = UPLOAD_DST / src.name
    # copiar si no existe o tamaño difiere
    if not dst.exists() or dst.stat().st_size != src.stat().st_size:
        shutil.copy2(src, dst)
        print(f"  PDF copiado: {src.name} -> {dst}")
    else:
        print(f"  PDF ya existe: {dst}")
    # API lo sirve como /uploads/pdf/<name>
    return f"/uploads/pdf/{src.name}"

def main():
    if not INVENTARIO_PASSWORD:
        sys.exit("ERROR: define la variable de entorno INVENTARIO_PASSWORD antes de ejecutar el loader.")
    existentes = get_dispositivos()
    idx = {d["codigo_activo"]: d for d in existentes}
    print(f"Existentes: {len(existentes)}")
    for c in existentes:
        print(f" - {c['codigo_activo']} id={c['id']} estado={c['estado']}")

    for disp in dispositivos:
        codigo = disp["codigo_activo"]
        pdf_path = disp.pop("pdf")
        mant_desc = disp.pop("mant_desc")
        fecha_hora = disp.pop("fecha_hora")
        motivo_baja = disp.pop("motivo_baja", None)

        print(f"\n=== {codigo} ===")
        disp_id = None
        if codigo in idx:
            disp_id = idx[codigo]["id"]
            print(f"Ya existe, id={disp_id}, se verificará mantenimiento")
            # actualizar especificaciones si hace falta (PATCH)
            try:
                # opcional PUT para sincronizar especificaciones
                pass
            except Exception as e:
                print(f"  update warn: {e}")
        else:
            # crear
            payload = {k: v for k, v in disp.items() if v is not None}
            # api espera asignado_a nullable
            print(f"Creando {codigo} ... payload={json.dumps(payload, ensure_ascii=False)}")
            r = requests.post(f"{API}/dispositivos", json=payload, headers=auth_headers(), timeout=10)
            if r.status_code != 201:
                print(f"ERROR crear {codigo}: {r.status_code} {r.text}")
                continue
            disp_id = r.json().get("id")
            print(f"Creado {codigo} -> {disp_id}")
            # si estado es dado_de_baja, aplicar baja
            if disp.get("estado") == "dado_de_baja" and motivo_baja:
                rb = requests.patch(f"{API}/dispositivos/{disp_id}/baja", json={"motivo_baja": motivo_baja}, headers=auth_headers(), timeout=10)
                print(f"  Baja aplicada: {rb.status_code} {rb.text}")

        # asegurar pdf copiado
        url_pdf = ensure_pdf_copied(pdf_path) if pdf_path else None

        # verificar mantenimientos existentes
        rm = requests.get(f"{API}/mantenimientos", params={"dispositivo_id": disp_id}, headers=auth_headers(), timeout=10)
        rm.raise_for_status()
        mantenimientos = rm.json().get("mantenimientos", [])
        # si ya existe uno con misma descripcion (contiene codigo), skip
        ya_tiene = any(codigo in (m.get("descripcion") or "") for m in mantenimientos)
        if ya_tiene and url_pdf and any(m.get("url_pdf")==url_pdf for m in mantenimientos):
            print(f"  Mantenimiento ya existe para {codigo}, skip")
            continue
        if ya_tiene and not url_pdf:
            print(f"  Mantenimiento ya existe (sin pdf) skip")
            continue

        # crear mantenimiento con PDF upload si hay pdf
        if pdf_path and pdf_path.exists() and url_pdf:
            # usar multipart con pdf
            print(f"  Creando mantenimiento con PDF {pdf_path.name}")
            with open(pdf_path, "rb") as f:
                files = {"pdf": (pdf_path.name, f, "application/pdf")}
                data = {
                    "dispositivo_id": disp_id,
                    "realizado_por": "Técnico Responsable",
                    "descripcion": f"{codigo}: {mant_desc}",
                    "costo": "0",
                    "fecha_hora": fecha_hora,
                }
                r2 = requests.post(f"{API}/mantenimientos", data=data, files=files, headers=auth_headers(), timeout=30)
                print(f"    -> {r2.status_code} {r2.text[:500]}")
                if r2.status_code not in (201,200):
                    # fallback JSON con url_pdf
                    print("    Fallback JSON con url_pdf")
                    r2 = requests.post(f"{API}/mantenimientos", json={
                        "dispositivo_id": disp_id,
                        "realizado_por": "Técnico Responsable",
                        "descripcion": f"{codigo}: {mant_desc}",
                        "costo": 0,
                        "fecha_hora": fecha_hora,
                        "url_pdf": url_pdf
                    }, headers=auth_headers(), timeout=10)
                    print(f"    fallback -> {r2.status_code} {r2.text[:500]}")
        else:
            print(f"  Creando mantenimiento JSON sin PDF")
            r2 = requests.post(f"{API}/mantenimientos", json={
                "dispositivo_id": disp_id,
                "realizado_por": "Técnico Responsable",
                "descripcion": f"{codigo}: {mant_desc}",
                "costo": 0,
                "fecha_hora": fecha_hora,
                "url_pdf": url_pdf
            }, headers=auth_headers(), timeout=10)
            print(f"    -> {r2.status_code} {r2.text[:500]}")

        time.sleep(0.2)

    # resumen final
    print("\n=== RESUMEN FINAL ===")
    final = get_dispositivos()
    print(json.dumps(final, indent=2, ensure_ascii=False))
    for d in final:
        rm = requests.get(f"{API}/mantenimientos", params={"dispositivo_id": d["id"]}, headers=auth_headers(), timeout=10).json().get("mantenimientos", [])
        print(f"{d['codigo_activo']}: {len(rm)} mantenimientos")
        for m in rm:
            print(f"  - {m['fecha_hora']} | {m['descripcion'][:80]} | pdf={m['url_pdf']}")

if __name__ == "__main__":
    main()
