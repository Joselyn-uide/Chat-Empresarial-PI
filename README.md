# Proyecto Integrador: Sistema de chat empresarial Cliente-Servidor con red segmentada

## Integrantes
* Joselyn Paulet Laguna Puetate 
* Jose Emiliano Velasco Sosa 
* Darwin Oswaldo Román Aguirre 

---

## Descripción del problema
Actualmente la empresa presenta dificultades en la comunicación interna entre los colaboradores que trabajan en sus dos sedes. Gran parte de la información operativa se transmite mediante llamadas, mensajes personales o correos electrónicos no centralizados, lo que provoca retrasos, pérdida de información y dificultad para mantener un registro ordenado de las conversaciones.

## Justificación del sistema seleccionado
Se desarrolló una aplicación de chat corporativo en arquitectura cliente-servidor para permitir a los empleados de ambas sedes comunicarse de forma directa, centralizada y sin depender de aplicaciones personales. El sistema utiliza el lenguaje Go por su alta eficiencia en el manejo de concurrencia mediante sockets y goroutines, y se integra con un microservicio de autenticación en FastAPI para proteger el acceso mediante hashes seguros.

## Objetivos del Proyecto
* **Objetivo General:** Desarrollar una aplicación de chat corporativo en arquitectura cliente/servidor, en el lenguaje Go, que permita la interacción concurrente y segura entre usuarios de dos unidades organizativas distintas, con verificación de identidad y sobre una infraestructura de red segmentada.
* **Objetivos Específicos:** 
  1.- Implementar funciones de mensajería bidireccional y gestión del historial básico.
  2.- Integrar el servicio de autenticación con FastAPI.
  3.- Controlar el acceso mediante hashing seguro.
  4.- Organizar el código bajo principios de Programación Orientada a Objetos (POO).
  5.-  Validar la conectividad mediante una red segmentada por VLANs y enrutamiento OSPF.

## Alcance del Proyecto
El proyecto abarca el diseño e implementación de un sistema que combina software y redes:
* **Software:** Lógica de chat cliente-servidor en Go y servicio de autenticación en FastAPI.
* **Infraestructura de Red:** Simulación en Cisco Packet Tracer de dos sedes interconectadas mediante VLANs, enlaces troncales (Trunk), Router-on-a-Stick, enrutamiento dinámico OSPF y redundancia RSTP.

## Exclusiones del Sistema
* No incluye despliegue en nubes comerciales de pago (AWS, Azure, Google Cloud); validación estrictamente local.
* No incluye llamadas de voz, videollamadas ni transmisión de archivos pesados (limitado a texto).
* No incluye aplicaciones móviles nativas ni pasarelas de mensajería pública externa.

---

## Arquitectura
~~~
[Cliente Go] --(1) POST /login usuario+contraseña+TOTP--> [FastAPI :8000]
     |                                                         |
     |<------------------- token de sesión (60 min) -----------|
     |
     +--(2) socket TCP/TLS :8080 "AUTH <token>"--> [Servidor Go] --(3) GET /auth/validar--> [FastAPI]
                                                        |
                          AUTH_OK / AUTH_ERR <----------+ (usuario y rol verificados)
~~~
El cliente se autentica primero en FastAPI y solo con un token válido el servidor Go lo admite en el chat. El servidor toma el nombre y el rol del usuario desde FastAPI, no desde el cliente.

## Requisitos de software
| Herramienta | Versión | Uso |
|---|---|---|
| Go | 1.21 o superior (probado con go1.24) | Compilar y ejecutar el servidor y el cliente |
| Python | 3.10 o superior | Ejecutar el servicio de autenticación FastAPI |
| Git | Cualquier versión reciente | Clonar el repositorio |
| OpenSSL (opcional) | Cualquier versión reciente | Generar el certificado TLS de pruebas |

La aplicación Go usa solo la librería estándar. Las librerías de Python están en `auth-service/requirements.txt`.

## Estructura del repositorio
~~~
Chat-Empresarial-PI/
├── app-go/
│   ├── go.mod                         → Módulo chat-empresarial
│   ├── cmd/server/main.go             → Servidor TCP/TLS: valida tokens, difunde mensajes, límite de conexiones
│   ├── cmd/client/main.go             → Cliente de consola con login y menú
│   └── internal/
│       ├── models/                    → Usuario y Mensaje (con serialización JSON)
│       ├── handlers/cliente.go        → ClienteChat: conectar, enviar, escuchar, desconectar
│       ├── services/validaciones.go   → Validaciones de entrada
│       ├── services/auth_client.go    → Cliente HTTP hacia FastAPI (/login)
│       ├── services/tls_helper.go     → Configuración TLS (verificación de certificado)
│       └── storage/                   → Historial en memoria y exportación JSON
├── auth-service/
│   ├── app/main.py                    → FastAPI: registro, login con bcrypt + TOTP, RBAC, auditoría
│   ├── crear_admin.py                 → Crea el primer Administrador (solo desde el servidor)
│   ├── migrar_a_sqlite.py             → Pasa los usuarios del antiguo usuarios.json a usuarios.db
│   ├── totp_helper.py                 → Genera el código TOTP de prueba a partir del secreto
│   ├── tests/                         → Scripts de pruebas de seguridad
│   └── requirements.txt
├── network/                           → Topología Packet Tracer, direccionamiento y diagramas
├── research/                          → Instrumento y datos de medición (Estadística)
└── docs/                              → Informes de fases anteriores
~~~

## Instalación y ejecución paso a paso
1. Clonar el repositorio:
   ```bash
   git clone https://github.com/Joselyn-uide/Chat-Empresarial-PI.git
   cd Chat-Empresarial-PI
   ```
2. **Servicio de autenticación (Terminal 1):**
   ```bash
   cd auth-service
   pip install -r requirements.txt
   python crear_admin.py              # solo la primera vez: crea el Administrador
   uvicorn app.main:app --host 0.0.0.0 --port 8000
   ```
   Los empleados se registran con `POST /register` (Swagger en `http://127.0.0.1:8000/docs`). El rol siempre queda como Empleado; solo un Administrador autenticado puede crear otro Administrador (`POST /admin/usuarios/crear`).
3. **Servidor de chat (Terminal 2):**
   ```bash
   cd app-go
   go run ./cmd/server
   ```
4. **Cliente (Terminal 3, y otra para un segundo usuario):**
   ```bash
   cd app-go
   go run ./cmd/client
   ```
   Ingresar la URL de FastAPI, la IP y el puerto del servidor (Enter usa los valores por defecto), el usuario, la contraseña y el código TOTP. Para obtener el código de prueba: `python auth-service/totp_helper.py <SECRETO_TOTP>`.
5. Menú del cliente:
   - `1` Enviar mensaje
   - `2` Ver el historial de la sesión
   - `3` Guardar el historial en la carpeta `data/` (cifrado con AES-256 si está definida `HISTORIAL_CLAVE`)
   - `4` Salir (envía `SALIR`)
   - `5` Ver usuarios conectados (solo rol Administrador)

## Variables de entorno
| Variable | Componente | Valor por defecto | Descripción |
|---|---|---|---|
| `CHAT_ADDR` | Servidor Go | `:8080` | IP y puerto de escucha del chat (ej. `0.0.0.0:8080`) |
| `AUTH_SERVICE_URL` | Servidor Go | `http://127.0.0.1:8000` | Dirección de FastAPI para validar tokens |
| `TLS_CERT`, `TLS_KEY` | Servidor Go | (vacío) | Certificado y llave: si se definen, el chat usa TLS |
| `TLS_SOCKET` | Cliente Go | (vacío) | `1` para conectarse al chat por TLS |
| `TLS_CA_FILE` | Cliente y servidor Go | (vacío) | Certificado de confianza para verificar el TLS |
| `TLS_SKIP_VERIFY` | Cliente y servidor Go | (vacío) | `1` omite la verificación del certificado (solo pruebas) |
| `HISTORIAL_CLAVE` | Cliente Go y `cmd/descifrar` | (vacío) | Clave (mínimo 12 caracteres) para cifrar el historial con AES-256-GCM |

### Historial cifrado
Si se define `HISTORIAL_CLAVE`, la opción 3 del menú guarda `data/historial_<usuario>_<fecha>.json.enc` cifrado. Solo quien tenga la clave (el administrador) puede recuperarlo:
```powershell
$env:HISTORIAL_CLAVE="<clave>"; go run .\cmd\descifrar\ data\historial_<usuario>_<fecha>.json.enc
```
La clave nunca se escribe en el código ni se sube al repositorio.

### Activar TLS en el chat
```bash
openssl req -x509 -newkey rsa:2048 -nodes -keyout key.pem -out cert.pem -days 90 \
  -subj "/CN=chat-empresarial" -addext "subjectAltName=IP:127.0.0.1"
TLS_CERT=cert.pem TLS_KEY=key.pem go run ./cmd/server          # servidor
TLS_SOCKET=1 TLS_CA_FILE=cert.pem go run ./cmd/client          # cliente
```
Si el servidor está en otra sede, se agrega su IP al `subjectAltName`. Los archivos `.pem` no se suben al repositorio.

## Datos de prueba seguros
El repositorio no incluye usuarios, contraseñas, tokens ni secretos TOTP. Los usuarios se guardan en la base de datos SQLite `auth-service/usuarios.db` (módulo `sqlite3` de Python, sin instalar nada adicional), con las contraseñas en hash bcrypt y consultas parametrizadas. `usuarios.db` y `auditoria_accesos.json` se generan al ejecutar el servicio y están en `.gitignore`. Si tenían usuarios en el antiguo `usuarios.json`, ejecuten `python migrar_a_sqlite.py` una vez.

## Pruebas
```bash
cd app-go
go vet ./...      # análisis estático
go test ./...     # pruebas unitarias de validaciones, historial y cifrado AES
go test -race ./...
python probar_concurrencia.py <TOKEN>   # límite de conexiones simultáneas
```

## Licencia
Este proyecto se distribuye bajo la licencia **GNU General Public License v3.0** (archivo `LICENSE`).

## Créditos y atribuciones
- Librería estándar de Go (The Go Authors, licencia BSD).
- FastAPI, Uvicorn, Pydantic (licencia MIT), bcrypt (licencia Apache 2.0) y slowapi (licencia MIT).
- Algoritmo TOTP según el RFC 6238, implementado con la librería estándar de Python.
- Cisco Packet Tracer para la simulación de la red.
- Diagramas y capturas: elaboración propia.

## Declaración de uso de Inteligencia Artificial
Utilizamos **Claude (Anthropic)**, **ChatGPT (OpenAI)** y **Gemini (Google)** como herramientas de apoyo para:
- Orientación en la estructura modular del código en Go, el manejo de errores y la concurrencia.
- Sugerencias de código para el cliente, el historial, las validaciones, la integración con FastAPI y TLS, que revisamos, probamos y adaptamos.
- Revisión de redacción de la documentación.

Todo el código fue revisado, ejecutado y validado por los integrantes del equipo, quienes entienden y pueden explicar su funcionamiento.

## Funcionalidades implementadas
- Comunicación cliente-servidor por TCP, con TLS opcional verificado.
- Autenticación en FastAPI con bcrypt y segundo factor TOTP antes de abrir el socket.
- Validación del token de sesión en el servidor Go (`/auth/validar`) y rechazo de tokens inválidos.
- Autorización por roles: comando `/conectados` solo para Administrador; RBAC en FastAPI.
- Varios usuarios simultáneos, con límite de conexiones concurrentes en el servidor.
- Envío y recepción de mensajes en tiempo real; el servidor identifica al remitente.
- Validación de mensajes en el cliente y en el servidor.
- Historial de la sesión en memoria con exportación e importación JSON, y opción de guardarlo cifrado con AES-256-GCM.
- Registro de auditoría de inicios de sesión.

## Limitaciones conocidas
- Las sesiones de FastAPI se guardan en memoria: si el servicio se reinicia, los usuarios deben volver a iniciar sesión.
- El historial no se guarda de forma automática: el usuario lo exporta con la opción 3. La clave AES se deriva con SHA-256 de un texto, sin un gestor de claves.
- FastAPI se ejecuta por HTTP en el entorno de pruebas; para HTTPS se debe iniciar Uvicorn con `--ssl-certfile` y `--ssl-keyfile`.

## Autores y contribuciones
Joselyn Paulet Laguna Puetate: diseño, desarrollo e implementación del sistema de chat, documentación y pruebas.

Jose Emiliano Velasco Sosa: programación del servidor y cliente en Go, integración con FastAPI y validación del funcionamiento.

Darwin Oswaldo Román Aguirre: infraestructura de red, integración de componentes, documentación y pruebas de conectividad.

## Videos
- Avance 1: https://drive.google.com/file/d/1BgLwMJoLMNJwATurPaoKMaBrOg6PJpEg/view?usp=drivesdk
- Avance 2: https://youtube.com/watch?v=4O63v6W47ZY&feature=shared
- Final: (agregar enlace)
