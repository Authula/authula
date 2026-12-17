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
)

func newSignInTestFixture(t *testing.T) *emailPasswordTestFixture {
	t.Helper()

	fixture := newEmailPasswordTestFixture()
	t.Cleanup(func() {
		fixture.userSvc.AssertExpectations(t)
		fixture.accountSvc.AssertExpectations(t)
		fixture.passwordSvc.AssertExpectations(t)
		fixture.tokenSvc.AssertExpectations(t)
		fixture.sessionSvc.AssertExpectations(t)
	})

	return fixture
}

func (f *emailPasswordTestFixture) expectUserByEmail(email string, user *models.User, err error) {
	f.userSvc.On("GetByEmail", mock.Anything, email).Return(user, err).Once()
}

func (f *emailPasswordTestFixture) expectAccountByUserID(userID string, account *models.Account, err error) {
	f.accountSvc.On("GetByUserIDAndProvider", mock.Anything, userID, models.AuthProviderEmail.String()).Return(account, err).Once()
}

func (f *emailPasswordTestFixture) expectPasswordVerify(password, hashedPassword string, matches bool) {
	f.passwordSvc.On("Verify", password, hashedPassword).Return(matches).Once()
}

func (f *emailPasswordTestFixture) expectSessionTokenGeneration(token, hashedToken string, err error) {
	f.tokenSvc.On("Generate").Return(token, err).Once()
	if err == nil {
		f.tokenSvc.On("Hash", token).Return(hashedToken).Once()
	}
}

func (f *emailPasswordTestFixture) expectSessionCreation(session *models.Session, err error) {
	f.sessionSvc.On("Create", mock.Anything, "user-1", "hashed-session-token", (*string)(nil), (*string)(nil), time.Hour).Return(session, err).Once()
}

func (f *emailPasswordTestFixture) expectSignedInEventPublished() {
	f.eventBus.On("Publish", mock.Anything).Return(nil).Maybe()
}

func TestSignInUseCase_SignIn(t *testing.T) {
	t.Parallel()

	errUserLookup := errors.New("user lookup failed")
	errAccountLookup := errors.New("account lookup failed")
	errTokenGenerate := errors.New("token generation failed")
	errSessionCreate := errors.New("session creation failed")

	testCases := []struct {
		name                     string
		password                 string
		requireEmailVerification bool
		emailVerified            bool
		userPresent              bool
		userErr                  error
		accountErr               error
		passwordMatches          bool
		tokenErr                 error
		sessionErr               error
		wantErr                  error
		wantSessionToken         string
	}{
		{
			name:                     "rejects unverified user when verification is required and password is correct",
			password:                 "Password1!",
			requireEmailVerification: true,
			emailVerified:            false,
			userPresent:              true,
			passwordMatches:          true,
			wantErr:                  constants.ErrEmailNotVerified,
		},
		{
			name:                     "allows unverified user when verification is not required",
			password:                 "Password1!",
			requireEmailVerification: false,
			emailVerified:            false,
			userPresent:              true,
			passwordMatches:          true,
			wantSessionToken:         "session-token",
		},
		{
			name:                     "allows verified user when verification is required",
			password:                 "Password1!",
			requireEmailVerification: true,
			emailVerified:            true,
			userPresent:              true,
			passwordMatches:          true,
			wantSessionToken:         "session-token",
		},
		{
			name:                     "allows verified user when verification is not required",
			password:                 "Password1!",
			requireEmailVerification: false,
			emailVerified:            true,
			userPresent:              true,
			passwordMatches:          true,
			wantSessionToken:         "session-token",
		},
		{
			name:                     "rejects wrong password as invalid credentials for unverified user when verification is required",
			password:                 "wrong-password",
			requireEmailVerification: true,
			emailVerified:            false,
			userPresent:              true,
			passwordMatches:          false,
			wantErr:                  constants.ErrInvalidCredentials,
		},
		{
			name:                     "rejects wrong password as invalid credentials for verified user when verification is required",
			password:                 "wrong-password",
			requireEmailVerification: true,
			emailVerified:            true,
			userPresent:              true,
			passwordMatches:          false,
			wantErr:                  constants.ErrInvalidCredentials,
		},
		{
			name:                     "rejects wrong password as invalid credentials for unverified user when verification is not required",
			password:                 "wrong-password",
			requireEmailVerification: false,
			emailVerified:            false,
			userPresent:              true,
			passwordMatches:          false,
			wantErr:                  constants.ErrInvalidCredentials,
		},
		{
			name:     "rejects missing user as invalid credentials",
			password: "Password1!",
			wantErr:  constants.ErrInvalidCredentials,
		},
		{
			name:     "returns error when user lookup fails",
			password: "Password1!",
			userErr:  errUserLookup,
			wantErr:  errUserLookup,
		},
		{
			name:                     "returns error when account lookup fails",
			password:                 "Password1!",
			requireEmailVerification: true,
			emailVerified:            true,
			userPresent:              true,
			accountErr:               errAccountLookup,
			wantErr:                  errAccountLookup,
		},
		{
			name:                     "returns error when token generation fails",
			password:                 "Password1!",
			requireEmailVerification: true,
			emailVerified:            true,
			userPresent:              true,
			passwordMatches:          true,
			tokenErr:                 errTokenGenerate,
			wantErr:                  errTokenGenerate,
		},
		{
			name:                     "returns error when session creation fails",
			password:                 "Password1!",
			requireEmailVerification: true,
			emailVerified:            true,
			userPresent:              true,
			passwordMatches:          true,
			sessionErr:               errSessionCreate,
			wantErr:                  errSessionCreate,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newSignInTestFixture(t)
			fixture.pluginConfig.RequireEmailVerification = tc.requireEmailVerification

			switch {
			case tc.userErr != nil:
				fixture.expectUserByEmail("test@example.com", nil, tc.userErr)
			case !tc.userPresent:
				fixture.expectUserByEmail("test@example.com", nil, nil)
			default:
				user := &models.User{ID: "user-1", Email: "test@example.com", EmailVerified: tc.emailVerified}
				fixture.expectUserByEmail("test@example.com", user, nil)

				if tc.accountErr != nil {
					fixture.expectAccountByUserID("user-1", nil, tc.accountErr)
					break
				}

				account := &models.Account{ID: "account-1", UserID: "user-1", Password: new("hashed-password")}
				fixture.expectAccountByUserID("user-1", account, nil)
				fixture.expectPasswordVerify(tc.password, "hashed-password", tc.passwordMatches)

				if tc.passwordMatches && (!tc.requireEmailVerification || tc.emailVerified) {
					if tc.tokenErr != nil {
						fixture.expectSessionTokenGeneration("", "", tc.tokenErr)
					} else {
						fixture.expectSessionTokenGeneration("session-token", "hashed-session-token", nil)
						if tc.sessionErr != nil {
							fixture.expectSessionCreation(nil, tc.sessionErr)
						} else {
							fixture.expectSessionCreation(&models.Session{ID: "session-1", UserID: "user-1"}, nil)
							fixture.expectSignedInEventPublished()
						}
					}
				}
			}

			// WHEN
			result, err := fixture.signInUseCase().SignIn(context.Background(), "test@example.com", tc.password, nil, nil, nil)

			// THEN
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, result)

				if errors.Is(tc.wantErr, constants.ErrEmailNotVerified) || errors.Is(tc.wantErr, constants.ErrInvalidCredentials) {
					fixture.tokenSvc.AssertNotCalled(t, "Generate")
					fixture.tokenSvc.AssertNotCalled(t, "Hash", "session-token")
					fixture.sessionSvc.AssertNotCalled(t, "Create", mock.Anything, "user-1", "hashed-session-token", (*string)(nil), (*string)(nil), time.Hour)
				}
				return
			}

			require.NoError(t, err)
			require.NotNil(t, result)
			require.NotNil(t, result.User)
			require.NotNil(t, result.Session)
			assert.Equal(t, "user-1", result.User.ID)
			assert.Equal(t, tc.emailVerified, result.User.EmailVerified)
			assert.Equal(t, "session-1", result.Session.ID)
			assert.Equal(t, tc.wantSessionToken, result.SessionToken)
		})
	}
}

func TestSignInUseCase_GetSessionByID(t *testing.T) {
	t.Parallel()

	errSessionLookup := errors.New("session lookup failed")

	testCases := []struct {
		name      string
		sessionID string
		wantID    string
		wantErr   error
	}{
		{name: "returns session when it exists", sessionID: "session-1", wantID: "session-1"},
		{name: "returns nil without error when session is not found", sessionID: "session-1"},
		{name: "returns error when session lookup fails", sessionID: "session-1", wantErr: errSessionLookup},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newSignInTestFixture(t)
			switch {
			case tc.wantErr != nil:
				fixture.sessionSvc.On("GetByID", mock.Anything, tc.sessionID).Return(nil, tc.wantErr).Once()
			case tc.wantID == "":
				fixture.sessionSvc.On("GetByID", mock.Anything, tc.sessionID).Return(nil, nil).Once()
			default:
				fixture.sessionSvc.On("GetByID", mock.Anything, tc.sessionID).Return(&models.Session{ID: tc.wantID, UserID: "user-1"}, nil).Once()
			}

			// WHEN
			session, err := fixture.signInUseCase().GetSessionByID(context.Background(), tc.sessionID)

			// THEN
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, session)
				return
			}

			require.NoError(t, err)
			if tc.wantID == "" {
				assert.Nil(t, session)
				return
			}
			require.NotNil(t, session)
			assert.Equal(t, tc.wantID, session.ID)
			assert.Equal(t, "user-1", session.UserID)
		})
	}
}

func TestSignInUseCase_GetUserByID(t *testing.T) {
	t.Parallel()

	errUserLookup := errors.New("user lookup failed")

	testCases := []struct {
		name    string
		userID  string
		wantID  string
		wantErr error
	}{
		{name: "returns user when it exists", userID: "user-1", wantID: "user-1"},
		{name: "returns nil without error when user is not found", userID: "user-1"},
		{name: "returns error when user lookup fails", userID: "user-1", wantErr: errUserLookup},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newSignInTestFixture(t)
			switch {
			case tc.wantErr != nil:
				fixture.expectUserByIDLookup(tc.userID, nil, tc.wantErr)
			case tc.wantID == "":
				fixture.expectUserByIDLookup(tc.userID, nil, nil)
			default:
				fixture.expectUserByIDLookup(tc.userID, &models.User{ID: tc.wantID, Email: "test@example.com"}, nil)
			}

			// WHEN
			user, err := fixture.signInUseCase().GetUserByID(context.Background(), tc.userID)

			// THEN
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, user)
				return
			}

			require.NoError(t, err)
			if tc.wantID == "" {
				assert.Nil(t, user)
				return
			}
			require.NotNil(t, user)
			assert.Equal(t, tc.wantID, user.ID)
			assert.Equal(t, "test@example.com", user.Email)
		})
	}
}

func (f *emailPasswordTestFixture) expectUserByIDLookup(userID string, user *models.User, err error) {
	f.userSvc.On("GetByID", mock.Anything, userID).Return(user, err).Once()
}
