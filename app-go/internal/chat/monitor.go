package chat

import (
	"fmt"
	"net"
	"sync"
	"time"
)

// IntentoRechazado guarda una conexión que el servidor no aceptó.
type IntentoRechazado struct {
	ip        string
	ubicacion Ubicacion
	motivo    string
	hora      time.Time
}

// String permite mostrar el intento en el panel de seguridad.
func (i IntentoRechazado) String() string {
	return fmt.Sprintf("%s %s (%s): %s", i.hora.Format("15:04:05"), i.ip, i.ubicacion, i.motivo)
}

// MonitorIntentos cuenta las conexiones rechazadas por IP. Si una misma IP
// llega al umbral dentro de la ventana de tiempo, avisamos a los administradores.
type MonitorIntentos struct {
	mu        sync.Mutex
	umbral    int
	ventana   time.Duration
	fallos    map[string][]time.Time
	recientes []IntentoRechazado
	maxLista  int
}

// NewMonitorIntentos crea el monitor. Ejemplo: 3 intentos en 2 minutos.
func NewMonitorIntentos(umbral int, ventana time.Duration) *MonitorIntentos {
	if umbral < 1 {
		umbral = 3
	}
	return &MonitorIntentos{
		umbral:   umbral,
		ventana:  ventana,
		fallos:   make(map[string][]time.Time),
		maxLista: 10,
	}
}

// Registrar anota un rechazo. Devuelve cuántos lleva esa IP dentro de la ventana
// y true solo cuando justo alcanza el umbral (así la alerta no se repite en cada intento).
func (m *MonitorIntentos) Registrar(direccion, motivo string) (int, bool) {
	return m.registrarEn(direccion, motivo, time.Now())
}

func (m *MonitorIntentos) registrarEn(direccion, motivo string, ahora time.Time) (int, bool) {
	ip := direccion
	if h, _, err := net.SplitHostPort(direccion); err == nil {
		ip = h
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	// Nos quedamos solo con los fallos que siguen dentro de la ventana
	vigentes := make([]time.Time, 0, len(m.fallos[ip])+1)
	for _, t := range m.fallos[ip] {
		if ahora.Sub(t) <= m.ventana {
			vigentes = append(vigentes, t)
		}
	}
	vigentes = append(vigentes, ahora)
	m.fallos[ip] = vigentes

	m.recientes = append(m.recientes, IntentoRechazado{ip: ip, ubicacion: UbicarIP(ip), motivo: motivo, hora: ahora})
	if len(m.recientes) > m.maxLista {
		m.recientes = m.recientes[len(m.recientes)-m.maxLista:]
	}
	return len(vigentes), len(vigentes) == m.umbral
}

// Recientes devuelve los últimos n intentos rechazados, del más nuevo al más viejo.
func (m *MonitorIntentos) Recientes(n int) []IntentoRechazado {
	m.mu.Lock()
	defer m.mu.Unlock()
	lista := make([]IntentoRechazado, 0, n)
	for i := len(m.recientes) - 1; i >= 0 && len(lista) < n; i-- {
		lista = append(lista, m.recientes[i])
	}
	return lista
}

// GetUmbral y GetVentana sirven para mostrar la configuración en el panel.
func (m *MonitorIntentos) GetUmbral() int            { return m.umbral }
func (m *MonitorIntentos) GetVentana() time.Duration { return m.ventana }
