#!/usr/bin/env python3
"""Simple HTTP server to serve test alerts YAML - reloads from file on each request"""
from http.server import HTTPServer, BaseHTTPRequestHandler
import os

ALERTS_FILE = "test-alerts.yaml"

class AlertHandler(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path == '/alerts.yaml' or self.path == '/api/v1/provisioning/alert-rules':
            try:
                # Read from file on each request - allows live updates!
                with open(ALERTS_FILE, 'r') as f:
                    content = f.read()

                self.send_response(200)
                self.send_header('Content-type', 'text/plain')
                self.end_headers()
                self.wfile.write(content.encode())
                print(f"✅ Served {len(content)} bytes from {ALERTS_FILE}")
            except Exception as e:
                self.send_response(500)
                self.end_headers()
                print(f"❌ Error reading file: {e}")
        else:
            self.send_response(404)
            self.end_headers()

    def log_message(self, format, *args):
        print(f"[Alert Server] {format % args}")

if __name__ == '__main__':
    port = 8888
    server = HTTPServer(('0.0.0.0', port), AlertHandler)
    print(f"🚀 Test alert server running on http://localhost:{port}")
    print(f"   Edit {ALERTS_FILE} to update alerts in real-time!")
    print(f"   Access alerts: http://localhost:{port}/alerts.yaml")
    server.serve_forever()
