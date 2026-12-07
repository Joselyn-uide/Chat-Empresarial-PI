// Programa para que el administrador recupere un historial cifrado con AES.
// Uso (PowerShell):
//
//	$env:HISTORIAL_CLAVE="<clave>"; go run .\cmd\descifrar\ data\historial_<usuario>_<fecha>.json.enc
//
// La clave se lee de una variable de entorno para que no quede escrita en el comando.
package main

import (
	"fmt"
	"os"

	"chat-empresarial/internal/storage"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Uso: go run ./cmd/descifrar <archivo.json.enc>")
		os.Exit(1)
	}
	clave := os.Getenv("HISTORIAL_CLAVE")
	if clave == "" {
		fmt.Println("Error: defina la variable HISTORIAL_CLAVE con la clave del historial")
		os.Exit(1)
	}
	historial := storage.NewHistorial()
	if err := historial.CargarCifrado(os.Args[1], clave); err != nil {
		fmt.Println("Error:", err)
		os.Exit(1)
	}
	fmt.Printf("Historial descifrado (%d mensajes):\n", historial.Cantidad())
	for _, m := range historial.ObtenerTodos() {
		fmt.Printf("[%s] %s: %s\n", m.GetFechaHora().Format("2006-01-02 15:04:05"), m.GetRemitente(), m.GetContenido())
	}
}
