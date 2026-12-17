package usecases

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	emailconstants "github.com/Authula/authula/core/email/constants"
	emailtmpl "github.com/Authula/authula/core/email/template"
	inttests "github.com/Authula/authula/internal/tests"
	"github.com/Authula/authula/models"
	"github.com/Authula/authula/plugins/magic-link/types"
)

type mockUserService = inttests.MockUserService
type mockAccountService = inttests.MockAccountService
type mockSessionService = inttests.MockSessionService
type mockVerificationService = inttests.MockVerificationService
type mockTokenService = inttests.MockTokenService
type mockMailerService = inttests.MockMailerService
type mockLogger = inttests.MockLogger

var (
	errMockDatabase      = errors.New("database error")
	errMockTokenGenerate = errors.New("token generation failed")
	errMockVerification  = errors.New("verification creation failed")
	errMockUserCreate    = errors.New("user creation failed")
	errMockAccountCreate = errors.New("account creation failed")
	errMockCallback      = errors.New("callback failed")
	errMockSMTP          = errors.New("smtp unavailable")
)

func passwordHash() *string {
	return new("hashed-password")
}

func newSignInTemplateManager(t *testing.T) *emailtmpl.Manager {
	t.Helper()

	mgr := emailtmpl.NewManager()
	require.NoError(t, mgr.Register(emailtmpl.Definition{
		Name:    emailconstants.MagicLinkSignInEmailTemplateName,
		Subject: "Sign in to {{.AppName}}",
		Text:    "Open this link to sign in: {{.MagicLink}}",
		HTML:    `<p>Open <a href="{{.MagicLink}}">this link</a> to sign in.</p>`,
	}))

	return mgr
}

type errorSignalingLogger struct {
	mockLogger

	mu       sync.Mutex
	messages []string
	first    sync.Once
	done     chan struct{}
}

func newErrorSignalingLogger() *errorSignalingLogger {
	return &errorSignalingLogger{done: make(chan struct{})}
}

func (l *errorSignalingLogger) Error(msg string, _ ...any) {
	l.mu.Lock()
	l.messages = append(l.messages, msg)
	l.mu.Unlock()

	l.first.Do(func() { close(l.done) })
}

func (l *errorSignalingLogger) messagesSnapshot() []string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return append([]string(nil), l.messages...)
}

// --- Sign-in fixture ---

type signInFixture struct {
	useCase         *SignInUseCaseImpl
	userSvc         *mockUserService
	accountSvc      *mockAccountService
	tokenSvc        *mockTokenService
	verificationSvc *mockVerificationService
	mailerSvc       *mockMailerService
	callbackCalls   int
	callbackEmail   string
	callbackHasCtx  bool
	createdName     string
}

func newSignInFixture(t *testing.T) *signInFixture {
	t.Helper()

	fixture := &signInFixture{
		userSvc:         new(mockUserService),
		accountSvc:      new(mockAccountService),
		tokenSvc:        new(mockTokenService),
		verificationSvc: new(mockVerificationService),
		mailerSvc:       new(mockMailerService),
		createdName:     "__unset__",
	}
	fixture.useCase = &SignInUseCaseImpl{
		GlobalConfig: &models.Config{
			BaseURL:  "http://localhost",
			BasePath: "/auth",
			AppName:  "TestApp",
		},
		PluginConfig: &types.MagicLinkPluginConfig{
			ExpiresIn: 15 * time.Minute,
		},
		Logger:              &mockLogger{},
		UserService:         fixture.userSvc,
		AccountService:      fixture.accountSvc,
		TokenService:        fixture.tokenSvc,
		VerificationService: fixture.verificationSvc,
		MailerService:       nil,
	}

	t.Cleanup(func() {
		fixture.userSvc.AssertExpectations(t)
		fixture.accountSvc.AssertExpectations(t)
		fixture.tokenSvc.AssertExpectations(t)
		fixture.verificationSvc.AssertExpectations(t)
		fixture.mailerSvc.AssertExpectations(t)
	})

	return fixture
}

func (f *signInFixture) expectGetByEmail(email string, user *models.User, err error) {
	f.userSvc.On("GetByEmail", mock.Anything, email).Return(user, err).Once()
}

func (f *signInFixture) expectPasswordLookup(userID string, account *models.Account, err error) {
	f.accountSvc.On("GetByUserIDAndProvider", mock.Anything, userID, models.AuthProviderEmail.String()).Return(account, err).Once()
}

func (f *signInFixture) expectCreateUser(name string, email string, user *models.User, err error) {
	f.userSvc.On("Create", mock.Anything, name, email, false, (*string)(nil), mock.Anything).
		Run(func(args mock.Arguments) {
			f.createdName = args.String(1)
		}).
		Return(user, err).
		Once()
}

func (f *signInFixture) expectCreateAccount(userID string, email string, account *models.Account, err error) {
	f.accountSvc.On("Create", mock.Anything, userID, email, models.AuthProviderMagicLink.String(), (*string)(nil)).Return(account, err).Once()
}

func (f *signInFixture) expectToken(token string, err error) {
	f.tokenSvc.On("Generate").Return(token, err).Once()
}

func (f *signInFixture) expectHash(token string, hashed string) {
	f.tokenSvc.On("Hash", token).Return(hashed).Once()
}

func (f *signInFixture) expectVerificationCreate(userID string, hashed string, email string, verification *models.Verification, err error) {
	f.verificationSvc.On("Create", mock.Anything, userID, hashed, models.TypeMagicLinkSignInRequest, email, f.useCase.PluginConfig.ExpiresIn).Return(verification, err).Once()
}

func (f *signInFixture) expectCallback(err error) {
	f.useCase.PluginConfig.SendMagicLinkVerificationEmail = func(params types.SendMagicLinkVerificationEmailParams, reqCtx *models.RequestContext) error {
		f.callbackCalls++
		f.callbackEmail = params.Email
		f.callbackHasCtx = reqCtx != nil
		return err
	}
}

func (f *signInFixture) expectSuccessfulExistingUserSignIn(email string, user *models.User) {
	f.expectPasswordLookup(user.ID, nil, nil)
	f.expectToken("token-123", nil)
	f.expectHash("token-123", "hashed-token-123")
	f.expectVerificationCreate(user.ID, "hashed-token-123", email, &models.Verification{ID: "verif-1"}, nil)
}

// --- Verify fixture ---

type verifyFixture struct {
	useCase         *VerifyUseCaseImpl
	userSvc         *mockUserService
	accountSvc      *mockAccountService
	verificationSvc *mockVerificationService
	tokenSvc        *mockTokenService
}

func newVerifyFixture(t *testing.T) *verifyFixture {
	t.Helper()

	fixture := &verifyFixture{
		userSvc:         new(mockUserService),
		accountSvc:      new(mockAccountService),
		verificationSvc: new(mockVerificationService),
		tokenSvc:        new(mockTokenService),
	}
	fixture.useCase = &VerifyUseCaseImpl{
		GlobalConfig: &models.Config{
			Session: models.SessionConfig{ExpiresIn: 24 * time.Hour},
		},
		PluginConfig:        &types.MagicLinkPluginConfig{ExpiresIn: 15 * time.Minute},
		Logger:              &mockLogger{},
		UserService:         fixture.userSvc,
		AccountService:      fixture.accountSvc,
		VerificationService: fixture.verificationSvc,
		TokenService:        fixture.tokenSvc,
	}

	t.Cleanup(func() {
		fixture.userSvc.AssertExpectations(t)
		fixture.accountSvc.AssertExpectations(t)
		fixture.verificationSvc.AssertExpectations(t)
		fixture.tokenSvc.AssertExpectations(t)
	})

	return fixture
}

func (f *verifyFixture) expectHash(token string, hashed string) {
	f.tokenSvc.On("Hash", token).Return(hashed).Once()
}

func (f *verifyFixture) expectGetByToken(hashed string, verification *models.Verification, err error) {
	f.verificationSvc.On("GetByToken", mock.Anything, hashed).Return(verification, err).Once()
}

func (f *verifyFixture) expectIsExpired(verification *models.Verification, expired bool) {
	f.verificationSvc.On("IsExpired", verification).Return(expired).Once()
}

func (f *verifyFixture) expectGetUser(userID string, user *models.User, err error) {
	f.userSvc.On("GetByID", mock.Anything, userID).Return(user, err).Once()
}

func (f *verifyFixture) expectPasswordLookup(userID string, account *models.Account, err error) {
	f.accountSvc.On("GetByUserIDAndProvider", mock.Anything, userID, models.AuthProviderEmail.String()).Return(account, err).Once()
}

func (f *verifyFixture) expectUpdateVerified(userID string, err error) {
	f.userSvc.On("UpdateFields", mock.Anything, userID, map[string]any{"email_verified": true}).Return(err).Once()
}

func (f *verifyFixture) expectDeleteVerification(verificationID string, err error) {
	f.verificationSvc.On("Delete", mock.Anything, verificationID).Return(err).Once()
}

func (f *verifyFixture) expectGenerate(token string, err error) {
	f.tokenSvc.On("Generate").Return(token, err).Once()
}

func (f *verifyFixture) expectCreateExchangeCode(userID string, hashed string, email string, verification *models.Verification, err error) {
	f.verificationSvc.On("Create", mock.Anything, userID, hashed, models.TypeMagicLinkExchangeCode, email, f.useCase.PluginConfig.ExpiresIn).Return(verification, err).Once()
}

// --- Exchange fixture ---

type exchangeFixture struct {
	useCase         *ExchangeUseCaseImpl
	userSvc         *mockUserService
	accountSvc      *mockAccountService
	sessionSvc      *mockSessionService
	verificationSvc *mockVerificationService
	tokenSvc        *mockTokenService
}

func newExchangeFixture(t *testing.T) *exchangeFixture {
	t.Helper()

	fixture := &exchangeFixture{
		userSvc:         new(mockUserService),
		accountSvc:      new(mockAccountService),
		sessionSvc:      new(mockSessionService),
		verificationSvc: new(mockVerificationService),
		tokenSvc:        new(mockTokenService),
	}
	fixture.useCase = &ExchangeUseCaseImpl{
		GlobalConfig: &models.Config{
			Session: models.SessionConfig{ExpiresIn: 30 * time.Minute},
		},
		PluginConfig:        &types.MagicLinkPluginConfig{ExpiresIn: 15 * time.Minute},
		Logger:              &mockLogger{},
		UserService:         fixture.userSvc,
		AccountService:      fixture.accountSvc,
		SessionService:      fixture.sessionSvc,
		VerificationService: fixture.verificationSvc,
		TokenService:        fixture.tokenSvc,
	}

	t.Cleanup(func() {
		fixture.userSvc.AssertExpectations(t)
		fixture.accountSvc.AssertExpectations(t)
		fixture.sessionSvc.AssertExpectations(t)
		fixture.verificationSvc.AssertExpectations(t)
		fixture.tokenSvc.AssertExpectations(t)
	})

	return fixture
}

func (f *exchangeFixture) expectHash(token string, hashed string) {
	f.tokenSvc.On("Hash", token).Return(hashed).Once()
}

func (f *exchangeFixture) expectGetByToken(hashed string, verification *models.Verification, err error) {
	f.verificationSvc.On("GetByToken", mock.Anything, hashed).Return(verification, err).Once()
}

func (f *exchangeFixture) expectIsExpired(verification *models.Verification, expired bool) {
	f.verificationSvc.On("IsExpired", verification).Return(expired).Once()
}

func (f *exchangeFixture) expectGetUser(userID string, user *models.User, err error) {
	f.userSvc.On("GetByID", mock.Anything, userID).Return(user, err).Once()
}

func (f *exchangeFixture) expectPasswordLookup(userID string, account *models.Account, err error) {
	f.accountSvc.On("GetByUserIDAndProvider", mock.Anything, userID, models.AuthProviderEmail.String()).Return(account, err).Once()
}

func (f *exchangeFixture) expectDeleteVerification(verificationID string, err error) {
	f.verificationSvc.On("Delete", mock.Anything, verificationID).Return(err).Once()
}

func (f *exchangeFixture) expectGenerate(token string, err error) {
	f.tokenSvc.On("Generate").Return(token, err).Once()
}

func (f *exchangeFixture) expectCreateSession(userID string, hashed string, ipAddress *string, userAgent *string, session *models.Session, err error) {
	f.sessionSvc.On("Create", mock.Anything, userID, hashed, ipAddress, userAgent, f.useCase.GlobalConfig.Session.ExpiresIn).Return(session, err).Once()
}
