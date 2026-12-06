package models

import (
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// Mensaje representa la estructura de un mensaje enviado en el chat
type Mensaje struct {
	remitente string
	contenido string
	fechaHora time.Time
}

// NewMensaje es la función constructora para crear y validar un mensaje de texto
func NewMensaje(remitente, contenido string) (*Mensaje, error) {
	remitente = strings.TrimSpace(remitente)
	contenido = strings.TrimSpace(contenido)

	if remitente == "" {
		return nil, errors.New("El remitente del mensaje no puede estar vacío")
	}
	if contenido == "" {
		return nil, errors.New("El contenido del mensaje no puede estar vacío")
	}

	return &Mensaje{
		remitente: remitente,
		contenido: contenido,
		fechaHora: time.Now(),
	}, nil
}

// GetRemitente retorna el remitente del mensaje
func (m *Mensaje) GetRemitente() string {
	return m.remitente
}

// GetContenido retorna el contenido del mensaje
func (m *Mensaje) GetContenido() string {
	return m.contenido
}

// GetFechaHora retorna la fecha y hora en que se envió el mensaje
func (m *Mensaje) GetFechaHora() time.Time {
	return m.fechaHora
}

// mensajeJSON es la forma en que guardamos un Mensaje en un archivo JSON.
// La necesitamos porque los atributos de Mensaje son privados (encapsulamiento)
// y el paquete encoding/json solo puede leer y escribir campos públicos.
type mensajeJSON struct {
	Remitente string    `json:"remitente"`
	Contenido string    `json:"contenido"`
	FechaHora time.Time `json:"fecha_hora"`
}

// MarshalJSON convierte el mensaje a JSON (serialización) sin exponer sus atributos.
func (m *Mensaje) MarshalJSON() ([]byte, error) {
	return json.Marshal(mensajeJSON{
		Remitente: m.remitente,
		Contenido: m.contenido,
		FechaHora: m.fechaHora,
	})
}

// UnmarshalJSON reconstruye el mensaje desde JSON (deserialización).
// Usa receptor por puntero porque modifica el estado del mensaje,
// y vuelve a validar los datos con el constructor NewMensaje.
func (m *Mensaje) UnmarshalJSON(datos []byte) error {
	var aux mensajeJSON
	if err := json.Unmarshal(datos, &aux); err != nil {
		return err
	}
	valido, err := NewMensaje(aux.Remitente, aux.Contenido)
	if err != nil {
		return err
	}
	valido.fechaHora = aux.FechaHora
	*m = *valido
	return nil
}
