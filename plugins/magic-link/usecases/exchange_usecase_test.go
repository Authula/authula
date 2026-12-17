package usecases

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	coreerrors "github.com/Authula/authula/core/errors"
	"github.com/Authula/authula/models"
	magicconstants "github.com/Authula/authula/plugins/magic-link/constants"
)

var (
	errMockExchangeLookup = errors.New("lookup failed")
	errMockSession        = errors.New("session failed")
)

func TestExchangeUseCase_Exchange(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name         string
		emailAccount *models.Account
	}{
		{
			name: "success returns a session and token without a password credential",
		},
		{
			name:         "null-password email account does not block exchange",
			emailAccount: &models.Account{ID: "account-1", UserID: "user-123", ProviderID: models.AuthProviderEmail.String()},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newExchangeFixture(t)
			user := &models.User{ID: "user-123", Email: "user@example.com"}
			verification := &models.Verification{ID: "verif-123", UserID: new(user.ID), Type: models.TypeMagicLinkExchangeCode}
			ipAddress := new("127.0.0.1")
			userAgent := new("TestAgent/1.0")

			fixture.expectHash("raw-token", "hashed-raw-token")
			fixture.expectGetByToken("hashed-raw-token", verification, nil)
			fixture.expectIsExpired(verification, false)
			fixture.expectGetUser(user.ID, user, nil)
			fixture.expectPasswordLookup(user.ID, tc.emailAccount, nil)
			fixture.expectDeleteVerification(verification.ID, nil)
			fixture.expectGenerate("generated-session-token", nil)
			fixture.expectHash("generated-session-token", "hashed-generated-session-token")
			fixture.expectCreateSession(user.ID, "hashed-generated-session-token", ipAddress, userAgent, &models.Session{ID: "session-123", UserID: user.ID}, nil)

			// WHEN
			result, err := fixture.useCase.Exchange(context.Background(), "raw-token", ipAddress, userAgent)

			// THEN
			require.NoError(t, err)
			require.NotNil(t, result)
			assert.Equal(t, "session-123", result.Session.ID)
			assert.Equal(t, "user-123", result.User.ID)
			assert.Equal(t, "generated-session-token", result.SessionToken)
		})
	}
}

func TestExchangeUseCase_Exchange_RefusesPasswordCredential(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newExchangeFixture(t)
	user := &models.User{ID: "user-123", Email: "user@example.com"}
	verification := &models.Verification{ID: "verif-123", UserID: new(user.ID), Type: models.TypeMagicLinkExchangeCode}

	fixture.expectHash("raw-token", "hashed-raw-token")
	fixture.expectGetByToken("hashed-raw-token", verification, nil)
	fixture.expectIsExpired(verification, false)
	fixture.expectGetUser(user.ID, user, nil)
	fixture.expectPasswordLookup(user.ID, &models.Account{
		ID:         "account-1",
		UserID:     user.ID,
		ProviderID: models.AuthProviderEmail.String(),
		Password:   passwordHash(),
	}, nil)

	// WHEN
	result, err := fixture.useCase.Exchange(context.Background(), "raw-token", nil, nil)

	// THEN
	require.ErrorIs(t, err, magicconstants.ErrAccountHasPasswordCredential)
	assert.Nil(t, result)
	fixture.verificationSvc.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
	fixture.tokenSvc.AssertNotCalled(t, "Generate")
	fixture.sessionSvc.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestExchangeUseCase_Exchange_TokenFailures(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name            string
		verification    *models.Verification
		getByTokenErr   error
		expired         bool
		wantErr         error
		wantErrContains string
	}{
		{
			name:          "verification lookup error returns the error",
			getByTokenErr: errMockExchangeLookup,
			wantErr:       errMockExchangeLookup,
		},
		{
			name:            "missing verification is rejected",
			wantErrContains: "invalid or expired token",
		},
		{
			name:            "verification repository reports not found",
			getByTokenErr:   coreerrors.ErrVerificationNotFound,
			wantErrContains: "invalid or expired token",
		},
		{
			name:            "expired verification is rejected",
			verification:    &models.Verification{ID: "verif-123", UserID: new("user-123"), Type: models.TypeMagicLinkExchangeCode},
			expired:         true,
			wantErrContains: "invalid or expired token",
		},
		{
			name:            "invalid token type is rejected",
			verification:    &models.Verification{ID: "verif-123", UserID: new("user-123"), Type: models.TypeEmailVerification},
			wantErrContains: "invalid token type",
		},
		{
			name:            "old sign in tokens are rejected",
			verification:    &models.Verification{ID: "verif-123", UserID: new("user-123"), Type: models.TypeMagicLinkSignInRequest},
			wantErrContains: "invalid token type",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newExchangeFixture(t)
			fixture.expectHash("raw-token", "hashed-raw-token")
			fixture.expectGetByToken("hashed-raw-token", tc.verification, tc.getByTokenErr)
			if tc.verification != nil && tc.getByTokenErr == nil {
				fixture.expectIsExpired(tc.verification, tc.expired)
			}

			// WHEN
			result, err := fixture.useCase.Exchange(context.Background(), "raw-token", nil, nil)

			// THEN
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
			} else {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErrContains)
			}
			assert.Nil(t, result)
		})
	}
}

func TestExchangeUseCase_Exchange_LookupFailures(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name              string
		user              *models.User
		getUserErr        error
		passwordLookupErr error
		wantErr           error
		wantErrContains   string
	}{
		{
			name:       "user lookup error returns the error",
			getUserErr: errMockUserLookup,
			wantErr:    errMockUserLookup,
		},
		{
			name:            "missing user is rejected",
			wantErrContains: "user not found",
		},
		{
			name:              "password lookup error returns the error",
			user:              &models.User{ID: "user-123", Email: "user@example.com"},
			passwordLookupErr: errMockExchangeLookup,
			wantErr:           errMockExchangeLookup,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newExchangeFixture(t)
			user := tc.user
			if tc.name == "missing user is rejected" {
				user = nil
			}
			verification := &models.Verification{ID: "verif-123", UserID: new("user-123"), Type: models.TypeMagicLinkExchangeCode}

			fixture.expectHash("raw-token", "hashed-raw-token")
			fixture.expectGetByToken("hashed-raw-token", verification, nil)
			fixture.expectIsExpired(verification, false)
			fixture.expectGetUser("user-123", user, tc.getUserErr)
			if user != nil && tc.getUserErr == nil {
				fixture.expectPasswordLookup("user-123", nil, tc.passwordLookupErr)
			}

			// WHEN
			result, err := fixture.useCase.Exchange(context.Background(), "raw-token", nil, nil)

			// THEN
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
			} else {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErrContains)
			}
			assert.Nil(t, result)
		})
	}
}

func TestExchangeUseCase_Exchange_DownstreamFailures(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		deleteErr   error
		generateErr error
		sessionErr  error
		wantErr     error
	}{
		{
			name:      "verification deletion failure is returned",
			deleteErr: errMockDelete,
			wantErr:   errMockDelete,
		},
		{
			name:        "session token generation failure is returned",
			generateErr: errMockGenerate,
			wantErr:     errMockGenerate,
		},
		{
			name:       "session creation failure is returned",
			sessionErr: errMockSession,
			wantErr:    errMockSession,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newExchangeFixture(t)
			user := &models.User{ID: "user-123", Email: "user@example.com"}
			verification := &models.Verification{ID: "verif-123", UserID: new(user.ID), Type: models.TypeMagicLinkExchangeCode}

			fixture.expectHash("raw-token", "hashed-raw-token")
			fixture.expectGetByToken("hashed-raw-token", verification, nil)
			fixture.expectIsExpired(verification, false)
			fixture.expectGetUser(user.ID, user, nil)
			fixture.expectPasswordLookup(user.ID, nil, nil)
			fixture.expectDeleteVerification(verification.ID, tc.deleteErr)

			if tc.deleteErr == nil {
				if tc.generateErr != nil {
					fixture.expectGenerate("", tc.generateErr)
				} else {
					fixture.expectGenerate("generated-session-token", nil)
					fixture.expectHash("generated-session-token", "hashed-generated-session-token")
					var session *models.Session
					if tc.sessionErr == nil {
						session = &models.Session{ID: "session-123", UserID: user.ID}
					}
					fixture.expectCreateSession(user.ID, "hashed-generated-session-token", (*string)(nil), (*string)(nil), session, tc.sessionErr)
				}
			}

			// WHEN
			result, err := fixture.useCase.Exchange(context.Background(), "raw-token", nil, nil)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Nil(t, result)
		})
	}
}
