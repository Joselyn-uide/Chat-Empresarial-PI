package gui

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"chat-empresarial/internal/services"
)

//go:embed web/index.html
var archivos embed.FS

// Configuracion son los valores que la página muestra ya llenos en el inicio de sesión.
type Configuracion struct {
	URLAuth string `json:"auth"`
	IP      string `json:"ip"`
	Puerto  string `json:"puerto"`
	Cifrado bool   `json:"cifrado"`
	Version string `json:"version"`
}

// ServidorWeb atiende la página y sus botones. Solo escucha en 127.0.0.1,
// así nadie de la red puede usar la sesión abierta en este equipo.
type ServidorWeb struct {
	app     *Aplicacion
	difusor *Difusor
	config  Configuracion
	clave   string // número aleatorio por ejecución; la página lo manda en cada petición
	pagina  []byte
}

// NewServidorWeb es el constructor. Genera la clave de esta ejecución.
func NewServidorWeb(config Configuracion) (*ServidorWeb, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return nil, fmt.Errorf("no se pudo generar la clave de la interfaz: %w", err)
	}
	pagina, err := archivos.ReadFile("web/index.html")
	if err != nil {
		return nil, err
	}
	difusor := NewDifusor()
	s := &ServidorWeb{
		app:     NewAplicacion(difusor),
		difusor: difusor,
		config:  config,
		clave:   hex.EncodeToString(b),
	}
	s.pagina = []byte(strings.Replace(string(pagina), "__CLAVE_INTERFAZ__", s.clave, 1))
	return s, nil
}

// Rutas arma el enrutador con todas las direcciones de la página.
func (s *ServidorWeb) Rutas() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("/", s.inicio)
	m.HandleFunc("/api/config", s.protegido(http.MethodGet, s.verConfig))
	m.HandleFunc("/api/eventos", s.eventos)
	m.HandleFunc("/api/login", s.protegido(http.MethodPost, s.login))
	m.HandleFunc("/api/registro", s.protegido(http.MethodPost, s.registro))
	m.HandleFunc("/api/perfil", s.protegido(http.MethodGet, s.verPerfil))
	m.HandleFunc("/api/enviar", s.protegido(http.MethodPost, s.enviar))
	m.HandleFunc("/api/comando", s.protegido(http.MethodPost, s.comando))
	m.HandleFunc("/api/historial", s.protegido(http.MethodPost, s.guardarHistorial))
	m.HandleFunc("/api/admin/crear", s.protegido(http.MethodPost, s.crearCuenta))
	m.HandleFunc("/api/salir", s.protegido(http.MethodPost, s.salir))
	return s.soloLocal(m)
}

// CerrarSesion se usa al apagar el programa, para avisar SALIR al servidor.
func (s *ServidorWeb) CerrarSesion() error { return s.app.CerrarSesion() }

// soloLocal rechaza peticiones que no vengan escritas para 127.0.0.1 o localhost.
// Esto evita que una página de internet use la interfaz con un truco de DNS.
func (s *ServidorWeb) soloLocal(siguiente http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if host != "127.0.0.1" && host != "localhost" {
			http.Error(w, "solo se permite desde este equipo", http.StatusForbidden)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		siguiente.ServeHTTP(w, r)
	})
}

// protegido revisa el método y la clave de esta ejecución antes de atender un botón.
func (s *ServidorWeb) protegido(metodo string, f http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != metodo {
			http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
			return
		}
		if r.Header.Get("X-JJD-Clave") != s.clave {
			http.Error(w, "clave de la interfaz inválida", http.StatusForbidden)
			return
		}
		f(w, r)
	}
}

func (s *ServidorWeb) inicio(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(s.pagina)
}

func (s *ServidorWeb) verConfig(w http.ResponseWriter, _ *http.Request) {
	responder(w, http.StatusOK, s.config)
}

// eventos mantiene abierta la conexión con la página (Server-Sent Events)
// y le manda cada evento apenas llega del servidor del chat.
func (s *ServidorWeb) eventos(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("clave") != s.clave {
		http.Error(w, "clave de la interfaz inválida", http.StatusForbidden)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "el navegador no admite eventos", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch, anteriores := s.difusor.Suscribir()
	defer s.difusor.Cancelar(ch)

	escribir := func(ev Evento) bool {
		datos, err := json.Marshal(ev)
		if err != nil {
			return true
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", datos); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}
	for _, ev := range anteriores {
		if !escribir(ev) {
			return
		}
	}

	latido := time.NewTicker(20 * time.Second)
	defer latido.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev, abierto := <-ch:
			if !abierto || !escribir(ev) {
				return
			}
		case <-latido.C:
			if _, err := fmt.Fprint(w, ": latido\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (s *ServidorWeb) login(w http.ResponseWriter, r *http.Request) {
	var d DatosLogin
	if !leerJSON(w, r, &d) {
		return
	}
	perfil, err := s.app.IniciarSesion(d)
	if err != nil {
		codigo := "error"
		switch {
		case errors.Is(err, services.ErrDemasiadosIntentos):
			codigo = "bloqueado"
		case errors.Is(err, services.ErrAuthNoDisponible):
			codigo = "auth_caida"
		case errors.Is(err, ErrServidorLleno):
			codigo = "servidor_lleno"
		case strings.Contains(err.Error(), "no se pudo conectar"):
			codigo = "sin_servidor"
		}
		responder(w, http.StatusBadRequest, map[string]string{"error": err.Error(), "codigo": codigo})
		return
	}
	responder(w, http.StatusOK, perfil)
}

func (s *ServidorWeb) registro(w http.ResponseWriter, r *http.Request) {
	var d struct {
		URLAuth string `json:"auth"`
		Usuario string `json:"usuario"`
		Clave   string `json:"clave"`
	}
	if !leerJSON(w, r, &d) {
		return
	}
	res, err := services.RegistrarCuenta(d.URLAuth, d.Usuario, d.Clave)
	if err != nil {
		responderError(w, err)
		return
	}
	responder(w, http.StatusCreated, res)
}

func (s *ServidorWeb) verPerfil(w http.ResponseWriter, _ *http.Request) {
	perfil, err := s.app.Perfil()
	if err != nil {
		responderError(w, err)
		return
	}
	responder(w, http.StatusOK, perfil)
}

func (s *ServidorWeb) enviar(w http.ResponseWriter, r *http.Request) {
	var d struct {
		Texto string `json:"texto"`
		Para  string `json:"para"`
	}
	if !leerJSON(w, r, &d) {
		return
	}
	if err := s.app.Enviar(d.Texto, d.Para); err != nil {
		responderError(w, err)
		return
	}
	responder(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *ServidorWeb) comando(w http.ResponseWriter, r *http.Request) {
	var d struct {
		Nombre string `json:"nombre"`
		Valor  string `json:"valor"`
	}
	if !leerJSON(w, r, &d) {
		return
	}
	if err := s.app.Comando(d.Nombre, d.Valor); err != nil {
		responderError(w, err)
		return
	}
	responder(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *ServidorWeb) guardarHistorial(w http.ResponseWriter, _ *http.Request) {
	ruta, cifrado, err := s.app.GuardarHistorial()
	if err != nil {
		responderError(w, err)
		return
	}
	responder(w, http.StatusOK, map[string]any{"ruta": ruta, "cifrado": cifrado})
}

func (s *ServidorWeb) crearCuenta(w http.ResponseWriter, r *http.Request) {
	var d struct {
		Usuario string `json:"usuario"`
		Clave   string `json:"clave"`
		Rol     string `json:"rol"`
	}
	if !leerJSON(w, r, &d) {
		return
	}
	res, err := s.app.CrearCuenta(d.Usuario, d.Clave, d.Rol)
	if err != nil {
		responderError(w, err)
		return
	}
	responder(w, http.StatusCreated, res)
}

func (s *ServidorWeb) salir(w http.ResponseWriter, _ *http.Request) {
	if err := s.app.CerrarSesion(); err != nil {
		responderError(w, err)
		return
	}
	responder(w, http.StatusOK, map[string]bool{"ok": true})
}

// leerJSON lee el cuerpo de la petición con un límite de tamaño.
func leerJSON(w http.ResponseWriter, r *http.Request, destino any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	if err := json.NewDecoder(r.Body).Decode(destino); err != nil {
		responder(w, http.StatusBadRequest, map[string]string{"error": "datos inválidos"})
		return false
	}
	return true
}

func responder(w http.ResponseWriter, estado int, datos any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(estado)
	_ = json.NewEncoder(w).Encode(datos)
}

func responderError(w http.ResponseWriter, err error) {
	codigo := "error"
	if errors.Is(err, services.ErrAuthNoDisponible) {
		codigo = "auth_caida"
	}
	if errors.Is(err, ErrSinSesion) {
		codigo = "sin_sesion"
	}
	responder(w, http.StatusBadRequest, map[string]string{"error": err.Error(), "codigo": codigo})
}
