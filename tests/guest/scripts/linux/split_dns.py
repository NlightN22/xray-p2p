"""Fake DNS server and a DNS-over-TCP query through a SOCKS5 proxy."""
import socket
import struct
import sys


def serve(bind: str, port: int, answer: str) -> None:
    sock = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
    sock.bind((bind, port))
    while True:
        query, peer = sock.recvfrom(512)
        end = 12
        while query[end]:
            end += query[end] + 1
        question = query[12:end + 5]
        qtype = struct.unpack(">H", query[end + 1:end + 3])[0]
        count = 1 if qtype == 1 else 0
        reply = query[:2] + struct.pack(">HHHHH", 0x8180, 1, count, 0, 0) + question
        if count:
            reply += b"\xc0\x0c" + struct.pack(">HHIH", 1, 1, 1, 4) + socket.inet_aton(answer)
        sock.sendto(reply, peer)


def read(sock: socket.socket, size: int) -> bytes:
    data = b""
    while len(data) < size:
        chunk = sock.recv(size - len(data))
        if not chunk:
            raise SystemExit("connection closed")
        data += chunk
    return data


def query(proxy_port: int, server: str, name: str) -> None:
    sock = socket.create_connection(("127.0.0.1", proxy_port), timeout=8)
    sock.sendall(b"\x05\x01\x00")
    read(sock, 2)
    sock.sendall(b"\x05\x01\x00\x01" + socket.inet_aton(server) + struct.pack(">H", 53))
    if read(sock, 10)[1] != 0:
        raise SystemExit("socks connect failed")
    labels = b"".join(bytes([len(part)]) + part.encode() for part in name.split(".")) + b"\x00"
    message = struct.pack(">HHHHHH", 7, 0x0100, 1, 0, 0, 0) + labels + struct.pack(">HH", 1, 1)
    sock.sendall(struct.pack(">H", len(message)) + message)
    reply = read(sock, struct.unpack(">H", read(sock, 2))[0])
    if struct.unpack(">H", reply[6:8])[0] == 0:
        raise SystemExit("no answer")
    print(socket.inet_ntoa(reply[-4:]))


if __name__ == "__main__":
    if sys.argv[1] == "serve":
        serve(sys.argv[2], int(sys.argv[3]), sys.argv[4])
    else:
        query(int(sys.argv[2]), sys.argv[3], sys.argv[4])
