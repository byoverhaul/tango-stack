package bootstrap

import (
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	"__TANGO_MODULE__/internal/adapter/jobs"
	"__TANGO_MODULE__/internal/adapter/jwt"
	"__TANGO_MODULE__/internal/adapter/password"
	queueadapter "__TANGO_MODULE__/internal/adapter/queue"
	"__TANGO_MODULE__/internal/auth"
	"__TANGO_MODULE__/internal/config"
	appmail "__TANGO_MODULE__/internal/mail"
	"__TANGO_MODULE__/internal/queue"
	"__TANGO_MODULE__/internal/user"
)

type HTTPServices struct {
	Users  *user.Service
	Auth   *auth.Service
	Tokens *jwt.Service
}

func WireHTTPServices(cfg *config.Config, db *sql.DB, logger *slog.Logger, dispatcher queue.Dispatcher) (HTTPServices, error) {
	repository := identityRepository(db)
	hasher := password.NewBcrypt(0)
	users := user.NewService(repository, hasher)

	tokens, err := jwt.NewService(
		cfg.Auth.JWTAccessSecret,
		cfg.Auth.JWTRefreshSecret,
		cfg.Auth.AccessTTLMinutes,
		cfg.Auth.RefreshTTLHours,
		cfg.Auth.Issuer,
		cfg.Auth.Audience,
	)
	if err != nil {
		return HTTPServices{}, fmt.Errorf("configure JWT service: %w", err)
	}

	mailer := appmail.NewMailer(
		appmail.Address{Name: cfg.Mail.FromName, Address: cfg.Mail.FromAddress},
		nil,
		queueadapter.NewMailDispatcher(dispatcher),
	)
	authService := auth.NewService(
		repository,
		repository,
		repository,
		tokens,
		hasher,
		jobs.NewVerificationNotifier(mailer, cfg.Auth.FrontendURL, logger),
		jobs.NewWelcomeNotifier(mailer, logger),
		time.Duration(cfg.Auth.VerificationTTLHours)*time.Hour,
		cfg.Auth.BootstrapAdminEmail,
	)

	return HTTPServices{Users: users, Auth: authService, Tokens: tokens}, nil
}
