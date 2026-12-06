import socket, sys, threading, time

# Uso: python probar_concurrencia.py <TOKEN_DE_SESION>
# El token se pasa al ejecutar; no se guarda en el repositorio.
if len(sys.argv) < 2:
    sys.exit("Uso: python probar_concurrencia.py <TOKEN_DE_SESION>")
TOKEN = sys.argv[1]

def intentar_conectar(i):
    s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
    s.settimeout(5)
    try:
        s.connect(("127.0.0.1", 8080))
        s.sendall(f"AUTH {TOKEN}\n".encode())
        resp = s.recv(1024).decode().strip()
        print(f"[Cliente {i}] Respuesta inicial: {resp}")
        time.sleep(3)  # Mantiene ocupados los cupos mientras prueban los demás
        s.close()
    except Exception as e:
        print(f"[Cliente {i}] Error: {e}")

hilos = [threading.Thread(target=intentar_conectar, args=(i,)) for i in range(1, 5)]
for h in hilos:
    h.start()
    time.sleep(0.15)
for h in hilos:
    h.join()
    