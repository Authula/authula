package tests

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"

	corerepos "github.com/Authula/authula/core/repositories"
	coresecurity "github.com/Authula/authula/core/security"
	coreservices "github.com/Authula/authula/core/services"
	"github.com/Authula/authula/models"
	servicesinterfaces "github.com/Authula/authula/services"
)

type PrehijackIntegrationFixture struct {
	DB                     *bun.DB
	Config                 *models.Config
	UserService            servicesinterfaces.UserService
	AccountService         servicesinterfaces.AccountService
	SessionService         servicesinterfaces.SessionService
	VerificationService    servicesinterfaces.VerificationService
	TokenService           servicesinterfaces.TokenService
	PasswordService        servicesinterfaces.PasswordService
	UserRepository         corerepos.UserRepository
	AccountRepository      corerepos.AccountRepository
	SessionRepository      corerepos.SessionRepository
	VerificationRepository corerepos.VerificationRepository
}

func NewPrehijackIntegrationFixture(t *testing.T) *PrehijackIntegrationFixture {
	t.Helper()

	ctx := context.Background()
	db := NewSQLiteIntegrationDB(t)

	for _, model := range []any{
		(*models.User)(nil),
		(*models.Account)(nil),
		(*models.Session)(nil),
		(*models.Verification)(nil),
	} {
		_, err := db.NewCreateTable().Model(model).IfNotExists().Exec(ctx)
		require.NoError(t, err)
	}

	key := MustDecodeKey(EncryptionKeyOne)
	tokenRepo, err := corerepos.NewCryptoTokenRepository(key, nil)
	require.NoError(t, err)

	userRepo := corerepos.NewBunUserRepository(db)
	accountRepo := corerepos.NewBunAccountRepository(db)
	sessionRepo := corerepos.NewBunSessionRepository(db)
	verificationRepo := corerepos.NewBunVerificationRepository(db)

	config := &models.Config{
		AppName:   "Authula",
		BaseURL:   "http://localhost:8080",
		BasePath:  "/auth",
		Secret:    EncryptionKeyOne,
		SecretKey: key,
		Session:   models.SessionConfig{ExpiresIn: time.Hour},
	}

	return &PrehijackIntegrationFixture{
		DB:                     db,
		Config:                 config,
		UserService:            coreservices.NewUserService(userRepo, nil, &MockLogger{}),
		AccountService:         coreservices.NewAccountService(config, accountRepo, tokenRepo, nil, &MockLogger{}),
		SessionService:         coreservices.NewSessionService(sessionRepo, nil, nil, &MockLogger{}),
		VerificationService:    coreservices.NewVerificationService(verificationRepo, coresecurity.NewHMACSigner(key), nil, &MockLogger{}),
		TokenService:           coreservices.NewTokenService(tokenRepo),
		PasswordService:        coreservices.NewArgon2PasswordService(),
		UserRepository:         userRepo,
		AccountRepository:      accountRepo,
		SessionRepository:      sessionRepo,
		VerificationRepository: verificationRepo,
	}
}

func (f *PrehijackIntegrationFixture) CreateTables(t *testing.T, tables ...any) {
	t.Helper()

	ctx := context.Background()
	for _, model := range tables {
		_, err := f.DB.NewCreateTable().Model(model).IfNotExists().Exec(ctx)
		require.NoError(t, err)
	}
}

func (f *PrehijackIntegrationFixture) CountVerifications(t *testing.T, userID string, verificationType models.VerificationType) int {
	t.Helper()

	count, err := f.DB.NewSelect().
		Model((*models.Verification)(nil)).
		Where("user_id = ?", userID).
		Where("type = ?", verificationType).
		Count(context.Background())
	require.NoError(t, err)
	return count
}

func (f *PrehijackIntegrationFixture) CountSessions(t *testing.T, userID string) int {
	t.Helper()

	count, err := f.DB.NewSelect().
		Model((*models.Session)(nil)).
		Where("user_id = ?", userID).
		Count(context.Background())
	require.NoError(t, err)
	return count
}
