package services

import (
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"os"
	"strings"
	"time"
)

// activo revisa si una variable de entorno está encendida (1, true o yes).
func activo(nombre string) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(nombre)))
	return v == "1" || v == "true" || v == "yes"
}

// configTLS arma la configuración TLS común del cliente HTTP y del socket.
// Por defecto SÍ se verifica el certificado del servidor. Si usamos un
// certificado propio (autofirmado), indicamos su ruta en TLS_CA_FILE.
// TLS_SKIP_VERIFY=1 solo debe usarse en pruebas locales.
func configTLS() *tls.Config {
	cfg := &tls.Config{
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: activo("TLS_SKIP_VERIFY"),
	}
	if ruta := strings.TrimSpace(os.Getenv("TLS_CA_FILE")); ruta != "" {
		if pem, err := os.ReadFile(ruta); err == nil {
			pool := x509.NewCertPool()
			if pool.AppendCertsFromPEM(pem) {
				cfg.RootCAs = pool
			}
		}
	}
	return cfg
}

// NuevoClienteHTTP devuelve un *http.Client preparado para HTTP o HTTPS (TLS).
func NuevoClienteHTTP(baseURL string, timeout time.Duration) *http.Client {
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(baseURL)), "https://") {
		return &http.Client{Timeout: timeout}
	}
	return &http.Client{
		Transport: &http.Transport{TLSClientConfig: configTLS()},
		Timeout:   timeout,
	}
}

// ConfigTLSClienteSocket devuelve la configuración TLS para el socket del chat
// si TLS_SOCKET=1; si no, devuelve nil y el cliente usa TCP normal.
func ConfigTLSClienteSocket() *tls.Config {
	if !activo("TLS_SOCKET") {
		return nil
	}
	return configTLS()
}
