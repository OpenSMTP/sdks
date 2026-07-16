package opensmtp

import (
	"encoding/base64"
	"errors"
	"strings"
)

// Message is the email a caller hands to Send, SendAsync, SendBatch, or Render.
//
// The field set mirrors the send request body in the protocol contract: an
// envelope (From/To and friends), content (Subject/TextBody/HTMLBody), and a
// handful of extras such as attachments, inline images, and per-message
// overrides of the daemon's configuration.
//
// At least one of TextBody or HTMLBody must be non-empty. When only HTMLBody is
// set the engine derives a plain-text alternative automatically, but supplying
// your own TextBody always wins.
type Message struct {
	// From is the envelope sender as an RFC 5322 addr-spec, with no display
	// name. Required.
	From string
	// To lists one or more recipients. Required.
	To []string

	// FromName is an optional display name rendered alongside From. Non-ASCII
	// values are RFC 2047 encoded by the engine.
	FromName string
	// CC and BCC are optional carbon-copy recipients. BCC addresses are kept in
	// the envelope but stripped from the visible headers.
	CC  []string
	BCC []string
	// ReplyTo sets the Reply-To header.
	ReplyTo string
	// ReturnPath overrides the envelope sender used for bounces; it defaults to
	// From when empty.
	ReturnPath string

	// Subject is the message subject.
	Subject string
	// TextBody is the plain-text part.
	TextBody string
	// HTMLBody is the HTML part.
	HTMLBody string

	// Headers adds custom headers. The engine rejects any attempt to override a
	// header it owns (From, To, Subject, Date, Message-ID, and so on) and
	// rejects header values containing carriage returns or newlines.
	Headers map[string]string
	// Attachments are files delivered with the message.
	Attachments []Attachment
	// InlineImages are images referenced from the HTML body via cid: URLs.
	InlineImages []InlineImage

	// Strategy overrides the daemon's sending strategy for this message:
	// "direct", "relay", or "auto".
	Strategy string
	// IdempotencyKey lets the engine collapse duplicate sends. A repeat send
	// with a key it has already seen returns the original result instead of
	// sending again.
	IdempotencyKey string

	// SkipSuppression sends even if the recipient is on the local hard-bounce
	// suppression list.
	SkipSuppression bool
	// Unsubscribe emits RFC 8058 one-click unsubscribe headers. Bulk senders to
	// Gmail and Yahoo are required to include these.
	Unsubscribe *Unsubscribe
	// Tracking enables open and click tracking against a base URL you host. It
	// is a no-op unless BaseURL is set.
	Tracking *Tracking
}

// Attachment is a file delivered with a message. Provide the bytes inline via
// Content, or a local file path via Path for the engine to stream from disk
// without buffering it in memory. Exactly one of Content or Path should be set.
type Attachment struct {
	// Filename is the name shown to the recipient.
	Filename string
	// ContentType is the MIME type. When empty the engine sniffs it from the
	// filename.
	ContentType string
	// Content holds the attachment bytes inline. It is base64-encoded on the
	// wire.
	Content []byte
	// Path references a file on the engine's filesystem to stream from disk.
	// Use this for large files or when the engine shares your filesystem.
	Path string
}

// InlineImage is an image embedded in the HTML body and referenced by its CID,
// as in <img src="cid:logo">.
type InlineImage struct {
	// CID is the content ID referenced from the HTML. It must be unique within
	// the message.
	CID string
	// Filename is the image's name.
	Filename string
	// ContentType is the image MIME type, for example "image/png".
	ContentType string
	// Content holds the image bytes, base64-encoded on the wire.
	Content []byte
}

// Unsubscribe carries the targets for RFC 8058 one-click unsubscribe headers.
// At least one of URL or Mailto should be set.
type Unsubscribe struct {
	URL    string `json:"url,omitempty"`
	Mailto string `json:"mailto,omitempty"`
}

// Tracking configures self-hosted open and click tracking. BaseURL is required;
// it must point at infrastructure you run. The engine only rewrites the markup
// and never receives or stores tracking hits.
type Tracking struct {
	Opens   bool   `json:"opens,omitempty"`
	Clicks  bool   `json:"clicks,omitempty"`
	BaseURL string `json:"base_url,omitempty"`
}

// validate performs the cheap client-side checks that catch the most common
// mistakes before a round trip. The engine remains the authority on validation;
// this only produces a faster, local error for obvious problems.
func (m Message) validate() error {
	if strings.TrimSpace(m.From) == "" {
		return newValidationError("from is required")
	}
	if len(m.To) == 0 {
		return newValidationError("at least one recipient is required")
	}
	if strings.TrimSpace(m.TextBody) == "" && strings.TrimSpace(m.HTMLBody) == "" {
		return newValidationError("at least one of TextBody or HTMLBody is required")
	}
	for _, a := range m.Attachments {
		if len(a.Content) == 0 && a.Path == "" {
			return newValidationError("attachment " + a.Filename + " has neither Content nor Path")
		}
	}
	seen := make(map[string]struct{}, len(m.InlineImages))
	for _, img := range m.InlineImages {
		if img.CID == "" {
			return newValidationError("inline image is missing a CID")
		}
		if _, dup := seen[img.CID]; dup {
			return newValidationError("duplicate inline image CID: " + img.CID)
		}
		seen[img.CID] = struct{}{}
	}
	return nil
}

// wire is the JSON representation sent to the engine.
type wireMessage struct {
	From            string            `json:"from"`
	To              []string          `json:"to"`
	FromName        string            `json:"from_name,omitempty"`
	CC              []string          `json:"cc,omitempty"`
	BCC             []string          `json:"bcc,omitempty"`
	ReplyTo         string            `json:"reply_to,omitempty"`
	ReturnPath      string            `json:"return_path,omitempty"`
	Subject         string            `json:"subject,omitempty"`
	TextBody        string            `json:"text_body,omitempty"`
	HTMLBody        string            `json:"html_body,omitempty"`
	Headers         map[string]string `json:"headers,omitempty"`
	Attachments     []wireAttachment  `json:"attachments,omitempty"`
	InlineImages    []wireInline      `json:"inline_images,omitempty"`
	Strategy        string            `json:"strategy,omitempty"`
	IdempotencyKey  string            `json:"idempotency_key,omitempty"`
	Async           bool              `json:"async,omitempty"`
	SkipSuppression bool              `json:"skip_suppression,omitempty"`
	Unsubscribe     *Unsubscribe      `json:"unsubscribe,omitempty"`
	Tracking        *Tracking         `json:"tracking,omitempty"`
}

type wireAttachment struct {
	Filename    string `json:"filename"`
	ContentType string `json:"content_type,omitempty"`
	Content     string `json:"content,omitempty"`
	Path        string `json:"path,omitempty"`
}

type wireInline struct {
	CID         string `json:"cid"`
	Filename    string `json:"filename"`
	ContentType string `json:"content_type,omitempty"`
	Content     string `json:"content,omitempty"`
}

func (m Message) toWire(async bool) wireMessage {
	w := wireMessage{
		From:            m.From,
		To:              m.To,
		FromName:        m.FromName,
		CC:              m.CC,
		BCC:             m.BCC,
		ReplyTo:         m.ReplyTo,
		ReturnPath:      m.ReturnPath,
		Subject:         m.Subject,
		TextBody:        m.TextBody,
		HTMLBody:        m.HTMLBody,
		Headers:         m.Headers,
		Strategy:        m.Strategy,
		IdempotencyKey:  m.IdempotencyKey,
		Async:           async,
		SkipSuppression: m.SkipSuppression,
		Unsubscribe:     m.Unsubscribe,
		Tracking:        m.Tracking,
	}
	for _, a := range m.Attachments {
		wa := wireAttachment{
			Filename:    a.Filename,
			ContentType: a.ContentType,
			Path:        a.Path,
		}
		if len(a.Content) > 0 {
			wa.Content = base64.StdEncoding.EncodeToString(a.Content)
		}
		w.Attachments = append(w.Attachments, wa)
	}
	for _, img := range m.InlineImages {
		wi := wireInline{
			CID:         img.CID,
			Filename:    img.Filename,
			ContentType: img.ContentType,
		}
		if len(img.Content) > 0 {
			wi.Content = base64.StdEncoding.EncodeToString(img.Content)
		}
		w.InlineImages = append(w.InlineImages, wi)
	}
	return w
}

// errEmptyBatch is returned by SendBatch when handed no messages.
var errEmptyBatch = errors.New("opensmtp: SendBatch requires at least one message")
