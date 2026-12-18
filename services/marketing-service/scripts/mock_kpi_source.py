"""Serve a fixture snapshot at GET /kpi on loopback for Marketing demos."""

import argparse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

from sync_kpi_export import MAX_RESPONSE_BYTES


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("snapshot", type=Path, help="JSON snapshot file, re-read on every request")
    parser.add_argument("--port", type=int, default=58090)
    args = parser.parse_args()

    class SnapshotHandler(BaseHTTPRequestHandler):
        def do_GET(self):
            if self.path != "/kpi":
                self.send_response(404)
                self.end_headers()
                return
            try:
                with args.snapshot.open("rb") as file:
                    body = file.read(MAX_RESPONSE_BYTES + 1)
            except OSError:
                self.send_response(503)
                self.end_headers()
                return
            if len(body) > MAX_RESPONSE_BYTES:
                self.send_response(503)
                self.end_headers()
                return
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Cache-Control", "no-store")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

    with ThreadingHTTPServer(("127.0.0.1", args.port), SnapshotHandler) as server:
        try:
            server.serve_forever()
        except KeyboardInterrupt:
            pass


if __name__ == "__main__":
    main()
