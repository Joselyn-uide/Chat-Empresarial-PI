// Package gui
// En este paquete armamos la interfaz gráfica de JJD Chat. No cambia el protocolo:
// la interfaz usa el mismo ClienteChat que el cliente de consola y habla con el
// servidor por el mismo socket TCP (puerto 8080) y con FastAPI (puerto 8000).
// Lo nuevo es una pequeña página web que solo se abre en este equipo (127.0.0.1).
package gui

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Tipos de evento que entiende la página. Cada línea que manda el servidor
// se convierte en uno de estos tipos.
const (
	TipoConectado    = "conectado"
	TipoInfo         = "info"
	TipoMensaje      = "mensaje"
	TipoPrivado      = "privado"
	TipoEntra        = "entra"
	TipoSale         = "sale"
	TipoExpulsion    = "expulsion"
	TipoAnuncio      = "anuncio"
	TipoAnuncioOK    = "anuncio_ok"
	TipoAlerta       = "alerta"
	TipoDenegado     = "denegado"
	TipoError        = "error"
	TipoCanal        = "canal"
	TipoCanalInfo    = "canal_info"
	TipoConectados   = "conectados"
	TipoRecibido     = "recibido"
	TipoExpulsadoYo  = "expulsado"
	TipoPanel        = "panel"
	TipoOcupado      = "ocupado"
	TipoDespedida    = "despedida"
	TipoDesconectado = "desconectado"
	TipoSistema      = "sistema"
)

// Persona es un usuario conectado con su sede y VLAN, tal como la calcula el servidor.
type Persona struct {
	Usuario string `json:"usuario"`
	Sede    string `json:"sede"`
}

// Evento es lo que recibe la página por cada línea del servidor.
// Usamos etiquetas json con omitempty para mandar solo los campos que se usan.
type Evento struct {
	Tipo       string    `json:"tipo"`
	Hora       string    `json:"hora"`
	Autor      string    `json:"autor,omitempty"`
	Sede       string    `json:"sede,omitempty"`
	Canal      string    `json:"canal,omitempty"`
	Texto      string    `json:"texto,omitempty"`
	Destino    string    `json:"destino,omitempty"`
	Lista      []Persona `json:"lista,omitempty"`
	Lineas     []string  `json:"lineas,omitempty"`
	Conectados int       `json:"conectados,omitempty"`
	Acceso     bool      `json:"acceso,omitempty"`
	Actual     bool      `json:"actual,omitempty"`
}

// Expresiones que reconocen los formatos de internal/chat (destino.go, comandos.go, sala.go).
var (
	rePrivado   = regexp.MustCompile(`^\[privado de (.+?) · (.+?)\] (.*)$`)
	reMensaje   = regexp.MustCompile(`^(?:\[#([a-z0-9-]+)\] )?\[(.+?) · (.+?)\] (.*)$`)
	reEntra     = regexp.MustCompile(`^\*\*\* (.+?) · (.+?) se unió al chat \*\*\*$`)
	reSale      = regexp.MustCompile(`^\*\*\* (.+?) · (.+?) salió del chat \*\*\*$`)
	reExpulsion = regexp.MustCompile(`^\*\*\* (.+?) fue expulsado por un administrador \*\*\*$`)
	reAnuncio   = regexp.MustCompile(`^\*\*\* ANUNCIO de (.+?): (.*) \*\*\*$`)
	reInfo      = regexp.MustCompile(`te conectaste desde (.+?) y estás en #([a-z0-9-]+)`)
	reCanal     = regexp.MustCompile(`^CANAL: ahora estás en #([a-z0-9-]+) \((.*)\)$`)
	reCanalInfo = regexp.MustCompile(`^#([a-z0-9-]+) - (.+) \((\d+) conectados\)( <- estás aquí| \(sin acceso\))?$`)
	reRecibido  = regexp.MustCompile(`^Servidor recibido -> (.*) \(([^()]*)\)$`)
)

// Interprete convierte las líneas del servidor en eventos.
// Guarda estado porque el panel de seguridad llega en varias líneas seguidas.
type Interprete struct {
	enPanel bool
	panel   []string
	reloj   func() time.Time
}

// NewInterprete es el constructor del intérprete.
func NewInterprete() *Interprete {
	return &Interprete{reloj: time.Now}
}

// Procesar recibe una línea y devuelve el evento. El segundo valor es false
// mientras la línea es parte del panel de seguridad y todavía no termina.
func (in *Interprete) Procesar(linea string) (Evento, bool) {
	linea = strings.TrimSpace(linea)
	ev := Evento{Hora: in.reloj().Format("15:04")}

	// El panel empieza con "=== PANEL DE SEGURIDAD ===" y termina con una línea de "="
	if strings.Contains(linea, "PANEL DE SEGURIDAD") && strings.HasPrefix(linea, "=") {
		in.enPanel, in.panel = true, nil
		return ev, false
	}
	if in.enPanel {
		if strings.Trim(linea, "=") == "" {
			in.enPanel = false
			ev.Tipo, ev.Lineas = TipoPanel, in.panel
			return ev, true
		}
		in.panel = append(in.panel, linea)
		return ev, false
	}

	switch {
	case strings.HasPrefix(linea, "AUTH_OK"):
		ev.Tipo, ev.Texto = TipoConectado, quitarPrefijo(linea, "AUTH_OK:")
	case strings.HasPrefix(linea, "INFO:"):
		ev.Tipo, ev.Texto = TipoInfo, quitarPrefijo(linea, "INFO:")
		if m := reInfo.FindStringSubmatch(linea); m != nil {
			ev.Sede, ev.Canal = m[1], m[2]
		}
	case strings.HasPrefix(linea, "ALERTA_SEGURIDAD:"):
		ev.Tipo, ev.Texto = TipoAlerta, quitarPrefijo(linea, "ALERTA_SEGURIDAD:")
	case strings.HasPrefix(linea, "ACCESO_DENEGADO:"):
		ev.Tipo, ev.Texto = TipoDenegado, quitarPrefijo(linea, "ACCESO_DENEGADO:")
	case strings.HasPrefix(linea, "EXPULSADO:"):
		ev.Tipo, ev.Texto = TipoExpulsadoYo, quitarPrefijo(linea, "EXPULSADO:")
	case strings.HasPrefix(linea, "SERVER_BUSY"):
		ev.Tipo, ev.Texto = TipoOcupado, quitarPrefijo(linea, "SERVER_BUSY:")
	case strings.HasPrefix(linea, "ERROR:"):
		ev.Tipo, ev.Texto = TipoError, quitarPrefijo(linea, "ERROR:")
	case strings.HasPrefix(linea, "Usuarios conectados:"):
		ev.Tipo, ev.Lista = TipoConectados, leerPersonas(quitarPrefijo(linea, "Usuarios conectados:"))
	case strings.HasPrefix(linea, "Anuncio enviado a"):
		ev.Tipo, ev.Texto = TipoAnuncioOK, linea
	case strings.HasPrefix(linea, "Conexión cerrada"):
		ev.Tipo, ev.Texto = TipoDespedida, linea
	default:
		in.interpretarChat(linea, &ev)
	}
	return ev, true
}

// interpretarChat reconoce los mensajes de personas y los avisos de la sala.
func (in *Interprete) interpretarChat(linea string, ev *Evento) {
	if m := reAnuncio.FindStringSubmatch(linea); m != nil {
		ev.Tipo, ev.Autor, ev.Texto = TipoAnuncio, m[1], m[2]
		return
	}
	if m := reEntra.FindStringSubmatch(linea); m != nil {
		ev.Tipo, ev.Autor, ev.Sede = TipoEntra, m[1], m[2]
		return
	}
	if m := reSale.FindStringSubmatch(linea); m != nil {
		ev.Tipo, ev.Autor, ev.Sede = TipoSale, m[1], m[2]
		return
	}
	if m := reExpulsion.FindStringSubmatch(linea); m != nil {
		ev.Tipo, ev.Autor = TipoExpulsion, m[1]
		return
	}
	if m := reCanal.FindStringSubmatch(linea); m != nil {
		ev.Tipo, ev.Canal, ev.Texto = TipoCanal, m[1], m[2]
		return
	}
	if m := reCanalInfo.FindStringSubmatch(linea); m != nil {
		n, _ := strconv.Atoi(m[3])
		ev.Tipo, ev.Canal, ev.Texto, ev.Conectados = TipoCanalInfo, m[1], m[2], n
		ev.Actual = m[4] == " <- estás aquí"
		ev.Acceso = m[4] != " (sin acceso)"
		return
	}
	if m := reRecibido.FindStringSubmatch(linea); m != nil {
		ev.Tipo, ev.Texto, ev.Destino = TipoRecibido, m[1], m[2]
		return
	}
	if m := rePrivado.FindStringSubmatch(linea); m != nil {
		ev.Tipo, ev.Autor, ev.Sede, ev.Texto = TipoPrivado, m[1], m[2], m[3]
		return
	}
	if m := reMensaje.FindStringSubmatch(linea); m != nil {
		canal := m[1]
		if canal == "" {
			canal = "general"
		}
		ev.Tipo, ev.Canal, ev.Autor, ev.Sede, ev.Texto = TipoMensaje, canal, m[2], m[3], m[4]
		return
	}
	ev.Tipo, ev.Texto = TipoSistema, linea
}

// leerPersonas separa "Ana · Sede A - Usuarios, Luis · Sede B - Usuarios".
func leerPersonas(texto string) []Persona {
	lista := []Persona{}
	for _, parte := range strings.Split(texto, ", ") {
		nombre, sede, ok := strings.Cut(strings.TrimSpace(parte), " · ")
		if !ok || strings.TrimSpace(nombre) == "" {
			continue
		}
		lista = append(lista, Persona{Usuario: nombre, Sede: sede})
	}
	return lista
}

func quitarPrefijo(linea, prefijo string) string {
	return strings.TrimSpace(strings.TrimPrefix(linea, prefijo))
}
