package services

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// RegistroAuditoria es una línea del registro de accesos que guarda FastAPI.
// Las etiquetas json coinciden con los campos de auditoria_accesos.json.
type RegistroAuditoria struct {
	FechaUTC  string `json:"timestamp_utc"`
	Usuario   string `json:"username"`
	IP        string `json:"ip"`
	Resultado string `json:"resultado"`
	Detalle   string `json:"detalle"`
}

type respuestaAuditoria struct {
	Registros []RegistroAuditoria `json:"registros"`
}

// Hora devuelve la fecha del registro en la hora local, o el texto original si no se puede leer.
func (r RegistroAuditoria) Hora() string {
	t, err := time.Parse(time.RFC3339Nano, r.FechaUTC)
	if err != nil {
		return r.FechaUTC
	}
	return t.Local().Format("2006-01-02 15:04")
}

// ConsultarAuditoria pide a FastAPI el registro de accesos. Solo funciona con el
// token de un Administrador: FastAPI responde 403 a cualquier otro rol.
func ConsultarAuditoria(baseURL, token string) ([]RegistroAuditoria, error) {
	url := strings.TrimRight(strings.TrimSpace(baseURL), "/") + "/admin/auditoria"
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))

	resp, err := NuevoClienteHTTP(url, 3*time.Second).Do(req)
	if err != nil {
		return nil, fmt.Errorf("no se pudo consultar la auditoría: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("FastAPI rechazó la consulta de auditoría (HTTP %d)", resp.StatusCode)
	}

	var datos respuestaAuditoria
	if err := json.NewDecoder(resp.Body).Decode(&datos); err != nil {
		return nil, fmt.Errorf("respuesta de auditoría inválida: %w", err)
	}
	return datos.Registros, nil
}

// FallidosRecientes filtra los intentos RECHAZADO y devuelve los últimos n, del más nuevo al más viejo.
func FallidosRecientes(registros []RegistroAuditoria, n int) []RegistroAuditoria {
	lista := make([]RegistroAuditoria, 0, n)
	for i := len(registros) - 1; i >= 0 && len(lista) < n; i-- {
		if registros[i].Resultado == "RECHAZADO" {
			lista = append(lista, registros[i])
		}
	}
	return lista
}
