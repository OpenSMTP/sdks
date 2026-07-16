// Command relay sends through an authenticated SMTP relay instead of connecting
// to recipient servers directly. This is the right mode from a laptop, a CI
// runner, or any environment where outbound port 25 is blocked.
package main

import (
	"context"
	"log"
	"os"

	"github.com/opensmtp/opensmtp"
)

func main() {
	client, err := opensmtp.New(
		opensmtp.WithStrategy("relay"),
		opensmtp.WithRelay("smtp.example.com", os.Getenv("SMTP_USER"), os.Getenv("SMTP_PASS")),
		opensmtp.WithRelayPort(587),
		opensmtp.WithRelayTLS("starttls"),
	)
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	res, err := client.Send(context.Background(), opensmtp.Message{
		From:     "alerts@mycompany.com",
		To:       []string{"oncall@mycompany.com"},
		Subject:  "Deploy finished",
		TextBody: "Release v2.4.0 is live.",
	})
	if err != nil {
		log.Fatalf("send failed: %v", err)
	}
	log.Printf("delivered %s via %s", res.MessageID, res.StrategyUsed)
}
