#!/usr/bin/env python3
"""Relay localhost OpenAI chat requests and record per-attempt first-token timing."""

import argparse
import http.client
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
from pathlib import Path
import threading
import time


def has_token(event):
    return any(
        any((choice.get("delta") or choice.get("message") or {}).get(key)
            for key in ("content", "reasoning_content", "reasoning", "tool_calls"))
        for choice in event.get("choices", [])
    )


def serve(port, upstream_port, attempt_id, log_path):
    lock = threading.Lock()

    class Relay(BaseHTTPRequestHandler):
        def do_POST(self):
            if self.path != "/v1/chat/completions":
                self.send_error(404)
                return
            body = self.rfile.read(int(self.headers.get("Content-Length", "0")))
            first = None
            started = time.monotonic()
            upstream = http.client.HTTPConnection("127.0.0.1", upstream_port, timeout=3600)
            try:
                upstream.request("POST", self.path, body, {"Content-Type": "application/json"})
                response = upstream.getresponse()
                self.send_response(response.status)
                content_type = response.getheader("Content-Type", "application/json")
                self.send_header("Content-Type", content_type)
                self.end_headers()
                if "text/event-stream" in content_type:
                    for line in iter(response.readline, b""):
                        if first is None and line.startswith(b"data:"):
                            try:
                                if has_token(json.loads(line[5:])):
                                    first = (time.monotonic() - started) * 1000
                            except json.JSONDecodeError:
                                pass
                        self.wfile.write(line)
                        self.wfile.flush()
                else:
                    self.wfile.write(response.read())
            except (OSError, http.client.HTTPException):
                self.close_connection = True
            finally:
                upstream.close()
                with lock, log_path.open("a") as log:
                    log.write(json.dumps({"attempt_id": attempt_id, "ttft_ms": first}) + "\n")

    ThreadingHTTPServer(("127.0.0.1", port), Relay).serve_forever()


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--port", required=True, type=int)
    parser.add_argument("--upstream-port", required=True, type=int)
    parser.add_argument("--attempt-id", required=True)
    parser.add_argument("--log", required=True, type=Path)
    args = parser.parse_args()
    serve(args.port, args.upstream_port, args.attempt_id, args.log)
