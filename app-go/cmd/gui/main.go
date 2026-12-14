// Interfaz gráfica de JJD Chat.
// Para ejecutarla, desde la carpeta app-go: go run ./cmd/gui
//
// El programa abre una página en el navegador de este equipo (http://127.0.0.1:8090).
// La página solo se ve en este equipo: hacia la red usa los mismos puertos que el
// cliente de consola (8000 para FastAPI y 8080 para el chat), así que no hay que
// cambiar nada en los switches ni en el firewall de R1.
//
// Variables opcionales:
//
//	GUI_ADDR          dirección local de la página (por defecto 127.0.0.1:8090)
//	CHAT_SERVIDOR     IP del servidor que aparece ya escrita (por defecto 127.0.0.1)
//	CHAT_PUERTO       puerto del chat (por defecto 8080)
//	AUTH_SERVICE_URL  dirección de FastAPI (por defecto http://127.0.0.1:8000)
//	GUI_NO_ABRIR=1    no abrir el navegador solo (útil para pruebas)
package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"chat-empresarial/internal/gui"
	"chat-empresarial/internal/services"
)

func main() {
	if err := ejecutar(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func ejecutar() error {
	direccion := variable("GUI_ADDR", "127.0.0.1:8090")
	host, _, err := net.SplitHostPort(direccion)
	if err != nil {
		return fmt.Errorf("GUI_ADDR inválida (%s): %w", direccion, err)
	}
	// La interfaz guarda una sesión abierta: no la dejamos visible para la red
	if host != "127.0.0.1" && host != "localhost" {
		return errors.New("por seguridad, GUI_ADDR debe usar 127.0.0.1 o localhost")
	}

	web, err := gui.NewServidorWeb(gui.Configuracion{
		URLAuth: variable("AUTH_SERVICE_URL", "http://127.0.0.1:8000"),
		IP:      variable("CHAT_SERVIDOR", "127.0.0.1"),
		Puerto:  variable("CHAT_PUERTO", "8080"),
		Cifrado: services.ConfigTLSClienteSocket() != nil,
		Version: "1.0",
	})
	if err != nil {
		return err
	}

	oyente, err := net.Listen("tcp", direccion)
	if err != nil {
		return fmt.Errorf("no se pudo abrir %s (¿ya hay otra ventana de JJD Chat abierta? usa otro GUI_ADDR): %w", direccion, err)
	}
	servidor := &http.Server{Handler: web.Rutas(), ReadHeaderTimeout: 5 * time.Second}

	url := "http://" + direccion + "/"
	fmt.Println("========================================")
	fmt.Println("          JJD Chat · Interfaz")
	fmt.Println("========================================")
	fmt.Println(" Abre en el navegador:", url)
	fmt.Println(" Para cerrar: Ctrl + C en esta ventana")
	fmt.Println("========================================")

	if variable("GUI_NO_ABRIR", "") == "" {
		if err := abrirNavegador(url); err != nil {
			fmt.Println("No se pudo abrir el navegador solo. Copia la dirección de arriba.")
		}
	}

	// Al presionar Ctrl + C avisamos SALIR al servidor y cerramos la página con orden
	senal := make(chan os.Signal, 1)
	signal.Notify(senal, os.Interrupt, syscall.SIGTERM)
	errServidor := make(chan error, 1)
	go func() { errServidor <- servidor.Serve(oyente) }()

	select {
	case err := <-errServidor:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-senal:
		fmt.Println("\nCerrando JJD Chat…")
	}
	_ = web.CerrarSesion()
	ctx, cancelar := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancelar()
	return servidor.Shutdown(ctx)
}

// variable lee una variable de entorno o devuelve el valor por defecto.
func variable(nombre, porDefecto string) string {
	if v := strings.TrimSpace(os.Getenv(nombre)); v != "" {
		return v
	}
	return porDefecto
}

// abrirNavegador abre la dirección con el programa que use cada sistema.
func abrirNavegador(url string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		return exec.Command("open", url).Start()
	default:
		return exec.Command("xdg-open", url).Start()
	}
}
