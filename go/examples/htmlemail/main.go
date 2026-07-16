// Command htmlemail renders an HTML email with html/template and sends it with a
// plain-text fallback. OpenSMTP imposes no template language: you build the
// markup however you like and hand the finished string to the SDK. The engine
// assembles the multipart/alternative message so clients that disable HTML still
// see readable text.
package main

import (
	"bytes"
	"context"
	"html/template"
	"log"

	"github.com/opensmtp/opensmtp"
)

type welcome struct {
	Name       string
	VerifyLink string
}

var htmlTmpl = template.Must(template.New("welcome").Parse(`
<!doctype html>
<html>
  <body style="font-family: sans-serif;">
    <h1>Welcome, {{.Name}}!</h1>
    <p>Please confirm your address to get started.</p>
    <p><a href="{{.VerifyLink}}">Verify my email</a></p>
  </body>
</html>`))

func main() {
	data := welcome{Name: "Ada", VerifyLink: "https://mycompany.com/verify/abc123"}

	var html bytes.Buffer
	if err := htmlTmpl.Execute(&html, data); err != nil {
		log.Fatalf("render: %v", err)
	}

	client, err := opensmtp.New(opensmtp.WithStrategy("auto"))
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	res, err := client.Send(context.Background(), opensmtp.Message{
		From:     "noreply@mycompany.com",
		FromName: "My Company",
		To:       []string{"ada@example.com"},
		Subject:  "Welcome to My Company",
		TextBody: "Welcome, Ada! Verify your email: https://mycompany.com/verify/abc123",
		HTMLBody: html.String(),
	})
	if err != nil {
		log.Fatalf("send failed: %v", err)
	}
	log.Printf("delivered %s (dkim signed: %t)", res.MessageID, res.DKIMSigned)
}
