package gui

import "sync"

// MaxRecientes es cuántos eventos recordamos para que, si se recarga la página,
// el chat vuelva a aparecer con lo que ya había llegado en esta sesión.
const MaxRecientes = 300

// Difusor reparte cada evento a todas las pestañas abiertas de la interfaz.
// Cada pestaña se suscribe con un channel; el mutex protege el mapa y la lista.
type Difusor struct {
	mu         sync.Mutex
	suscritos  map[chan Evento]struct{}
	recientes  []Evento
	maxGuardar int
}

// NewDifusor es el constructor del difusor.
func NewDifusor() *Difusor {
	return &Difusor{suscritos: make(map[chan Evento]struct{}), maxGuardar: MaxRecientes}
}

// Suscribir devuelve un channel nuevo y los eventos que ya habían llegado.
func (d *Difusor) Suscribir() (chan Evento, []Evento) {
	d.mu.Lock()
	defer d.mu.Unlock()
	ch := make(chan Evento, 64)
	d.suscritos[ch] = struct{}{}
	copia := make([]Evento, len(d.recientes))
	copy(copia, d.recientes)
	return ch, copia
}

// Cancelar quita una pestaña que se cerró.
func (d *Difusor) Cancelar(ch chan Evento) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := d.suscritos[ch]; ok {
		delete(d.suscritos, ch)
		close(ch)
	}
}

// Publicar guarda el evento y lo manda a todas las pestañas.
// Si una pestaña está atrasada no la esperamos: así un navegador lento no frena el chat.
func (d *Difusor) Publicar(ev Evento) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.recientes = append(d.recientes, ev)
	if len(d.recientes) > d.maxGuardar {
		d.recientes = d.recientes[len(d.recientes)-d.maxGuardar:]
	}
	for ch := range d.suscritos {
		select {
		case ch <- ev:
		default:
		}
	}
}

// Limpiar borra lo guardado; lo usamos al iniciar una sesión nueva.
func (d *Difusor) Limpiar() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.recientes = nil
}
