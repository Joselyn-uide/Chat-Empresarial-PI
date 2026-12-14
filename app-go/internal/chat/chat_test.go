package chat

import (
	"bufio"
	"net"
	"strings"
	"testing"
	"time"
)

// conexionFalsa simula la conexión de un cliente con net.Pipe y una IP de origen elegida.
type conexionFalsa struct {
	net.Conn
	ip string
}

func (c conexionFalsa) RemoteAddr() net.Addr {
	return &net.TCPAddr{IP: net.ParseIP(c.ip), Port: 50000}
}

// nuevaSesionPrueba crea una sesión y devuelve también el lado del "cliente" para leer lo que le llega.
func nuevaSesionPrueba(t *testing.T, usuario, rol, ip string) (*Sesion, *bufio.Reader) {
	t.Helper()
	servidor, cliente := net.Pipe()
	t.Cleanup(func() { servidor.Close(); cliente.Close() })
	s, err := NewSesion(conexionFalsa{Conn: servidor, ip: ip}, usuario, rol, "token")
	if err != nil {
		t.Fatal(err)
	}
	return s, bufio.NewReader(cliente)
}

func leerLinea(t *testing.T, r *bufio.Reader) string {
	t.Helper()
	ch := make(chan string, 1)
	go func() {
		l, _ := r.ReadString('\n')
		ch <- strings.TrimSpace(l)
	}()
	select {
	case l := <-ch:
		return l
	case <-time.After(2 * time.Second):
		t.Fatal("no llegó ninguna línea")
		return ""
	}
}

func TestUbicarIP(t *testing.T) {
	casos := map[string]string{
		"10.10.10.150:58609": "Sede A - Usuarios",
		"10.10.20.2":         "Sede A - Servidores",
		"10.10.30.100":       "Sede A - Invitados",
		"10.10.99.5":         "Sede A - Administración",
		"10.10.11.120":       "Sede B - Usuarios",
		"10.10.20.18":        "Sede B - Servidores",
		"127.0.0.1:63439":    "Local - Este equipo",
		"8.8.8.8":            "Externa - Fuera del plan",
	}
	for ip, esperado := range casos {
		if got := UbicarIP(ip).String(); got != esperado {
			t.Errorf("UbicarIP(%s) = %q, se esperaba %q", ip, got, esperado)
		}
	}
}

func TestCanalPuedeEntrar(t *testing.T) {
	empleadoA, _ := nuevaSesionPrueba(t, "Ashley", "Empleado", "10.10.10.150")
	admin, _ := nuevaSesionPrueba(t, "Ivan", RolAdministrador, "127.0.0.1")
	sedeB := NewCanal("#Sede-B", "", "Sede B", false)
	soloAdmin := NewCanal("admin", "", "", true)

	if sedeB.PuedeEntrar(empleadoA) {
		t.Error("un empleado de la Sede A no debería entrar a #sede-b")
	}
	if soloAdmin.PuedeEntrar(empleadoA) {
		t.Error("un empleado no debería entrar a #admin")
	}
	if !sedeB.PuedeEntrar(admin) || !soloAdmin.PuedeEntrar(admin) {
		t.Error("el administrador debería entrar a todos los canales")
	}
	if sedeB.GetNombre() != "sede-b" {
		t.Errorf("el nombre del canal no se normalizó: %q", sedeB.GetNombre())
	}
}

func TestMensajePrivadoSoloLlegaAlDestinatario(t *testing.T) {
	sala := NewSala(CanalesIniciales())
	ashley, _ := nuevaSesionPrueba(t, "Ashley", "Empleado", "10.10.10.150")
	ivan, lectorIvan := nuevaSesionPrueba(t, "Ivan", RolAdministrador, "127.0.0.1")
	sala.Agregar(ashley)
	sala.Agregar(ivan)

	var destino Destino = NewDestinoUsuario("ivan") // sin importar mayúsculas
	go func() {
		if n, err := destino.Entregar(sala, ashley, "hola"); err != nil || n != 1 {
			t.Errorf("Entregar devolvió n=%d err=%v", n, err)
		}
	}()
	linea := leerLinea(t, lectorIvan)
	if !strings.HasPrefix(linea, "[privado de Ashley · Sede A - Usuarios]") {
		t.Errorf("línea inesperada: %q", linea)
	}

	if _, err := NewDestinoUsuario("Nadie").Entregar(sala, ashley, "hola"); err != ErrUsuarioNoConectado {
		t.Errorf("se esperaba ErrUsuarioNoConectado, llegó %v", err)
	}
	if _, err := NewDestinoUsuario("Ashley").Entregar(sala, ashley, "hola"); err != ErrPrivadoASiMismo {
		t.Errorf("se esperaba ErrPrivadoASiMismo, llegó %v", err)
	}
}

func TestCambiarCanalRespetaPermisos(t *testing.T) {
	sala := NewSala(CanalesIniciales())
	ashley, _ := nuevaSesionPrueba(t, "Ashley", "Empleado", "10.10.10.150")
	sala.Agregar(ashley)

	if _, err := sala.CambiarCanal(ashley, "sede-a"); err != nil {
		t.Errorf("Ashley (Sede A) debería poder entrar a #sede-a: %v", err)
	}
	if _, err := sala.CambiarCanal(ashley, "admin"); err != ErrCanalNoPermitido {
		t.Errorf("se esperaba ErrCanalNoPermitido, llegó %v", err)
	}
	if _, err := sala.CambiarCanal(ashley, "no-existe"); err != ErrCanalNoExiste {
		t.Errorf("se esperaba ErrCanalNoExiste, llegó %v", err)
	}
	if ashley.GetCanal() != "sede-a" {
		t.Errorf("Ashley debería seguir en #sede-a, está en #%s", ashley.GetCanal())
	}
}

func TestMonitorAlertaUnaSolaVezAlLlegarAlUmbral(t *testing.T) {
	m := NewMonitorIntentos(3, 2*time.Minute)
	t0 := time.Now()
	alertas := 0
	for i := 0; i < 5; i++ {
		if _, alerta := m.registrarEn("10.10.10.150:4000", "token inválido", t0.Add(time.Duration(i)*time.Second)); alerta {
			alertas++
		}
	}
	if alertas != 1 {
		t.Errorf("se esperaba 1 alerta, hubo %d", alertas)
	}
	// Un intento fuera de la ventana vuelve a empezar la cuenta
	if n, _ := m.registrarEn("10.10.10.150:4001", "token inválido", t0.Add(10*time.Minute)); n != 1 {
		t.Errorf("fuera de la ventana la cuenta debería volver a 1, quedó en %d", n)
	}
	if len(m.Recientes(3)) != 3 {
		t.Error("Recientes(3) debería devolver 3 intentos")
	}
}

func TestParsearComando(t *testing.T) {
	c, ok := ParsearComando("  /PRIVADO Ivan hola qué tal ")
	if !ok || c.GetNombre() != "/privado" || c.GetArgs() != "Ivan hola qué tal" {
		t.Errorf("comando mal separado: %+v", c)
	}
	if _, ok := ParsearComando("hola"); ok {
		t.Error("un texto normal no es un comando")
	}
}
