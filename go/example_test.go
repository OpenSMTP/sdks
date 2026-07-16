package opensmtp_test

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/opensmtp/opensmtp"
)

// Example shows the shortest path to a delivered message: construct a client,
// send, and let deferred Close shut the engine down.
func Example() {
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
		HTMLBody: "<h1>Welcome!</h1>",
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("sent %s via %s\n", res.MessageID, res.StrategyUsed)
}

// ExampleClient_Send_errorHandling shows branching on the typed error: retry the
// retryable failures, suppress permanently rejected addresses, and surface the
// rest.
func ExampleClient_Send_errorHandling() {
	client, _ := opensmtp.New()
	defer client.Close()

	_, err := client.Send(context.Background(), opensmtp.Message{
		From:     "noreply@mycompany.com",
		To:       []string{"customer@gmail.com"},
		Subject:  "Receipt",
		TextBody: "Your order shipped.",
	})

	switch {
	case err == nil:
		fmt.Println("delivered")
	case errors.Is(err, opensmtp.ErrSuppressed):
		fmt.Println("recipient previously hard-bounced; skip")
	case errors.Is(err, opensmtp.ErrSMTPPermanent):
		fmt.Println("permanent rejection; stop mailing this address")
	default:
		var apiErr *opensmtp.Error
		if errors.As(err, &apiErr) && apiErr.Retryable {
			fmt.Println("temporary failure; schedule a retry")
		} else {
			fmt.Println("unrecoverable:", err)
		}
	}
}
