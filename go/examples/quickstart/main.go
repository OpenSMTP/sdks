// Command quickstart sends a single plain-text email in a few lines. It is the
// smallest useful OpenSMTP program: construct a client, send, done.
package main

import (
	"context"
	"log"

	"github.com/opensmtp/opensmtp"
)

func main() {
	client, err := opensmtp.New(opensmtp.WithStrategy("auto"))
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	res, err := client.Send(context.Background(), opensmtp.Message{
		From:     "noreply@mycompany.com",
		To:       []string{"customer@gmail.com"},
		Subject:  "Welcome",
		TextBody: "Thanks for signing up.",
	})
	if err != nil {
		log.Fatalf("send failed: %v", err)
	}
	log.Printf("delivered %s via %s", res.MessageID, res.StrategyUsed)
}
