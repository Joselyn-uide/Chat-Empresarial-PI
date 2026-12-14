package chat

import (
	"errors"
	"fmt"
	"strings"
)

// Errores propios al entregar un mensaje.
var (
	ErrUsuarioNoConectado = errors.New("ese usuario no está conectado")
	ErrPrivadoASiMismo    = errors.New("no puedes enviarte un mensaje privado a ti mismo")
)

// Destino es cualquier lugar al que se puede mandar un mensaje.
// Usamos una interfaz porque el servidor entrega igual un mensaje a un canal
// completo o a una sola persona: solo llama a Entregar() y cada tipo decide
// a quién le llega. Si mañana agregamos otro destino (por ejemplo, un grupo),
// basta con crear otro tipo que cumpla esta interfaz.
type Destino interface {
	Descripcion() string
	Entregar(sala *Sala, remitente *Sesion, texto string) (int, error)
}

// DestinoCanal entrega el mensaje a todos los que están en un canal.
type DestinoCanal struct {
	canal string
}

// NewDestinoCanal crea el destino a partir del nombre del canal.
func NewDestinoCanal(canal string) DestinoCanal {
	return DestinoCanal{canal: NormalizarCanal(canal)}
}

// Descripcion devuelve "#general", "#sede-a", etc.
func (d DestinoCanal) Descripcion() string { return "#" + d.canal }

// Entregar envía el mensaje a todos los del canal menos al remitente.
// En #general mantenemos el formato de siempre; en los otros canales agregamos su nombre.
func (d DestinoCanal) Entregar(sala *Sala, remitente *Sesion, texto string) (int, error) {
	linea := fmt.Sprintf("[%s] %s", remitente.Etiqueta(), texto)
	if d.canal != CanalPorDefecto {
		linea = fmt.Sprintf("[#%s] %s", d.canal, linea)
	}
	return sala.DifundirCanal(remitente, d.canal, linea), nil
}

// DestinoUsuario entrega el mensaje solo a una persona (mensaje privado).
type DestinoUsuario struct {
	usuario string
}

// NewDestinoUsuario crea el destino a partir del nombre del usuario.
func NewDestinoUsuario(usuario string) DestinoUsuario {
	return DestinoUsuario{usuario: strings.TrimSpace(usuario)}
}

// Descripcion devuelve "privado a <usuario>".
func (d DestinoUsuario) Descripcion() string { return "privado a " + d.usuario }

// Entregar busca al usuario en la sala y le envía el mensaje solo a él.
func (d DestinoUsuario) Entregar(sala *Sala, remitente *Sesion, texto string) (int, error) {
	receptor := sala.BuscarUsuario(d.usuario)
	if receptor == nil {
		return 0, ErrUsuarioNoConectado
	}
	if receptor == remitente {
		return 0, ErrPrivadoASiMismo
	}
	if err := receptor.Enviar(fmt.Sprintf("[privado de %s] %s", remitente.Etiqueta(), texto)); err != nil {
		return 0, err
	}
	return 1, nil
}
