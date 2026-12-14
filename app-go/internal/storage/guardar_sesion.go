package storage

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// GuardarSesion guarda el historial con el nombre del usuario y la fecha,
// dentro de la carpeta data/. Si el administrador definió HISTORIAL_CLAVE,
// lo guarda cifrado con AES-256; si no, lo guarda en JSON normal.
// La usan el cliente de consola y la interfaz gráfica, así la regla está en un solo lugar.
// Devuelve la ruta del archivo y si quedó cifrado.
func GuardarSesion(h *Historial, usuario string) (string, bool, error) {
	if h == nil {
		return "", false, errors.New("no hay historial para guardar")
	}
	usuario = strings.TrimSpace(usuario)
	if usuario == "" {
		return "", false, errors.New("falta el nombre del usuario")
	}

	ruta := fmt.Sprintf("data/historial_%s_%s.json", usuario, time.Now().Format("20060102_150405"))
	if clave := os.Getenv("HISTORIAL_CLAVE"); clave != "" {
		ruta += ".enc"
		return ruta, true, h.GuardarCifrado(ruta, clave)
	}
	return ruta, false, h.GuardarJSON(ruta)
}
