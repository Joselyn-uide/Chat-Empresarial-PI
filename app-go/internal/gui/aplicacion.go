package gui

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"chat-empresarial/internal/handlers"
	"chat-empresarial/internal/models"
	"chat-empresarial/internal/services"
	"chat-empresarial/internal/storage"
)

// Errores propios de la interfaz.
var (
	ErrSinSesion       = errors.New("primero inicia sesión")
	ErrServidorLleno   = errors.New("el servidor llegó a su límite de conexiones (SERVER_BUSY)")
	ErrSoloAdmin       = errors.New("esta opción es solo para el rol Administrador")
	ErrSesionYaAbierta = errors.New("ya hay una sesión abierta en esta ventana; cierra sesión primero")
)

// DatosLogin son los datos que llena el usuario en la pantalla de inicio.
type DatosLogin struct {
	URLAuth   string `json:"auth"`
	IP        string `json:"ip"`
	Puerto    string `json:"puerto"`
	Usuario   string `json:"usuario"`
	Clave     string `json:"clave"`
	CodigoOTP string `json:"totp"`
}

// Perfil es lo que la página necesita saber del usuario que entró.
type Perfil struct {
	Usuario  string `json:"usuario"`
	Rol      string `json:"rol"`
	EsAdmin  bool   `json:"esAdmin"`
	IPLocal  string `json:"ipLocal"`
	Servidor string `json:"servidor"`
	Cifrado  bool   `json:"cifrado"`
}

// Aplicacion guarda la sesión abierta en esta ventana: el usuario, su ClienteChat
// y su historial. Es la misma pieza que usa el cliente de consola, solo que aquí
// cada botón de la página llama a uno de sus métodos.
type Aplicacion struct {
	mu        sync.Mutex
	usuario   *models.Usuario
	cliente   *handlers.ClienteChat
	historial *storage.Historial
	urlAuth   string
	perfil    Perfil
	difusor   *Difusor
}

// NewAplicacion es el constructor.
func NewAplicacion(difusor *Difusor) *Aplicacion {
	return &Aplicacion{difusor: difusor}
}

// IniciarSesion valida los datos, pide el token a FastAPI y abre el socket con el servidor.
// Después lanza una goroutine que escucha al servidor y publica cada línea como evento.
func (a *Aplicacion) IniciarSesion(d DatosLogin) (Perfil, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cliente != nil {
		return Perfil{}, ErrSesionYaAbierta
	}

	ip, err := services.ValidarIP(d.IP)
	if err != nil {
		return Perfil{}, err
	}
	puerto, err := services.ValidarPuerto(d.Puerto)
	if err != nil {
		return Perfil{}, err
	}
	nombre, err := services.ValidarUsuario(d.Usuario)
	if err != nil {
		return Perfil{}, err
	}
	if strings.TrimSpace(d.Clave) == "" {
		return Perfil{}, errors.New("la contraseña no puede estar vacía")
	}

	res, err := services.AutenticarFastAPI(d.URLAuth, nombre, d.Clave, d.CodigoOTP)
	if err != nil {
		return Perfil{}, err
	}
	usuario, err := models.NewUsuario(res.Username, res.Rol, res.Token)
	if err != nil {
		return Perfil{}, err
	}
	historial := storage.NewHistorial()
	cliente, err := handlers.NewClienteChat(usuario, historial)
	if err != nil {
		return Perfil{}, err
	}
	if err := cliente.Conectar(ip, puerto); err != nil {
		if strings.Contains(err.Error(), "SERVER_BUSY") {
			return Perfil{}, ErrServidorLleno
		}
		return Perfil{}, err
	}

	a.usuario, a.cliente, a.historial, a.urlAuth = usuario, cliente, historial, d.URLAuth
	a.perfil = Perfil{
		Usuario:  usuario.GetNombreUsuario(),
		Rol:      usuario.GetRol(),
		EsAdmin:  usuario.GetRol() == "Administrador",
		IPLocal:  soloIP(cliente.DireccionLocal()),
		Servidor: ip + ":" + puerto,
		Cifrado:  services.ConfigTLSClienteSocket() != nil,
	}

	a.difusor.Limpiar()
	go a.escuchar(cliente)

	// Pedimos la lista de canales para saber en cuáles podemos entrar,
	// y si es Administrador también la lista de conectados.
	_ = cliente.ListarCanales()
	if a.perfil.EsAdmin {
		_ = cliente.ConsultarConectados()
	}
	return a.perfil, nil
}

// escuchar corre en su propia goroutine mientras dure la conexión.
func (a *Aplicacion) escuchar(cliente *handlers.ClienteChat) {
	interprete := NewInterprete()
	fin := make(chan error, 1)
	cliente.Escuchar(func(m *models.Mensaje) {
		if ev, listo := interprete.Procesar(m.GetContenido()); listo {
			a.difusor.Publicar(ev)
		}
	}, fin)

	motivo := "El servidor cerró la conexión."
	if err := <-fin; err != nil {
		motivo = err.Error()
	}

	a.mu.Lock()
	// Si la sesión ya se cerró con el botón Salir, no avisamos dos veces
	sigueActiva := a.cliente == cliente
	if sigueActiva {
		a.cliente, a.usuario = nil, nil
	}
	a.mu.Unlock()
	if sigueActiva {
		a.difusor.Publicar(Evento{Tipo: TipoDesconectado, Texto: motivo})
	}
}

// sesion devuelve el cliente si hay una sesión abierta. Debe llamarse con el mutex tomado.
func (a *Aplicacion) sesion() (*handlers.ClienteChat, error) {
	if a.cliente == nil {
		return nil, ErrSinSesion
	}
	return a.cliente, nil
}

// Perfil devuelve los datos del usuario conectado.
func (a *Aplicacion) Perfil() (Perfil, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cliente == nil {
		return Perfil{}, ErrSinSesion
	}
	return a.perfil, nil
}

// Enviar manda un mensaje al canal actual, o un privado si viene el destinatario.
func (a *Aplicacion) Enviar(texto, para string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	c, err := a.sesion()
	if err != nil {
		return err
	}
	if strings.TrimSpace(para) != "" {
		return c.EnviarPrivado(para, texto)
	}
	return c.EnviarMensaje(texto)
}

// Comando ejecuta una de las opciones del menú. El servidor siempre vuelve a
// revisar el rol: si un Empleado llega a pedir algo de Administrador, responde ACCESO_DENEGADO.
func (a *Aplicacion) Comando(nombre, valor string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	c, err := a.sesion()
	if err != nil {
		return err
	}
	switch nombre {
	case "canal":
		return c.CambiarCanal(valor)
	case "canales":
		return c.ListarCanales()
	case "conectados":
		return c.ConsultarConectados()
	case "seguridad":
		return c.VerPanelSeguridad()
	case "expulsar":
		return c.Expulsar(valor)
	case "anuncio":
		return c.EnviarAnuncio(valor)
	default:
		return fmt.Errorf("opción desconocida: %s", nombre)
	}
}

// GuardarHistorial guarda el historial de la sesión (cifrado si hay HISTORIAL_CLAVE).
func (a *Aplicacion) GuardarHistorial() (string, bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cliente == nil {
		return "", false, ErrSinSesion
	}
	return storage.GuardarSesion(a.historial, a.usuario.GetNombreUsuario())
}

// CrearCuenta crea otra cuenta desde la sesión de un Administrador.
func (a *Aplicacion) CrearCuenta(usuario, clave, rol string) (*services.ResultadoRegistro, error) {
	a.mu.Lock()
	if a.cliente == nil {
		a.mu.Unlock()
		return nil, ErrSinSesion
	}
	if !a.perfil.EsAdmin {
		a.mu.Unlock()
		return nil, ErrSoloAdmin
	}
	urlAuth, token := a.urlAuth, a.usuario.GetToken()
	a.mu.Unlock()
	return services.CrearCuentaAdmin(urlAuth, token, usuario, clave, rol)
}

// CerrarSesion manda SALIR y cierra el socket.
func (a *Aplicacion) CerrarSesion() error {
	a.mu.Lock()
	c := a.cliente
	a.cliente, a.usuario = nil, nil
	a.mu.Unlock()
	if c == nil {
		return nil
	}
	return c.Desconectar()
}

// soloIP quita el puerto de "10.10.10.150:52344".
func soloIP(direccion string) string {
	if i := strings.LastIndex(direccion, ":"); i > 0 {
		return strings.Trim(direccion[:i], "[]")
	}
	return direccion
}
