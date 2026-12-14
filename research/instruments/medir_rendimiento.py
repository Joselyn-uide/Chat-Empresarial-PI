"""
research/instruments/medir_rendimiento.py  (versión 2 - campaña final)

Mide el tiempo de respuesta de la versión actual del chat empresarial:
FastAPI con bcrypt + TOTP y servidor Go que exige token de sesión (AUTH <token>).
Cada medición se guarda como una fila del CSV (mismas columnas que la prueba piloto).

Pruebas disponibles (--prueba):
  login_valido     Login correcto con contraseña + código TOTP (espera 200). Pausa por defecto 31 s.
  login_invalido   Usuario existente con contraseña incorrecta (espera 401). Pausa por defecto 12.5 s.
  rafaga_limite    30 intentos seguidos con contraseña incorrecta (espera 401 y luego 429).
  chat_conexion    Conectar al chat + enviar AUTH <token> hasta recibir AUTH_OK.
  chat_mensaje     Dos usuarios conectados: tiempo hasta la confirmación del servidor
                   (mensaje_confirmacion) y hasta que el otro usuario recibe el mensaje (mensaje_entrega).
  red_sedes        Registra los tiempos de ping copiados de Packet Tracer (--tiempos-ping).

Con --entorno red (script en otra computadora de la misma red) el escenario se guarda
con el sufijo _red, para compararlo con la medición local.

La contraseña y el secreto TOTP se piden por teclado (no se muestran) o se leen de las
variables PI_PASSWORD y PI_TOTP_SECRET. No se guardan en ningún archivo.
"""
import argparse
import base64
import csv
import getpass
import hashlib
import hmac
import json
import os
import queue
import socket
import ssl
import struct
import threading
import time
import urllib.error
import urllib.request
from datetime import datetime, timezone
from pathlib import Path

CAMPOS = ["id_medicion", "timestamp_utc", "componente", "escenario_condicion", "latencia_ms",
          "tamano_carga_bytes", "codigo_estado", "operacion_exitosa"]
PREFIJOS = {"login_valido": "LOGV", "login_invalido": "LOGI", "rafaga_limite": "RAFA",
            "chat_conexion": "CONX", "mensaje_confirmacion": "MSJC", "mensaje_entrega": "MSJE",
            "red_sedes": "PING"}


# ---------------------------------------------------------------- utilidades
def ahora_iso():
    return datetime.now(timezone.utc).isoformat()


def limpiar_secreto(secreto: str) -> str:
    """Quita comillas, comas y espacios que se copian por accidente desde /docs."""
    s = secreto.strip().strip('",\'').replace(" ", "").upper()
    if s.startswith("TOTP_SECRET"):
        s = s.split(":", 1)[-1].strip().strip('",\'')
    validos = set("ABCDEFGHIJKLMNOPQRSTUVWXYZ234567")
    if not s or any(c not in validos for c in s):
        raise SystemExit(
            "El secreto TOTP no es válido. Debe ser el texto largo de letras y números que devolvió "
            "/register en el campo \"totp_secret\" (ej. JBSWY3DPEHPK3PXP...), sin comillas. "
            "No es el código de 6 dígitos.")
    return s


def codigo_totp(secreto_b32: str) -> str:
    s = secreto_b32
    k = base64.b32decode(s + "=" * ((8 - len(s) % 8) % 8), casefold=True)
    c = int(time.time() // 30)
    d = hmac.new(k, struct.pack(">Q", c), hashlib.sha1).digest()
    o = d[-1] & 0x0F
    return f"{(struct.unpack('>I', d[o:o + 4])[0] & 0x7FFFFFFF) % 1_000_000:06d}"


def esperar_nueva_ventana_totp(ultimo: str | None, secreto: str):
    """El servicio no acepta el mismo código dos veces: espera a que cambie."""
    while ultimo is not None and codigo_totp(secreto) == ultimo:
        time.sleep(0.5)


class RegistroCSV:
    def __init__(self, ruta: Path):
        self.ruta = ruta
        ruta.parent.mkdir(parents=True, exist_ok=True)
        self.contadores = {}
        if ruta.exists():
            with ruta.open(encoding="utf-8") as f:
                for fila in csv.DictReader(f):
                    pre = fila["id_medicion"].rsplit("-", 1)[0]
                    self.contadores[pre] = self.contadores.get(pre, 0) + 1
        nuevo = not ruta.exists()
        self.f = ruta.open("a", newline="", encoding="utf-8")
        self.w = csv.DictWriter(self.f, fieldnames=CAMPOS)
        if nuevo:
            self.w.writeheader()

    entorno = "local"

    def guardar(self, componente, escenario, lat_ms, bytes_, codigo, exito):
        pre = f"M-{PREFIJOS.get(escenario, escenario[:4].upper())}"
        if self.entorno == "red" and componente != "red_sedes":
            escenario, pre = escenario + "_red", pre + "R"
        self.contadores[pre] = self.contadores.get(pre, 0) + 1
        self.w.writerow({"id_medicion": f"{pre}-{self.contadores[pre]:04d}", "timestamp_utc": ahora_iso(),
                         "componente": componente, "escenario_condicion": escenario,
                         "latencia_ms": round(lat_ms, 3), "tamano_carga_bytes": bytes_,
                         "codigo_estado": codigo, "operacion_exitosa": exito})
        self.f.flush()
        print(f"  {pre}-{self.contadores[pre]:04d}  {escenario:<22} {lat_ms:9.3f} ms  {codigo}")

    def cerrar(self):
        self.f.close()


# ---------------------------------------------------------------- FastAPI
def contexto_ssl(args):
    if not args.url.lower().startswith("https"):
        return None
    if args.no_verificar:
        return ssl._create_unverified_context()
    return ssl.create_default_context(cafile=args.ca) if args.ca else ssl.create_default_context()


def post_login(args, usuario, clave, totp=None):
    cuerpo = {"username": usuario, "password": clave}
    if totp:
        cuerpo["totp_code"] = totp
    datos = json.dumps(cuerpo).encode("utf-8")
    req = urllib.request.Request(args.url.rstrip("/") + "/login", data=datos,
                                 headers={"Content-Type": "application/json"}, method="POST")
    t0 = time.perf_counter()
    try:
        with urllib.request.urlopen(req, timeout=args.timeout, context=contexto_ssl(args)) as r:
            respuesta = r.read()
            lat = (time.perf_counter() - t0) * 1000
            return lat, len(datos), str(r.getcode()), json.loads(respuesta or b"{}")
    except urllib.error.HTTPError as e:
        e.read()
        return (time.perf_counter() - t0) * 1000, len(datos), str(e.code), {}
    except Exception as e:  # servicio caído, timeout, certificado, etc.
        print("   error:", e)
        return (time.perf_counter() - t0) * 1000, len(datos), "ERR_HTTP", {}


def obtener_token(args, usuario, clave, secreto):
    lat, _, cod, cuerpo = post_login(args, usuario, clave, codigo_totp(secreto) if secreto else None)
    if cod != "200" or "token" not in cuerpo:
        raise SystemExit(f"No se pudo iniciar sesión para obtener el token (código {cod}). "
                         "Revise usuario, contraseña, secreto TOTP y que FastAPI esté encendido.")
    print(f"Sesión iniciada como '{cuerpo.get('username')}' (rol {cuerpo.get('rol')}).")
    return cuerpo["token"]


# ---------------------------------------------------------------- Chat Go
def abrir_socket(args):
    s = socket.create_connection((args.host, args.port), timeout=args.timeout)
    if args.tls_chat:
        ctx = ssl._create_unverified_context() if args.no_verificar else ssl.create_default_context(cafile=args.ca)
        s = ctx.wrap_socket(s, server_hostname=args.host)
    s.settimeout(args.timeout)
    return s


class Lector(threading.Thread):
    """Lee líneas del socket y las guarda con la hora exacta en que llegaron."""
    def __init__(self, sock):
        super().__init__(daemon=True)
        self.sock, self.cola, self.activo = sock, queue.Queue(), True

    def run(self):
        buf = b""
        while self.activo:
            try:
                datos = self.sock.recv(4096)
            except socket.timeout:
                continue
            except OSError:
                break
            if not datos:
                break
            buf += datos
            while b"\n" in buf:
                linea, buf = buf.split(b"\n", 1)
                self.cola.put((time.perf_counter(), linea.decode("utf-8", "replace").strip()))

    def esperar(self, condicion, limite):
        fin = time.time() + limite
        while time.time() < fin:
            try:
                t, linea = self.cola.get(timeout=max(0.01, fin - time.time()))
            except queue.Empty:
                break
            if condicion(linea):
                return t, linea
        return None, None


def autenticar(sock, token, timeout):
    datos = f"AUTH {token}\n".encode()
    t0 = time.perf_counter()
    sock.sendall(datos)
    buf = b""
    while b"\n" not in buf:
        parte = sock.recv(1024)
        if not parte:
            break
        buf += parte
    lat = (time.perf_counter() - t0) * 1000
    linea = buf.decode("utf-8", "replace").strip()
    if linea.startswith("AUTH_OK"):
        return lat, len(datos), "AUTH_OK", 1
    if linea.startswith("SERVER_BUSY"):
        return lat, len(datos), "SERVER_BUSY", 0
    if linea.startswith("AUTH_ERR"):
        return lat, len(datos), "AUTH_ERR", 0
    return lat, len(datos), "ERR_TCP", 0


# ---------------------------------------------------------------- pruebas
def credenciales(args, pedir_totp=True):
    usuario = args.usuario or input("Usuario de prueba: ").strip()
    clave = os.getenv("PI_PASSWORD") or getpass.getpass("Contraseña (no se muestra): ")
    secreto = None
    if pedir_totp and not args.sin_2fa:
        secreto = limpiar_secreto(os.getenv("PI_TOTP_SECRET") or getpass.getpass("Secreto TOTP (no se muestra): "))
    return usuario, clave, secreto


def p_login_valido(args, reg):
    usuario, clave, secreto = credenciales(args)
    ultimo = None
    for i in range(args.n):
        if secreto:
            esperar_nueva_ventana_totp(ultimo, secreto)
            ultimo = codigo_totp(secreto)
        lat, b, cod, _ = post_login(args, usuario, clave, ultimo)
        reg.guardar("fastapi_auth", "login_valido", lat, b, cod, 1 if cod == "200" else 0)
        if i < args.n - 1:
            time.sleep(args.pausa_ms / 1000)


def p_login_invalido(args, reg, escenario="login_invalido"):
    usuario = args.usuario or input("Usuario de prueba (existente): ").strip()
    for i in range(args.n):
        lat, b, cod, _ = post_login(args, usuario, "ClaveIncorrecta_PI_123")
        esperado = cod == "401" or (escenario == "rafaga_limite" and cod == "429")
        reg.guardar("fastapi_auth", escenario, lat, b, cod, 1 if esperado else 0)
        if i < args.n - 1:
            time.sleep(args.pausa_ms / 1000)


def p_chat_conexion(args, reg):
    token = obtener_token(args, *credenciales(args))
    time.sleep(1)
    for i in range(args.n):
        t0 = time.perf_counter()
        try:
            s = abrir_socket(args)
            _, b, cod, ok = autenticar(s, token, args.timeout)
            lat = (time.perf_counter() - t0) * 1000  # conexión + TLS (si aplica) + validación del token
            try:
                s.sendall(b"SALIR\n")
            finally:
                s.close()
        except Exception as e:
            print("   error:", e)
            lat, b, cod, ok = (time.perf_counter() - t0) * 1000, 0, "ERR_TCP", 0
        reg.guardar("go_tcp_chat", "chat_conexion", lat, b, cod, ok)
        if i < args.n - 1:
            time.sleep(args.pausa_ms / 1000)


def p_chat_mensaje(args, reg):
    usuario, clave, secreto = credenciales(args)
    token = obtener_token(args, usuario, clave, secreto)
    emisor, receptor = abrir_socket(args), abrir_socket(args)
    for s in (emisor, receptor):
        if autenticar(s, token, args.timeout)[2] != "AUTH_OK":
            raise SystemExit("El servidor de chat no aceptó el token (revise que use la misma FastAPI).")
    le, lr = Lector(emisor), Lector(receptor)
    le.start(); lr.start()
    time.sleep(1)  # descartar avisos de "se unió al chat"
    for cola in (le.cola, lr.cola):
        while not cola.empty():
            cola.get()
    for i in range(1, args.n + 1):
        texto = f"MEDICION_PI_{i:04d}"
        datos = (texto + "\n").encode()
        t0 = time.perf_counter()
        emisor.sendall(datos)
        # El servidor nuevo agrega el destino al final: "Servidor recibido -> TEXTO (#general)".
        # Comparamos el comienzo de la línea para que sirva con las dos versiones del servidor.
        t_ack, _ = le.esperar(lambda l: l.startswith("Servidor recibido -> " + texto), args.timeout)
        t_ent, _ = lr.esperar(lambda l: l.endswith("] " + texto), args.timeout)
        for esc, t in (("mensaje_confirmacion", t_ack), ("mensaje_entrega", t_ent)):
            if t is None:
                reg.guardar("go_tcp_chat", esc, args.timeout * 1000, len(datos), "TIMEOUT", 0)
            else:
                reg.guardar("go_tcp_chat", esc, (t - t0) * 1000, len(datos),
                            "ACK_OK" if esc == "mensaje_confirmacion" else "ENTREGA_OK", 1)
        if i < args.n:
            time.sleep(args.pausa_ms / 1000)
    le.activo = lr.activo = False
    for s in (emisor, receptor):
        try:
            s.sendall(b"SALIR\n"); s.close()
        except OSError:
            pass


def p_red_sedes(args, reg):
    if not args.tiempos_ping:
        raise SystemExit('Indique los tiempos copiados de Packet Tracer, ej.: --tiempos-ping "12,8,9,10"')
    for v in args.tiempos_ping.replace(";", ",").split(","):
        v = v.strip().lower().replace("ms", "").replace("<", "")
        if not v:
            continue
        if v in ("perdido", "timeout", "x"):
            reg.guardar("red_sedes", "red_sedes", 0, 32, "PERDIDO", 0)
        else:
            reg.guardar("red_sedes", "red_sedes", float(v), 32, "REPLY", 1)


def main():
    ap = argparse.ArgumentParser(description="Medición de rendimiento del chat empresarial (campaña final).")
    ap.add_argument("--prueba", required=True, choices=["login_valido", "login_invalido", "rafaga_limite",
                                                        "chat_conexion", "chat_mensaje", "red_sedes"])
    ap.add_argument("--n", type=int, default=30, help="Número de mediciones (por defecto 30)")
    ap.add_argument("--pausa-ms", type=float, default=None, help="Pausa entre mediciones (ms)")
    ap.add_argument("--salida", type=Path, default=Path("research/data/mediciones_final.csv"))
    ap.add_argument("--url", default="http://127.0.0.1:8000", help="Dirección de FastAPI")
    ap.add_argument("--host", default="127.0.0.1", help="IP del servidor de chat Go")
    ap.add_argument("--port", type=int, default=8080)
    ap.add_argument("--usuario", default=None)
    ap.add_argument("--sin-2fa", action="store_true", help="Usuario registrado sin segundo factor")
    ap.add_argument("--tls-chat", action="store_true", help="El servidor Go usa TLS")
    ap.add_argument("--ca", default=None, help="Certificado (cert.pem) para verificar TLS")
    ap.add_argument("--no-verificar", action="store_true", help="No verificar el certificado (solo pruebas)")
    ap.add_argument("--timeout", type=float, default=5.0)
    ap.add_argument("--tiempos-ping", default=None)
    ap.add_argument("--entorno", choices=["local", "red"], default="local",
                    help="red = el script corre en OTRA computadora distinta a la de los servidores")
    args = ap.parse_args()

    pausas = {"login_valido": 31000, "login_invalido": 12500, "rafaga_limite": 100,
              "chat_conexion": 200, "chat_mensaje": 200, "red_sedes": 0}
    if args.pausa_ms is None:
        args.pausa_ms = pausas[args.prueba]
    if args.prueba == "login_valido" and args.sin_2fa and args.pausa_ms == 31000:
        args.pausa_ms = 12500

    reg = RegistroCSV(args.salida)
    reg.entorno = args.entorno
    print(f"Prueba: {args.prueba} | n = {args.n} | pausa = {args.pausa_ms:.0f} ms | archivo: {args.salida}")
    inicio = time.time()
    try:
        {"login_valido": p_login_valido, "login_invalido": p_login_invalido,
         "rafaga_limite": lambda a, r: p_login_invalido(a, r, "rafaga_limite"),
         "chat_conexion": p_chat_conexion, "chat_mensaje": p_chat_mensaje,
         "red_sedes": p_red_sedes}[args.prueba](args, reg)
    finally:
        reg.cerrar()
    print(f"Listo en {time.time() - inicio:.1f} s. Mediciones guardadas en: {args.salida}")


if __name__ == "__main__":
    main()