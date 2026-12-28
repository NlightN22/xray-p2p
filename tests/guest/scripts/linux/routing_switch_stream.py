#!/usr/bin/env python3
"""A long-lived TCP stream for routing switch tests.

`serve HOST PORT` sends one tick per 200 ms to every client. `read PROXY_PORT
HOST PORT FILE` connects through a SOCKS5 proxy and appends what it receives.
"""

import socket
import socketserver
import struct
import sys
import time


class Ticker(socketserver.BaseRequestHandler):
    def handle(self):
        try:
            while True:
                self.request.sendall(b".")
                time.sleep(0.2)
        except OSError:
            return


def serve(host, port):
    socketserver.ThreadingTCPServer.allow_reuse_address = True
    with socketserver.ThreadingTCPServer((host, port), Ticker) as server:
        server.serve_forever()


def read(proxy_port, host, port, path):
    sock = socket.create_connection(("127.0.0.1", proxy_port), timeout=10)
    sock.sendall(b"\x05\x01\x00")
    assert sock.recv(2) == b"\x05\x00"
    sock.sendall(b"\x05\x01\x00\x01" + socket.inet_aton(host) + struct.pack(">H", port))
    assert sock.recv(10)[1] == 0
    with open(path, "ab", buffering=0) as output:
        while chunk := sock.recv(4096):
            output.write(chunk)


if __name__ == "__main__":
    if sys.argv[1] == "serve":
        serve(sys.argv[2], int(sys.argv[3]))
    else:
        read(int(sys.argv[2]), sys.argv[3], int(sys.argv[4]), sys.argv[5])
