import base64
import hashlib
import hmac
import json
import os
import secrets
import sqlite3
import struct
import time
from contextlib import closing
from datetime import datetime, timezone
import bcrypt
from fastapi import FastAPI, HTTPException, Depends, Request
from fastapi.security import HTTPBearer, HTTPAuthorizationCredentials
from pydantic import BaseModel
from slowapi import Limiter, _rate_limit_exceeded_handler
from slowapi.util import get_remote_address
from slowapi.errors import RateLimitExceeded

# Inicialización del limitador de tasa basado en la dirección IP del cliente
limiter = Limiter(key_func=get_remote_address)

app = FastAPI(title="Microservicio de Autenticación y Control de Acceso (RBAC + 2FA) - Chat Empresarial")

# Asociar el manejador de excepciones de Rate Limiting (HTTP 429)
app.state.limiter = limiter
app.add_exception_handler(RateLimitExceeded, _rate_limit_exceeded_handler)

DB_FILE = "usuarios.db"  # Base de datos SQLite (antes usuarios.json)
AUDIT_FILE = "auditoria_accesos.json"
ROLES_VALIDOS ={"Empleado", "Administrador"}

# Almacén en memoria de sesiones activas: { token: {"username": ..., "rol": ..., "expira": ...} }
sesiones_activas = {}
SESION_MINUTOS = 60  # Tiempo de vida del token de sesión

# Último código TOTP aceptado por usuario, para que no se pueda reutilizar (RF-SEC-06)
ultimo_totp_usado = {}

# Esquema de seguridad nativo para Swagger UI (Bearer Token)
security = HTTPBearer()
security_opcional= HTTPBearer(auto_error=False)

# Modelos de entrada
class UsuarioRegistro(BaseModel):
    username: str
    password: str
    rol: str = "Empleado"
    habilitar_2fa: bool = True

class UsuarioLogin(BaseModel):
    username: str
    password: str
    totp_code: str | None = None 
    
    
def generar_secreto_totp() -> str:
    # Genera secreto en Base32 (16 bytes -> 26 chars) compatible con RFC 6238
    raw = secrets.token_bytes(16)
    return base64.b32encode(raw).decode("utf-8").rstrip("=")


def calcular_totp(secreto_b32: str, offset_ventanas: int = 0) -> str:
    limpio = secreto_b32.strip().upper()
    padding = "=" * ((8 - len(limpio) % 8) % 8)
    key = base64.b32decode(limpio + padding, casefold=True)
    contador = int(time.time() // 30) + offset_ventanas
    msg = struct.pack(">Q", contador)
    digest = hmac.new(key, msg, hashlib.sha1).digest()
    offset = digest[-1] & 0x0F
    codigo = (struct.unpack(">I", digest[offset:offset + 4])[0] & 0x7FFFFFFF) % 1_000_000
    return f"{codigo:06d}"


def verificar_totp(secreto_b32: str, codigo_ingresado: str | None) -> bool:
    if not secreto_b32 or not codigo_ingresado:
        return False
    limpio_cod = codigo_ingresado.strip()
    if not (len(limpio_cod) == 6 and limpio_cod.isdigit()):
        return False
    # Acepta ventana actual y +/- 1 ventana (30s) por desfase de reloj
    for delta in (-1, 0, 1):
        if hmac.compare_digest(calcular_totp(secreto_b32, delta), limpio_cod):
            return True
    return False


# Funciones auxiliares para leer/guardar usuarios en la base de datos SQLite.
# El resto del código sigue trabajando con un diccionario, igual que con el JSON.
def conectar_bd():
    con = sqlite3.connect(DB_FILE)
    con.execute("""
        CREATE TABLE IF NOT EXISTS usuarios (
            username         TEXT PRIMARY KEY,
            password_hash    TEXT NOT NULL,
            rol              TEXT NOT NULL CHECK (rol IN ('Empleado', 'Administrador')),
            dos_fa_habilitado INTEGER NOT NULL,
            totp_secret      TEXT
        )""")
    return con

def cargar_usuarios() -> dict:
    with closing(conectar_bd()) as con:
        filas = con.execute(
            "SELECT username, password_hash, rol, dos_fa_habilitado, totp_secret FROM usuarios"
        ).fetchall()
    return {
        f[0]: {"username": f[0], "password_hash": f[1], "rol": f[2],
               "2fa_habilitado": bool(f[3]), "totp_secret": f[4]}
        for f in filas
    }

def guardar_usuarios(usuarios: dict):
    # Consultas parametrizadas (?): los datos nunca se pegan dentro del SQL (evita inyección SQL)
    with closing(conectar_bd()) as con:
        with con:  # confirma (commit) los cambios al terminar
            con.executemany(
                "INSERT OR REPLACE INTO usuarios VALUES (?, ?, ?, ?, ?)",
                [(u["username"], u["password_hash"], u["rol"],
                  int(bool(u.get("2fa_habilitado"))), u.get("totp_secret"))
                 for u in usuarios.values()]
            )

def registrar_auditoria(username: str, ip: str, exito: bool, detalle: str):
    registros = []
    if os.path.exists(AUDIT_FILE):
        try:
            with open(AUDIT_FILE, "r", encoding="utf-8") as f:
                registros = json.load(f)
        except Exception:
            registros = []

    registros.append({
        "timestamp_utc": datetime.now(timezone.utc).isoformat(),
        "username": username or "desconocido",
        "ip": ip,
        "resultado": "EXITO" if exito else "RECHAZADO",
        "detalle": detalle
    })
    with open(AUDIT_FILE, "w", encoding="utf-8") as f:
        json.dump(registros, f, indent=2, ensure_ascii=False)

# Dependencia de Autorización RBAC
def obtener_sesion_actual(credentials: HTTPAuthorizationCredentials = Depends(security)):
    token = credentials.credentials.strip()
    sesion = sesiones_activas.get(token)
    if not sesion or sesion["expira"] < time.time():
        sesiones_activas.pop(token, None)  # Si venció, la eliminamos
        raise HTTPException(status_code=401, detail="Sesión inválida o expirada")
    return sesion

def obtener_sesion_opcional(credentials: HTTPAuthorizationCredentials | None = Depends(security_opcional)):
    if credentials is None:
        return None
    token = credentials.credentials.strip()
    sesion = sesiones_activas.get(token)
    if not sesion or sesion["expira"] < time.time():
        return None
    return sesion

def requerir_roles(roles_permitidos: set):
    def verificador(sesion: dict = Depends(obtener_sesion_actual)):
        if sesion["rol"] not in roles_permitidos:
            raise HTTPException(
                status_code=403,
                detail=f"Acceso denegado: el rol '{sesion['rol']}' no tiene privilegios suficientes para este recurso administrativo."
            )
        return sesion
    return verificador

def _crear_cuenta_en_bd(username: str, password: str, rol: str, habilitar_2fa: bool = True):
    username = username.strip()
    rol = rol.strip()

    if len(username) < 3 or len(datos_pass := password) < 6:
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
    password_hash = bcrypt.hashpw(datos_pass.encode("utf-8"), salt).decode("utf-8")
    totp_secret = generar_secreto_totp() if habilitar_2fa else None

    usuarios[username] = {
        "username": username,
        "password_hash": password_hash,
        "rol": rol,
        "2fa_habilitado": habilitar_2fa,
        "totp_secret": totp_secret
    }
    guardar_usuarios(usuarios)
    respuesta = {
        "mensaje": f"Usuario '{username}' registrado exitosamente",
        "rol": rol,
        "2fa_habilitado": habilitar_2fa
    }
    if totp_secret:
        respuesta["totp_secret"] = totp_secret
    return respuesta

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
    return _crear_cuenta_en_bd(datos.username, datos.password, rol_final, datos.habilitar_2fa)


# 2. Endpoint exclusivo para que un Administrador cree cuentas (Empleado o Administrador)
@app.post("/admin/usuarios/crear", status_code=201)
def crear_usuario_administrativo(
    datos: UsuarioRegistro,
    _sesion: dict = Depends(requerir_roles({"Administrador"}))
):
    return _crear_cuenta_en_bd(datos.username, datos.password, datos.rol, datos.habilitar_2fa)

# 3. Endpoint de Inicio de Sesión (Login)
@app.post("/login")
@limiter.limit("5/minute")
def iniciar_sesion(request:Request, datos: UsuarioLogin):
    ip_cliente = request.client.host if request.client else "desconocida"
    usuario_nombre = datos.username.strip()
    usuarios = cargar_usuarios()
    usuario = usuarios.get(usuario_nombre)

    # Verificar existencia y comparar hash
    if not usuario or not bcrypt.checkpw(
        datos.password.encode("utf-8"),
        usuario["password_hash"].encode("utf-8")
    ):
        registrar_auditoria(usuario_nombre, ip_cliente, False, "Credenciales inválidas (HTTP 401)")
        raise HTTPException(status_code=401, detail="Credenciales inválidas")
    
    # Si el usuario existía de antes sin secreto TOTP, lo inicializamos al activar 2FA
    usa_2fa = usuario.get("2fa_habilitado", True)
    if usa_2fa and not usuario.get("totp_secret"):
        usuario["2fa_habilitado"] = True
        usuario["totp_secret"] = generar_secreto_totp()
        usuarios[usuario_nombre] = usuario
        guardar_usuarios(usuarios)

    if usa_2fa:
        if not datos.totp_code:
            registrar_auditoria(usuario_nombre, ip_cliente, False, "Código TOTP faltante (HTTP 401)")
            raise HTTPException(status_code=401, detail="Segundo factor TOTP requerido")
        if datos.totp_code.strip() == ultimo_totp_usado.get(usuario_nombre):
            registrar_auditoria(usuario_nombre, ip_cliente, False, "Código TOTP reutilizado (HTTP 401)")
            raise HTTPException(status_code=401, detail="Código TOTP ya utilizado, espere el siguiente")
        if not verificar_totp(usuario["totp_secret"], datos.totp_code):
            registrar_auditoria(usuario_nombre, ip_cliente, False, "Código TOTP inválido o vencido (HTTP 401)")
            raise HTTPException(status_code=401, detail="Código TOTP inválido o expirado")

    if usa_2fa:
        ultimo_totp_usado[usuario_nombre] = datos.totp_code.strip()

    # Generar token de sesión temporal (vence en SESION_MINUTOS)
    token_sesion = secrets.token_hex(16)
    sesiones_activas[token_sesion] = {
        "username": usuario["username"],
        "rol": usuario["rol"],
        "expira": time.time() + SESION_MINUTOS * 60
    }
    registrar_auditoria(usuario_nombre, ip_cliente, True, "Autenticación 2FA exitosa (HTTP 200)")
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
    
# 7. Endpoint de Auditoría de Accesos (Solo Administrador)
@app.get("/admin/auditoria")
def consultar_auditoria(sesion: dict = Depends(requerir_roles({"Administrador"}))):
    if not os.path.exists(AUDIT_FILE):
        return {"registros": []}
    with open(AUDIT_FILE, "r", encoding="utf-8") as f:
        return {"registros": json.load(f)}