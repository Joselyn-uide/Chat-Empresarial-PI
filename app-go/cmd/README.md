# Carpeta: cmd/
Aquí pondremos el código principal que servirá para que corra el servidor y el programa del chat.

## Programas

| Carpeta | Qué hace | Cómo se ejecuta (desde `app-go`) |
|---|---|---|
| `server` | Servidor del chat (TCP, puerto 8080). Valida el token con FastAPI. | `go run ./cmd/server` |
| `client` | Cliente de consola con menú numerado. | `go run ./cmd/client` |
| `gui` | **Interfaz gráfica JJD Chat.** Abre una página en el navegador de este equipo (`http://127.0.0.1:8090`) y usa el mismo `ClienteChat` que la consola. | `go run ./cmd/gui` |
| `descifrar` | Abre un historial guardado con cifrado AES-256. | `go run ./cmd/descifrar` |

La interfaz gráfica no cambia la red: hacia afuera usa los mismos puertos que la consola
(8000 para FastAPI y 8080 para el chat). La página solo se puede abrir desde el mismo equipo.
