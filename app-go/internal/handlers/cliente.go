// Package handlers
// En este paquete organizamos toda la lógica de comunicación del cliente
// por sockets TCP: conectar, enviar, escuchar y desconectar.
// Decidimos devolver siempre los fallos con el tipo error de Go
// y no usar panic, para que el programa nunca se caiga de golpe.
package handlers

import (
	"bufio"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"

	"chat-empresarial/internal/models"
	"chat-empresarial/internal/services"
	"chat-empresarial/internal/storage"
)

// ComandoSalir es la instrucción que nuestro servidor reconoce para cerrar la sesión.
const ComandoSalir = "SALIR"

// RemitenteServidor lo usamos para identificar en el historial
// los mensajes que nos llegan desde el servidor.
const RemitenteServidor = "Servidor"

// Definimos nuestros propios errores para poder compararlos con errors.Is.
var (
	ErrDireccionInvalida = errors.New("la IP y el puerto no pueden estar vacíos")
	ErrNoConectado       = errors.New("el cliente no está conectado al servidor")
)

// ClienteChat representa la conexión de un usuario con el servidor.
// Dejamos sus atributos en minúscula (privados) para aplicar encapsulamiento:
// solo se pueden usar a través de sus métodos.
type ClienteChat struct {
	usuario   *models.Usuario
	conexion  net.Conn
	lector    *bufio.Reader // lo guardamos para no perder líneas que ya llegaron junto con AUTH_OK
	historial *storage.Historial
}

// NewClienteChat es nuestro constructor. Validamos que reciba un usuario
// y un historial antes de crear el cliente.
func NewClienteChat(usuario *models.Usuario, historial *storage.Historial) (*ClienteChat, error) {
	if usuario == nil {
		return nil, errors.New("el cliente necesita un usuario válido")
	}
	if historial == nil {
		return nil, errors.New("el cliente necesita un historial")
	}
	return &ClienteChat{usuario: usuario, historial: historial}, nil
}

// Conectar abre el socket TCP y valida el token de sesión del usuario con el servidor.
func (c *ClienteChat) Conectar(ip, puerto string) error {
	ip, puerto = strings.TrimSpace(ip), strings.TrimSpace(puerto)
	if ip == "" || puerto == "" {
		return ErrDireccionInvalida
	}
	if strings.TrimSpace(c.usuario.GetToken()) == "" {
		return errors.New("no se puede abrir el socket sin un token de sesión válido")
	}

	direccion := net.JoinHostPort(ip, puerto)
	var (
		conexion net.Conn
		err      error
	)

	if cfgTLS := services.ConfigTLSClienteSocket(); cfgTLS != nil {
		dialer := &net.Dialer{Timeout: 5 * time.Second}
		conexion, err = tls.DialWithDialer(dialer, "tcp", direccion, cfgTLS)
	} else {
		conexion, err = net.DialTimeout("tcp", direccion, 5*time.Second)
	}
	if err != nil {
		return fmt.Errorf("no se pudo conectar a %s: %w", direccion, err)
	}

	// Enviamos el token para que el servidor lo valide contra FastAPI
	_ = conexion.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := fmt.Fprintf(conexion, "AUTH %s\n", c.usuario.GetToken()); err != nil {
		_ = conexion.Close()
		return fmt.Errorf("error enviando credencial de sesión al servidor: %w", err)
	}

	lector := bufio.NewReader(conexion)
	respuesta, err := lector.ReadString('\n')
	_ = conexion.SetDeadline(time.Time{})
	if err != nil {
		_ = conexion.Close()
		return fmt.Errorf("el servidor rechazó o cerró la conexión durante la validación: %w", err)
	}

	respuesta = strings.TrimSpace(respuesta)
	if !strings.HasPrefix(respuesta, "AUTH_OK") {
		_ = conexion.Close()
		return fmt.Errorf("acceso denegado por el servidor: %s", respuesta)
	}

	c.conexion = conexion
	c.lector = lector
	return nil
}

// DireccionLocal devuelve la IP y el puerto de este equipo en la conexión
// (por ejemplo 10.10.10.150:52344). Si no estamos conectados, devuelve "".
func (c *ClienteChat) DireccionLocal() string {
	if c.conexion == nil {
		return ""
	}
	return c.conexion.LocalAddr().String()
}

// EnviarMensaje valida el texto usando el constructor NewMensaje del modelo,
// lo envía por el socket y lo guarda en el historial de la sesión.
func (c *ClienteChat) EnviarMensaje(texto string) error {
	if c.conexion == nil {
		return ErrNoConectado
	}

	// Primero validamos el texto (vacío, solo espacios, muy largo o con caracteres
	// no permitidos). Si algo está mal, devolvemos el error y no se envía nada
	texto, err := services.ValidarMensaje(texto)
	if err != nil {
		return err
	}

	mensaje, err := models.NewMensaje(c.usuario.GetNombreUsuario(), texto)
	if err != nil {
		return err
	}

	// Enviamos solo el texto: el servidor le agrega el nombre del usuario autenticado
	linea := mensaje.GetContenido() + "\n"
	if _, err := c.conexion.Write([]byte(linea)); err != nil {
		return fmt.Errorf("error al enviar el mensaje: %w", err)
	}
	return c.historial.Agregar(mensaje)
}

// Escuchar lee las respuestas del servidor línea por línea.
// Este método lo ejecutamos en una goroutine para poder recibir mensajes
// mientras el usuario usa el menú. Cada respuesta la guardamos en el
// historial y la mostramos en pantalla con la función mostrar.
// Cuando termina, avisamos por el channel fin (nil si fue un cierre normal).
func (c *ClienteChat) Escuchar(mostrar func(*models.Mensaje), fin chan<- error) {
	if c.conexion == nil {
		fin <- ErrNoConectado
		return
	}

	// Reutilizamos el lector de Conectar: si el servidor mandó el mensaje INFO
	// pegado a AUTH_OK, ya está guardado ahí y no queremos perderlo.
	lector := c.lector
	if lector == nil {
		lector = bufio.NewReader(c.conexion)
	}
	for {
		linea, err := lector.ReadString('\n')
		if err != nil {
			// Si el servidor cerró la conexión de forma normal, no es un error grave
			if errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) {
				fin <- nil
				return
			}
			fin <- fmt.Errorf("se perdió la conexión con el servidor: %w", err)
			return
		}

		// Si llega una línea vacía la ignoramos sin detener el cliente
		respuesta, err := models.NewMensaje(RemitenteServidor, linea)
		if err != nil {
			continue
		}
		if err := c.historial.Agregar(respuesta); err != nil {
			fin <- err
			return
		}
		mostrar(respuesta)
	}
}

// Comandos que el cliente le envía al servidor. El servidor decide si el rol tiene permiso.
const (
	ComandoConectados = "/conectados"
	ComandoSeguridad  = "/seguridad"
	ComandoExpulsar   = "/expulsar"
	ComandoAnuncio    = "/anuncio"
	ComandoPrivado    = "/privado"
	ComandoCanal      = "/canal"
	ComandoCanales    = "/canales"
)

// enviarComando es el método privado que reutilizan todas las opciones del menú
// que mandan un comando: así el envío y el manejo de errores están en un solo lugar.
func (c *ClienteChat) enviarComando(comando string) error {
	if c.conexion == nil {
		return ErrNoConectado
	}
	if _, err := c.conexion.Write([]byte(comando + "\n")); err != nil {
		return fmt.Errorf("error al enviar el comando: %w", err)
	}
	return nil
}

// ConsultarConectados pide la lista de usuarios conectados (solo Administrador).
// La respuesta llega por Escuchar(), igual que en los demás comandos.
func (c *ClienteChat) ConsultarConectados() error {
	return c.enviarComando(ComandoConectados)
}

// VerPanelSeguridad pide el panel de seguridad (solo Administrador).
func (c *ClienteChat) VerPanelSeguridad() error {
	return c.enviarComando(ComandoSeguridad)
}

// ListarCanales pide la lista de canales y en cuáles podemos entrar.
func (c *ClienteChat) ListarCanales() error {
	return c.enviarComando(ComandoCanales)
}

// CambiarCanal pide al servidor pasar a otro canal (por ejemplo "sede-a").
func (c *ClienteChat) CambiarCanal(canal string) error {
	canal = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(canal), "#"))
	if canal == "" {
		return errors.New("debes escribir el nombre del canal")
	}
	return c.enviarComando(ComandoCanal + " " + canal)
}

// EnviarPrivado manda un mensaje solo a un usuario. Validamos el usuario y el
// texto antes de enviarlo, igual que en EnviarMensaje, y lo guardamos en el historial.
func (c *ClienteChat) EnviarPrivado(destinatario, texto string) error {
	destinatario, err := services.ValidarUsuario(destinatario)
	if err != nil {
		return err
	}
	texto, err = services.ValidarMensaje(texto)
	if err != nil {
		return err
	}
	mensaje, err := models.NewMensaje(c.usuario.GetNombreUsuario(), "(privado a "+destinatario+") "+texto)
	if err != nil {
		return err
	}
	if err := c.enviarComando(ComandoPrivado + " " + destinatario + " " + texto); err != nil {
		return err
	}
	return c.historial.Agregar(mensaje)
}

// Expulsar pide sacar a un usuario del chat (solo Administrador).
func (c *ClienteChat) Expulsar(usuario string) error {
	usuario, err := services.ValidarUsuario(usuario)
	if err != nil {
		return err
	}
	return c.enviarComando(ComandoExpulsar + " " + usuario)
}

// EnviarAnuncio manda un aviso a todos los conectados (solo Administrador).
func (c *ClienteChat) EnviarAnuncio(texto string) error {
	texto, err := services.ValidarMensaje(texto)
	if err != nil {
		return err
	}
	return c.enviarComando(ComandoAnuncio + " " + texto)
}

// Desconectar envía el comando SALIR al servidor y cierra el socket de forma ordenada.
func (c *ClienteChat) Desconectar() error {
	if c.conexion == nil {
		return ErrNoConectado
	}

	// Si el aviso falla igual cerramos el socket, por eso solo lo informamos
	if _, err := c.conexion.Write([]byte(ComandoSalir + "\n")); err != nil {
		fmt.Println("Aviso: no se pudo notificar la salida al servidor:", err)
	}

	// Esperamos un momento para que alcance a llegar la despedida del servidor
	time.Sleep(300 * time.Millisecond)

	err := c.conexion.Close()
	c.conexion = nil
	c.lector = nil
	if err != nil && !errors.Is(err, net.ErrClosed) {
		return fmt.Errorf("error al cerrar la conexión: %w", err)
	}
	return nil
}
