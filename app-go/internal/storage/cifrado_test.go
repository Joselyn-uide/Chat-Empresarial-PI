package storage

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"chat-empresarial/internal/models"
)

const claveDePrueba = "clave-de-prueba-123"

func TestGuardarYCargarCifrado(t *testing.T) {
	h := NewHistorial()
	m, _ := models.NewMensaje("ana", "mensaje confidencial")
	_ = h.Agregar(m)
	ruta := filepath.Join(t.TempDir(), "historial.json.enc")

	if err := h.GuardarCifrado(ruta, claveDePrueba); err != nil {
		t.Fatalf("no se guardó: %v", err)
	}
	contenido, _ := os.ReadFile(ruta)
	if bytes.Contains(contenido, []byte("confidencial")) {
		t.Fatal("el archivo cifrado no debe contener el texto del mensaje")
	}

	recuperado := NewHistorial()
	if err := recuperado.CargarCifrado(ruta, claveDePrueba); err != nil {
		t.Fatalf("no se pudo descifrar con la clave correcta: %v", err)
	}
	if recuperado.ObtenerTodos()[0].GetContenido() != "mensaje confidencial" {
		t.Fatal("el contenido recuperado no coincide")
	}
}

func TestCargarCifradoConClaveIncorrecta(t *testing.T) {
	h := NewHistorial()
	m, _ := models.NewMensaje("ana", "hola")
	_ = h.Agregar(m)
	ruta := filepath.Join(t.TempDir(), "historial.json.enc")
	_ = h.GuardarCifrado(ruta, claveDePrueba)

	err := NewHistorial().CargarCifrado(ruta, "otra-clave-distinta")
	if !errors.Is(err, ErrDescifrado) {
		t.Fatalf("se esperaba ErrDescifrado, se obtuvo: %v", err)
	}
}

func TestClaveCorta(t *testing.T) {
	if _, err := CifrarAES([]byte("x"), "corta"); !errors.Is(err, ErrClaveCorta) {
		t.Fatalf("se esperaba ErrClaveCorta, se obtuvo: %v", err)
	}
}
