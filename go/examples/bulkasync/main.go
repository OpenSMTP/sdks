// Command bulkasync sends a batch of messages asynchronously, polls each job to
// completion, and reacts to the outcomes: hard bounces should be suppressed,
// retryable failures re-queued. This is the shape of a real bulk send, where
// holding an HTTP connection open per message would be absurd.
package main

import (
	"context"
	"errors"
	"log"

	"github.com/opensmtp/opensmtp"
)

func main() {
	recipients := []string{
		"alice@example.com",
		"bob@example.com",
		"carol@example.com",
	}

	client, err := opensmtp.New(
		opensmtp.WithStrategy("auto"),
		opensmtp.WithConcurrency(8),
		opensmtp.WithQueueMode("disk"),
	)
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	ctx := context.Background()

	msgs := make([]opensmtp.Message, len(recipients))
	for i, to := range recipients {
		msgs[i] = opensmtp.Message{
			From:     "newsletter@mycompany.com",
			To:       []string{to},
			Subject:  "This month at My Company",
			TextBody: "Here is what shipped this month.",
			HTMLBody: "<h1>This month at My Company</h1><p>Here is what shipped.</p>",
			Unsubscribe: &opensmtp.Unsubscribe{
				URL:    "https://mycompany.com/unsubscribe?u=" + to,
				Mailto: "unsub@mycompany.com",
			},
		}
	}

	jobs, err := client.SendBatch(ctx, msgs)
	if err != nil {
		log.Fatalf("batch enqueue failed: %v", err)
	}

	for _, job := range jobs {
		if err := job.Wait(ctx); err != nil {
			log.Printf("job %s: polling error: %v", job.ID, err)
			continue
		}
		switch job.Status {
		case opensmtp.JobSent:
			log.Printf("job %s: delivered %s", job.ID, job.Result.MessageID)
		case opensmtp.JobFailed:
			handleFailure(job)
		}
	}

	// The suppression list now reflects any hard bounces from this run.
	suppressed, err := client.Suppression(ctx)
	if err == nil {
		log.Printf("%d addresses are suppressed", len(suppressed))
	}
}

func handleFailure(job *opensmtp.Job) {
	if job.Error == nil {
		log.Printf("job %s: failed without detail", job.ID)
		return
	}
	err := error(job.Error)
	switch {
	case errors.Is(err, opensmtp.ErrSMTPPermanent), errors.Is(err, opensmtp.ErrSuppressed):
		log.Printf("job %s: permanent failure, address suppressed", job.ID)
	case job.Error.Retryable:
		log.Printf("job %s: retryable failure (%s); re-queue later", job.ID, job.Error.Code)
	default:
		log.Printf("job %s: failed: %v", job.ID, err)
	}
}
