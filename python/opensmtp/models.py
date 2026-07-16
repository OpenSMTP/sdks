"""Typed value objects returned by the client.

These are thin, immutable views over the JSON the engine returns. Every object keeps
the decoded body on ``.raw`` so a caller can reach a field the SDK version they have
does not model yet.
"""

from __future__ import annotations

from dataclasses import dataclass, field
from typing import Any, Dict, List, Optional

__all__ = [
    "Attachment",
    "InlineImage",
    "Unsubscribe",
    "Tracking",
    "TLSInfo",
    "SendResult",
    "RenderResult",
    "SuppressionEntry",
]


@dataclass
class Attachment:
    """A file to attach. Provide ``content`` bytes or a local ``path`` to read."""

    filename: str
    content: Optional[bytes] = None
    path: Optional[str] = None
    content_type: Optional[str] = None


@dataclass
class InlineImage:
    """An image embedded in the HTML body, referenced as ``<img src="cid:...">``."""

    cid: str
    filename: str
    content: Optional[bytes] = None
    path: Optional[str] = None
    content_type: Optional[str] = None


@dataclass
class Unsubscribe:
    """One-click unsubscribe (RFC 8058). Required for bulk to Gmail and Yahoo."""

    url: Optional[str] = None
    mailto: Optional[str] = None

    def to_payload(self) -> Dict[str, str]:
        out: Dict[str, str] = {}
        if self.url:
            out["url"] = self.url
        if self.mailto:
            out["mailto"] = self.mailto
        return out


@dataclass
class Tracking:
    """Open/click tracking. Self-hosted only; ``base_url`` is your own endpoint."""

    opens: bool = False
    clicks: bool = False
    base_url: Optional[str] = None

    def to_payload(self) -> Dict[str, Any]:
        out: Dict[str, Any] = {"opens": self.opens, "clicks": self.clicks}
        if self.base_url:
            out["base_url"] = self.base_url
        return out


@dataclass
class TLSInfo:
    """The TLS details of a completed send."""

    used: bool = False
    version: Optional[str] = None
    verified: bool = False

    @classmethod
    def from_raw(cls, data: Optional[Dict[str, Any]]) -> "TLSInfo":
        data = data or {}
        return cls(
            used=bool(data.get("used", False)),
            version=data.get("version"),
            verified=bool(data.get("verified", False)),
        )


@dataclass
class SendResult:
    """The outcome of a synchronous send."""

    ok: bool
    message_id: Optional[str] = None
    strategy_used: Optional[str] = None
    accepted: List[str] = field(default_factory=list)
    mx_host: Optional[str] = None
    attempts: Optional[int] = None
    duration_ms: Optional[int] = None
    dkim_signed: bool = False
    tls: TLSInfo = field(default_factory=TLSInfo)
    idempotent_replay: bool = False
    raw: Dict[str, Any] = field(default_factory=dict)

    @classmethod
    def from_raw(cls, data: Dict[str, Any]) -> "SendResult":
        return cls(
            ok=bool(data.get("ok", False)),
            message_id=data.get("message_id"),
            strategy_used=data.get("strategy_used"),
            accepted=list(data.get("accepted", [])),
            mx_host=data.get("mx_host"),
            attempts=data.get("attempts"),
            duration_ms=data.get("duration_ms"),
            dkim_signed=bool(data.get("dkim_signed", False)),
            tls=TLSInfo.from_raw(data.get("tls")),
            idempotent_replay=bool(data.get("idempotent_replay", False)),
            raw=data,
        )


@dataclass
class RenderResult:
    """The assembled MIME message from :meth:`OpenSMTP.render`. Nothing was sent."""

    ok: bool
    message_id: Optional[str] = None
    size_bytes: Optional[int] = None
    mime: str = ""
    raw: Dict[str, Any] = field(default_factory=dict)

    @classmethod
    def from_raw(cls, data: Dict[str, Any]) -> "RenderResult":
        return cls(
            ok=bool(data.get("ok", False)),
            message_id=data.get("message_id"),
            size_bytes=data.get("size_bytes"),
            mime=data.get("mime", ""),
            raw=data,
        )


@dataclass
class SuppressionEntry:
    """One address on the local hard-bounce suppression list."""

    recipient: str
    reason: Optional[str] = None
    smtp_code: Optional[int] = None
    suppressed_at: Optional[str] = None
    raw: Dict[str, Any] = field(default_factory=dict)

    @classmethod
    def from_raw(cls, data: Dict[str, Any]) -> "SuppressionEntry":
        return cls(
            recipient=data.get("recipient", ""),
            reason=data.get("reason"),
            smtp_code=data.get("smtp_code"),
            suppressed_at=data.get("suppressed_at"),
            raw=data,
        )
