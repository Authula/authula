package usecases

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	emailtmpl "github.com/Authula/authula/core/email/template"
	"github.com/Authula/authula/models"
	magicconstants "github.com/Authula/authula/plugins/magic-link/constants"
)

func TestSignInUseCase_SignIn(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name              string
		inputName         *string
		email             string
		existingUser      *models.User
		emailAccount      *models.Account
		wantCreatedName   string
		wantCallbackEmail string
	}{
		{
			name:              "existing user without a password credential returns a token",
			email:             "test@example.com",
			existingUser:      &models.User{ID: "user-1", Email: "test@example.com"},
			wantCallbackEmail: "test@example.com",
		},
		{
			name:              "existing user with a null-password email account returns a token",
			email:             "test@example.com",
			existingUser:      &models.User{ID: "user-1", Email: "test@example.com", EmailVerified: true},
			emailAccount:      &models.Account{ID: "account-1", UserID: "user-1", ProviderID: models.AuthProviderEmail.String(), Password: nil},
			wantCallbackEmail: "test@example.com",
		},
		{
			name:            "new user signs up and gets a token",
			inputName:       new("John Doe"),
			email:           "newuser@example.com",
			wantCreatedName: "John Doe",
		},
		{
			name:            "new user without a name uses an empty name and lowercases the email",
			email:           "TEST@EXAMPLE.COM",
			wantCreatedName: "",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newSignInFixture(t)
			fixture.expectCallback(nil)

			isNewUser := tc.existingUser == nil
			normalizedEmail := "test@example.com"
			if tc.email == "newuser@example.com" {
				normalizedEmail = tc.email
			}

			if isNewUser {
				createdUser := &models.User{ID: "user-1", Email: normalizedEmail}
				if tc.inputName != nil {
					createdUser.Name = *tc.inputName
				}
				fixture.expectGetByEmail(normalizedEmail, nil, nil)
				fixture.expectCreateUser(tc.wantCreatedName, normalizedEmail, createdUser, nil)
				fixture.expectCreateAccount("user-1", normalizedEmail, &models.Account{ID: "account-1", UserID: "user-1"}, nil)
				fixture.expectToken("token-123", nil)
				fixture.expectHash("token-123", "hashed-token-123")
				fixture.expectVerificationCreate("user-1", "hashed-token-123", normalizedEmail, &models.Verification{ID: "verif-1"}, nil)
			} else {
				fixture.expectGetByEmail(normalizedEmail, tc.existingUser, nil)
				fixture.expectPasswordLookup(tc.existingUser.ID, tc.emailAccount, nil)
				fixture.expectToken("token-123", nil)
				fixture.expectHash("token-123", "hashed-token-123")
				fixture.expectVerificationCreate(tc.existingUser.ID, "hashed-token-123", normalizedEmail, &models.Verification{ID: "verif-1"}, nil)
			}

			ctx := models.SetRequestContext(context.Background(), &models.RequestContext{Values: map[string]any{}})

			// WHEN
			result, err := fixture.useCase.SignIn(ctx, tc.inputName, tc.email, nil)

			// THEN
			require.NoError(t, err)
			require.NotNil(t, result)
			assert.Equal(t, "token-123", result.Token)
			if isNewUser {
				assert.Equal(t, tc.wantCreatedName, fixture.createdName)
			}
			if tc.wantCallbackEmail != "" {
				assert.Equal(t, 1, fixture.callbackCalls)
				assert.Equal(t, tc.wantCallbackEmail, fixture.callbackEmail)
				assert.True(t, fixture.callbackHasCtx)
			}
		})
	}
}

func TestSignInUseCase_SignIn_RefusesExistingUserWithPasswordCredential(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name         string
		existingUser *models.User
	}{
		{
			name:         "unverified legacy password account",
			existingUser: &models.User{ID: "user-1", Email: "test@example.com", EmailVerified: false},
		},
		{
			name:         "verified password account",
			existingUser: &models.User{ID: "user-1", Email: "test@example.com", EmailVerified: true},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newSignInFixture(t)
			fixture.expectCallback(nil)
			fixture.expectGetByEmail("test@example.com", tc.existingUser, nil)
			fixture.expectPasswordLookup(tc.existingUser.ID, &models.Account{
				ID:         "account-1",
				UserID:     tc.existingUser.ID,
				ProviderID: models.AuthProviderEmail.String(),
				Password:   passwordHash(),
			}, nil)

			// WHEN
			result, err := fixture.useCase.SignIn(context.Background(), nil, "test@example.com", nil)

			// THEN
			require.ErrorIs(t, err, magicconstants.ErrAccountHasPasswordCredential)
			assert.Nil(t, result)
			assert.Zero(t, fixture.callbackCalls, "no email callback must fire on refusal")
			fixture.tokenSvc.AssertNotCalled(t, "Generate")
			fixture.tokenSvc.AssertNotCalled(t, "Hash", mock.Anything)
			fixture.verificationSvc.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			fixture.mailerSvc.AssertNotCalled(t, "SendEmail", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
		})
	}
}

func TestSignInUseCase_SignIn_Failures(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name                    string
		email                   string
		disableSignUp           bool
		existingUser            *models.User
		getByEmailErr           error
		passwordLookupErr       error
		createUserErr           error
		createAccountErr        error
		tokenGenErr             error
		verificationCreateErr   error
		configurePasswordLookup bool
		configureCreateUser     bool
		configureCreateAccount  bool
		configureToken          bool
		configureVerification   bool
		wantErr                 error
	}{
		{
			name:          "get by email error returns the error",
			email:         "test@example.com",
			getByEmailErr: errMockDatabase,
			wantErr:       errMockDatabase,
		},
		{
			name:          "new user sign-up disabled returns an error",
			email:         "newuser@example.com",
			disableSignUp: true,
			wantErr:       errMockDatabase,
		},
		{
			name:                    "password lookup error returns the error",
			email:                   "test@example.com",
			existingUser:            &models.User{ID: "user-1", Email: "test@example.com"},
			passwordLookupErr:       errMockDatabase,
			configurePasswordLookup: true,
			wantErr:                 errMockDatabase,
		},
		{
			name:                "user creation error returns the error",
			email:               "newuser@example.com",
			createUserErr:       errMockUserCreate,
			configureCreateUser: true,
			wantErr:             errMockUserCreate,
		},
		{
			name:                   "account creation error returns the error",
			email:                  "newuser@example.com",
			createAccountErr:       errMockAccountCreate,
			configureCreateUser:    true,
			configureCreateAccount: true,
			wantErr:                errMockAccountCreate,
		},
		{
			name:           "token generation error returns the error",
			email:          "test@example.com",
			existingUser:   &models.User{ID: "user-1", Email: "test@example.com"},
			tokenGenErr:    errMockTokenGenerate,
			configureToken: true,
			wantErr:        errMockTokenGenerate,
		},
		{
			name:                  "verification creation error returns the error",
			email:                 "test@example.com",
			existingUser:          &models.User{ID: "user-1", Email: "test@example.com"},
			verificationCreateErr: errMockVerification,
			configureToken:        true,
			configureVerification: true,
			wantErr:               errMockVerification,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newSignInFixture(t)
			fixture.useCase.PluginConfig.DisableSignUp = tc.disableSignUp

			normalizedEmail := tc.email
			fixture.expectGetByEmail(normalizedEmail, tc.existingUser, tc.getByEmailErr)

			if tc.existingUser != nil && tc.getByEmailErr == nil {
				if tc.configurePasswordLookup {
					fixture.expectPasswordLookup(tc.existingUser.ID, nil, tc.passwordLookupErr)
				} else {
					fixture.expectPasswordLookup(tc.existingUser.ID, nil, nil)
				}
			}
			if tc.configureCreateUser {
				var createdUser *models.User
				if tc.createUserErr == nil {
					createdUser = &models.User{ID: "user-1", Email: normalizedEmail}
				}
				fixture.expectCreateUser("", normalizedEmail, createdUser, tc.createUserErr)
			}
			if tc.configureCreateAccount {
				fixture.expectCreateAccount("user-1", normalizedEmail, nil, tc.createAccountErr)
			}
			if tc.configureToken {
				if tc.tokenGenErr != nil {
					fixture.expectToken("", tc.tokenGenErr)
				} else {
					fixture.expectToken("token-123", nil)
					fixture.expectHash("token-123", "hashed-token-123")
				}
			}
			if tc.configureVerification {
				fixture.expectVerificationCreate("user-1", "hashed-token-123", normalizedEmail, nil, tc.verificationCreateErr)
			}

			// WHEN
			result, err := fixture.useCase.SignIn(context.Background(), nil, tc.email, nil)

			// THEN
			if tc.disableSignUp {
				require.Error(t, err)
				assert.Contains(t, err.Error(), "magic link sign up is disabled")
				assert.Nil(t, result)
				return
			}
			require.ErrorIs(t, err, tc.wantErr)
			assert.Nil(t, result)
		})
	}
}

func TestSignInUseCase_SignIn_CallbackErrorStillReturnsToken(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newSignInFixture(t)
	logger := newErrorSignalingLogger()
	fixture.useCase.Logger = logger
	fixture.expectCallback(errMockCallback)

	existingUser := &models.User{ID: "user-1", Email: "test@example.com"}
	fixture.expectGetByEmail("test@example.com", existingUser, nil)
	fixture.expectSuccessfulExistingUserSignIn("test@example.com", existingUser)

	// WHEN
	result, err := fixture.useCase.SignIn(context.Background(), nil, "test@example.com", nil)

	// THEN
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, "token-123", result.Token)
	assert.Equal(t, 1, fixture.callbackCalls)
}

func TestSignInUseCase_SignIn_CallbackSkipsBuiltInMailer(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newSignInFixture(t)
	fixture.useCase.MailerService = fixture.mailerSvc
	fixture.expectCallback(nil)

	existingUser := &models.User{ID: "user-1", Email: "test@example.com"}
	fixture.expectGetByEmail("test@example.com", existingUser, nil)
	fixture.expectSuccessfulExistingUserSignIn("test@example.com", existingUser)

	ctx := models.SetRequestContext(context.Background(), &models.RequestContext{Values: map[string]any{}})

	// WHEN
	result, err := fixture.useCase.SignIn(ctx, nil, "test@example.com", nil)

	// THEN
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, "token-123", result.Token)
	assert.Equal(t, 1, fixture.callbackCalls)
	assert.True(t, fixture.callbackHasCtx)
	fixture.mailerSvc.AssertNotCalled(t, "SendEmail", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

type sentMagicLinkEmail struct {
	to      string
	subject string
	text    string
	html    string
}

func TestSignInUseCase_BuiltInMailer(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name             string
		registerTemplate bool
		wantMailer       bool
		wantLog          string
	}{
		{
			name:             "sends the magic link email in the background",
			registerTemplate: true,
			wantMailer:       true,
		},
		{
			name:             "logs a background render failure",
			registerTemplate: false,
			wantLog:          "failed to send magic link verification email via built-in email service",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newSignInFixture(t)
			logger := newErrorSignalingLogger()
			fixture.useCase.Logger = logger
			fixture.useCase.MailerService = fixture.mailerSvc
			if tc.registerTemplate {
				fixture.useCase.EmailTemplateManager = newSignInTemplateManager(t)
			} else {
				fixture.useCase.EmailTemplateManager = emailtmpl.NewManager()
			}

			existingUser := &models.User{ID: "user-1", Email: "test@example.com"}
			fixture.expectGetByEmail("test@example.com", existingUser, nil)
			fixture.expectSuccessfulExistingUserSignIn("test@example.com", existingUser)

			sent := &sentMagicLinkEmail{}
			mailerDone := make(chan struct{})
			if tc.wantMailer {
				fixture.mailerSvc.On("SendEmail", mock.Anything, "test@example.com", mock.Anything, mock.Anything, mock.Anything).
					Run(func(args mock.Arguments) {
						sent.to = args.String(1)
						sent.subject = args.String(2)
						sent.text = args.String(3)
						sent.html = args.String(4)
						close(mailerDone)
					}).
					Return(nil).
					Once()
			}

			// WHEN
			result, err := fixture.useCase.SignIn(context.Background(), nil, "test@example.com", nil)

			// THEN
			require.NoError(t, err)
			require.NotNil(t, result)
			assert.Equal(t, "token-123", result.Token)

			select {
			case <-mailerDone:
			case <-logger.done:
			case <-time.After(5 * time.Second):
				t.Fatal("timed out waiting for the background email work")
			}

			if tc.wantLog != "" {
				require.Eventually(t, func() bool {
					return slices.Contains(logger.messagesSnapshot(), tc.wantLog)
				}, 5*time.Second, 10*time.Millisecond, "expected log %q, got %v", tc.wantLog, logger.messagesSnapshot())
				return
			}

			assert.Empty(t, logger.messagesSnapshot())
			assert.Equal(t, "test@example.com", sent.to)
			assert.Contains(t, sent.subject, "TestApp")
			assert.Contains(t, sent.text, "token-123")
			assert.Contains(t, sent.html, "token-123")
		})
	}
}

func TestSignInUseCase_SendMagicLinkVerificationEmail(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name             string
		registerTemplate bool
		mailerErr        error
		wantMailer       bool
		wantErr          error
		wantErrContains  string
	}{
		{
			name:             "renders and sends the email",
			registerTemplate: true,
			wantMailer:       true,
		},
		{
			name:            "render failure is returned",
			wantErrContains: "not found",
		},
		{
			name:             "mailer failure is returned",
			registerTemplate: true,
			mailerErr:        errMockSMTP,
			wantMailer:       true,
			wantErr:          errMockSMTP,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newSignInFixture(t)
			if tc.registerTemplate {
				fixture.useCase.EmailTemplateManager = newSignInTemplateManager(t)
			} else {
				fixture.useCase.EmailTemplateManager = emailtmpl.NewManager()
			}
			fixture.useCase.MailerService = fixture.mailerSvc

			sent := &sentMagicLinkEmail{}
			if tc.wantMailer {
				fixture.mailerSvc.On("SendEmail", mock.Anything, "test@example.com", mock.Anything, mock.Anything, mock.Anything).
					Run(func(args mock.Arguments) {
						sent.to = args.String(1)
						sent.subject = args.String(2)
						sent.text = args.String(3)
						sent.html = args.String(4)
					}).
					Return(tc.mailerErr).
					Once()
			}

			// WHEN
			err := fixture.useCase.sendMagicLinkVerificationEmail(context.Background(), "test@example.com", "http://localhost/auth/magic-link/verify?token=abc")

			// THEN
			if tc.wantErrContains != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErrContains)
				return
			}
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "test@example.com", sent.to)
			assert.Contains(t, sent.subject, "TestApp")
			assert.Contains(t, sent.text, "http://localhost/auth/magic-link/verify?token=abc")
			assert.Contains(t, sent.html, "http://localhost/auth/magic-link/verify?token=abc")
		})
	}
}
