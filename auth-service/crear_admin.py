"""Crea el primer usuario Administrador del sistema.

Como /register ya no permite autoasignarse el rol Administrador, el primer
administrador se crea desde el servidor con este script (acceso local).
Uso, desde la carpeta auth-service:
    python crear_admin.py
"""
import getpass

from fastapi import HTTPException

from app.main import _crear_cuenta_en_bd


def main():
    usuario = input("Nombre del administrador: ").strip()
    clave = getpass.getpass("Contraseña (no se muestra): ")
    try:
        datos = _crear_cuenta_en_bd(usuario, clave, "Administrador", True)
    except HTTPException as e:
        print(f"No se pudo crear el administrador: {e.detail}")
        return
    print(datos["mensaje"])
    print("Registre este secreto en su aplicación autenticadora (no lo comparta):")
    print(datos["totp_secret"])


if __name__ == "__main__":
    main()
