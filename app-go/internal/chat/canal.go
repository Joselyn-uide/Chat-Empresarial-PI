package chat

import "strings"

// Canal es un espacio de conversación dentro de la sala.
// Cada canal define quién puede entrar: todos, solo una sede o solo administradores.
type Canal struct {
	nombre      string
	descripcion string
	sede        string // si no está vacío, solo entran usuarios de esa sede (y los administradores)
	soloAdmin   bool
}

// NewCanal crea un canal. El nombre se guarda en minúsculas y sin el símbolo #.
func NewCanal(nombre, descripcion, sede string, soloAdmin bool) Canal {
	return Canal{
		nombre:      NormalizarCanal(nombre),
		descripcion: descripcion,
		sede:        sede,
		soloAdmin:   soloAdmin,
	}
}

// NormalizarCanal acepta "#Sede-A", "sede-a" o " #sede-a " y devuelve "sede-a".
func NormalizarCanal(nombre string) string {
	return strings.ToLower(strings.TrimPrefix(strings.TrimSpace(nombre), "#"))
}

// CanalesIniciales son los canales con los que arranca el servidor.
func CanalesIniciales() []Canal {
	return []Canal{
		NewCanal("general", "Toda la empresa", "", false),
		NewCanal("sede-a", "Solo personal de la Sede A", "Sede A", false),
		NewCanal("sede-b", "Solo personal de la Sede B", "Sede B", false),
		NewCanal("admin", "Solo administradores", "", true),
	}
}

// GetNombre devuelve el nombre del canal sin #.
func (c Canal) GetNombre() string { return c.nombre }

// GetDescripcion devuelve el texto que se muestra en /canales.
func (c Canal) GetDescripcion() string { return c.descripcion }

// PuedeEntrar aplica la regla de autorización del canal a una sesión.
// Los administradores pueden entrar a todos los canales.
func (c Canal) PuedeEntrar(s *Sesion) bool {
	if s.EsAdministrador() {
		return true
	}
	if c.soloAdmin {
		return false
	}
	if c.sede != "" {
		return s.GetUbicacion().GetSede() == c.sede
	}
	return true
}
