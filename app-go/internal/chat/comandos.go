package chat

import (
	"fmt"
	"net"
	"strings"
	"time"

	"chat-empresarial/internal/services"
)

// Comandos que entiende el servidor. Los marcados como admin solo los puede usar el rol Administrador.
const (
	CmdAyuda      = "/ayuda"
	CmdConectados = "/conectados" // admin
	CmdSeguridad  = "/seguridad"  // admin
	CmdExpulsar   = "/expulsar"   // admin
	CmdAnuncio    = "/anuncio"    // admin
	CmdPrivado    = "/privado"
	CmdCanal      = "/canal"
	CmdCanales    = "/canales"
)

// comandosAdmin agrupa los comandos que exigen el rol Administrador.
var comandosAdmin = map[string]bool{CmdConectados: true, CmdSeguridad: true, CmdExpulsar: true, CmdAnuncio: true}

// Comando es una línea que empieza con "/" ya separada en nombre y argumentos.
type Comando struct {
	nombre string
	args   string
}

// ParsearComando separa "/privado Ivan hola" en nombre="/privado" y args="Ivan hola".
// Devuelve false si la línea no es un comando.
func ParsearComando(linea string) (Comando, bool) {
	linea = strings.TrimSpace(linea)
	if !strings.HasPrefix(linea, "/") {
		return Comando{}, false
	}
	partes := strings.SplitN(linea, " ", 2)
	c := Comando{nombre: strings.ToLower(partes[0])}
	if len(partes) == 2 {
		c.args = strings.TrimSpace(partes[1])
	}
	return c, true
}

// GetNombre devuelve el comando ("/privado").
func (c Comando) GetNombre() string { return c.nombre }

// GetArgs devuelve el texto que viene después del comando.
func (c Comando) GetArgs() string { return c.args }

// ConsultaAuditoria es la función que usa el panel para pedir el registro a FastAPI.
// La recibimos como parámetro para poder probar el procesador sin FastAPI.
type ConsultaAuditoria func(token string) ([]services.RegistroAuditoria, error)

// Procesador ejecuta los comandos de los usuarios sobre la sala.
// Composición: usa la Sala, el MonitorIntentos y la consulta de auditoría.
type Procesador struct {
	sala          *Sala
	monitor       *MonitorIntentos
	auditoria     ConsultaAuditoria
	maxConexiones int
}

// NewProcesador crea el procesador de comandos.
func NewProcesador(sala *Sala, monitor *MonitorIntentos, auditoria ConsultaAuditoria, maxConexiones int) *Procesador {
	return &Procesador{sala: sala, monitor: monitor, auditoria: auditoria, maxConexiones: maxConexiones}
}

// Ejecutar atiende un comando. Primero revisa la autorización y después lo despacha.
func (p *Procesador) Ejecutar(s *Sesion, c Comando) {
	if comandosAdmin[c.nombre] && !s.EsAdministrador() {
		fmt.Printf("Acceso denegado: '%s' (rol %s) intentó usar %s\n", s.GetUsuario(), s.GetRol(), c.nombre)
		_ = s.Enviar(fmt.Sprintf("ACCESO_DENEGADO: el comando %s es exclusivo del rol Administrador", c.nombre))
		return
	}

	switch c.nombre {
	case CmdAyuda:
		p.ayuda(s)
	case CmdConectados:
		p.conectados(s)
	case CmdSeguridad:
		p.panelSeguridad(s)
	case CmdExpulsar:
		p.expulsar(s, c.args)
	case CmdAnuncio:
		p.anuncio(s, c.args)
	case CmdPrivado:
		p.privado(s, c.args)
	case CmdCanal:
		p.cambiarCanal(s, c.args)
	case CmdCanales:
		for _, linea := range p.sala.DescribirCanales(s) {
			_ = s.Enviar(linea)
		}
	default:
		_ = s.Enviar("ERROR: comando desconocido. Escribe /ayuda para ver la lista")
	}
}

// Mensaje entrega un mensaje normal al canal en el que está el usuario (usa la interfaz Destino).
func (p *Procesador) Mensaje(s *Sesion, texto string) {
	p.entregar(s, NewDestinoCanal(s.GetCanal()), texto)
}

// entregar valida el texto y lo manda a cualquier Destino (canal o usuario).
func (p *Procesador) entregar(s *Sesion, destino Destino, texto string) {
	texto, err := services.ValidarMensaje(texto)
	if err != nil {
		_ = s.Enviar("ERROR: mensaje rechazado: " + err.Error())
		return
	}
	enviados, err := destino.Entregar(p.sala, s, texto)
	if err != nil {
		_ = s.Enviar("ERROR: " + err.Error())
		return
	}
	fmt.Printf("Mensaje de %s (%s) a %s: %s (%d destinatario(s))\n", s.GetUsuario(), s.GetDireccion(), destino.Descripcion(), texto, enviados)
	_ = s.Enviar(fmt.Sprintf("Servidor recibido -> %s (%s)", texto, destino.Descripcion()))
}

func (p *Procesador) ayuda(s *Sesion) {
	lineas := []string{
		"Comandos: /canales  /canal <nombre>  /privado <usuario> <mensaje>  /ayuda",
	}
	if s.EsAdministrador() {
		lineas = append(lineas, "Administrador: /conectados  /seguridad  /expulsar <usuario>  /anuncio <mensaje>")
	}
	for _, l := range lineas {
		_ = s.Enviar(l)
	}
}

func (p *Procesador) conectados(s *Sesion) {
	nombres := make([]string, 0)
	for _, otra := range p.sala.Conectados() {
		nombres = append(nombres, otra.Etiqueta())
	}
	_ = s.Enviar("Usuarios conectados: " + strings.Join(nombres, ", "))
}

func (p *Procesador) privado(s *Sesion, args string) {
	partes := strings.SplitN(args, " ", 2)
	if len(partes) < 2 || strings.TrimSpace(partes[1]) == "" {
		_ = s.Enviar("ERROR: uso correcto: /privado <usuario> <mensaje>")
		return
	}
	p.entregar(s, NewDestinoUsuario(partes[0]), partes[1])
}

func (p *Procesador) cambiarCanal(s *Sesion, nombre string) {
	if strings.TrimSpace(nombre) == "" {
		_ = s.Enviar("ERROR: uso correcto: /canal <nombre>. Escribe /canales para ver la lista")
		return
	}
	canal, err := p.sala.CambiarCanal(s, nombre)
	if err != nil {
		fmt.Printf("Canal: '%s' no pudo entrar a #%s: %v\n", s.GetUsuario(), NormalizarCanal(nombre), err)
		_ = s.Enviar("ERROR: " + err.Error())
		return
	}
	_ = s.Enviar(fmt.Sprintf("CANAL: ahora estás en #%s (%s)", canal.GetNombre(), canal.GetDescripcion()))
}

func (p *Procesador) expulsar(admin *Sesion, nombre string) {
	objetivo := p.sala.BuscarUsuario(nombre)
	switch {
	case strings.TrimSpace(nombre) == "":
		_ = admin.Enviar("ERROR: uso correcto: /expulsar <usuario>")
		return
	case objetivo == nil:
		_ = admin.Enviar("ERROR: " + ErrUsuarioNoConectado.Error())
		return
	case objetivo == admin:
		_ = admin.Enviar("ERROR: no puedes expulsarte a ti mismo")
		return
	case objetivo.EsAdministrador():
		_ = admin.Enviar("ACCESO_DENEGADO: no se puede expulsar a otro Administrador")
		return
	}
	_ = objetivo.Enviar(fmt.Sprintf("EXPULSADO: el administrador %s te sacó del chat", admin.GetUsuario()))
	fmt.Printf("Expulsión: '%s' expulsó a '%s' (%s)\n", admin.GetUsuario(), objetivo.GetUsuario(), objetivo.GetDireccion())
	p.sala.Quitar(objetivo)
	_ = objetivo.Cerrar()
	p.sala.DifundirTodos(nil, fmt.Sprintf("*** %s fue expulsado por un administrador ***", objetivo.GetUsuario()))
}

func (p *Procesador) anuncio(admin *Sesion, texto string) {
	texto, err := services.ValidarMensaje(texto)
	if err != nil {
		_ = admin.Enviar("ERROR: anuncio rechazado: " + err.Error())
		return
	}
	n := p.sala.DifundirTodos(admin, fmt.Sprintf("*** ANUNCIO de %s: %s ***", admin.GetUsuario(), texto))
	fmt.Printf("Anuncio de '%s' enviado a %d usuario(s): %s\n", admin.GetUsuario(), n, texto)
	_ = admin.Enviar(fmt.Sprintf("Anuncio enviado a %d usuario(s)", n))
}

// panelSeguridad junta en un solo lugar lo que el Administrador necesita vigilar:
// quién está conectado y desde dónde, los rechazos del servidor y los logins fallidos en FastAPI.
func (p *Procesador) panelSeguridad(admin *Sesion) {
	conectados := p.sala.Conectados()
	lineas := []string{
		"=========== PANEL DE SEGURIDAD ===========",
		fmt.Sprintf("Conectados (%d/%d):", len(conectados), p.maxConexiones),
	}
	for _, s := range conectados {
		lineas = append(lineas, fmt.Sprintf("  - %s | %s | #%s | desde %s | %s",
			s.Etiqueta(), s.GetRol(), s.GetCanal(), s.GetConectadoDesde().Format("15:04"), s.GetDireccion()))
	}

	lineas = append(lineas, fmt.Sprintf("Conexiones rechazadas por el servidor (alerta con %d en %s):",
		p.monitor.GetUmbral(), p.monitor.GetVentana()))
	rechazos := p.monitor.Recientes(5)
	if len(rechazos) == 0 {
		lineas = append(lineas, "  (ninguna)")
	}
	for _, r := range rechazos {
		lineas = append(lineas, "  - "+r.String())
	}

	lineas = append(lineas, "Inicios de sesión fallidos en FastAPI (últimos 5):")
	if p.auditoria == nil {
		lineas = append(lineas, "  (consulta no disponible)")
	} else if registros, err := p.auditoria(admin.GetToken()); err != nil {
		lineas = append(lineas, "  (no se pudo consultar: "+err.Error()+")")
	} else {
		fallidos := services.FallidosRecientes(registros, 5)
		if len(fallidos) == 0 {
			lineas = append(lineas, "  (ninguno)")
		}
		for _, f := range fallidos {
			lineas = append(lineas, fmt.Sprintf("  - %s %s desde %s (%s): %s",
				f.Hora(), f.Usuario, f.IP, UbicarIP(f.IP), f.Detalle))
		}
	}
	lineas = append(lineas, "==========================================")
	for _, l := range lineas {
		_ = admin.Enviar(l)
	}
}

// RegistrarRechazo anota una conexión rechazada y, si la IP llegó al umbral, avisa a los administradores.
func (p *Procesador) RegistrarRechazo(direccion, motivo string) {
	cuenta, alerta := p.monitor.Registrar(direccion, motivo)
	if alerta {
		ip := direccion
		if h, _, err := net.SplitHostPort(direccion); err == nil {
			ip = h
		}
		msg := fmt.Sprintf("ALERTA_SEGURIDAD: %d conexiones rechazadas desde %s (%s) en menos de %s",
			cuenta, ip, UbicarIP(ip), p.monitor.GetVentana().Round(time.Second))
		fmt.Println(msg)
		p.sala.AvisarAdministradores(msg)
	}
}
