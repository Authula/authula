package usecases_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	coreerrors "github.com/Authula/authula/core/errors"
	internaltests "github.com/Authula/authula/internal/tests"
	"github.com/Authula/authula/models"
	emailconstants "github.com/Authula/authula/plugins/email-password/constants"
	emailtypes "github.com/Authula/authula/plugins/email-password/types"
	emailusecases "github.com/Authula/authula/plugins/email-password/usecases"
	magicconstants "github.com/Authula/authula/plugins/magic-link/constants"
	magichandlers "github.com/Authula/authula/plugins/magic-link/handlers"
	magictypes "github.com/Authula/authula/plugins/magic-link/types"
	magicusecases "github.com/Authula/authula/plugins/magic-link/usecases"
)

type prehijackMagicLinkIntegrationFixture struct {
	*internaltests.PrehijackIntegrationFixture

	emailPluginConfig     emailtypes.EmailPasswordPluginConfig
	magicPluginConfig     *magictypes.MagicLinkPluginConfig
	capturedMagicEmails   []magictypes.SendMagicLinkVerificationEmailParams
	capturedResetToken    string
	capturedResetEmails   int
	changedPasswordEmails int
}

func newPrehijackMagicLinkIntegrationFixture(t *testing.T) *prehijackMagicLinkIntegrationFixture {
	t.Helper()

	shared := internaltests.NewPrehijackIntegrationFixture(t)

	fixture := &prehijackMagicLinkIntegrationFixture{
		PrehijackIntegrationFixture: shared,
		emailPluginConfig: emailtypes.EmailPasswordPluginConfig{
			MinPasswordLength:        8,
			MaxPasswordLength:        128,
			RequireEmailVerification: true,
			AutoSignIn:               true,
			PasswordResetExpiresIn:   time.Hour,
		},
		magicPluginConfig: &magictypes.MagicLinkPluginConfig{
			Enabled:   true,
			ExpiresIn: 15 * time.Minute,
		},
	}
	fixture.magicPluginConfig.SendMagicLinkVerificationEmail = func(params magictypes.SendMagicLinkVerificationEmailParams, _ *models.RequestContext) error {
		fixture.capturedMagicEmails = append(fixture.capturedMagicEmails, params)
		return nil
	}
	fixture.emailPluginConfig.SendPasswordResetEmail = func(params emailtypes.SendPasswordResetEmailParams, _ *models.RequestContext) error {
		fixture.capturedResetToken = params.Token
		fixture.capturedResetEmails++
		return nil
	}
	fixture.emailPluginConfig.SendChangedPasswordEmail = func(_ emailtypes.SendChangedPasswordEmailParams, _ *models.RequestContext) error {
		fixture.changedPasswordEmails++
		return nil
	}

	return fixture
}

func (f *prehijackMagicLinkIntegrationFixture) signUpUseCase() emailusecases.SignUpUseCase {
	return emailusecases.NewSignUpUseCase(
		f.Config,
		f.emailPluginConfig,
		&internaltests.MockLogger{},
		f.UserService,
		f.AccountService,
		f.SessionService,
		f.TokenService,
		f.PasswordService,
		nil,
	)
}

func (f *prehijackMagicLinkIntegrationFixture) passwordSignInUseCase() emailusecases.SignInUseCase {
	return emailusecases.NewSignInUseCase(
		f.Config,
		f.emailPluginConfig,
		&internaltests.MockLogger{},
		f.UserService,
		f.AccountService,
		f.SessionService,
		f.TokenService,
		f.PasswordService,
		nil,
	)
}

func (f *prehijackMagicLinkIntegrationFixture) requestPasswordResetUseCase() emailusecases.RequestPasswordResetUseCase {
	return emailusecases.NewRequestPasswordResetUseCase(
		&internaltests.MockLogger{},
		f.Config,
		f.emailPluginConfig,
		f.UserService,
		f.VerificationService,
		f.TokenService,
		nil,
		nil,
	)
}

func (f *prehijackMagicLinkIntegrationFixture) changePasswordUseCase() emailusecases.ChangePasswordUseCase {
	return emailusecases.NewChangePasswordUseCase(
		f.Config,
		&internaltests.MockLogger{},
		f.emailPluginConfig,
		f.UserService,
		f.AccountService,
		f.SessionService,
		f.VerificationService,
		f.TokenService,
		f.PasswordService,
		nil,
		nil,
		nil,
	)
}

func (f *prehijackMagicLinkIntegrationFixture) magicSignInUseCase() *magicusecases.SignInUseCaseImpl {
	return &magicusecases.SignInUseCaseImpl{
		GlobalConfig:         f.Config,
		PluginConfig:         f.magicPluginConfig,
		Logger:               &internaltests.MockLogger{},
		UserService:          f.UserService,
		AccountService:       f.AccountService,
		TokenService:         f.TokenService,
		VerificationService:  f.VerificationService,
		MailerService:        nil,
		EmailTemplateManager: nil,
	}
}

func (f *prehijackMagicLinkIntegrationFixture) magicVerifyUseCase() *magicusecases.VerifyUseCaseImpl {
	return &magicusecases.VerifyUseCaseImpl{
		GlobalConfig:        f.Config,
		PluginConfig:        f.magicPluginConfig,
		Logger:              &internaltests.MockLogger{},
		UserService:         f.UserService,
		AccountService:      f.AccountService,
		VerificationService: f.VerificationService,
		TokenService:        f.TokenService,
	}
}

func (f *prehijackMagicLinkIntegrationFixture) magicExchangeUseCase() *magicusecases.ExchangeUseCaseImpl {
	return &magicusecases.ExchangeUseCaseImpl{
		GlobalConfig:        f.Config,
		PluginConfig:        f.magicPluginConfig,
		Logger:              &internaltests.MockLogger{},
		UserService:         f.UserService,
		AccountService:      f.AccountService,
		SessionService:      f.SessionService,
		VerificationService: f.VerificationService,
		TokenService:        f.TokenService,
	}
}

func (f *prehijackMagicLinkIntegrationFixture) seedMagicVerification(t *testing.T, userID string, email string, verificationType models.VerificationType) string {
	t.Helper()

	ctx := context.Background()
	token, err := f.TokenService.Generate()
	require.NoError(t, err)

	_, err = f.VerificationService.Create(ctx, userID, f.TokenService.Hash(token), verificationType, email, time.Hour)
	require.NoError(t, err)

	return token
}

func TestMagicLinkPrehijack_PasswordAccountRefusedAtEveryCheckpointThenResetRecovers(t *testing.T) {
	t.Parallel()

	// GIVEN an attacker registers a password account for the victim's email
	ctx := context.Background()
	fixture := newPrehijackMagicLinkIntegrationFixture(t)
	victimEmail := "victim@example.com"
	attackerPassword := "attacker-password-1"
	victimNewPassword := "victim-new-password-1"

	signUpResult, err := fixture.signUpUseCase().SignUp(ctx, "Attacker", victimEmail, attackerPassword, nil, nil, nil, nil, nil)
	require.NoError(t, err)
	require.NotNil(t, signUpResult.User)
	assert.False(t, signUpResult.User.EmailVerified)

	userID := signUpResult.User.ID

	attackerSession, err := fixture.SessionService.Create(ctx, userID, fixture.TokenService.Hash("attacker-session-token"), nil, nil, time.Hour)
	require.NoError(t, err)

	// WHEN the victim requests a magic link
	result, err := fixture.magicSignInUseCase().SignIn(ctx, nil, victimEmail, nil)

	// THEN the request is refused before any token or email is created
	require.ErrorIs(t, err, magicconstants.ErrAccountHasPasswordCredential)
	assert.Nil(t, result)
	assert.Empty(t, fixture.capturedMagicEmails)
	assert.Equal(t, 0, fixture.CountVerifications(t, userID, models.TypeMagicLinkSignInRequest))

	// WHEN a previously issued magic-link token is verified
	verifyToken := fixture.seedMagicVerification(t, userID, victimEmail, models.TypeMagicLinkSignInRequest)
	exchangeCode, err := fixture.magicVerifyUseCase().Verify(ctx, verifyToken, nil, nil)

	// THEN verification is refused without verifying the email or issuing an exchange code
	require.ErrorIs(t, err, magicconstants.ErrAccountHasPasswordCredential)
	assert.Empty(t, exchangeCode)
	assert.Equal(t, 1, fixture.CountVerifications(t, userID, models.TypeMagicLinkSignInRequest))
	assert.Equal(t, 0, fixture.CountVerifications(t, userID, models.TypeMagicLinkExchangeCode))

	userAfterVerifyRefusal, err := fixture.UserService.GetByID(ctx, userID)
	require.NoError(t, err)
	require.NotNil(t, userAfterVerifyRefusal)
	assert.False(t, userAfterVerifyRefusal.EmailVerified)

	// WHEN a previously issued exchange code is redeemed
	seededExchangeCode := fixture.seedMagicVerification(t, userID, victimEmail, models.TypeMagicLinkExchangeCode)
	exchangeResult, err := fixture.magicExchangeUseCase().Exchange(ctx, seededExchangeCode, nil, nil)

	// THEN exchange is refused before any session is created
	require.ErrorIs(t, err, magicconstants.ErrAccountHasPasswordCredential)
	assert.Nil(t, exchangeResult)
	assert.Equal(t, 1, fixture.CountSessions(t, userID))
	assert.Equal(t, 1, fixture.CountVerifications(t, userID, models.TypeMagicLinkExchangeCode))

	// WHEN the victim completes the password-reset recovery path
	err = fixture.requestPasswordResetUseCase().RequestReset(ctx, victimEmail, nil)
	require.NoError(t, err)
	require.NotEmpty(t, fixture.capturedResetToken)
	assert.Equal(t, 1, fixture.capturedResetEmails)

	err = fixture.changePasswordUseCase().ChangePassword(ctx, fixture.capturedResetToken, victimNewPassword)
	require.NoError(t, err)

	// THEN the account is rehabilitated and the attacker's credential and sessions are dead
	userAfterReset, err := fixture.UserService.GetByID(ctx, userID)
	require.NoError(t, err)
	require.NotNil(t, userAfterReset)
	assert.True(t, userAfterReset.EmailVerified)
	assert.Equal(t, 1, fixture.changedPasswordEmails)
	assert.Equal(t, 0, fixture.CountSessions(t, userID))

	_, err = fixture.SessionService.GetByID(ctx, attackerSession.ID)
	require.ErrorIs(t, err, coreerrors.ErrSessionNotFound)

	_, err = fixture.passwordSignInUseCase().SignIn(ctx, victimEmail, attackerPassword, nil, nil, nil)
	require.ErrorIs(t, err, emailconstants.ErrInvalidCredentials)

	// WHEN the victim signs in with the new password and requests a magic link again
	passwordSignIn, err := fixture.passwordSignInUseCase().SignIn(ctx, victimEmail, victimNewPassword, nil, nil, nil)
	require.NoError(t, err)
	require.NotNil(t, passwordSignIn)
	require.NotNil(t, passwordSignIn.Session)

	result, err = fixture.magicSignInUseCase().SignIn(ctx, nil, victimEmail, nil)

	// THEN password sign-in is the recovery path: magic link stays refused for the password account
	require.ErrorIs(t, err, magicconstants.ErrAccountHasPasswordCredential)
	assert.Nil(t, result)
	assert.Empty(t, fixture.capturedMagicEmails)
}

func TestMagicLinkPrehijack_NullPasswordAccount_MagicLinkFlowSucceedsAgainstRealDatabase(t *testing.T) {
	t.Parallel()

	// GIVEN a real user with an email account row whose password is nil
	ctx := context.Background()
	fixture := newPrehijackMagicLinkIntegrationFixture(t)
	email := "victim@example.com"

	user, err := fixture.UserService.Create(ctx, "Victim", email, false, nil, nil)
	require.NoError(t, err)
	require.NotNil(t, user)

	_, err = fixture.AccountService.Create(ctx, user.ID, email, models.AuthProviderEmail.String(), nil)
	require.NoError(t, err)

	// WHEN the victim requests, verifies, and exchanges a magic link
	result, err := fixture.magicSignInUseCase().SignIn(ctx, nil, email, nil)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotEmpty(t, result.Token)
	require.Len(t, fixture.capturedMagicEmails, 1)
	assert.Equal(t, result.Token, fixture.capturedMagicEmails[0].Token)
	assert.Equal(t, email, fixture.capturedMagicEmails[0].Email)

	exchangeCode, err := fixture.magicVerifyUseCase().Verify(ctx, result.Token, nil, nil)
	require.NoError(t, err)
	require.NotEmpty(t, exchangeCode)

	exchangeResult, err := fixture.magicExchangeUseCase().Exchange(ctx, exchangeCode, nil, nil)

	// THEN the full flow succeeds, verifies the email, and creates a session
	require.NoError(t, err)
	require.NotNil(t, exchangeResult)
	require.NotNil(t, exchangeResult.Session)
	assert.Equal(t, user.ID, exchangeResult.User.ID)
	assert.NotEmpty(t, exchangeResult.SessionToken)
	assert.Equal(t, 1, fixture.CountSessions(t, user.ID))

	storedUser, err := fixture.UserService.GetByID(ctx, user.ID)
	require.NoError(t, err)
	require.NotNil(t, storedUser)
	assert.True(t, storedUser.EmailVerified)

	emailAccount, err := fixture.AccountRepository.GetByUserIDAndProvider(ctx, user.ID, models.AuthProviderEmail.String())
	require.NoError(t, err)
	require.NotNil(t, emailAccount)
	assert.Nil(t, emailAccount.Password)
}

func TestSignInHandler_Prehijack_GenericSuccessAgainstRealDatabase(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name                       string
		email                      string
		createPasswordAccount      bool
		wantCapturedEmails         int
		wantMagicLinkVerifications int
	}{
		{
			name:                       "password account returns generic success without email or token",
			email:                      "victim@example.com",
			createPasswordAccount:      true,
			wantCapturedEmails:         0,
			wantMagicLinkVerifications: 0,
		},
		{
			name:                       "brand-new email returns identical generic success and sends a magic link",
			email:                      "new@example.com",
			createPasswordAccount:      false,
			wantCapturedEmails:         1,
			wantMagicLinkVerifications: 1,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN the requested email state in a real database
			ctx := context.Background()
			fixture := newPrehijackMagicLinkIntegrationFixture(t)

			if tc.createPasswordAccount {
				signUpResult, err := fixture.signUpUseCase().SignUp(ctx, "Attacker", tc.email, "attacker-password-1", nil, nil, nil, nil, nil)
				require.NoError(t, err)
				require.NotNil(t, signUpResult.User)
			}

			handler := &magichandlers.SignInHandler{UseCase: fixture.magicSignInUseCase()}
			body := internaltests.MarshalToJSON(t, magictypes.MagicLinkSignInRequest{Email: tc.email})
			req, w, reqCtx := internaltests.NewHandlerRequestWithActor(t, http.MethodPost, "/magic-link/sign-in", body, nil)

			// WHEN the magic-link sign-in handler runs against the real use case
			handler.Handler()(w, req)

			// THEN both cases return the identical generic success response
			assert.Equal(t, http.StatusOK, reqCtx.ResponseStatus)

			var response magictypes.MagicLinkSignInResponse
			require.NoError(t, json.Unmarshal(reqCtx.ResponseBody, &response))
			assert.Equal(t, "if an account exists for this email, a magic link has been sent.", response.Message)

			assert.Len(t, fixture.capturedMagicEmails, tc.wantCapturedEmails)

			user, err := fixture.UserService.GetByEmail(ctx, tc.email)
			require.NoError(t, err)
			require.NotNil(t, user)
			assert.Equal(t, tc.wantMagicLinkVerifications, fixture.CountVerifications(t, user.ID, models.TypeMagicLinkSignInRequest))
		})
	}
}
