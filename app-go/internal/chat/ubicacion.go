// Package chat
// En este paquete pusimos la lógica del lado del servidor: las sesiones de los
// usuarios conectados, la sala, los canales, los mensajes privados y el monitor
// de intentos rechazados. Así cmd/server/main.go solo se encarga de aceptar
// conexiones y de leer lo que envía cada cliente.
package chat

import (
	"net"
	"strings"
)

// Ubicacion indica desde qué sede y qué segmento (VLAN) se conecta un usuario.
// La podemos calcular porque el router R1 no hace NAT entre las redes internas,
// así que el servidor recibe la IP real de cada cliente.
type Ubicacion struct {
	sede     string
	segmento string
}

// segmentoRed relaciona una subred del plan de direccionamiento con su sede y su VLAN.
type segmentoRed struct {
	red      *net.IPNet
	sede     string
	segmento string
}

// planDeRed es el direccionamiento del proyecto integrador (igual que en network/addressing).
var planDeRed = construirPlan([][3]string{
	{"10.10.10.0/24", "Sede A", "Usuarios"},
	{"10.10.20.0/28", "Sede A", "Servidores"},
	{"10.10.30.64/25", "Sede A", "Invitados"},
	{"10.10.99.0/28", "Sede A", "Administración"},
	{"10.10.11.0/24", "Sede B", "Usuarios"},
	{"10.10.20.16/28", "Sede B", "Servidores"},
	{"10.10.31.0/25", "Sede B", "Invitados"},
	{"10.10.99.16/28", "Sede B", "Administración"},
})

func construirPlan(filas [][3]string) []segmentoRed {
	plan := make([]segmentoRed, 0, len(filas))
	for _, f := range filas {
		_, red, err := net.ParseCIDR(f[0])
		if err != nil {
			continue // una fila mal escrita no debe tumbar el servidor
		}
		plan = append(plan, segmentoRed{red: red, sede: f[1], segmento: f[2]})
	}
	return plan
}

// UbicarIP devuelve la sede y el segmento de una IP. Acepta "10.10.10.150" o "10.10.10.150:58609".
func UbicarIP(direccion string) Ubicacion {
	host := strings.TrimSpace(direccion)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return Ubicacion{sede: "Desconocida", segmento: "Desconocido"}
	}
	if ip.IsLoopback() {
		return Ubicacion{sede: "Local", segmento: "Este equipo"}
	}
	for _, s := range planDeRed {
		if s.red.Contains(ip) {
			return Ubicacion{sede: s.sede, segmento: s.segmento}
		}
	}
	return Ubicacion{sede: "Externa", segmento: "Fuera del plan"}
}

// GetSede devuelve la sede ("Sede A", "Sede B", "Local"...).
func (u Ubicacion) GetSede() string { return u.sede }

// GetSegmento devuelve el nombre de la VLAN ("Usuarios", "Servidores"...).
func (u Ubicacion) GetSegmento() string { return u.segmento }

// String permite imprimir la ubicación directamente con fmt (interfaz fmt.Stringer).
func (u Ubicacion) String() string {
	return u.sede + " - " + u.segmento
}
