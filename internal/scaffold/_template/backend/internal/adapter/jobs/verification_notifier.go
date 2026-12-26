package jobs

import (
	"context"
	"log/slog"
	"net/url"

	appmail "__TANGO_MODULE__/internal/mail"
	"__TANGO_MODULE__/internal/user"
)

type VerificationNotifier struct {
	mailer      *appmail.Mailer
	frontendURL string
	logger      *slog.Logger
}

func NewVerificationNotifier(mailer *appmail.Mailer, frontendURL string, logger *slog.Logger) *VerificationNotifier {
	return &VerificationNotifier{mailer: mailer, frontendURL: frontendURL, logger: logger}
}

func (n *VerificationNotifier) NotifyVerification(ctx context.Context, account user.User, token string) error {
	if _, err := n.mailer.Queue(ctx, appmail.EmailVerification{
		Username: account.Username,
		Email:    account.Email,
		URL:      n.frontendURL + "/verify-email#token=" + url.QueryEscape(token),
	}, appmail.QueueOptions{}); err != nil {
		n.logger.WarnContext(ctx, "queue email verification failed", "user_id", account.ID, "error", err)
		return err
	}

	return nil
}
