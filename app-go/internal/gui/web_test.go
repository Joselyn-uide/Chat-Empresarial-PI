package gui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// La página solo debe responder a este equipo y con la clave de la ejecución.
func TestServidorWebSoloLocalYConClave(t *testing.T) {
	s, err := NewServidorWeb(Configuracion{IP: "127.0.0.1", Puerto: "8080"})
	if err != nil {
		t.Fatal(err)
	}
	rutas := s.Rutas()

	pedir := func(metodo, url, host, clave string) int {
		r := httptest.NewRequest(metodo, url, strings.NewReader("{}"))
		r.Host = host
		if clave != "" {
			r.Header.Set("X-JJD-Clave", clave)
		}
		w := httptest.NewRecorder()
		rutas.ServeHTTP(w, r)
		return w.Code
	}

	if c := pedir(http.MethodGet, "/", "127.0.0.1:8090", ""); c != http.StatusOK {
		t.Errorf("la página principal respondió %d", c)
	}
	if c := pedir(http.MethodGet, "/", "pagina-mala.com", ""); c != http.StatusForbidden {
		t.Errorf("un Host externo debería dar 403 y dio %d", c)
	}
	if c := pedir(http.MethodPost, "/api/enviar", "127.0.0.1:8090", ""); c != http.StatusForbidden {
		t.Errorf("sin clave debería dar 403 y dio %d", c)
	}
	if c := pedir(http.MethodPost, "/api/enviar", "127.0.0.1:8090", s.clave); c != http.StatusBadRequest {
		t.Errorf("con clave pero sin sesión debería dar 400 y dio %d", c)
	}
	if c := pedir(http.MethodGet, "/api/enviar", "127.0.0.1:8090", s.clave); c != http.StatusMethodNotAllowed {
		t.Errorf("GET en un botón debería dar 405 y dio %d", c)
	}
}
