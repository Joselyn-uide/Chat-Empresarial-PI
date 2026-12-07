package storage

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"unicode/utf8"

	"chat-empresarial/internal/models"
)

// MinLongitudClave es el largo mínimo de la clave del historial.
const MinLongitudClave = 12

var (
	ErrClaveCorta        = fmt.Errorf("la clave del historial debe tener al menos %d caracteres", MinLongitudClave)
	ErrDescifrado        = errors.New("no se pudo descifrar: la clave es incorrecta o el archivo fue modificado")
	ErrArchivoIncompleto = errors.New("el archivo cifrado está incompleto")
)

// nuevoCifrador prepara AES-256 en modo GCM. La clave de 32 bytes se obtiene
// con SHA-256 a partir del texto que define el administrador.
// GCM, además de cifrar, detecta si alguien modificó el archivo.
func nuevoCifrador(clave string) (cipher.AEAD, error) {
	if utf8.RuneCountInString(clave) < MinLongitudClave {
		return nil, ErrClaveCorta
	}
	llave := sha256.Sum256([]byte(clave))
	bloque, err := aes.NewCipher(llave[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(bloque)
}

// CifrarAES cifra los datos. El resultado lleva al inicio el nonce
// (número aleatorio de un solo uso) que se necesita para descifrar.
func CifrarAES(datos []byte, clave string) ([]byte, error) {
	gcm, err := nuevoCifrador(clave)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("no se pudo generar el nonce: %w", err)
	}
	return gcm.Seal(nonce, nonce, datos, nil), nil
}

// DescifrarAES recupera los datos originales con la misma clave.
func DescifrarAES(cifrado []byte, clave string) ([]byte, error) {
	gcm, err := nuevoCifrador(clave)
	if err != nil {
		return nil, err
	}
	if len(cifrado) < gcm.NonceSize() {
		return nil, ErrArchivoIncompleto
	}
	nonce, datos := cifrado[:gcm.NonceSize()], cifrado[gcm.NonceSize():]
	claro, err := gcm.Open(nil, nonce, datos, nil)
	if err != nil {
		return nil, ErrDescifrado
	}
	return claro, nil
}

// GuardarCifrado exporta el historial a JSON y lo guarda cifrado con AES.
func (h *Historial) GuardarCifrado(ruta, clave string) error {
	mensajes := h.ObtenerTodos()
	if len(mensajes) == 0 {
		return ErrHistorialVacio
	}
	datos, err := json.Marshal(mensajes)
	if err != nil {
		return fmt.Errorf("no se pudo convertir el historial a JSON: %w", err)
	}
	cifrado, err := CifrarAES(datos, clave)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return fmt.Errorf("no se pudo crear la carpeta: %w", err)
	}
	// 0o600: solo el usuario dueño del archivo puede leerlo
	if err := os.WriteFile(ruta, cifrado, 0o600); err != nil {
		return fmt.Errorf("no se pudo escribir el archivo %s: %w", ruta, err)
	}
	return nil
}

// CargarCifrado lee un historial cifrado y lo carga si la clave es correcta.
func (h *Historial) CargarCifrado(ruta, clave string) error {
	cifrado, err := os.ReadFile(ruta)
	if err != nil {
		return fmt.Errorf("no se pudo leer el archivo %s: %w", ruta, err)
	}
	datos, err := DescifrarAES(cifrado, clave)
	if err != nil {
		return err
	}
	var mensajes []*models.Mensaje
	if err := json.Unmarshal(datos, &mensajes); err != nil {
		return fmt.Errorf("el contenido descifrado no es un historial válido: %w", err)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.mensajes = mensajes
	return nil
}
