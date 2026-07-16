// Command attachments sends a message with a file attachment and an inline CID
// image referenced from the HTML body. Attachments carry bytes inline via
// Content, or a filesystem path via Path for the engine to stream from disk
// without buffering the whole file in memory.
package main

import (
	"context"
	"log"
	"os"

	"github.com/opensmtp/opensmtp"
)

func main() {
	// A tiny 1x1 transparent PNG, embedded so the example is self-contained.
	logoPNG := []byte{
		0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D,
		0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4, 0x89, 0x00, 0x00, 0x00,
		0x0A, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9C, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0D, 0x0A, 0x2D, 0xB4, 0x00, 0x00, 0x00, 0x00, 0x49,
		0x45, 0x4E, 0x44, 0xAE, 0x42, 0x60, 0x82,
	}

	invoice, err := os.ReadFile("invoice.pdf")
	if err != nil {
		// For the example, fall back to placeholder bytes if the file is absent.
		invoice = []byte("%PDF-1.4 placeholder invoice")
	}

	client, err := opensmtp.New(opensmtp.WithStrategy("auto"))
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	res, err := client.Send(context.Background(), opensmtp.Message{
		From:     "billing@mycompany.com",
		To:       []string{"customer@example.com"},
		Subject:  "Your invoice",
		TextBody: "Your invoice is attached.",
		HTMLBody: `<p><img src="cid:logo" alt="logo"> Your invoice is attached.</p>`,
		Attachments: []opensmtp.Attachment{
			{Filename: "invoice.pdf", ContentType: "application/pdf", Content: invoice},
		},
		InlineImages: []opensmtp.InlineImage{
			{CID: "logo", Filename: "logo.png", ContentType: "image/png", Content: logoPNG},
		},
	})
	if err != nil {
		log.Fatalf("send failed: %v", err)
	}
	log.Printf("delivered %s", res.MessageID)
}
