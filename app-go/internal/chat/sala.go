package chat

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// Errores propios al cambiar de canal.
var (
	ErrCanalNoExiste    = errors.New("ese canal no existe; usa /canales para ver la lista")
	ErrCanalNoPermitido = errors.New("no tienes permiso para entrar a ese canal")
)

// Sala reúne a todas las sesiones conectadas y los canales disponibles.
// Usamos composición: la Sala contiene Sesiones y Canales, y un solo mutex
// protege todo porque cada cliente se atiende en su propia goroutine.
type Sala struct {
	mu       sync.Mutex
	sesiones map[*Sesion]struct{}
	canales  map[string]Canal
	orden    []string // para mostrar los canales siempre en el mismo orden
}

// NewSala crea la sala con los canales iniciales.
func NewSala(canales []Canal) *Sala {
	sala := &Sala{
		sesiones: make(map[*Sesion]struct{}),
		canales:  make(map[string]Canal),
	}
	for _, c := range canales {
		sala.canales[c.GetNombre()] = c
		sala.orden = append(sala.orden, c.GetNombre())
	}
	return sala
}

// Agregar registra una sesión nueva en la sala.
func (sa *Sala) Agregar(s *Sesion) {
	sa.mu.Lock()
	defer sa.mu.Unlock()
	sa.sesiones[s] = struct{}{}
}

// Quitar saca una sesión de la sala. Devuelve false si ya no estaba
// (por ejemplo, si un administrador la expulsó antes).
func (sa *Sala) Quitar(s *Sesion) bool {
	sa.mu.Lock()
	defer sa.mu.Unlock()
	if _, ok := sa.sesiones[s]; !ok {
		return false
	}
	delete(sa.sesiones, s)
	return true
}

// Cantidad devuelve cuántos usuarios hay conectados.
func (sa *Sala) Cantidad() int {
	sa.mu.Lock()
	defer sa.mu.Unlock()
	return len(sa.sesiones)
}

// BuscarUsuario devuelve la sesión de un usuario (sin importar mayúsculas) o nil.
func (sa *Sala) BuscarUsuario(nombre string) *Sesion {
	sa.mu.Lock()
	defer sa.mu.Unlock()
	for s := range sa.sesiones {
		if strings.EqualFold(s.GetUsuario(), strings.TrimSpace(nombre)) {
			return s
		}
	}
	return nil
}

// Conectados devuelve una copia de las sesiones, ordenadas por nombre.
func (sa *Sala) Conectados() []*Sesion {
	sa.mu.Lock()
	defer sa.mu.Unlock()
	lista := make([]*Sesion, 0, len(sa.sesiones))
	for s := range sa.sesiones {
		lista = append(lista, s)
	}
	sort.Slice(lista, func(i, j int) bool { return lista[i].GetUsuario() < lista[j].GetUsuario() })
	return lista
}

// DifundirCanal envía una línea a todos los que están en un canal, menos al remitente.
// Devuelve a cuántos usuarios les llegó. Si falla uno, seguimos con los demás.
func (sa *Sala) DifundirCanal(remitente *Sesion, canal, linea string) int {
	sa.mu.Lock()
	defer sa.mu.Unlock()
	enviados := 0
	for s := range sa.sesiones {
		if s == remitente || s.canal != canal {
			continue
		}
		if err := s.Enviar(linea); err != nil {
			fmt.Println(err)
			continue
		}
		enviados++
	}
	return enviados
}

// DifundirTodos envía una línea a todos los conectados (avisos del sistema y anuncios).
// remitente puede ser nil.
func (sa *Sala) DifundirTodos(remitente *Sesion, linea string) int {
	sa.mu.Lock()
	defer sa.mu.Unlock()
	enviados := 0
	for s := range sa.sesiones {
		if s == remitente {
			continue
		}
		if err := s.Enviar(linea); err == nil {
			enviados++
		}
	}
	return enviados
}

// AvisarAdministradores envía una línea solo a los administradores conectados.
func (sa *Sala) AvisarAdministradores(linea string) {
	sa.mu.Lock()
	defer sa.mu.Unlock()
	for s := range sa.sesiones {
		if s.EsAdministrador() {
			_ = s.Enviar(linea)
		}
	}
}

// CambiarCanal mueve a la sesión a otro canal, si existe y si su regla lo permite.
func (sa *Sala) CambiarCanal(s *Sesion, nombre string) (Canal, error) {
	sa.mu.Lock()
	defer sa.mu.Unlock()
	canal, ok := sa.canales[NormalizarCanal(nombre)]
	if !ok {
		return Canal{}, ErrCanalNoExiste
	}
	if !canal.PuedeEntrar(s) {
		return Canal{}, ErrCanalNoPermitido
	}
	s.canal = canal.GetNombre()
	return canal, nil
}

// DescribirCanales arma la lista de canales para una sesión: cuántos hay en cada
// uno y si esa sesión puede entrar.
func (sa *Sala) DescribirCanales(s *Sesion) []string {
	sa.mu.Lock()
	defer sa.mu.Unlock()
	lineas := make([]string, 0, len(sa.orden))
	for _, nombre := range sa.orden {
		canal := sa.canales[nombre]
		cuantos := 0
		for otra := range sa.sesiones {
			if otra.canal == nombre {
				cuantos++
			}
		}
		marca := ""
		switch {
		case s.canal == nombre:
			marca = " <- estás aquí"
		case !canal.PuedeEntrar(s):
			marca = " (sin acceso)"
		}
		lineas = append(lineas, fmt.Sprintf("#%s - %s (%d conectados)%s", nombre, canal.GetDescripcion(), cuantos, marca))
	}
	return lineas
}
