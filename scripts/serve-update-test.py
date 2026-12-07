#!/usr/bin/env python3
"""Loopback-only fixture server; control file can slow/cut archive downloads."""
import argparse
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
import json
from pathlib import Path
import time

p=argparse.ArgumentParser();p.add_argument('--root',required=True);p.add_argument('--control',required=True);p.add_argument('--port-file',required=True);args=p.parse_args()
class Handler(SimpleHTTPRequestHandler):
    def log_message(self,*args):pass
    def do_GET(self):
        control={}
        try:control=json.loads(Path(args.control).read_text())
        except (FileNotFoundError,ValueError):pass
        if self.path.endswith('.tar.gz') and (control.get('slow') or control.get('truncate')):
            path=Path(self.translate_path(self.path))
            if not path.is_file():self.send_error(404);return
            total=path.stat().st_size;self.send_response(200);self.send_header('Content-Length',str(total));self.end_headers()
            try:
                with path.open('rb') as f:
                    sent=0
                    while data:=f.read(128*1024):
                        self.wfile.write(data);self.wfile.flush();sent+=len(data)
                        if control.get('truncate') and sent>total//3:return
                        if control.get('slow'):time.sleep(.35)
            except (BrokenPipeError,ConnectionResetError):pass
            return
        super().do_GET()
server=ThreadingHTTPServer(('127.0.0.1',0),partial(Handler,directory=args.root))
Path(args.port_file).write_text(str(server.server_address[1]))
server.serve_forever()
