"""Pasa los usuarios del antiguo usuarios.json a la base de datos usuarios.db.

Uso, desde la carpeta auth-service:
    python migrar_a_sqlite.py
Los hashes bcrypt se copian tal cual: las contraseñas siguen sin poder leerse.
"""
import json
import os

from app.main import guardar_usuarios, cargar_usuarios

ARCHIVO_JSON = "usuarios.json"


def main():
    if not os.path.exists(ARCHIVO_JSON):
        print("No existe usuarios.json: no hay nada que migrar.")
        return
    with open(ARCHIVO_JSON, "r", encoding="utf-8") as f:
        usuarios = json.load(f)
    guardar_usuarios(usuarios)
    print(f"Migrados {len(usuarios)} usuarios a usuarios.db. En la base hay {len(cargar_usuarios())}.")
    print("Comprueben el inicio de sesión y luego borren usuarios.json.")


if __name__ == "__main__":
    main()
