package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"__TANGO_MODULE__/internal/clock"
	"__TANGO_MODULE__/internal/user"
)

type UserStore interface {
	RegisterUser(context.Context, *user.User, *EmailVerificationToken, func(context.Context) error) error
	GetUserByID(context.Context, int) (*user.User, error)
	GetUserByEmail(context.Context, string) (*user.User, error)
	GetUserByEmailOrPending(context.Context, string) (*user.User, error)
}

type RefreshTokenRepository interface {
	CreateRefreshToken(context.Context, *RefreshToken) error
	GetRefreshTokenByHash(context.Context, string) (*RefreshToken, error)
	RevokeRefreshTokenByHash(context.Context, string) error
	RevokeAllUserSessions(context.Context, int) error
	RotateRefreshToken(context.Context, string, *RefreshToken) error
}

type VerificationRepository interface {
	ReplaceEmailVerificationToken(context.Context, *EmailVerificationToken) error
	VerifyEmail(context.Context, string, time.Time, VerificationRolePolicy) (*EmailVerificationResult, error)
	CanIssueEmailVerification(context.Context, int, time.Time) (bool, error)
}

type TokenService interface {
	GenerateAccessToken(int, int) (string, time.Time, error)
	GenerateRefreshToken(int, int) (string, time.Time, error)
	ValidateRefreshToken(string) (Claims, error)
}

type PasswordHasher interface {
	Hash(context.Context, string) (string, error)
	Compare(context.Context, string, string) error
}

type VerificationNotifier interface {
	NotifyVerification(context.Context, user.User, string) error
}

type WelcomeNotifier interface {
	NotifyWelcome(context.Context, user.User) error
}

type Claims struct {
	UserID       int
	TokenVersion int
}

type Tokens struct {
	AccessToken      string
	AccessExpiresAt  time.Time
	RefreshToken     string
	RefreshExpiresAt time.Time
}

type Service struct {
	users           UserStore
	refresh         RefreshTokenRepository
	verification    VerificationRepository
	tokens          TokenService
	password        PasswordHasher
	notifier        VerificationNotifier
	welcome         WelcomeNotifier
	verificationTTL time.Duration
	bootstrapEmail  string
	dummyHash       string
	clock           clock.Clock
}

func NewService(
	users UserStore,
	refresh RefreshTokenRepository,
	verification VerificationRepository,
	tokens TokenService,
	password PasswordHasher,
	notifier VerificationNotifier,
	welcome WelcomeNotifier,
	verificationTTL time.Duration,
	bootstrapEmail string,
) *Service {
	dummyHash := fallbackDummyPasswordHash

	if password != nil {
		if generated, err := password.Hash(context.Background(), "dummy-timing-equalizer"); err == nil && generated != "" {
			dummyHash = generated
		}
	}

	return &Service{
		users: users, refresh: refresh, verification: verification, tokens: tokens, password: password,
		notifier: notifier, welcome: welcome, verificationTTL: verificationTTL, bootstrapEmail: user.NormalizeEmail(bootstrapEmail),
		dummyHash: dummyHash,
		clock:     clock.Real{},
	}
}

func (s *Service) SetClock(value clock.Clock) {
	if value != nil {
		s.clock = value
	}
}

func (s *Service) Register(ctx context.Context, account *user.User) error {
	if err := user.NormalizeAndValidate(account, true); err != nil {
		return err
	}

	hashedPassword, err := s.password.Hash(ctx, account.Password)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}

	account.Password = hashedPassword
	account.Role = user.RoleUser
	account.TokenVersion = 1

	token, err := randomToken()
	if err != nil {
		return fmt.Errorf("generate verification token: %w", err)
	}

	verification := &EmailVerificationToken{
		TokenHash: hashToken(token), ExpiresAt: s.clock.Now().Add(s.verificationTTL),
	}
	if err := s.users.RegisterUser(ctx, account, verification, func(txCtx context.Context) error {
		if s.notifier == nil {
			return nil
		}

		return s.notifier.NotifyVerification(txCtx, *account, token)
	}); err != nil {
		return fmt.Errorf("register user: %w", err)
	}

	return nil
}

func (s *Service) ResendVerification(ctx context.Context, email string) error {
	account, err := s.users.GetUserByEmailOrPending(ctx, user.NormalizeEmail(email))
	if errors.Is(err, user.ErrNotFound) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("find user for verification: %w", err)
	}

	if account == nil {
		return nil
	}

	if account.EmailVerified() && account.PendingEmail == "" {
		return nil
	}

	return s.sendVerification(ctx, account)
}

func (s *Service) SendVerificationForUser(ctx context.Context, userID int) error {
	account, err := s.users.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}

	if account.EmailVerified() && account.PendingEmail == "" {
		return nil
	}

	return s.sendVerification(ctx, account)
}

func (s *Service) VerifyEmail(ctx context.Context, token string) error {
	if token == "" {
		return ErrInvalidToken
	}

	rolePolicy := func(account user.User, adminCount int64) (user.Role, error) {
		if s.bootstrapEmail != "" && account.Email == s.bootstrapEmail && adminCount == 0 {
			return user.RoleAdmin, nil
		}

		return account.Role, nil
	}

	result, err := s.verification.VerifyEmail(ctx, hashToken(token), s.clock.Now(), rolePolicy)
	if err != nil {
		if errors.Is(err, ErrInvalidToken) {
			return ErrInvalidToken
		}

		return fmt.Errorf("verify email: %w", err)
	}

	if result != nil && result.FirstVerification && result.User != nil && s.welcome != nil {
		_ = s.welcome.NotifyWelcome(ctx, *result.User)
	}

	return nil
}

const fallbackDummyPasswordHash = "$2a$12$HT/u9JiywviXnwqC.hYgu.deWvDR0nBUC/HkEA.09dogRsMOiDmp6"

func (s *Service) Login(ctx context.Context, email, password string) (*Tokens, error) {
	account, err := s.users.GetUserByEmail(ctx, user.NormalizeEmail(email))
	if errors.Is(err, user.ErrNotFound) {
		if compareErr := s.password.Compare(ctx, s.dummyHash, password); errors.Is(compareErr, context.Canceled) || errors.Is(compareErr, context.DeadlineExceeded) {
			return nil, compareErr
		}

		return nil, ErrInvalidCredentials
	}

	if err != nil {
		return nil, fmt.Errorf("find user for login: %w", err)
	}

	if account == nil {
		if compareErr := s.password.Compare(ctx, s.dummyHash, password); errors.Is(compareErr, context.Canceled) || errors.Is(compareErr, context.DeadlineExceeded) {
			return nil, compareErr
		}

		return nil, ErrInvalidCredentials
	}

	if compareErr := s.password.Compare(ctx, account.Password, password); compareErr != nil {
		if errors.Is(compareErr, context.Canceled) || errors.Is(compareErr, context.DeadlineExceeded) {
			return nil, compareErr
		}

		return nil, ErrInvalidCredentials
	}

	if !account.EmailVerified() {
		return nil, ErrEmailUnverified
	}

	return s.issueTokens(ctx, account)
}

const refreshReuseGraceWindow = 10 * time.Second

func (s *Service) Refresh(ctx context.Context, refreshToken string) (*Tokens, error) {
	claims, err := s.tokens.ValidateRefreshToken(refreshToken)
	if err != nil {
		if errors.Is(err, ErrExpiredToken) {
			return nil, ErrUnauthorized
		}

		return nil, ErrInvalidToken
	}

	tokenHash := hashToken(refreshToken)

	storedToken, err := s.refresh.GetRefreshTokenByHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, ErrUnauthorized) || errors.Is(err, user.ErrNotFound) {
			return nil, ErrUnauthorized
		}

		return nil, fmt.Errorf("find refresh token: %w", err)
	}

	if storedToken == nil || storedToken.UserID != claims.UserID {
		return nil, ErrUnauthorized
	}

	now := s.clock.Now()
	if storedToken.RevokedAt != nil {
		if now.Sub(*storedToken.RevokedAt) > refreshReuseGraceWindow {
			_ = s.refresh.RevokeAllUserSessions(ctx, storedToken.UserID)
		}

		return nil, ErrUnauthorized
	}

	if !storedToken.ExpiresAt.IsZero() && !storedToken.ExpiresAt.After(now) {
		return nil, ErrUnauthorized
	}

	account, err := s.users.GetUserByID(ctx, claims.UserID)
	if err != nil {
		if errors.Is(err, user.ErrNotFound) {
			return nil, ErrUnauthorized
		}

		return nil, fmt.Errorf("find user for refresh: %w", err)
	}

	if account == nil || account.TokenVersion != claims.TokenVersion || !account.EmailVerified() {
		return nil, ErrUnauthorized
	}

	accessToken, accessExp, err := s.tokens.GenerateAccessToken(account.ID, account.TokenVersion)
	if err != nil {
		return nil, fmt.Errorf("generate access token: %w", err)
	}

	newRefreshToken, refreshExp, err := s.tokens.GenerateRefreshToken(account.ID, account.TokenVersion)
	if err != nil {
		return nil, fmt.Errorf("generate refresh token: %w", err)
	}

	if err := s.refresh.RotateRefreshToken(ctx, tokenHash, &RefreshToken{
		UserID: account.ID, TokenHash: hashToken(newRefreshToken), ExpiresAt: refreshExp,
	}); err != nil {
		return nil, fmt.Errorf("rotate refresh token: %w", err)
	}

	return &Tokens{
		AccessToken: accessToken, AccessExpiresAt: accessExp,
		RefreshToken: newRefreshToken, RefreshExpiresAt: refreshExp,
	}, nil
}

func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	if refreshToken == "" {
		return nil
	}

	if err := s.refresh.RevokeRefreshTokenByHash(ctx, hashToken(refreshToken)); err != nil && !errors.Is(err, user.ErrNotFound) {
		return fmt.Errorf("revoke refresh token: %w", err)
	}

	return nil
}

func (s *Service) Me(ctx context.Context, userID int) (*user.User, error) {
	account, err := s.users.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, user.ErrNotFound) {
			return nil, ErrUnauthorized
		}

		return nil, fmt.Errorf("find current user: %w", err)
	}

	if account == nil {
		return nil, ErrUnauthorized
	}

	return account, nil
}

func (s *Service) sendVerification(ctx context.Context, account *user.User) error {
	allowed, err := s.verification.CanIssueEmailVerification(ctx, account.ID, s.clock.Now().Add(-time.Minute))
	if err != nil {
		return fmt.Errorf("check verification rate: %w", err)
	}

	if !allowed {
		return ErrVerificationRate
	}

	token, err := randomToken()
	if err != nil {
		return fmt.Errorf("generate verification token: %w", err)
	}

	if err := s.verification.ReplaceEmailVerificationToken(ctx, &EmailVerificationToken{
		UserID: account.ID, TokenHash: hashToken(token), ExpiresAt: s.clock.Now().Add(s.verificationTTL),
	}); err != nil {
		return fmt.Errorf("store verification token: %w", err)
	}

	if s.notifier != nil {
		recipient := *account
		if recipient.PendingEmail != "" {
			recipient.Email = recipient.PendingEmail
		}

		if err := s.notifier.NotifyVerification(ctx, recipient, token); err != nil {
			return fmt.Errorf("notify verification: %w", err)
		}
	}

	return nil
}

func (s *Service) issueTokens(ctx context.Context, account *user.User) (*Tokens, error) {
	accessToken, accessExp, err := s.tokens.GenerateAccessToken(account.ID, account.TokenVersion)
	if err != nil {
		return nil, fmt.Errorf("generate access token: %w", err)
	}

	refreshToken, refreshExp, err := s.tokens.GenerateRefreshToken(account.ID, account.TokenVersion)
	if err != nil {
		return nil, fmt.Errorf("generate refresh token: %w", err)
	}

	if err := s.refresh.CreateRefreshToken(ctx, &RefreshToken{
		UserID: account.ID, TokenHash: hashToken(refreshToken), ExpiresAt: refreshExp,
	}); err != nil {
		return nil, fmt.Errorf("store refresh token: %w", err)
	}

	return &Tokens{
		AccessToken: accessToken, AccessExpiresAt: accessExp,
		RefreshToken: refreshToken, RefreshExpiresAt: refreshExp,
	}, nil
}

func randomToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func hashToken(token string) string {
	hashed := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hashed[:])
}
