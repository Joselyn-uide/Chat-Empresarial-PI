import json
import os
import secrets
import bcrypt
from fastapi import FastAPI, HTTPException, Depends, Request
from fastapi.security import HTTPBearer, HTTPAuthorizationCredentials
from pydantic import BaseModel
from slowapi import Limiter, _rate_limit_exceeded_handler
from slowapi.util import get_remote_address
from slowapi.errors import RateLimitExceeded

# Inicialización del limitador de tasa basado en la dirección IP del cliente
limiter = Limiter(key_func=get_remote_address)

app = FastAPI(title="Microservicio de Autenticación y Control de Acceso (RBAC) - Chat Empresarial")

# Asociar el manejador de excepciones de Rate Limiting (HTTP 429)
app.state.limiter = limiter
app.add_exception_handler(RateLimitExceeded, _rate_limit_exceeded_handler)

DB_FILE = "usuarios.json"
ROLES_VALIDOS ={"Empleado", "Administrador"}

# Almacén en memoria de sesiones activas: { token: {"username": ..., "rol": ...} }
sesiones_activas = {}

# Esquema de seguridad nativo para Swagger UI (Bearer Token)
security = HTTPBearer()
security_opcional= HTTPBearer(auto_error=False)

# Modelos de entrada
class UsuarioRegistro(BaseModel):
    username: str
    password: str
    rol: str = "Empleado"

class UsuarioLogin(BaseModel):
    username: str
    password: str

# Funciones auxiliares para leer/guardar usuarios
def cargar_usuarios() -> dict:
    if not os.path.exists(DB_FILE):
        return {}
    with open(DB_FILE, "r", encoding="utf-8") as f:
        return json.load(f)

def guardar_usuarios(usuarios: dict):
    with open(DB_FILE, "w", encoding="utf-8") as f:
        json.dump(usuarios, f, indent=4)

# Dependencia de Autorización RBAC
def obtener_sesion_actual(credentials: HTTPAuthorizationCredentials = Depends(security)):
    token = credentials.credentials.strip()
    sesion = sesiones_activas.get(token)
    if not sesion:
        raise HTTPException(status_code=401, detail="Sesión inválida o expirada")
    return sesion

def obtener_sesion_opcional(credentials: HTTPAuthorizationCredentials | None = Depends(security_opcional)):
    if credentials is None:
        return None
    token = credentials.credentials.strip()
    return sesiones_activas.get(token)

def requerir_roles(roles_permitidos: set):
    def verificador(sesion: dict = Depends(obtener_sesion_actual)):
        if sesion["rol"] not in roles_permitidos:
            raise HTTPException(
                status_code=403,
                detail=f"Acceso denegado: el rol '{sesion['rol']}' no tiene privilegios suficientes para este recurso administrativo."
            )
        return sesion
    return verificador

def _crear_cuenta_en_bd(username: str, password: str, rol: str):
    username = username.strip()
    rol = rol.strip()

    if len(username) < 3 or len(password) < 6:
        raise HTTPException(status_code=400, detail="Usuario (min 3) o contraseña (min 6) muy cortos")

    if rol not in ROLES_VALIDOS:
        raise HTTPException(
            status_code=400,
            detail=f"Rol inválido. Los roles permitidos según el diseño de seguridad son: {', '.join(sorted(ROLES_VALIDOS))}"
        )

    usuarios = cargar_usuarios()
    if username in usuarios:
        raise HTTPException(status_code=409, detail="El usuario ya existe")

    salt = bcrypt.gensalt()
    password_hash = bcrypt.hashpw(password.encode("utf-8"), salt).decode("utf-8")

    usuarios[username] = {
        "username": username,
        "password_hash": password_hash,
        "rol": rol
    }
    guardar_usuarios(usuarios)
    return {"mensaje": f"Usuario '{username}' registrado exitosamente", "rol": rol}

# 1. Endpoint de Registro de Usuario (nunca permite autoasignarse "Administrador")
@app.post("/register", status_code=201)
def registrar_usuario(
    datos: UsuarioRegistro,
    sesion: dict | None = Depends(obtener_sesion_opcional)
):
    rol_solicitado = datos.rol.strip()
    es_admin = sesion is not None and sesion.get("rol") == "Administrador"

    if rol_solicitado == "Administrador" and not es_admin:
        raise HTTPException(
            status_code=403,
            detail="Acceso denegado: se requiere autorización de Administrador para asignar el rol Administrador."
        )

    rol_final = rol_solicitado if es_admin else "Empleado"
    return _crear_cuenta_en_bd(datos.username, datos.password, rol_final)


# 2. Endpoint exclusivo para que un Administrador cree cuentas (Empleado o Administrador)
@app.post("/admin/usuarios/crear", status_code=201)
def crear_usuario_administrativo(
    datos: UsuarioRegistro,
    _sesion: dict = Depends(requerir_roles({"Administrador"}))
):
    return _crear_cuenta_en_bd(datos.username, datos.password, datos.rol)

# 3. Endpoint de Inicio de Sesión (Login)
@app.post("/login")
@limiter.limit("5/minute")
def iniciar_sesion(request:Request, datos: UsuarioLogin):
    usuarios = cargar_usuarios()
    usuario = usuarios.get(datos.username.strip())

    # Verificar existencia y comparar hash
    if not usuario or not bcrypt.checkpw(
        datos.password.encode("utf-8"),
        usuario["password_hash"].encode("utf-8")
    ):
        raise HTTPException(status_code=401, detail="Credenciales inválidas")

    # Generar token de sesión temporal
    token_sesion = secrets.token_hex(16)
    sesiones_activas[token_sesion] = {
        "username": usuario["username"],
        "rol": usuario["rol"]
    }
    return {
        "mensaje": "Autenticación exitosa",
        "username": usuario["username"],
        "rol": usuario["rol"],
        "token": token_sesion
    }


# 4. Validación de token para servicios internos (como el servidor TCP en Go)
@app.get("/auth/validar")
def validar_token_sesion(sesion: dict = Depends(obtener_sesion_actual)):
    return {
        "valido": True,
        "username": sesion["username"],
        "rol": sesion["rol"]
    }


# 5. Recurso Operativo (Permitido para Empleados y Administradores)
@app.get("/chat/mensajes")
def acceder_chat_operativo(sesion: dict = Depends(requerir_roles({"Empleado", "Administrador"}))):
    return {
        "estado": "Acceso permitido",
        "usuario": sesion["username"],
        "rol": sesion["rol"],
        "recurso": "Historial de chat activo y envío de mensajes corporativos"
    }

# 6. Módulo Administrativo Exclusivo (Restringido solo a Administrador)
@app.post("/admin/usuarios")
def gestionar_cuentas_administrativas(sesion: dict = Depends(requerir_roles({"Administrador"}))):
    return {
        "estado": "Acceso administrativo concedido",
        "usuario": sesion["username"],
        "rol": sesion["rol"],
        "mensaje": "Acción administrativa ejecutada con éxito (Gestión de cuentas/auditoría)"
    } 
