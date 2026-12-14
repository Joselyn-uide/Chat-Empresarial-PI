package chat

import (
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
)

// RolAdministrador es el rol que FastAPI entrega a los administradores.
const RolAdministrador = "Administrador"

// CanalPorDefecto es el canal en el que entra todo usuario al conectarse.
const CanalPorDefecto = "general"

// Sesion representa a un usuario autenticado que está conectado al servidor.
// Todos sus atributos son privados: el resto del código solo los usa a través
// de los métodos, así nadie puede cambiar el rol o el nombre desde fuera.
type Sesion struct {
	conexion  net.Conn
	usuario   string
	rol       string
	token     string
	ubicacion Ubicacion
	canal     string
	desde     time.Time
	escritura sync.Mutex // dos goroutines pueden escribirle al mismo usuario a la vez
}

// NewSesion crea la sesión con los datos que FastAPI ya validó.
func NewSesion(conexion net.Conn, usuario, rol, token string) (*Sesion, error) {
	if conexion == nil {
		return nil, errors.New("la sesión necesita una conexión")
	}
	usuario = strings.TrimSpace(usuario)
	if usuario == "" {
		return nil, errors.New("la sesión necesita un nombre de usuario")
	}
	return &Sesion{
		conexion:  conexion,
		usuario:   usuario,
		rol:       rol,
		token:     strings.TrimSpace(token),
		ubicacion: UbicarIP(conexion.RemoteAddr().String()),
		canal:     CanalPorDefecto,
		desde:     time.Now(),
	}, nil
}

// Métodos de acceso (solo lectura).
func (s *Sesion) GetUsuario() string           { return s.usuario }
func (s *Sesion) GetRol() string               { return s.rol }
func (s *Sesion) GetToken() string             { return s.token }
func (s *Sesion) GetUbicacion() Ubicacion      { return s.ubicacion }
func (s *Sesion) GetDireccion() string         { return s.conexion.RemoteAddr().String() }
func (s *Sesion) GetConectadoDesde() time.Time { return s.desde }

// GetCanal devuelve el canal donde está el usuario. Solo lo cambia la Sala,
// que lo protege con su propio mutex.
func (s *Sesion) GetCanal() string { return s.canal }

// EsAdministrador indica si la sesión tiene el rol Administrador.
func (s *Sesion) EsAdministrador() bool { return s.rol == RolAdministrador }

// Etiqueta es lo que ven los demás junto a cada mensaje: nombre, sede y VLAN.
func (s *Sesion) Etiqueta() string {
	return fmt.Sprintf("%s · %s", s.usuario, s.ubicacion)
}

// Enviar escribe una línea al cliente de esta sesión.
func (s *Sesion) Enviar(texto string) error {
	s.escritura.Lock()
	defer s.escritura.Unlock()
	if _, err := s.conexion.Write([]byte(texto + "\n")); err != nil {
		return fmt.Errorf("no se pudo enviar a %s: %w", s.usuario, err)
	}
	return nil
}

// Cerrar termina la conexión de la sesión (se usa al salir o al ser expulsado).
func (s *Sesion) Cerrar() error {
	return s.conexion.Close()
}
