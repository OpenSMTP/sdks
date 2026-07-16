// Command httpmiddleware sends a notification email from inside an
// http.HandlerFunc: the native Go microservice case. One client is created at
// startup and shared across requests (a Client is safe for concurrent use); each
// request sends with the request's context so a client disconnect cancels the
// send.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/opensmtp/opensmtp"
)

type server struct {
	mail *opensmtp.Client
}

func (s *server) signupHandler(w http.ResponseWriter, r *http.Request) {
	email := r.FormValue("email")
	if email == "" {
		http.Error(w, "email required", http.StatusBadRequest)
		return
	}

	// Bound the send so a slow relay cannot hold the HTTP handler open.
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	_, err := s.mail.Send(ctx, opensmtp.Message{
		From:     "welcome@mycompany.com",
		To:       []string{email},
		Subject:  "Welcome aboard",
		TextBody: "Thanks for signing up.",
	})
	if err != nil {
		var apiErr *opensmtp.Error
		if errors.As(err, &apiErr) && apiErr.Retryable {
			// Accept the signup and let a background job retry the mail.
			log.Printf("welcome mail deferred for %s: %v", email, err)
			w.WriteHeader(http.StatusAccepted)
			return
		}
		http.Error(w, "could not send welcome email", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func main() {
	client, err := opensmtp.New(opensmtp.WithStrategy("auto"))
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	srv := &server{mail: client}
	mux := http.NewServeMux()
	mux.HandleFunc("/signup", srv.signupHandler)

	log.Println("listening on :8080")
	if err := http.ListenAndServe(":8080", mux); err != nil {
		log.Fatal(err)
	}
}
