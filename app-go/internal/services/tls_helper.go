package services

import (
	"crypto/tls"
	"net/http"
	"os"
	"strings"
	"time"
)

func tlsSkipVerify() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("TLS_SKIP_VERIFY")))
	return v == "1" || v == "true" || v == "yes"
}

func socketTLSEnabled() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("TLS_SOCKET")))
	return v == "1" || v == "true" || v == "yes"
}

// NuevoClienteHTTP devuelve un *http.Client preparado para HTTP o HTTPS (TLS).
func NuevoClienteHTTP(baseURL string, timeout time.Duration) *http.Client {
	usarTLS := strings.HasPrefix(strings.ToLower(strings.TrimSpace(baseURL)), "https://") || tlsSkipVerify()
	if !usarTLS {
		return &http.Client{Timeout: timeout}
	}
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: tlsSkipVerify() || strings.HasPrefix(strings.ToLower(strings.TrimSpace(baseURL)), "https://"),
			MinVersion:         tls.VersionTLS12,
		},
	}
	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
	}
}

// ConfigTLSClienteSocket devuelve la configuración TLS para el socket del chat si está activa.
func ConfigTLSClienteSocket() *tls.Config {
	if !socketTLSEnabled() && !tlsSkipVerify() {
		return nil
	}
	return &tls.Config{
		InsecureSkipVerify: true,
		MinVersion:         tls.VersionTLS12,
	}
}
