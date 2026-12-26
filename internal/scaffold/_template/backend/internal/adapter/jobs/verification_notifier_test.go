package jobs

import (
	"context"
	"log/slog"
	"strings"
	"testing"

	appmail "__TANGO_MODULE__/internal/mail"
	"__TANGO_MODULE__/internal/user"
)

type verificationDispatcherFake struct {
	message appmail.Message
}

func (d *verificationDispatcherFake) DispatchMessage(_ context.Context, job appmail.SendJob, _ appmail.QueueOptions) (*appmail.QueuedMessageInfo, error) {
	d.message = job.Message
	return &appmail.QueuedMessageInfo{}, nil
}

func TestVerificationNotifierLinksToFrontend(t *testing.T) {
	dispatcher := &verificationDispatcherFake{}
	mailer := appmail.NewMailer(appmail.Address{Address: "hello@example.com"}, nil, dispatcher)
	notifier := NewVerificationNotifier(mailer, "https://app.example.com", slog.New(slog.DiscardHandler))

	account := user.User{ID: 1, Username: "rifki", Email: "rifki@example.com"}
	if err := notifier.NotifyVerification(context.Background(), account, "to+ken"); err != nil {
		t.Fatal(err)
	}

	const link = "https://app.example.com/verify-email#token=to%2Bken"
	if !strings.Contains(dispatcher.message.Content.Text, link) || !strings.Contains(dispatcher.message.Content.HTML, link) {
		t.Fatalf("verification content does not link to the frontend: %+v", dispatcher.message.Content)
	}
}
