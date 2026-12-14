package services

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type ResultadoLogin struct {
	Mensaje  string `json:"mensaje"`
	Username string `json:"username"`
	Rol      string `json:"rol"`
	Token    string `json:"token"`
}

// Errores propios para que quien llame pueda reaccionar con errors.Is
// (por ejemplo, la interfaz gráfica muestra la pantalla de bloqueo con el 429).
var (
	ErrDemasiadosIntentos = errors.New("demasiados intentos de inicio de sesión (HTTP 429)")
	ErrAuthNoDisponible   = errors.New("el servicio de autenticación no responde")
)

type errorAPI struct {
	Detail string `json:"detail"`
}

// AutenticarFastAPI envía usuario, contraseña y código TOTP opcional a /login
func AutenticarFastAPI(baseURL, username, password, totpCode string) (*ResultadoLogin, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = "http://127.0.0.1:8000"
	}

	payload := map[string]any{
		"username": strings.TrimSpace(username),
		"password": password,
	}
	totpLimpio := strings.TrimSpace(totpCode)
	if totpLimpio != "" {
		payload["totp_code"] = totpLimpio
	}

	cuerpo, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("error preparando solicitud de login: %w", err)
	}

	clienteHTTP := NuevoClienteHTTP(baseURL, 5*time.Second)
	resp, err := clienteHTTP.Post(baseURL+"/login", "application/json", bytes.NewBuffer(cuerpo))
	if err != nil {
		return nil, fmt.Errorf("%w (%s): %v", ErrAuthNoDisponible, baseURL, err)
	}
	defer resp.Body.Close()

	bodyBytes, _ := io.ReadAll(resp.Body)

	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, ErrDemasiadosIntentos
	}
	if resp.StatusCode != http.StatusOK {
		var detalle errorAPI
		_ = json.Unmarshal(bodyBytes, &detalle)
		if detalle.Detail != "" {
			return nil, fmt.Errorf("autenticación rechazada (HTTP %d): %s", resp.StatusCode, detalle.Detail)
		}
		return nil, fmt.Errorf("autenticación rechazada (HTTP %d)", resp.StatusCode)
	}

	var res ResultadoLogin
	if err := json.Unmarshal(bodyBytes, &res); err != nil {
		return nil, fmt.Errorf("respuesta inválida del servicio de autenticación: %w", err)
	}
	if strings.TrimSpace(res.Token) == "" {
		return nil, errors.New("el servicio de autenticación no devolvió un token válido")
	}

	return &res, nil
}
