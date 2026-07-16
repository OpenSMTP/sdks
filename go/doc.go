// Package opensmtp is an idiomatic Go client for the OpenSMTP local mail engine.
//
// OpenSMTP is an open-source, portable mail-sending engine: a single Go binary
// that runs on your own machine, CI runner, or VPS and speaks SMTP directly to
// recipient servers, with no cloud API in between. This package is the Go SDK
// for it. It manages the engine as a child process and talks the loopback HTTP
// protocol to it, giving Go applications the same one-import ergonomics the
// Python and Node SDKs provide. It does not reimplement SMTP; it drives the
// engine that does.
//
// This is a different module from the engine itself (github.com/opensmtp/core),
// which is the binary this client spawns. You do not need to install that binary
// separately: the client resolves it from an explicit path, the OPENSMTP_BINARY
// environment variable, your PATH, or a verified download into the user cache.
//
// # Quickstart
//
//	client, err := opensmtp.New(opensmtp.WithStrategy("auto"))
//	if err != nil {
//	    log.Fatal(err)
//	}
//	defer client.Close()
//
//	res, err := client.Send(context.Background(), opensmtp.Message{
//	    From:     "noreply@mycompany.com",
//	    To:       []string{"customer@gmail.com"},
//	    Subject:  "Welcome",
//	    TextBody: "Thanks for signing up.",
//	    HTMLBody: "<h1>Welcome!</h1>",
//	})
//	if err != nil {
//	    log.Fatal(err)
//	}
//	log.Printf("sent %s via %s", res.MessageID, res.StrategyUsed)
//
// # Configuration
//
// The engine is configured through functional options passed to New, each of
// which maps to an environment variable the spawned binary reads. WithStrategy,
// WithRelay, WithDKIM, WithConcurrency, WithTimeout, and the rest cover the
// common cases; WithEnv is an escape hatch for anything else. WithBinary pins
// the engine path and WithLogger routes the engine's structured logs to an
// slog.Logger.
//
// # Errors
//
// Every network method returns a typed error. A whole-message failure is an
// *Error carrying a stable Code, a Retryable flag, and SMTP detail; branch on it
// with errors.Is against the sentinels (ErrSMTPPermanent, ErrSuppressed,
// ErrRateLimited, and so on) or with errors.As for the fields. A send where some
// recipients are accepted and others rejected returns a *PartialDeliveryError.
// Never parse error message strings; the Code is the contract.
//
// # Concurrency and lifecycle
//
// A Client is safe for concurrent use. The engine starts lazily on the first
// call and runs until Close, which drains in-flight sends before exiting. Call
// Close once, typically via defer.
package opensmtp
