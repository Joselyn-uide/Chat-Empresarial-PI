# JJD Chat · Interfaz gráfica (Go)

La interfaz es un programa de Go (`cmd/gui`). Al abrirlo, muestra JJD Chat en el navegador de la computadora.

- **No cambia la red.** Usa los mismos puertos que el cliente de consola: **8000** para FastAPI y **8080** para el chat. No hay que tocar los switches, R1 ni el firewall.
- **No usa librerías nuevas.** Solo usa Go estándar, así que `go.mod` queda igual y no necesita internet para compilar.
- **La página solo se abre en la misma computadora** (`127.0.0.1`). Nadie de la red puede usar la sesión abierta.

---

## 1. Copiar al repositorio

1. Descompriman `JJD_Chat_interfaz.zip` **encima** de la carpeta del repositorio. Las rutas empiezan con `app-go/...`.
2. Abran PowerShell en la carpeta `app-go` y escriban:

   ```
   go build ./...
   go test ./...
   ```

   Las dos órdenes deben terminar sin errores. En `go test` todas las líneas dicen `ok`.

---

## 2. Probar en UNA sola computadora

Van a abrir **4 ventanas de PowerShell**.

**Ventana 1 · FastAPI** (en la carpeta `auth-service`)
```
python -m uvicorn app.main:app --host 0.0.0.0 --port 8000
```

**Ventana 2 · Servidor del chat** (en la carpeta `app-go`)
```
go run ./cmd/server
```

**Ventana 3 · Interfaz del Administrador** (en la carpeta `app-go`)
```
go run ./cmd/gui
```
El navegador se abre solo en `http://127.0.0.1:8090`. Entren con el usuario Administrador y su código TOTP.

**Ventana 4 · Interfaz del Empleado** (en la carpeta `app-go`)
```
$env:GUI_ADDR="127.0.0.1:8091"
go run ./cmd/gui
```
Se abre una segunda página en `http://127.0.0.1:8091`. Entren con un usuario Empleado.

> ⚠️ **Ojo con el TOTP:** FastAPI no acepta el mismo código dos veces. Si un login falla con "Código TOTP ya utilizado", esperen 30 segundos al siguiente código.

---

## 3. Lista de pruebas (marquen cada una)

| # | Prueba | Qué tiene que pasar |
|---|---|---|
| 1 | Escribir un mensaje en #GENERAL | Primero dice **Pendiente**, luego **Enviado** y luego **Recibido**. La otra ventana lo ve. |
| 2 | Tocar el nombre de alguien en "Conectados" y escribir | Sale un **mensaje privado**. Al otro le aparecen la tarjeta "Mensaje privado sin leer", el número en su nombre y la etiqueta **SIN LEER**. |
| 3 | El Empleado toca **#ADMIN** | Sale el aviso **ACCESO_DENEGADO** con el candado que tiembla. |
| 4 | El Administrador envía un **Anuncio** | Al Empleado le sale el aviso morado con la **campanita** que se mueve. |
| 5 | Alerta de seguridad: en otra ventana de PowerShell escriban esto **3 veces**:<br>`Test-NetConnection 127.0.0.1 -Port 8080` | Al Administrador le sale **ALERTA_SEGURIDAD**, con el ícono ⚠️ que tiembla. |
| 6 | El Administrador toca **Actualizar** en el panel | Muestra a los conectados con su IP y sede, las conexiones rechazadas y los logins fallidos de FastAPI. |
| 7 | **Guardar historial** | Guarda el archivo en `app-go/data/`. Si antes de abrir la interfaz escriben `$env:HISTORIAL_CLAVE="unaClaveLarga"`, lo guarda **cifrado**. |
| 8 | El Administrador **expulsa** al Empleado | Al Empleado le sale la pantalla "Te sacaron del chat". |
| 9 | **+ Nueva cuenta** (Administrador) | FastAPI responde 201 y muestra la clave TOTP de la cuenta nueva. |
| 10 | **Regístrate** (en el inicio) | Crea la cuenta como **Empleado** y muestra la clave TOTP una sola vez. |
| 11 | Equivocarse en la contraseña 6 veces seguidas | Sale la pantalla de **bloqueo (HTTP 429)** con la cuenta regresiva de 60 segundos. |
| 12 | Botón **Modo oscuro / Modo claro** | Toda la pantalla cambia. Siempre empieza en claro. |

---

## 4. Probar en la red del Proyecto Integrador

En la laptop conectada a la **VLAN 10** (usuarios):

1. Abran la interfaz con `go run ./cmd/gui`.
2. En el inicio de sesión, abran **"Conexión"** y toquen **"Red del PI (10.10.20.2)"**.
3. Entren. En el encabezado van a ver su sede y su IP real (por ejemplo, **Sede A · Usuarios · 10.10.10.150**).

Desde la **VLAN 30** (invitados), la interfaz muestra **"No llegamos al servidor"**. Así tiene que ser, porque el firewall de R1 lo bloquea.

> Recuerden que el servidor acepta como máximo **3 conexiones al mismo tiempo** (`MaxConexionesSimultaneas`).

---

## 5. Crear el programa .exe (opcional)

```
go build -o JJDChat.exe ./cmd/gui
```
Con doble clic en `JJDChat.exe` se abre la interfaz. La ventana negra que aparece tiene que quedar abierta mientras usan el chat.

---

## 6. Qué archivos cambian

**Nuevos (interfaz)**
- `app-go/cmd/gui/main.go`: el programa. Abre la página en `127.0.0.1:8090` y el navegador.
- `app-go/internal/gui/eventos.go`: el `Interprete`, que convierte cada línea del servidor en un evento (mensaje, privado, anuncio, alerta…).
- `app-go/internal/gui/difusor.go`: el `Difusor`, que reparte los eventos a la página (con mutex y channels).
- `app-go/internal/gui/aplicacion.go`: la `Aplicacion`, que guarda la sesión y usa el **mismo `ClienteChat`** que la consola.
- `app-go/internal/gui/web.go`: las rutas de la página. Solo atiende a `127.0.0.1` y pide una clave aleatoria en cada ejecución.
- `app-go/internal/gui/web/index.html`: la pantalla con el diseño JJD: inicio, registro, bloqueo, avisos, chat de Administrador y de Empleado.
- `app-go/internal/gui/eventos_test.go` y `web_test.go`: 5 pruebas nuevas.
- `app-go/internal/services/registro.go`: registro (`/register`) y "Nueva cuenta" del Administrador (`/admin/usuarios/crear`).
- `app-go/internal/storage/guardar_sesion.go`: la regla para guardar el historial, que ahora comparten la consola y la interfaz.

**Modificados**
- `app-go/internal/handlers/cliente.go`: guarda el lector de la conexión. Antes, si el mensaje INFO llegaba pegado a AUTH_OK, se podía perder. También tiene `DireccionLocal()`.
- `app-go/internal/services/auth_client.go`: tiene dos errores propios, `ErrDemasiadosIntentos` (429) y `ErrAuthNoDisponible`.
- `app-go/cmd/client/main.go`: usa `storage.GuardarSesion` (hace lo mismo que antes).
- `app-go/cmd/README.md`: tabla con los programas.
- `research/instruments/medir_rendimiento.py`: es el script de Darwin (versión del 13-dic) con un solo arreglo. Con el servidor nuevo, la confirmación termina con el destino (`Servidor recibido -> texto (#general)`), y el script antes daba TIMEOUT en `mensaje_confirmacion`. Ahora funciona con el servidor viejo y con el nuevo.
- `.gitignore`: ahora también ignora `app-go/data/` (historiales), para que nunca se suban por error.

**También van en el zip** (son las 4 funciones de antes, por si todavía no las subieron): `internal/chat/*`, `internal/services/auditoria.go` y `cmd/server/main.go`.

**No cambia:** FastAPI, `go.mod` ni la red.

---

## 7. Subir a GitHub (cuando las pruebas pasen)

```
git checkout -b interfaz-grafica
git add app-go
git commit -m "Interfaz gráfica JJD Chat (cmd/gui) con el mismo ClienteChat"
git push -u origin interfaz-grafica
```
Después abran un Pull Request y lo revisan juntos. **No suban** la carpeta `data/` ni archivos con claves.
