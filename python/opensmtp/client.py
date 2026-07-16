"""The :class:`OpenSMTP` client -- the one class most users ever touch.

    from opensmtp import OpenSMTP

    with OpenSMTP(default_from="noreply@mycompany.com") as mail:
        mail.send(to="customer@gmail.com", subject="Hi", text_body="Hello!")

Constructing the client spawns the engine and completes its handshake; the context
manager (or :meth:`close`) shuts it back down.
"""

from __future__ import annotations

import base64
import mimetypes
import os
from pathlib import Path
from typing import (
    Any,
    Dict,
    List,
    Mapping,
    Optional,
    Sequence,
    Tuple,
    Union,
)

from .binary import resolve_binary
from .errors import OpenSMTPError
from .job import Job, jobs_from_list
from .models import (
    Attachment,
    InlineImage,
    RenderResult,
    SendResult,
    SuppressionEntry,
    Tracking,
    Unsubscribe,
)
from .process import EngineProcess
from .transport import Transport

__all__ = ["OpenSMTP"]

# Recipient inputs: one address or several.
Recipients = Union[str, Sequence[str]]
# Attachment inputs: a model, a raw payload dict, a path, or a (name, bytes) pair.
AttachmentInput = Union[Attachment, Mapping[str, Any], str, Path, Tuple[str, bytes]]
# Inline-image inputs: a model, a payload dict, a (cid, path) or (cid, name, bytes).
InlineImageInput = Union[
    InlineImage,
    Mapping[str, Any],
    Tuple[str, Union[str, Path]],
    Tuple[str, str, bytes],
]

# Client kwarg -> engine environment variable. The client maps ergonomics onto the
# configuration surface in section 6 of the protocol; nothing is invented here.
_ENV_MAP: Dict[str, str] = {
    "strategy": "OPENSMTP_STRATEGY",
    "host": "OPENSMTP_HOST",
    "port": "OPENSMTP_PORT",
    "auth_token": "OPENSMTP_AUTH_TOKEN",
    "relay_host": "OPENSMTP_RELAY_HOST",
    "relay_port": "OPENSMTP_RELAY_PORT",
    "relay_username": "OPENSMTP_RELAY_USERNAME",
    "relay_password": "OPENSMTP_RELAY_PASSWORD",
    "relay_tls": "OPENSMTP_RELAY_TLS",
    "dkim_private_key": "OPENSMTP_DKIM_PRIVATE_KEY",
    "dkim_private_key_pem": "OPENSMTP_DKIM_PRIVATE_KEY_PEM",
    "dkim_domain": "OPENSMTP_DKIM_DOMAIN",
    "dkim_selector": "OPENSMTP_DKIM_SELECTOR",
    "helo_host": "OPENSMTP_HELO_HOST",
    "tls_policy": "OPENSMTP_TLS_POLICY",
    "tls_insecure_skip_verify": "OPENSMTP_TLS_INSECURE_SKIP_VERIFY",
    "concurrency": "OPENSMTP_CONCURRENCY",
    "rate_adaptive": "OPENSMTP_RATE_ADAPTIVE",
    "rate_limit_ms": "OPENSMTP_RATE_LIMIT_MS",
    "max_retries": "OPENSMTP_MAX_RETRIES",
    "retry_backoff_ms": "OPENSMTP_RETRY_BACKOFF_MS",
    "timeout_ms": "OPENSMTP_TIMEOUT_MS",
    "shutdown_timeout_ms": "OPENSMTP_SHUTDOWN_TIMEOUT_MS",
    "max_message_size": "OPENSMTP_MAX_MESSAGE_SIZE",
    "queue_mode": "OPENSMTP_QUEUE_MODE",
    "queue_dir": "OPENSMTP_QUEUE_DIR",
    "webhook_url": "OPENSMTP_WEBHOOK_URL",
    "webhook_secret": "OPENSMTP_WEBHOOK_SECRET",
    "log_level": "OPENSMTP_LOG_LEVEL",
    "log_format": "OPENSMTP_LOG_FORMAT",
    "metrics": "OPENSMTP_METRICS",
}


def _env_value(value: Any) -> str:
    """Render a kwarg as an environment string the way the engine expects."""

    if isinstance(value, bool):
        return "true" if value else "false"
    return str(value)


class OpenSMTP:
    """A handle to a running engine plus the full send API.

    All engine configuration is passed as keyword arguments and mapped onto the
    environment variables the binary reads (protocol section 6). Anything not listed
    here can still be set through the process environment before construction.

    Args:
        default_from: Sender address used when a ``send`` call omits ``from_``. Purely
            an SDK convenience; the engine still requires a ``from`` on every message.
        default_from_name: Display name paired with ``default_from``.
        strategy: ``"direct"`` / ``"relay"`` / ``"auto"``.
        relay_host, relay_port, relay_username, relay_password, relay_tls: Relay setup.
        dkim_private_key, dkim_private_key_pem, dkim_domain, dkim_selector: DKIM setup.
        binary_path: Skip resolution and use this engine binary.
        env: Base environment for the subprocess (defaults to the current one).
        handshake_timeout: Seconds to wait for the startup handshake.
        request_timeout: Per-request timeout for the local HTTP API.
        autostart: When ``False``, construct without spawning; call :meth:`start`.
        **config: Any other kwarg in the configuration map above.
    """

    def __init__(
        self,
        *,
        default_from: Optional[str] = None,
        default_from_name: Optional[str] = None,
        binary_path: Optional[Union[str, Path]] = None,
        env: Optional[Mapping[str, str]] = None,
        handshake_timeout: float = 15.0,
        request_timeout: float = 60.0,
        autostart: bool = True,
        **config: Any,
    ) -> None:
        self.default_from = default_from
        self.default_from_name = default_from_name
        self._binary_path = Path(binary_path) if binary_path else None
        self._handshake_timeout = handshake_timeout
        self._request_timeout = request_timeout

        unknown = set(config) - set(_ENV_MAP)
        if unknown:
            raise TypeError("unexpected configuration argument(s): " + ", ".join(sorted(unknown)))

        base_env: Dict[str, str] = dict(os.environ if env is None else env)
        for key, value in config.items():
            if value is not None:
                base_env[_ENV_MAP[key]] = _env_value(value)
        self._env = base_env

        self._process: Optional[EngineProcess] = None
        self._transport: Optional[Transport] = None
        if autostart:
            self.start()

    # -- lifecycle -------------------------------------------------------------

    def start(self) -> "OpenSMTP":
        """Spawn the engine and connect. Idempotent; safe to call once."""

        if self._process is not None:
            return self
        binary = self._binary_path or resolve_binary(env=dict(self._env))
        shutdown_ms = self._env.get("OPENSMTP_SHUTDOWN_TIMEOUT_MS")
        shutdown_timeout = (float(shutdown_ms) / 1000.0) if shutdown_ms else 10.0
        process = EngineProcess(
            Path(binary),
            env=self._env,
            handshake_timeout=self._handshake_timeout,
            shutdown_timeout=shutdown_timeout,
        )
        try:
            process.start()
        except Exception:
            # A failed handshake must not leak the child process it spawned.
            process.close()
            raise
        host = self._env.get("OPENSMTP_HOST", "127.0.0.1")
        self._process = process
        self._transport = Transport(
            host,
            process.port,
            process.token,
            timeout=self._request_timeout,
        )
        return self

    def close(self) -> None:
        """Shut the engine down. Idempotent."""

        if self._process is not None:
            self._process.close()
            self._process = None
        self._transport = None

    def __enter__(self) -> "OpenSMTP":
        return self.start()

    def __exit__(self, *exc: object) -> None:
        self.close()

    @property
    def port(self) -> int:
        """The loopback port the engine bound to."""

        return self._require_process().port

    @property
    def token(self) -> str:
        """The bearer token for the local API."""

        return self._require_process().token

    def _require_process(self) -> EngineProcess:
        if self._process is None:
            raise OpenSMTPError("client is not started; call start() first", code=None)
        return self._process

    def _api(self) -> Transport:
        if self._transport is None:
            raise OpenSMTPError("client is not started; call start() first", code=None)
        return self._transport

    # -- sending ---------------------------------------------------------------

    def send(
        self,
        to: Recipients,
        subject: Optional[str] = None,
        *,
        text_body: Optional[str] = None,
        html_body: Optional[str] = None,
        from_: Optional[str] = None,
        from_name: Optional[str] = None,
        cc: Optional[Recipients] = None,
        bcc: Optional[Recipients] = None,
        reply_to: Optional[str] = None,
        return_path: Optional[str] = None,
        headers: Optional[Mapping[str, str]] = None,
        attachments: Optional[Sequence[AttachmentInput]] = None,
        inline_images: Optional[Sequence[InlineImageInput]] = None,
        strategy: Optional[str] = None,
        idempotency_key: Optional[str] = None,
        unsubscribe: Optional[Union[Unsubscribe, Mapping[str, str]]] = None,
        tracking: Optional[Union[Tracking, Mapping[str, Any]]] = None,
        skip_suppression: bool = False,
    ) -> SendResult:
        """Build and send a message synchronously, blocking until it resolves."""

        payload = self._build_payload(
            to=to,
            subject=subject,
            text_body=text_body,
            html_body=html_body,
            from_=from_,
            from_name=from_name,
            cc=cc,
            bcc=bcc,
            reply_to=reply_to,
            return_path=return_path,
            headers=headers,
            attachments=attachments,
            inline_images=inline_images,
            strategy=strategy,
            idempotency_key=idempotency_key,
            unsubscribe=unsubscribe,
            tracking=tracking,
            skip_suppression=skip_suppression,
        )
        data = self._api().request("POST", "/v1/send", body=payload)
        return SendResult.from_raw(data)

    def send_async(self, to: Recipients, subject: Optional[str] = None, **kwargs: Any) -> Job:
        """Spool a message and return a :class:`Job` immediately (protocol 12.1)."""

        payload = self._build_payload(to=to, subject=subject, **kwargs)
        payload["async"] = True
        data = self._api().request("POST", "/v1/send", body=payload)
        return Job(self, data)

    def send_batch(self, messages: Sequence[Mapping[str, Any]]) -> List[Job]:
        """Spool an array of messages in one call, returning one job per message.

        Each item is the same keyword set :meth:`send` accepts, as a mapping.
        """

        built = [self._build_payload(**dict(message)) for message in messages]
        data = self._api().request("POST", "/v1/send/batch", body={"messages": built})
        return jobs_from_list(self, data)

    def render(self, to: Recipients, subject: Optional[str] = None, **kwargs: Any) -> RenderResult:
        """Build the MIME message and return it without sending anything."""

        payload = self._build_payload(to=to, subject=subject, **kwargs)
        data = self._api().request("POST", "/v1/render", body=payload)
        return RenderResult.from_raw(data)

    # -- jobs ------------------------------------------------------------------

    def job(self, job_id: str) -> Job:
        """Fetch the current state of one spooled job."""

        data = self._api().request("GET", f"/v1/jobs/{job_id}")
        return Job(self, data)

    def jobs(self, status: Optional[str] = None) -> List[Job]:
        """List spooled/in-flight jobs, optionally filtered by ``status``."""

        path = "/v1/jobs"
        if status:
            path += f"?status={status}"
        data = self._api().request("GET", path)
        return jobs_from_list(self, data)

    def cancel(self, job_id: str) -> bool:
        """Cancel a job not yet handed to a remote server. Returns success."""

        data = self._api().request("DELETE", f"/v1/jobs/{job_id}")
        return bool(data.get("ok", True))

    # -- introspection ---------------------------------------------------------

    def suppression(self) -> List[SuppressionEntry]:
        """Return the local hard-bounce suppression list."""

        data = self._api().request("GET", "/v1/suppression")
        raw_items: Any = data.get("entries", data) if isinstance(data, dict) else data
        if isinstance(raw_items, dict):
            raw_items = raw_items.get("suppression", [])
        if not isinstance(raw_items, list):
            return []
        return [SuppressionEntry.from_raw(item) for item in raw_items if isinstance(item, dict)]

    def health(self) -> Dict[str, Any]:
        """Liveness/readiness of the engine. Needs no auth."""

        return self._api().request("GET", "/v1/health", auth=False)

    def version(self) -> Dict[str, Any]:
        """Engine build metadata. Needs no auth."""

        return self._api().request("GET", "/v1/version", auth=False)

    # -- payload construction --------------------------------------------------

    def _build_payload(
        self,
        *,
        to: Recipients,
        subject: Optional[str] = None,
        text_body: Optional[str] = None,
        html_body: Optional[str] = None,
        from_: Optional[str] = None,
        from_name: Optional[str] = None,
        cc: Optional[Recipients] = None,
        bcc: Optional[Recipients] = None,
        reply_to: Optional[str] = None,
        return_path: Optional[str] = None,
        headers: Optional[Mapping[str, str]] = None,
        attachments: Optional[Sequence[AttachmentInput]] = None,
        inline_images: Optional[Sequence[InlineImageInput]] = None,
        strategy: Optional[str] = None,
        idempotency_key: Optional[str] = None,
        unsubscribe: Optional[Union[Unsubscribe, Mapping[str, str]]] = None,
        tracking: Optional[Union[Tracking, Mapping[str, Any]]] = None,
        skip_suppression: bool = False,
    ) -> Dict[str, Any]:
        sender = from_ or self.default_from
        if not sender:
            raise OpenSMTPError(
                "no sender address: pass from_ to send() or default_from to OpenSMTP()",
                code=None,
            )
        if text_body is None and html_body is None:
            raise OpenSMTPError(
                "a message needs at least one of text_body or html_body",
                code=None,
            )

        payload: Dict[str, Any] = {
            "from": sender,
            "to": _as_list(to),
        }
        name = from_name or (self.default_from_name if from_ is None else None)
        if name:
            payload["from_name"] = name
        if subject is not None:
            payload["subject"] = subject
        if text_body is not None:
            payload["text_body"] = text_body
        if html_body is not None:
            payload["html_body"] = html_body
        if cc is not None:
            payload["cc"] = _as_list(cc)
        if bcc is not None:
            payload["bcc"] = _as_list(bcc)
        if reply_to is not None:
            payload["reply_to"] = reply_to
        if return_path is not None:
            payload["return_path"] = return_path
        if headers:
            payload["headers"] = dict(headers)
        if attachments:
            payload["attachments"] = [_normalize_attachment(a) for a in attachments]
        if inline_images:
            payload["inline_images"] = [_normalize_inline_image(i) for i in inline_images]
        if strategy is not None:
            payload["strategy"] = strategy
        if idempotency_key is not None:
            payload["idempotency_key"] = idempotency_key
        if skip_suppression:
            payload["skip_suppression"] = True
        if unsubscribe is not None:
            payload["unsubscribe"] = (
                unsubscribe.to_payload()
                if isinstance(unsubscribe, Unsubscribe)
                else dict(unsubscribe)
            )
        if tracking is not None:
            payload["tracking"] = (
                tracking.to_payload() if isinstance(tracking, Tracking) else dict(tracking)
            )
        return payload


def _as_list(value: Recipients) -> List[str]:
    if isinstance(value, str):
        return [value]
    return list(value)


def _b64(data: bytes) -> str:
    return base64.b64encode(data).decode("ascii")


def _guess_type(filename: str) -> Optional[str]:
    guessed, _ = mimetypes.guess_type(filename)
    return guessed


def _part(
    filename: str,
    content_b64: str,
    *,
    content_type: Optional[str],
    cid: Optional[str] = None,
) -> Dict[str, Any]:
    """Assemble one attachment/inline-image payload dict from its pieces."""

    part: Dict[str, Any] = {"filename": filename, "content": content_b64}
    ctype = content_type or _guess_type(filename)
    if ctype:
        part["content_type"] = ctype
    if cid is not None:
        part = {"cid": cid, **part}
    return part


def _normalize_attachment(item: AttachmentInput) -> Dict[str, Any]:
    """Coerce a caller's attachment into the protocol's ``attachments[]`` shape.

    Accepts an :class:`Attachment`, a ready-made payload dict, a filesystem path, or a
    ``(filename, bytes)`` pair. Paths and bytes are read and base64-encoded here so the
    engine never has to reach the caller's filesystem -- correct for the sidecar case.
    """

    if isinstance(item, Attachment):
        if item.content is not None:
            data = item.content
        elif item.path is not None:
            data = Path(item.path).read_bytes()
        else:
            raise OpenSMTPError(
                f"attachment {item.filename!r} has neither content nor path",
                code=None,
            )
        return _part(item.filename, _b64(data), content_type=item.content_type)

    if isinstance(item, Mapping):
        return dict(item)

    if isinstance(item, (str, Path)):
        path = Path(item)
        return _part(path.name, _b64(path.read_bytes()), content_type=None)

    if isinstance(item, tuple) and len(item) == 2:
        filename, data = item
        return _part(filename, _b64(data), content_type=None)

    raise OpenSMTPError(f"unsupported attachment value: {item!r}", code=None)


def _normalize_inline_image(item: InlineImageInput) -> Dict[str, Any]:
    """Coerce a caller's inline image into the ``inline_images[]`` shape."""

    if isinstance(item, InlineImage):
        if item.content is not None:
            data = item.content
        elif item.path is not None:
            data = Path(item.path).read_bytes()
        else:
            raise OpenSMTPError(
                f"inline image {item.cid!r} has neither content nor path",
                code=None,
            )
        return _part(item.filename, _b64(data), content_type=item.content_type, cid=item.cid)

    if isinstance(item, Mapping):
        return dict(item)

    if isinstance(item, tuple):
        if len(item) == 2:
            cid, source = item
            path = Path(source)
            return _part(path.name, _b64(path.read_bytes()), content_type=None, cid=cid)
        if len(item) == 3:
            cid, filename, data = item
            return _part(filename, _b64(data), content_type=None, cid=cid)

    raise OpenSMTPError(f"unsupported inline image value: {item!r}", code=None)
