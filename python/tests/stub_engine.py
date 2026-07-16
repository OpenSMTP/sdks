#!/usr/bin/env python3
"""A standalone stand-in for the real engine, for the test suite.

It speaks just enough of the protocol to exercise the SDK end to end without the
native binary: it prints the ``READY_ON_PORT`` / ``READY_TOKEN`` handshake, keeps a
log line flowing on stdout, and answers ``/v1/*`` over loopback.

Behaviour is driven by the first recipient's local part, so one test can walk every
error code:

    err-SMTP_PERMANENT@x.com   -> that error code, with the right HTTP status
    partial@x.com              -> 207 partial delivery
    suppressed@x.com           -> 409 SUPPRESSED
    <anything else>            -> 200 success

Environment:
    STUB_TOKEN        fixed bearer token (else a random one is generated)
    STUB_ENV_DUMP     path to write the received OPENSMTP_* environment as JSON
    STUB_NO_HANDSHAKE if set, skip the handshake (to test the timeout path)
"""

from __future__ import annotations

import json
import os
import secrets
import sys
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import Any, Dict, Optional, Tuple
from urllib.parse import urlparse

TOKEN = os.environ.get("STUB_TOKEN") or secrets.token_hex(32)

# code -> (http_status, retryable)
ERROR_TABLE: Dict[str, Tuple[int, bool]] = {
    "VALIDATION_ERROR": (400, False),
    "AUTH_REQUIRED": (401, False),
    "DNS_ERROR": (502, True),
    "CONNECTION_ERROR": (502, True),
    "TLS_ERROR": (502, False),
    "RELAY_AUTH_ERROR": (502, False),
    "SMTP_TEMPORARY": (502, True),
    "SMTP_PERMANENT": (502, False),
    "DKIM_ERROR": (500, False),
    "RATE_LIMITED": (429, True),
    "SUPPRESSED": (409, False),
    "TIMEOUT": (504, True),
    "INTERNAL": (500, False),
}

_state_lock = threading.Lock()
_jobs: Dict[str, Dict[str, Any]] = {}
_idempotency: Dict[str, Dict[str, Any]] = {}
_job_counter = 0


def _next_job_id() -> str:
    global _job_counter
    _job_counter += 1
    return f"01J2ZQ8F3K5P7M9R{_job_counter:04d}"


def _first_recipient(body: Dict[str, Any]) -> str:
    to = body.get("to", [])
    if isinstance(to, str):
        return to
    if isinstance(to, list) and to:
        return str(to[0])
    return ""


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    # Silence the default stderr access log; the SDK routes real logs via stdout.
    def log_message(self, *args: Any) -> None:
        return

    # -- helpers ----------------------------------------------------------------

    def _send_json(self, status: int, payload: Dict[str, Any]) -> None:
        raw = json.dumps(payload).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

    def _read_body(self) -> Dict[str, Any]:
        length = int(self.headers.get("Content-Length", "0") or "0")
        if length == 0:
            return {}
        data = self.rfile.read(length)
        parsed = json.loads(data)
        return parsed if isinstance(parsed, dict) else {}

    def _authed(self) -> bool:
        return self.headers.get("Authorization") == f"Bearer {TOKEN}"

    def _error(self, code: str, recipient: str = "") -> None:
        status, retryable = ERROR_TABLE[code]
        self._send_json(
            status,
            {
                "ok": False,
                "error": {
                    "code": code,
                    "message": f"stub error {code}",
                    "retryable": retryable,
                    "smtp_code": 550 if code == "SMTP_PERMANENT" else None,
                    "smtp_enhanced": "5.1.1" if code == "SMTP_PERMANENT" else None,
                    "recipient": recipient or None,
                    "attempts": 1,
                },
            },
        )

    # -- routing ----------------------------------------------------------------

    def do_GET(self) -> None:
        path = urlparse(self.path)
        route = path.path
        if route == "/v1/health":
            self._send_json(
                200,
                {"ok": True, "status": "ready", "uptime_s": 1, "in_flight": 0, "version": "1.0.0"},
            )
            return
        if route == "/v1/version":
            self._send_json(
                200,
                {
                    "version": "1.0.0",
                    "commit": "stubbed",
                    "built_at": "2026-07-16T09:00:00Z",
                    "os": "test",
                    "arch": "test",
                },
            )
            return
        if not self._authed():
            self._error("AUTH_REQUIRED")
            return
        if route == "/v1/suppression":
            self._send_json(
                200,
                {
                    "suppression": [
                        {
                            "recipient": "dead@example.com",
                            "reason": "mailbox_not_found",
                            "smtp_code": 550,
                            "suppressed_at": "2026-07-16T09:00:00Z",
                        },
                    ]
                },
            )
            return
        if route.startswith("/v1/jobs/"):
            self._get_job(route.rsplit("/", 1)[-1])
            return
        if route == "/v1/jobs":
            self._list_jobs(path.query)
            return
        self._send_json(
            404,
            {
                "ok": False,
                "error": {"code": "INTERNAL", "message": "not found", "retryable": False},
            },
        )

    def do_POST(self) -> None:
        route = urlparse(self.path).path
        if not self._authed():
            self._error("AUTH_REQUIRED")
            return
        body = self._read_body()
        if route == "/v1/send":
            self._handle_send(body)
            return
        if route == "/v1/send/batch":
            self._handle_batch(body)
            return
        if route == "/v1/render":
            self._handle_render(body)
            return
        self._send_json(
            404,
            {
                "ok": False,
                "error": {"code": "INTERNAL", "message": "not found", "retryable": False},
            },
        )

    def do_DELETE(self) -> None:
        route = urlparse(self.path).path
        if not self._authed():
            self._error("AUTH_REQUIRED")
            return
        if route.startswith("/v1/jobs/"):
            job_id = route.rsplit("/", 1)[-1]
            with _state_lock:
                job = _jobs.get(job_id)
                if job is not None:
                    job["status"] = "cancelled"
            self._send_json(200, {"ok": True, "job_id": job_id, "status": "cancelled"})
            return
        self._send_json(
            404,
            {
                "ok": False,
                "error": {"code": "INTERNAL", "message": "not found", "retryable": False},
            },
        )

    # -- handlers ---------------------------------------------------------------

    def _handle_send(self, body: Dict[str, Any]) -> None:
        recipient = _first_recipient(body)
        local = recipient.split("@", 1)[0]

        if local.startswith("err-"):
            code = local[len("err-") :]
            if code in ERROR_TABLE:
                self._error(code, recipient)
                return
        if local == "suppressed":
            self._error("SUPPRESSED", recipient)
            return
        if local == "partial":
            self._send_json(
                207,
                {
                    "ok": False,
                    "code": "PARTIAL_DELIVERY",
                    "accepted": ["good@example.com"],
                    "rejected": [
                        {"recipient": recipient, "smtp_code": 550, "message": "mailbox not found"}
                    ],
                },
            )
            return

        if body.get("async"):
            job_id = _next_job_id()
            with _state_lock:
                _jobs[job_id] = {
                    "job_id": job_id,
                    "status": "queued",
                    "message_id": "<stub@example.com>",
                    "attempts": 0,
                    "_polls": 0,
                }
            self._send_json(
                202,
                {
                    "ok": True,
                    "job_id": job_id,
                    "status": "queued",
                    "message_id": "<stub@example.com>",
                },
            )
            return

        key = body.get("idempotency_key")
        if key and key in _idempotency:
            replay = dict(_idempotency[key])
            replay["idempotent_replay"] = True
            self._send_json(200, replay)
            return

        result = {
            "ok": True,
            "message_id": "<stub@example.com>",
            "strategy_used": body.get("strategy", "direct"),
            "accepted": body.get("to") if isinstance(body.get("to"), list) else [recipient],
            "mx_host": "mx.example.com",
            "attempts": 1,
            "duration_ms": 5,
            "dkim_signed": bool(body.get("_dkim", True)),
            "tls": {"used": True, "version": "TLS1.3", "verified": True},
        }
        if key:
            with _state_lock:
                _idempotency[key] = dict(result)
        self._send_json(200, result)

    def _handle_batch(self, body: Dict[str, Any]) -> None:
        messages = body.get("messages", [])
        jobs = []
        with _state_lock:
            for _ in messages:
                job_id = _next_job_id()
                record = {
                    "job_id": job_id,
                    "status": "queued",
                    "message_id": "<stub@example.com>",
                    "attempts": 0,
                    "_polls": 0,
                }
                _jobs[job_id] = record
                jobs.append({k: v for k, v in record.items() if not k.startswith("_")})
        self._send_json(200, {"ok": True, "jobs": jobs})

    def _handle_render(self, body: Dict[str, Any]) -> None:
        subject = body.get("subject", "")
        mime = (
            "MIME-Version: 1.0\r\n"
            f"From: {body.get('from', '')}\r\n"
            f"Subject: {subject}\r\n"
            "Content-Type: text/plain; charset=utf-8\r\n\r\n"
            f"{body.get('text_body', '')}\r\n"
        )
        self._send_json(
            200,
            {"ok": True, "message_id": "<stub@example.com>", "size_bytes": len(mime), "mime": mime},
        )

    def _get_job(self, job_id: str) -> None:
        with _state_lock:
            job = _jobs.get(job_id)
            if job is None:
                self._send_json(
                    404,
                    {
                        "ok": False,
                        "error": {"code": "INTERNAL", "message": "no such job", "retryable": False},
                    },
                )
                return
            # Advance the job on each poll so wait() has something to converge on:
            # queued -> sending -> sent.
            if job["status"] not in ("sent", "failed", "cancelled"):
                job["_polls"] += 1
                if job["_polls"] == 1:
                    job["status"] = "sending"
                    job["attempts"] = 1
                else:
                    job["status"] = "sent"
                    job["result"] = {
                        "ok": True,
                        "message_id": job["message_id"],
                        "accepted": ["good@example.com"],
                    }
            payload = {k: v for k, v in job.items() if not k.startswith("_")}
        self._send_json(200, payload)

    def _list_jobs(self, query: str) -> None:
        wanted: Optional[str] = None
        for part in query.split("&"):
            if part.startswith("status="):
                wanted = part[len("status=") :]
        with _state_lock:
            jobs = [
                {k: v for k, v in job.items() if not k.startswith("_")}
                for job in _jobs.values()
                if wanted is None or job["status"] == wanted
            ]
        self._send_json(200, {"ok": True, "jobs": jobs})


def main() -> None:
    dump = os.environ.get("STUB_ENV_DUMP")
    if dump:
        env = {k: v for k, v in os.environ.items() if k.startswith("OPENSMTP_")}
        with open(dump, "w", encoding="utf-8") as handle:
            json.dump(env, handle)

    if os.environ.get("STUB_NO_HANDSHAKE"):
        # Simulate a binary that starts but never announces itself.
        threading.Event().wait()
        return

    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    port = server.server_address[1]
    sys.stdout.write(f"READY_ON_PORT:{port}\n")
    sys.stdout.write(f"READY_TOKEN:{TOKEN}\n")
    sys.stdout.write(
        '{"level":"info","ts":"2026-07-16T09:30:00Z","event":"startup","msg":"stub engine ready"}\n'
    )
    sys.stdout.flush()
    server.serve_forever()


if __name__ == "__main__":
    main()
