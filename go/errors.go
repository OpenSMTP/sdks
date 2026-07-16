package opensmtp

import (
	"errors"
	"fmt"
	"strconv"
)

// Error codes as defined by the protocol contract. Branch on Error.Code, or use
// the matching sentinel error with errors.Is; never parse Error.Message, which
// is human-facing and may change.
const (
	CodeValidation     = "VALIDATION_ERROR"
	CodeAuthRequired   = "AUTH_REQUIRED"
	CodeDNS            = "DNS_ERROR"
	CodeConnection     = "CONNECTION_ERROR"
	CodeTLS            = "TLS_ERROR"
	CodeRelayAuth      = "RELAY_AUTH_ERROR"
	CodeSMTPTemporary  = "SMTP_TEMPORARY"
	CodeSMTPPermanent  = "SMTP_PERMANENT"
	CodeDKIM           = "DKIM_ERROR"
	CodeRateLimited    = "RATE_LIMITED"
	CodeSuppressed     = "SUPPRESSED"
	CodeTimeout        = "TIMEOUT"
	CodeInternal       = "INTERNAL"
	CodePartialDeliver = "PARTIAL_DELIVERY"
)

// Sentinel errors for use with errors.Is. Every *Error returned by a network
// method wraps exactly one of these according to its Code, so callers can write
// errors.Is(err, ErrSMTPPermanent) without inspecting the concrete type.
var (
	// ErrValidation is a malformed payload: a bad address, both bodies empty,
	// an oversize message, and so on. Not retryable.
	ErrValidation = errors.New("opensmtp: validation error")
	// ErrAuth is a missing or invalid bearer token. Not retryable.
	ErrAuth = errors.New("opensmtp: authentication required")
	// ErrDNS is an MX lookup failure. Retryable.
	ErrDNS = errors.New("opensmtp: dns error")
	// ErrConnection is a TCP connect failure or timeout, the classic symptom of
	// a blocked port 25. Retryable.
	ErrConnection = errors.New("opensmtp: connection error")
	// ErrTLS is a STARTTLS negotiation or certificate verification failure. Not
	// retryable.
	ErrTLS = errors.New("opensmtp: tls error")
	// ErrRelayAuth means the relay rejected the credentials. Not retryable.
	ErrRelayAuth = errors.New("opensmtp: relay authentication error")
	// ErrSMTPTemporary is a recipient 4xx after exhausting retries. Retryable.
	ErrSMTPTemporary = errors.New("opensmtp: smtp temporary failure")
	// ErrSMTPPermanent is a recipient 5xx: mailbox gone, blocked, or rejected.
	// Not retryable.
	ErrSMTPPermanent = errors.New("opensmtp: smtp permanent failure")
	// ErrDKIM means the signing key is unreadable or unusable. Not retryable.
	ErrDKIM = errors.New("opensmtp: dkim error")
	// ErrRateLimited means the local rate limiter shed the request. Retryable.
	ErrRateLimited = errors.New("opensmtp: rate limited")
	// ErrSuppressed means the recipient is on the local hard-bounce suppression
	// list. Not retryable; override with Message.SkipSuppression.
	ErrSuppressed = errors.New("opensmtp: recipient suppressed")
	// ErrTimeout means the operation exceeded the configured timeout.
	// Retryable.
	ErrTimeout = errors.New("opensmtp: timeout")
	// ErrInternal is an engine bug that should never surface. Not retryable.
	ErrInternal = errors.New("opensmtp: internal error")
	// ErrPartialDelivery is wrapped by *PartialDeliveryError; use it to detect
	// that some but not all recipients were accepted.
	ErrPartialDelivery = errors.New("opensmtp: partial delivery")
	// ErrClosed is returned when a method is called on a closed client.
	ErrClosed = errors.New("opensmtp: client is closed")
)

// sentinelFor maps a protocol error code to its sentinel. Unknown codes fall
// back to ErrInternal so an unrecognized code never yields a nil sentinel.
func sentinelFor(code string) error {
	switch code {
	case CodeValidation:
		return ErrValidation
	case CodeAuthRequired:
		return ErrAuth
	case CodeDNS:
		return ErrDNS
	case CodeConnection:
		return ErrConnection
	case CodeTLS:
		return ErrTLS
	case CodeRelayAuth:
		return ErrRelayAuth
	case CodeSMTPTemporary:
		return ErrSMTPTemporary
	case CodeSMTPPermanent:
		return ErrSMTPPermanent
	case CodeDKIM:
		return ErrDKIM
	case CodeRateLimited:
		return ErrRateLimited
	case CodeSuppressed:
		return ErrSuppressed
	case CodeTimeout:
		return ErrTimeout
	default:
		return ErrInternal
	}
}

// Error is a typed error carrying the structured fields from a failed request.
// It satisfies errors.As, and its Unwrap returns the sentinel matching Code so
// errors.Is works too:
//
//	res, err := client.Send(ctx, msg)
//	if errors.Is(err, opensmtp.ErrSMTPPermanent) {
//	    // give up on this address
//	}
//	var apiErr *opensmtp.Error
//	if errors.As(err, &apiErr) && apiErr.Retryable {
//	    // schedule a retry
//	}
type Error struct {
	// Code is the stable machine-readable error code, one of the Code
	// constants.
	Code string
	// Message is the human-facing description. Do not parse it.
	Message string
	// Retryable reports whether re-sending can possibly help.
	Retryable bool
	// SMTPCode is the remote SMTP status code when the failure came from a mail
	// server, else 0.
	SMTPCode int
	// Enhanced is the RFC 3463 enhanced status code, for example "5.1.1".
	Enhanced string
	// Recipient is the address the error concerns, when applicable.
	Recipient string
	// Attempts is how many delivery attempts were made.
	Attempts int
	// HTTPStatus is the HTTP status the engine returned.
	HTTPStatus int
}

func (e *Error) Error() string {
	var b []byte
	b = append(b, "opensmtp: "...)
	b = append(b, e.Code...)
	if e.SMTPCode != 0 {
		b = append(b, " (smtp "...)
		b = strconv.AppendInt(b, int64(e.SMTPCode), 10)
		if e.Enhanced != "" {
			b = append(b, ' ')
			b = append(b, e.Enhanced...)
		}
		b = append(b, ')')
	}
	if e.Recipient != "" {
		b = append(b, " for "...)
		b = append(b, e.Recipient...)
	}
	if e.Message != "" {
		b = append(b, ": "...)
		b = append(b, e.Message...)
	}
	return string(b)
}

// Unwrap returns the sentinel error matching Code so that errors.Is resolves
// against the exported sentinels.
func (e *Error) Unwrap() error { return sentinelFor(e.Code) }

// newValidationError builds a client-side validation *Error.
func newValidationError(msg string) *Error {
	return &Error{Code: CodeValidation, Message: msg, Retryable: false, HTTPStatus: 400}
}

// RejectedRecipient describes one recipient the server refused during a partial
// delivery.
type RejectedRecipient struct {
	Recipient string `json:"recipient"`
	SMTPCode  int    `json:"smtp_code"`
	Enhanced  string `json:"smtp_enhanced"`
	Message   string `json:"message"`
}

// PartialDeliveryError reports that some recipients were accepted and others
// rejected within a single send. Reporting this as a flat success would silently
// lose mail; reporting it as a flat failure would cause duplicate sends on
// retry. It wraps ErrPartialDelivery for errors.Is.
type PartialDeliveryError struct {
	// Accepted lists the recipients the destination accepted.
	Accepted []string
	// Rejected lists the recipients it refused, with per-recipient detail.
	Rejected []RejectedRecipient
	// MessageID is the message identifier assigned to the send, when present.
	MessageID string
}

func (e *PartialDeliveryError) Error() string {
	return fmt.Sprintf("opensmtp: partial delivery: %d accepted, %d rejected",
		len(e.Accepted), len(e.Rejected))
}

// Unwrap returns ErrPartialDelivery for errors.Is.
func (e *PartialDeliveryError) Unwrap() error { return ErrPartialDelivery }
