package main

import (
	"bufio"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"chat-empresarial/internal/chat"
	"chat-empresarial/internal/services"
)

const MaxConexionesSimultaneas = 3 // Límite configurable (ej. 3 para pruebas, 50 en producción)

// Umbral del monitor: si una misma IP acumula 3 conexiones rechazadas en 2 minutos, avisamos a los administradores.
const (
	UmbralRechazos  = 3
	VentanaRechazos = 2 * time.Minute
)

// La sala guarda a los usuarios conectados y los canales; el procesador ejecuta
// los comandos. Los dos viven en el paquete internal/chat.
var (
	sala          = chat.NewSala(chat.CanalesIniciales())
	monitor       = chat.NewMonitorIntentos(UmbralRechazos, VentanaRechazos)
	procesador    *chat.Procesador
	semaforoConex = make(chan struct{}, MaxConexionesSimultaneas)
)

type validacionTokenResp struct {
	Valido   bool   `json:"valido"`
	Username string `json:"username"`
	Rol      string `json:"rol"`
}

// urlAutenticacion devuelve la dirección de FastAPI (AUTH_SERVICE_URL o la local por defecto).
func urlAutenticacion() string {
	if u := strings.TrimSpace(os.Getenv("AUTH_SERVICE_URL")); u != "" {
		return u
	}
	return "http://127.0.0.1:8000"
}

func main() {
	// Dirección de escucha configurable: CHAT_ADDR=0.0.0.0:8080 (por defecto :8080)
	puerto := strings.TrimSpace(os.Getenv("CHAT_ADDR"))
	if puerto == "" {
		puerto = ":8080"
	}
	certFile := strings.TrimSpace(os.Getenv("TLS_CERT"))
	keyFile := strings.TrimSpace(os.Getenv("TLS_KEY"))

	var (
		servidor net.Listener
		err      error
		modoTLS  bool
	)

	if certFile != "" || keyFile != "" {
		if certFile == "" || keyFile == "" {
			fmt.Println("Error de configuración TLS: debes definir tanto TLS_CERT como TLS_KEY")
			os.Exit(1)
		}
		cert, errCert := tls.LoadX509KeyPair(certFile, keyFile)
		if errCert != nil {
			fmt.Println("Error al cargar certificado/llave TLS:", errCert)
			os.Exit(1)
		}
		tlsCfg := &tls.Config{
			Certificates: []tls.Certificate{cert},
			MinVersion:   tls.VersionTLS12,
		}
		servidor, err = tls.Listen("tcp", puerto, tlsCfg)
		modoTLS = true
	} else {
		servidor, err = net.Listen("tcp", puerto)
	}

	if err != nil {
		fmt.Println("Error al iniciar el servidor:", err)
		os.Exit(1)
	}
	defer servidor.Close()

	// El panel de seguridad consulta la auditoría de FastAPI con el token del administrador
	procesador = chat.NewProcesador(sala, monitor, func(token string) ([]services.RegistroAuditoria, error) {
		return services.ConsultarAuditoria(urlAutenticacion(), token)
	}, MaxConexionesSimultaneas)

	estadoCifrado := "TCP plano"
	if modoTLS {
		estadoCifrado = "TLS (cifrado)"
	}

	fmt.Println("========================================")
	fmt.Println(" Servidor de Chat Empresarial Iniciado")
	fmt.Printf(" Puerto: %s | Transporte: %s | Límite concurrencia: %d\n", puerto, estadoCifrado, MaxConexionesSimultaneas)
	fmt.Println(" Canales: #general, #sede-a, #sede-b, #admin")
	fmt.Println("========================================")

	// Ciclo infinito para aceptar múltiples conexiones de clientes de forma concurrente
	for {
		conexion, err := servidor.Accept()
		if err != nil {
			fmt.Println("Error al aceptar la conexión del cliente:", err)
			continue
		}

		select {
		case semaforoConex <- struct{}{}:
			go func(conn net.Conn) {
				defer func() { <-semaforoConex }()
				manejarCliente(conn)
			}(conexion)
		default:
			fmt.Printf("Conexión rechazada por saturación (%d/%d activas) desde %s\n",
				MaxConexionesSimultaneas, MaxConexionesSimultaneas, conexion.RemoteAddr())
			_, _ = conexion.Write([]byte("SERVER_BUSY: límite de conexiones concurrentes alcanzado\n"))
			_ = conexion.Close()
		}
	}
}

// validarTokenConFastAPI consulta a FastAPI si el token Bearer pertenece a una sesión activa
// y obtiene el usuario y rol verificados.
func validarTokenConFastAPI(authBaseURL, token string) (*validacionTokenResp, error) {
	urlValidar := strings.TrimRight(authBaseURL, "/") + "/auth/validar"
	req, err := http.NewRequest("GET", urlValidar, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))

	clienteHTTP := services.NuevoClienteHTTP(urlValidar, 3*time.Second)
	resp, err := clienteHTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("error consultando FastAPI: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("token no válido o expirado (HTTP %d)", resp.StatusCode)
	}

	var datos validacionTokenResp
	if err := json.NewDecoder(resp.Body).Decode(&datos); err != nil || !datos.Valido {
		return nil, errors.New("respuesta de validación inválida")
	}

	return &datos, nil
}

// rechazar cierra una conexión que no pasó la autenticación y la anota en el monitor.
func rechazar(conexion net.Conn, respuesta, motivo string) {
	direccion := conexion.RemoteAddr().String()
	fmt.Printf("Conexión rechazada desde %s (%s): %s\n", direccion, chat.UbicarIP(direccion), motivo)
	_, _ = conexion.Write([]byte(respuesta + "\n"))
	_ = conexion.Close()
	procesador.RegistrarRechazo(direccion, motivo)
}

// manejarCliente gestiona la comunicación individual con cada cliente conectado
func manejarCliente(conexion net.Conn) {
	direccionCliente := conexion.RemoteAddr().String()
	lector := bufio.NewReader(conexion)

	// 1. Exigir y validar el token de sesión antes de admitir al cliente en el chat
	_ = conexion.SetReadDeadline(time.Now().Add(5 * time.Second))
	lineaAuth, err := lector.ReadString('\n')
	_ = conexion.SetReadDeadline(time.Time{})
	if err != nil {
		rechazar(conexion, "AUTH_ERR: falta credencial de sesión", fmt.Sprintf("no envió credencial de sesión (%v)", err))
		return
	}

	partes := strings.Fields(strings.TrimSpace(lineaAuth))
	if len(partes) != 2 || partes[0] != "AUTH" {
		rechazar(conexion, "AUTH_ERR: formato de autenticación inválido", "formato de autenticación inválido")
		return
	}

	validada, err := validarTokenConFastAPI(urlAutenticacion(), partes[1])
	if err != nil {
		rechazar(conexion, "AUTH_ERR: token inválido o expirado", err.Error())
		return
	}

	// 2. Cliente autenticado: creamos su sesión (con su sede y VLAN) y lo agregamos a la sala
	sesion, err := chat.NewSesion(conexion, validada.Username, validada.Rol, partes[1])
	if err != nil {
		rechazar(conexion, "AUTH_ERR: sesión inválida", err.Error())
		return
	}
	sala.Agregar(sesion)
	defer func() {
		// Si un administrador ya lo expulsó, Quitar devuelve false y no repetimos el aviso
		if sala.Quitar(sesion) {
			sala.DifundirTodos(sesion, fmt.Sprintf("*** %s salió del chat ***", sesion.Etiqueta()))
		}
		_ = sesion.Cerrar()
	}()

	fmt.Printf("Usuario autenticado '%s' (rol: %s) conectado desde %s [%s] (%d/%d)\n",
		sesion.GetUsuario(), sesion.GetRol(), direccionCliente, sesion.GetUbicacion(), len(semaforoConex), MaxConexionesSimultaneas)

	_ = sesion.Enviar("AUTH_OK: ¡Conectado exitosamente al Servidor de Chat Empresarial!")
	_ = sesion.Enviar(fmt.Sprintf("INFO: te conectaste desde %s y estás en #%s. Escribe /ayuda para ver los comandos.",
		sesion.GetUbicacion(), sesion.GetCanal()))
	sala.DifundirTodos(sesion, fmt.Sprintf("*** %s se unió al chat ***", sesion.Etiqueta()))

	for {
		// Lee lo que escribe el cliente línea por línea
		mensaje, err := lector.ReadString('\n')
		if err != nil {
			fmt.Println("Cliente desconectado:", direccionCliente)
			break
		}

		mensajeLimpio := strings.TrimSpace(mensaje)
		if mensajeLimpio == "" {
			continue
		}
		if mensajeLimpio == "SALIR" {
			fmt.Println("El cliente", direccionCliente, "solicitó salir del chat.")
			_ = sesion.Enviar("Conexión cerrada. ¡Hasta luego!")
			break
		}

		// Los comandos (/privado, /canal, /seguridad...) los resuelve el procesador,
		// que revisa el rol antes de ejecutar los que son solo para administradores.
		if comando, esComando := chat.ParsearComando(mensajeLimpio); esComando {
			procesador.Ejecutar(sesion, comando)
			continue
		}

		// Mensaje normal: va al canal en el que está el usuario. El remitente
		// lo pone el servidor con el usuario validado por FastAPI, no el cliente.
		procesador.Mensaje(sesion, mensajeLimpio)
	}
}
