package usecases

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/Authula/authula/models"
	"github.com/Authula/authula/plugins/email-password/constants"
	"github.com/Authula/authula/plugins/email-password/types"
)

const (
	signUpTestName     = "Test User"
	signUpTestEmail    = "test@example.com"
	signUpTestPassword = "Password1!"
	signUpTestUserID   = "user-1"
	signUpTestToken    = "session-token"
)

func newSignUpTestMetadata() map[string]any {
	return map[string]any{"role": "member"}
}

func newSignUpTestUser() *models.User {
	return &models.User{
		ID:            signUpTestUserID,
		Name:          signUpTestName,
		Email:         signUpTestEmail,
		EmailVerified: false,
	}
}

// signUpUseCaseFixture wraps the shared fixture (owned by another phase)
// with a fresh instance per subtest plus cleanup-verified mock expectations.
type signUpUseCaseFixture struct {
	*emailPasswordTestFixture

	beforeSignUpUser  *models.User
	afterSignUpResult *types.SignUpResult
}

func newSignUpUseCaseFixture(t *testing.T) *signUpUseCaseFixture {
	t.Helper()

	fixture := &signUpUseCaseFixture{emailPasswordTestFixture: newEmailPasswordTestFixture()}

	t.Cleanup(func() {
		fixture.userSvc.AssertExpectations(t)
		fixture.accountSvc.AssertExpectations(t)
		fixture.passwordSvc.AssertExpectations(t)
		fixture.sessionSvc.AssertExpectations(t)
		fixture.tokenSvc.AssertExpectations(t)
		fixture.eventBus.AssertExpectations(t)
	})

	return fixture
}

func (f *signUpUseCaseFixture) expectGetByEmailNotFound() {
	f.userSvc.On("GetByEmail", mock.Anything, signUpTestEmail).Return((*models.User)(nil), nil).Once()
}

func (f *signUpUseCaseFixture) expectGetByEmailExistingUser() {
	f.userSvc.On("GetByEmail", mock.Anything, signUpTestEmail).
		Return(&models.User{ID: signUpTestUserID, Email: signUpTestEmail}, nil).Once()
}

func (f *signUpUseCaseFixture) expectGetByEmailFailure(err error) {
	f.userSvc.On("GetByEmail", mock.Anything, signUpTestEmail).Return((*models.User)(nil), err).Once()
}

func (f *signUpUseCaseFixture) expectCreateUserSuccess() {
	f.userSvc.On("Create", mock.Anything, signUpTestName, signUpTestEmail, false, (*string)(nil), newSignUpTestMetadata()).
		Return(newSignUpTestUser(), nil).Once()
}

func (f *signUpUseCaseFixture) expectCreateUserSuccessWithoutMetadata() {
	f.userSvc.On("Create", mock.Anything, signUpTestName, signUpTestEmail, false, (*string)(nil), map[string]any{}).
		Return(newSignUpTestUser(), nil).Once()
}

func (f *signUpUseCaseFixture) expectCreateUserFailure(err error) {
	f.userSvc.On("Create", mock.Anything, signUpTestName, signUpTestEmail, false, (*string)(nil), newSignUpTestMetadata()).
		Return((*models.User)(nil), err).Once()
}

func (f *signUpUseCaseFixture) expectHashPasswordSuccess() {
	f.passwordSvc.On("Hash", signUpTestPassword).Return("hashed-password", nil).Once()
}

func (f *signUpUseCaseFixture) expectHashPasswordFailure(err error) {
	f.passwordSvc.On("Hash", signUpTestPassword).Return("", err).Once()
}

func (f *signUpUseCaseFixture) expectCreateAccountSuccess() {
	f.accountSvc.On("Create", mock.Anything, signUpTestUserID, signUpTestEmail, models.AuthProviderEmail.String(), new("hashed-password")).
		Return(&models.Account{ID: "account-1", UserID: signUpTestUserID}, nil).Once()
}

func (f *signUpUseCaseFixture) expectCreateAccountFailure(err error) {
	f.accountSvc.On("Create", mock.Anything, signUpTestUserID, signUpTestEmail, models.AuthProviderEmail.String(), new("hashed-password")).
		Return((*models.Account)(nil), err).Once()
}

func (f *signUpUseCaseFixture) expectCreateSessionSuccess() {
	f.tokenSvc.On("Generate").Return(signUpTestToken, nil).Once()
	f.tokenSvc.On("Hash", signUpTestToken).Return("hashed-session-token").Once()
	f.sessionSvc.On("Create", mock.Anything, signUpTestUserID, "hashed-session-token", (*string)(nil), (*string)(nil), time.Hour).
		Return(&models.Session{ID: "session-1", UserID: signUpTestUserID}, nil).Once()
}

func (f *signUpUseCaseFixture) expectGenerateTokenFailure(err error) {
	f.tokenSvc.On("Generate").Return("", err).Once()
}

func (f *signUpUseCaseFixture) expectCreateSessionFailure(err error) {
	f.tokenSvc.On("Generate").Return(signUpTestToken, nil).Once()
	f.tokenSvc.On("Hash", signUpTestToken).Return("hashed-session-token").Once()
	f.sessionSvc.On("Create", mock.Anything, signUpTestUserID, "hashed-session-token", (*string)(nil), (*string)(nil), time.Hour).
		Return((*models.Session)(nil), err).Once()
}

func (f *signUpUseCaseFixture) expectSignedUpEventPublished() {
	f.eventBus.On("Publish", mock.MatchedBy(func(event models.Event) bool {
		return event.Type == constants.EventUserSignedUp
	})).Return(nil).Maybe()
}

func TestSignUpUseCase_SignUp(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name                     string
		password                 string
		disableSignUp            bool
		minPasswordLength        int
		requireEmailVerification bool
		autoSignIn               bool
		emailAlreadyExists       bool
		wantErr                  error
		wantSession              bool
		wantSessionToken         string
	}{
		{
			name:                     "creates unverified user with session when verification is not required and auto sign in is enabled",
			password:                 signUpTestPassword,
			requireEmailVerification: false,
			autoSignIn:               true,
			wantSession:              true,
			wantSessionToken:         signUpTestToken,
		},
		{
			name:                     "creates unverified user without session when verification is required and auto sign in is enabled",
			password:                 signUpTestPassword,
			requireEmailVerification: true,
			autoSignIn:               true,
		},
		{
			name:                     "creates unverified user without session when auto sign in is disabled",
			password:                 signUpTestPassword,
			requireEmailVerification: false,
			autoSignIn:               false,
		},
		{
			name:                     "creates unverified user without session when verification is required and auto sign in is disabled",
			password:                 signUpTestPassword,
			requireEmailVerification: true,
			autoSignIn:               false,
		},
		{
			name:          "rejects sign up when disabled",
			password:      signUpTestPassword,
			disableSignUp: true,
			autoSignIn:    true,
			wantErr:       constants.ErrSignUpDisabled,
		},
		{
			name:              "rejects password shorter than the minimum length",
			password:          "short",
			minPasswordLength: 12,
			autoSignIn:        true,
			wantErr:           constants.ErrInvalidPasswordLength,
		},
		{
			name:               "rejects email that is already registered",
			password:           signUpTestPassword,
			emailAlreadyExists: true,
			autoSignIn:         true,
			wantErr:            constants.ErrEmailAlreadyExists,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newSignUpUseCaseFixture(t)
			fixture.pluginConfig.DisableSignUp = tc.disableSignUp
			if tc.minPasswordLength != 0 {
				fixture.pluginConfig.MinPasswordLength = tc.minPasswordLength
			}
			fixture.pluginConfig.RequireEmailVerification = tc.requireEmailVerification
			fixture.pluginConfig.AutoSignIn = tc.autoSignIn

			switch {
			case tc.disableSignUp, tc.minPasswordLength != 0:
				// validation fails before any dependency is called
			case tc.emailAlreadyExists:
				fixture.expectGetByEmailExistingUser()
			default:
				fixture.expectGetByEmailNotFound()
				fixture.expectCreateUserSuccess()
				fixture.expectHashPasswordSuccess()
				fixture.expectCreateAccountSuccess()
				if tc.wantSession {
					fixture.expectCreateSessionSuccess()
				}
				fixture.expectSignedUpEventPublished()
			}

			// WHEN
			result, err := fixture.signUpUseCase().SignUp(
				context.Background(),
				signUpTestName,
				signUpTestEmail,
				tc.password,
				nil,
				newSignUpTestMetadata(),
				nil,
				nil,
				nil,
			)

			// THEN
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, result)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, result)
			require.NotNil(t, result.User)
			assert.Equal(t, signUpTestUserID, result.User.ID)
			assert.Equal(t, signUpTestEmail, result.User.Email)
			assert.False(t, result.User.EmailVerified)
			assert.Equal(t, tc.wantSessionToken, result.SessionToken)
			if tc.wantSession {
				require.NotNil(t, result.Session)
				assert.Equal(t, "session-1", result.Session.ID)
				assert.Equal(t, signUpTestUserID, result.Session.UserID)
			} else {
				assert.Nil(t, result.Session)
			}
		})
	}
}

func TestSignUpUseCase_SignUp_DependencyFailures(t *testing.T) {
	t.Parallel()

	errEmailLookup := errors.New("email lookup failed")
	errUserCreate := errors.New("user creation failed")
	errPasswordHash := errors.New("password hashing failed")
	errAccountCreate := errors.New("account creation failed")
	errTokenGenerate := errors.New("token generation failed")
	errSessionCreate := errors.New("session creation failed")

	// failAt names the stage whose dependency fails; every earlier stage succeeds.
	testCases := []struct {
		name    string
		failAt  string
		wantErr error
	}{
		{name: "returns error when email lookup fails", failAt: "emailLookup", wantErr: errEmailLookup},
		{name: "returns error when user creation fails", failAt: "userCreate", wantErr: errUserCreate},
		{name: "returns error when password hashing fails", failAt: "passwordHash", wantErr: errPasswordHash},
		{name: "returns error when account creation fails", failAt: "accountCreate", wantErr: errAccountCreate},
		{name: "returns error when token generation fails with auto sign in", failAt: "tokenGenerate", wantErr: errTokenGenerate},
		{name: "returns error when session creation fails with auto sign in", failAt: "sessionCreate", wantErr: errSessionCreate},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newSignUpUseCaseFixture(t)
			fixture.pluginConfig.RequireEmailVerification = false
			fixture.pluginConfig.AutoSignIn = true

			switch tc.failAt {
			case "emailLookup":
				fixture.expectGetByEmailFailure(tc.wantErr)
			case "userCreate":
				fixture.expectGetByEmailNotFound()
				fixture.expectCreateUserFailure(tc.wantErr)
			case "passwordHash":
				fixture.expectGetByEmailNotFound()
				fixture.expectCreateUserSuccess()
				fixture.expectHashPasswordFailure(tc.wantErr)
			case "accountCreate":
				fixture.expectGetByEmailNotFound()
				fixture.expectCreateUserSuccess()
				fixture.expectHashPasswordSuccess()
				fixture.expectCreateAccountFailure(tc.wantErr)
			case "tokenGenerate":
				fixture.expectGetByEmailNotFound()
				fixture.expectCreateUserSuccess()
				fixture.expectHashPasswordSuccess()
				fixture.expectCreateAccountSuccess()
				fixture.expectGenerateTokenFailure(tc.wantErr)
			case "sessionCreate":
				fixture.expectGetByEmailNotFound()
				fixture.expectCreateUserSuccess()
				fixture.expectHashPasswordSuccess()
				fixture.expectCreateAccountSuccess()
				fixture.expectCreateSessionFailure(tc.wantErr)
			}

			// WHEN
			result, err := fixture.signUpUseCase().SignUp(
				context.Background(),
				signUpTestName,
				signUpTestEmail,
				signUpTestPassword,
				nil,
				newSignUpTestMetadata(),
				nil,
				nil,
				nil,
			)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Nil(t, result)
		})
	}
}
