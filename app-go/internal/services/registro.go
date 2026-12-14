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

// ResultadoRegistro es lo que responde FastAPI cuando crea una cuenta.
// TotpSecreto solo llega una vez: el usuario lo guarda en su app de códigos.
type ResultadoRegistro struct {
	Mensaje     string `json:"mensaje"`
	Rol         string `json:"rol"`
	DosFactores bool   `json:"2fa_habilitado"`
	TotpSecreto string `json:"totp_secret"`
}

// RegistrarCuenta crea una cuenta nueva con POST /register.
// FastAPI siempre la crea como Empleado: nadie puede darse el rol Administrador.
func RegistrarCuenta(baseURL, usuario, clave string) (*ResultadoRegistro, error) {
	return crearCuenta(baseURL, "/register", "", usuario, clave, "Empleado")
}

// CrearCuentaAdmin crea una cuenta con POST /admin/usuarios/crear.
// Necesita el token de un Administrador; FastAPI responde 403 si el rol no alcanza.
func CrearCuentaAdmin(baseURL, tokenAdmin, usuario, clave, rol string) (*ResultadoRegistro, error) {
	if strings.TrimSpace(tokenAdmin) == "" {
		return nil, errors.New("se necesita la sesión de un Administrador")
	}
	return crearCuenta(baseURL, "/admin/usuarios/crear", tokenAdmin, usuario, clave, rol)
}

// crearCuenta es el método privado que comparten los dos registros.
func crearCuenta(baseURL, ruta, token, usuario, clave, rol string) (*ResultadoRegistro, error) {
	usuario, err := ValidarUsuario(usuario)
	if err != nil {
		return nil, err
	}
	if len(clave) < 6 {
		return nil, errors.New("la contraseña debe tener al menos 6 caracteres")
	}

	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = "http://127.0.0.1:8000"
	}
	cuerpo, err := json.Marshal(map[string]any{
		"username":      usuario,
		"password":      clave,
		"rol":           rol,
		"habilitar_2fa": true,
	})
	if err != nil {
		return nil, fmt.Errorf("error preparando el registro: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, baseURL+ruta, bytes.NewBuffer(cuerpo))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))
	}

	resp, err := NuevoClienteHTTP(baseURL, 5*time.Second).Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w (%s): %v", ErrAuthNoDisponible, baseURL, err)
	}
	defer resp.Body.Close()
	datos, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		var detalle errorAPI
		_ = json.Unmarshal(datos, &detalle)
		if detalle.Detail != "" {
			return nil, fmt.Errorf("registro rechazado (HTTP %d): %s", resp.StatusCode, detalle.Detail)
		}
		return nil, fmt.Errorf("registro rechazado (HTTP %d)", resp.StatusCode)
	}

	var res ResultadoRegistro
	if err := json.Unmarshal(datos, &res); err != nil {
		return nil, fmt.Errorf("respuesta inválida del registro: %w", err)
	}
	return &res, nil
}
