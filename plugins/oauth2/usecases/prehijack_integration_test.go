package usecases_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	coreerrors "github.com/Authula/authula/core/errors"
	internaltests "github.com/Authula/authula/internal/tests"
	"github.com/Authula/authula/models"
	emailconstants "github.com/Authula/authula/plugins/email-password/constants"
	emailtypes "github.com/Authula/authula/plugins/email-password/types"
	emailusecases "github.com/Authula/authula/plugins/email-password/usecases"
	oauthconstants "github.com/Authula/authula/plugins/oauth2/constants"
	"github.com/Authula/authula/plugins/oauth2/repositories"
	oauth2tests "github.com/Authula/authula/plugins/oauth2/tests"
	"github.com/Authula/authula/plugins/oauth2/types"
	"github.com/Authula/authula/plugins/oauth2/usecases"
	"github.com/Authula/authula/util"
)

type prehijackCallbackExecutor interface {
	Callback(ctx context.Context, req *types.CallbackRequest, ipAddress *string, userAgent *string) (*types.CallbackResult, error)
}

type prehijackOAuthIntegrationFixture struct {
	*internaltests.PrehijackIntegrationFixture

	flowStateRepo         repositories.FlowStateRepository
	emailPluginConfig     emailtypes.EmailPasswordPluginConfig
	capturedResetToken    string
	capturedResetEmails   int
	changedPasswordEmails int
}

func newPrehijackOAuthIntegrationFixture(t *testing.T) *prehijackOAuthIntegrationFixture {
	t.Helper()

	shared := internaltests.NewPrehijackIntegrationFixture(t)
	shared.CreateTables(t, (*types.OAuthFlowState)(nil))

	fixture := &prehijackOAuthIntegrationFixture{
		PrehijackIntegrationFixture: shared,
		flowStateRepo:               repositories.NewBunFlowStateRepository(shared.DB),
		emailPluginConfig: emailtypes.EmailPasswordPluginConfig{
			MinPasswordLength:        8,
			MaxPasswordLength:        128,
			RequireEmailVerification: true,
			AutoSignIn:               true,
			PasswordResetExpiresIn:   time.Hour,
		},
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

func (f *prehijackOAuthIntegrationFixture) signUpUseCase() emailusecases.SignUpUseCase {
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

func (f *prehijackOAuthIntegrationFixture) signInUseCase() emailusecases.SignInUseCase {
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

func (f *prehijackOAuthIntegrationFixture) requestPasswordResetUseCase() emailusecases.RequestPasswordResetUseCase {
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

func (f *prehijackOAuthIntegrationFixture) changePasswordUseCase() emailusecases.ChangePasswordUseCase {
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

func (f *prehijackOAuthIntegrationFixture) newCallbackUseCase(provider *oauth2tests.MockProvider) prehijackCallbackExecutor {
	return usecases.NewCallbackUseCase(
		f.Config,
		oauth2tests.NewRegistry(provider),
		&internaltests.MockLogger{},
		f.flowStateRepo,
		f.UserService,
		f.AccountService,
		f.SessionService,
		f.TokenService,
	)
}

func (f *prehijackOAuthIntegrationFixture) newGoogleProvider(email string) *oauth2tests.MockProvider {
	return &oauth2tests.MockProvider{
		ProviderName: "google",
		Token: &oauth2.Token{
			AccessToken:  "plain-access-token",
			RefreshToken: "plain-refresh-token",
			Expiry:       time.Now().Add(time.Hour),
		},
		UserInfo: &types.UserInfo{
			ProviderAccountID: "google-victim",
			Email:             email,
			EmailVerified:     true,
			Name:              "Victim",
		},
	}
}

func (f *prehijackOAuthIntegrationFixture) seedFlowState(t *testing.T, state string, binding string, purpose string, userID *string) {
	t.Helper()

	_, err := f.flowStateRepo.Create(context.Background(), &types.OAuthFlowState{
		ID:        util.GenerateUUID(),
		StateHash: util.HashWithSalt(state, binding),
		Provider:  "google",
		Purpose:   purpose,
		UserID:    userID,
		ExpiresAt: time.Now().UTC().Add(5 * time.Minute),
	})
	require.NoError(t, err)
}

func TestCallbackUseCase_Prehijack_AttackerPasswordAccountRefusedThenResetRecoversAndLinkWorks(t *testing.T) {
	t.Parallel()

	// GIVEN an attacker registers a password account for the victim's email
	ctx := context.Background()
	fixture := newPrehijackOAuthIntegrationFixture(t)
	victimEmail := "victim@example.com"
	attackerPassword := "attacker-password-1"
	victimNewPassword := "victim-new-password-1"

	signUpResult, err := fixture.signUpUseCase().SignUp(ctx, "Attacker", victimEmail, attackerPassword, nil, nil, nil, nil, nil)
	require.NoError(t, err)
	require.NotNil(t, signUpResult.User)
	assert.False(t, signUpResult.User.EmailVerified)
	assert.Empty(t, signUpResult.SessionToken)
	assert.Nil(t, signUpResult.Session)

	userID := signUpResult.User.ID

	attackerSession, err := fixture.SessionService.Create(ctx, userID, fixture.TokenService.Hash("attacker-session-token"), nil, nil, time.Hour)
	require.NoError(t, err)

	// WHEN the victim signs in via OAuth with the same verified email
	fixture.seedFlowState(t, "state-refused", "binding-refused", types.OAuthFlowPurposeLogin, nil)
	result, err := fixture.newCallbackUseCase(fixture.newGoogleProvider(victimEmail)).Callback(
		ctx,
		&types.CallbackRequest{ProviderID: "google", Code: "code-1", State: "state-refused", Binding: "binding-refused"},
		nil,
		nil,
	)

	// THEN the auto-merge is refused and nothing is linked, created, or verified
	require.ErrorIs(t, err, oauthconstants.ErrAccountExistsWithDifferentCredential)
	assert.Nil(t, result)

	linked, err := fixture.AccountRepository.GetByProviderAndAccountID(ctx, "google", "google-victim")
	require.NoError(t, err)
	assert.Nil(t, linked)
	assert.Equal(t, 1, fixture.CountSessions(t, userID))

	userAfterRefusal, err := fixture.UserService.GetByID(ctx, userID)
	require.NoError(t, err)
	require.NotNil(t, userAfterRefusal)
	assert.False(t, userAfterRefusal.EmailVerified)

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

	_, err = fixture.signInUseCase().SignIn(ctx, victimEmail, attackerPassword, nil, nil, nil)
	require.ErrorIs(t, err, emailconstants.ErrInvalidCredentials)

	// WHEN the victim signs in with the new password
	victimSignIn, err := fixture.signInUseCase().SignIn(ctx, victimEmail, victimNewPassword, nil, nil, nil)

	// THEN password sign-in works
	require.NoError(t, err)
	require.NotNil(t, victimSignIn)
	require.NotNil(t, victimSignIn.Session)
	assert.NotEmpty(t, victimSignIn.SessionToken)

	// WHEN the victim explicitly links OAuth while signed in
	fixture.seedFlowState(t, "state-link", "binding-link", types.OAuthFlowPurposeLink, &userID)
	linkResult, err := fixture.newCallbackUseCase(fixture.newGoogleProvider(victimEmail)).Callback(
		ctx,
		&types.CallbackRequest{
			ProviderID: "google",
			Code:       "code-link",
			State:      "state-link",
			Binding:    "binding-link",
			ActorID:    userID,
			SessionID:  victimSignIn.Session.ID,
		},
		nil,
		nil,
	)

	// THEN the explicit link succeeds against the same user and password sign-in is preserved
	require.NoError(t, err)
	require.NotNil(t, linkResult)
	require.NotNil(t, linkResult.Session)
	assert.True(t, linkResult.ReusedSession)
	assert.Equal(t, victimSignIn.Session.ID, linkResult.Session.ID)

	linked, err = fixture.AccountRepository.GetByProviderAndAccountID(ctx, "google", "google-victim")
	require.NoError(t, err)
	require.NotNil(t, linked)
	assert.Equal(t, userID, linked.UserID)

	accounts, err := fixture.AccountRepository.GetAllByUserID(ctx, userID)
	require.NoError(t, err)
	assert.Len(t, accounts, 2)
}

func TestCallbackUseCase_Prehijack_PasswordCredentialRuleAgainstRealDatabase(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name               string
		emailVerified      bool
		createEmailAccount bool
		password           *string
		wantErr            error
	}{
		{
			name:               "refuses legacy verified user with a password credential",
			emailVerified:      true,
			createEmailAccount: true,
			password:           new("hashed-attacker-password"),
			wantErr:            oauthconstants.ErrAccountExistsWithDifferentCredential,
		},
		{
			name:               "refuses unverified user with a password credential",
			emailVerified:      false,
			createEmailAccount: true,
			password:           new("hashed-attacker-password"),
			wantErr:            oauthconstants.ErrAccountExistsWithDifferentCredential,
		},
		{
			name:               "allows email-match merge when the email account password is nil",
			emailVerified:      false,
			createEmailAccount: true,
			password:           nil,
		},
		{
			name:               "allows email-match merge when no email account exists",
			emailVerified:      false,
			createEmailAccount: false,
			password:           nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN a real user row and, where stated, a real email account row
			ctx := context.Background()
			fixture := newPrehijackOAuthIntegrationFixture(t)
			email := "victim@example.com"

			user, err := fixture.UserService.Create(ctx, "Victim", email, tc.emailVerified, nil, nil)
			require.NoError(t, err)
			require.NotNil(t, user)

			if tc.createEmailAccount {
				_, err = fixture.AccountService.Create(ctx, user.ID, email, models.AuthProviderEmail.String(), tc.password)
				require.NoError(t, err)
			}

			fixture.seedFlowState(t, "state-1", "binding-1", types.OAuthFlowPurposeLogin, nil)

			// WHEN the victim signs in via OAuth with a verified email
			result, err := fixture.newCallbackUseCase(fixture.newGoogleProvider(email)).Callback(
				ctx,
				&types.CallbackRequest{ProviderID: "google", Code: "code-1", State: "state-1", Binding: "binding-1"},
				nil,
				nil,
			)

			// THEN refusal or merge matches the stored password credential
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, result)
				assert.Equal(t, 0, fixture.CountSessions(t, user.ID))

				linked, err := fixture.AccountRepository.GetByProviderAndAccountID(ctx, "google", "google-victim")
				require.NoError(t, err)
				assert.Nil(t, linked)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, result)
			require.NotNil(t, result.User)
			require.NotNil(t, result.Session)
			assert.Equal(t, user.ID, result.User.ID)

			linked, err := fixture.AccountRepository.GetByProviderAndAccountID(ctx, "google", "google-victim")
			require.NoError(t, err)
			require.NotNil(t, linked)
			assert.Equal(t, user.ID, linked.UserID)

			if tc.createEmailAccount {
				emailAccount, err := fixture.AccountRepository.GetByUserIDAndProvider(ctx, user.ID, models.AuthProviderEmail.String())
				require.NoError(t, err)
				require.NotNil(t, emailAccount)
				assert.Nil(t, emailAccount.Password)
			}
		})
	}
}
