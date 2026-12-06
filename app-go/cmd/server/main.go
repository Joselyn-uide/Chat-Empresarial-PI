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
	"sort"
	"strings"
	"sync"
	"time"

	"chat-empresarial/internal/services"
)

const MaxConexionesSimultaneas = 3 // Límite configurable (ej. 3 para pruebas, 50 en producción)

// Comando del chat que solo puede usar el rol Administrador (control de autorización en Go).
const (
	ComandoConectados = "/conectados"
	RolAdministrador  = "Administrador"
)

// Guardamos las conexiones de todos los clientes conectados para poder
// reenviarles los mensajes (broadcast). Usamos un mutex porque cada cliente
// se atiende en su propia goroutine y todas usan este mapa al mismo tiempo.
var (
	clientes      = make(map[net.Conn]string) //conexion -> nombreUsuario
	clientesMu    sync.Mutex
	semaforoConex = make(chan struct{}, MaxConexionesSimultaneas)
)

type validacionTokenResp struct {
	Valido   bool   `json:"valido"`
	Username string `json:"username"`
	Rol      string `json:"rol"`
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

	estadoCifrado := "TCP plano"
	if modoTLS {
		estadoCifrado = "TLS (cifrado)"
	}

	fmt.Println("========================================")
	fmt.Println(" Servidor de Chat Empresarial Iniciado")
	fmt.Printf(" Puerto: %s | Transporte: %s | Límite concurrencia: %d\n", puerto, estadoCifrado, MaxConexionesSimultaneas)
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

// agregarCliente registra una nueva conexión en la lista de clientes.
func agregarCliente(conexion net.Conn, username string) {
	clientesMu.Lock()
	defer clientesMu.Unlock()
	clientes[conexion] = username
}

// quitarCliente elimina una conexión de la lista cuando el cliente se va.
func quitarCliente(conexion net.Conn) {
	clientesMu.Lock()
	defer clientesMu.Unlock()
	delete(clientes, conexion)
}

// listarConectados devuelve los nombres de los usuarios conectados, ordenados.
func listarConectados() string {
	clientesMu.Lock()
	defer clientesMu.Unlock()
	nombres := make([]string, 0, len(clientes))
	for _, nombre := range clientes {
		nombres = append(nombres, nombre)
	}
	sort.Strings(nombres)
	return strings.Join(nombres, ", ")
}

// difundir envía un mensaje a todos los clientes conectados, excepto al remitente.
// Si falla el envío a uno de ellos, lo informamos y seguimos con los demás.
func difundir(remitente net.Conn, mensaje string) {
	clientesMu.Lock()
	defer clientesMu.Unlock()
	for conexion := range clientes {
		if conexion == remitente {
			continue
		}
		if _, err := conexion.Write([]byte(mensaje + "\n")); err != nil {
			fmt.Println("No se pudo enviar el mensaje a", conexion.RemoteAddr(), ":", err)
		}
	}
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
		fmt.Printf("Conexión rechazada desde %s: no envió credencial de sesión (%v)\n", direccionCliente, err)
		_, _ = conexion.Write([]byte("AUTH_ERR: falta credencial de sesión\n"))
		_ = conexion.Close()
		return
	}

	partes := strings.Fields(strings.TrimSpace(lineaAuth))
	if len(partes) != 2 || partes[0] != "AUTH" {
		fmt.Printf("Conexión rechazada desde %s: formato de autenticación inválido\n", direccionCliente)
		_, _ = conexion.Write([]byte("AUTH_ERR: formato de autenticación inválido\n"))
		_ = conexion.Close()
		return
	}

	authURL := strings.TrimSpace(os.Getenv("AUTH_SERVICE_URL"))
	if authURL == "" {
		authURL = "http://127.0.0.1:8000"
	}
	sesionValidada, err := validarTokenConFastAPI(authURL, partes[1])
	if err != nil {
		fmt.Printf("Conexión rechazada desde %s: %v\n", direccionCliente, err)
		_, _ = conexion.Write([]byte("AUTH_ERR: token inválido o expirado\n"))
		_ = conexion.Close()
		return
	}

	//2. Cliente autenticado: registrar en el mapa y habilitar la sala de chat
	agregarCliente(conexion, sesionValidada.Username)
	defer func() {
		quitarCliente(conexion)
		_ = conexion.Close()
		difundir(conexion, fmt.Sprintf("*** %s salió del chat ***", sesionValidada.Username))
	}()

	fmt.Printf("Usuario autenticado '%s' (rol: %s) conectado desde %s (%d/%d)\n",
		sesionValidada.Username, sesionValidada.Rol, direccionCliente, len(semaforoConex), MaxConexionesSimultaneas)

	_, _ = conexion.Write([]byte("AUTH_OK: ¡Conectado exitosamente al Servidor de Chat Empresarial!\n"))
	difundir(conexion, fmt.Sprintf("*** %s se unió al chat ***", sesionValidada.Username))

	for {
		//Lee lo que escribe el cliente linea por linea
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
			_, _ = conexion.Write([]byte("Conexión cerrada. ¡Hasta luego!\n"))
			break
		}

		// Autorización: el comando /conectados es exclusivo del rol Administrador
		if mensajeLimpio == ComandoConectados {
			if sesionValidada.Rol != RolAdministrador {
				fmt.Printf("Acceso denegado: '%s' (rol %s) intentó usar %s\n", sesionValidada.Username, sesionValidada.Rol, ComandoConectados)
				_, _ = conexion.Write([]byte("ACCESO_DENEGADO: el comando /conectados es exclusivo del rol Administrador\n"))
				continue
			}
			_, _ = conexion.Write([]byte("Usuarios conectados: " + listarConectados() + "\n"))
			continue
		}

		// Validamos también en el servidor, porque un cliente modificado podría saltarse la validación local
		texto, err := services.ValidarMensaje(mensajeLimpio)
		if err != nil {
			_, _ = conexion.Write([]byte("ERROR: mensaje rechazado: " + err.Error() + "\n"))
			continue
		}

		// El remitente lo pone el servidor con el usuario validado por FastAPI, no el cliente
		linea := fmt.Sprintf("[%s] %s", sesionValidada.Username, texto)
		fmt.Printf("Mensaje recibido de %s: %s\n", direccionCliente, linea)
		_, _ = conexion.Write([]byte("Servidor recibido -> " + texto + "\n"))
		difundir(conexion, linea)
	}
}
