import base64
import hashlib
import hmac
import struct
import sys
import time


def main():
    if len(sys.argv) < 2:
        print("Uso: python totp_helper.py <TOTP_SECRET>")
        return
    s = sys.argv[1].strip().upper()
    k = base64.b32decode(s + "=" * ((8 - len(s) % 8) % 8), casefold=True)
    c = int(time.time() // 30)
    d = hmac.new(k, struct.pack(">Q", c), hashlib.sha1).digest()
    o = d[-1] & 0x0F
    code = (struct.unpack(">I", d[o : o + 4])[0] & 0x7FFFFFFF) % 1_000_000
    print(f"Código TOTP: {code:06d} (cambia en {30 - (int(time.time()) % 30)}s)")


if __name__ == "__main__":
    main()