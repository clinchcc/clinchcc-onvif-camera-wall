"""Loopback test fixture: keep the first TCP session open but withhold its frames.

New playback sessions pass through unmodified, so retrying can really recover.
"""
import pathlib
import socket
import sys
import threading

flag = pathlib.Path(sys.argv[1])

def copy(src, dst, withhold):
    try:
        while data := src.recv(65536):
            if not (withhold and flag.exists()):
                dst.sendall(data)
    except OSError:
        pass
    finally:
        for sock in (src, dst):
            try:
                sock.shutdown(socket.SHUT_RDWR)
            except OSError:
                pass

def session(client, first):
    with client, socket.create_connection(("127.0.0.1", 18554)) as upstream:
        downstream = threading.Thread(target=copy, args=(upstream, client, first), daemon=True)
        downstream.start()
        copy(client, upstream, False)
        downstream.join(timeout=2)

with socket.socket() as listener:
    listener.bind(("127.0.0.1", 18555))
    listener.listen()
    print("ready", flush=True)
    first = True
    while True:
        client, _ = listener.accept()
        threading.Thread(target=session, args=(client, first), daemon=True).start()
        first = False
