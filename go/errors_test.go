package opensmtp

import (
	"errors"
	"testing"
)

func TestSentinelForEveryCode(t *testing.T) {
	cases := map[string]error{
		CodeValidation:    ErrValidation,
		CodeAuthRequired:  ErrAuth,
		CodeDNS:           ErrDNS,
		CodeConnection:    ErrConnection,
		CodeTLS:           ErrTLS,
		CodeRelayAuth:     ErrRelayAuth,
		CodeSMTPTemporary: ErrSMTPTemporary,
		CodeSMTPPermanent: ErrSMTPPermanent,
		CodeDKIM:          ErrDKIM,
		CodeRateLimited:   ErrRateLimited,
		CodeSuppressed:    ErrSuppressed,
		CodeTimeout:       ErrTimeout,
		CodeInternal:      ErrInternal,
	}
	for code, sentinel := range cases {
		err := &Error{Code: code}
		if !errors.Is(err, sentinel) {
			t.Errorf("code %s: errors.Is against its sentinel = false, want true", code)
		}
	}
	// An unknown code must not resolve to a nil sentinel.
	if got := (&Error{Code: "MYSTERY"}).Unwrap(); got != ErrInternal {
		t.Errorf("unknown code Unwrap = %v, want ErrInternal", got)
	}
}

func TestErrorDoesNotCrossWires(t *testing.T) {
	err := &Error{Code: CodeSMTPPermanent}
	if errors.Is(err, ErrSMTPTemporary) {
		t.Error("permanent failure must not match ErrSMTPTemporary")
	}
	if !errors.Is(err, ErrSMTPPermanent) {
		t.Error("permanent failure must match ErrSMTPPermanent")
	}
}

func TestErrorAsExtractsFields(t *testing.T) {
	orig := &Error{Code: CodeSMTPPermanent, SMTPCode: 550, Enhanced: "5.1.1", Recipient: "x@y.com", Retryable: false}
	var wrapped error = orig
	var got *Error
	if !errors.As(wrapped, &got) {
		t.Fatal("errors.As failed to extract *Error")
	}
	if got.SMTPCode != 550 || got.Enhanced != "5.1.1" || got.Recipient != "x@y.com" {
		t.Errorf("extracted fields wrong: %+v", got)
	}
}

func TestErrorMessageIncludesDetail(t *testing.T) {
	err := &Error{Code: CodeSMTPPermanent, SMTPCode: 550, Enhanced: "5.1.1", Recipient: "x@y.com", Message: "no such user"}
	msg := err.Error()
	for _, want := range []string{"SMTP_PERMANENT", "550", "5.1.1", "x@y.com", "no such user"} {
		if !contains(msg, want) {
			t.Errorf("Error() = %q, missing %q", msg, want)
		}
	}
}

func TestPartialDeliveryError(t *testing.T) {
	err := &PartialDeliveryError{
		Accepted: []string{"good@x.com"},
		Rejected: []RejectedRecipient{{Recipient: "bad@x.com", SMTPCode: 550}},
	}
	if !errors.Is(err, ErrPartialDelivery) {
		t.Error("partial delivery must match ErrPartialDelivery")
	}
	var got *PartialDeliveryError
	if !errors.As(error(err), &got) {
		t.Fatal("errors.As failed for *PartialDeliveryError")
	}
	if len(got.Accepted) != 1 || len(got.Rejected) != 1 {
		t.Errorf("lists not preserved: %+v", got)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
