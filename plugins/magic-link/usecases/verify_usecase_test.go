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
	errMockLookup     = errors.New("lookup failed")
	errMockUserLookup = errors.New("user lookup failed")
	errMockUpdate     = errors.New("update failed")
	errMockDelete     = errors.New("delete failed")
	errMockGenerate   = errors.New("generation failed")
	errMockCreate     = errors.New("creation failed")
)

func newTestVerification(userID string, vType models.VerificationType) *models.Verification {
	return &models.Verification{ID: "verif-1", UserID: new(userID), Type: vType}
}

func TestVerifyUseCase_Verify(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name         string
		user         *models.User
		emailAccount *models.Account
		wantUpdate   bool
		wantCode     string
	}{
		{
			name:       "valid token issues a new exchange code and marks the email verified",
			user:       &models.User{ID: "user-1", Email: "test@example.com"},
			wantUpdate: true,
			wantCode:   "new-exchange-code",
		},
		{
			name:         "already verified user skips the email verification update",
			user:         &models.User{ID: "user-1", Email: "test@example.com", EmailVerified: true},
			emailAccount: &models.Account{ID: "account-1", UserID: "user-1", ProviderID: models.AuthProviderEmail.String()},
			wantCode:     "new-exchange-code",
		},
		{
			name:         "null-password email account does not block verification",
			user:         &models.User{ID: "user-1", Email: "test@example.com"},
			emailAccount: &models.Account{ID: "account-1", UserID: "user-1", ProviderID: models.AuthProviderEmail.String(), Password: nil},
			wantUpdate:   true,
			wantCode:     "new-exchange-code",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newVerifyFixture(t)
			verification := newTestVerification("user-1", models.TypeMagicLinkSignInRequest)

			fixture.expectHash("test-token", "hashed-test-token")
			fixture.expectGetByToken("hashed-test-token", verification, nil)
			fixture.expectIsExpired(verification, false)
			fixture.expectGetUser("user-1", tc.user, nil)
			fixture.expectPasswordLookup("user-1", tc.emailAccount, nil)
			if tc.wantUpdate {
				fixture.expectUpdateVerified("user-1", nil)
			}
			fixture.expectDeleteVerification("verif-1", nil)
			fixture.expectGenerate("new-exchange-code", nil)
			fixture.expectHash("new-exchange-code", "hashed-new-exchange-code")
			fixture.expectCreateExchangeCode("user-1", "hashed-new-exchange-code", "test@example.com", &models.Verification{ID: "verif-2"}, nil)

			// WHEN
			code, err := fixture.useCase.Verify(context.Background(), "test-token", nil, nil)

			// THEN
			require.NoError(t, err)
			assert.Equal(t, tc.wantCode, code)
			if !tc.wantUpdate {
				fixture.userSvc.AssertNotCalled(t, "UpdateFields", mock.Anything, mock.Anything, mock.Anything)
			}
		})
	}
}

func TestVerifyUseCase_Verify_RefusesPasswordCredential(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name string
		user *models.User
	}{
		{
			name: "unverified password account is refused before marking verified",
			user: &models.User{ID: "user-1", Email: "test@example.com", EmailVerified: false},
		},
		{
			name: "verified password account is refused",
			user: &models.User{ID: "user-1", Email: "test@example.com", EmailVerified: true},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newVerifyFixture(t)
			verification := newTestVerification("user-1", models.TypeMagicLinkSignInRequest)

			fixture.expectHash("test-token", "hashed-test-token")
			fixture.expectGetByToken("hashed-test-token", verification, nil)
			fixture.expectIsExpired(verification, false)
			fixture.expectGetUser("user-1", tc.user, nil)
			fixture.expectPasswordLookup("user-1", &models.Account{
				ID:         "account-1",
				UserID:     "user-1",
				ProviderID: models.AuthProviderEmail.String(),
				Password:   passwordHash(),
			}, nil)

			// WHEN
			code, err := fixture.useCase.Verify(context.Background(), "test-token", nil, nil)

			// THEN
			require.ErrorIs(t, err, magicconstants.ErrAccountHasPasswordCredential)
			assert.Empty(t, code)
			fixture.userSvc.AssertNotCalled(t, "UpdateFields", mock.Anything, mock.Anything, mock.Anything)
			fixture.verificationSvc.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
			fixture.verificationSvc.AssertNotCalled(t, "Create", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			fixture.tokenSvc.AssertNotCalled(t, "Generate")
		})
	}
}

func TestVerifyUseCase_Verify_TokenFailures(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name            string
		token           string
		verification    *models.Verification
		getByTokenErr   error
		expired         bool
		wantErrContains string
	}{
		{
			name:            "expired token is rejected",
			token:           "expired-token",
			verification:    newTestVerification("user-1", models.TypeMagicLinkSignInRequest),
			expired:         true,
			wantErrContains: "invalid or expired token",
		},
		{
			name:            "missing token is rejected",
			token:           "invalid-token",
			wantErrContains: "invalid or expired token",
		},
		{
			name:            "verification repository reports not found",
			token:           "invalid-token",
			getByTokenErr:   coreerrors.ErrVerificationNotFound,
			wantErrContains: "invalid or expired token",
		},
		{
			name:            "invalid token type is rejected",
			token:           "test-token",
			verification:    newTestVerification("user-1", models.TypeEmailVerification),
			wantErrContains: "invalid token type",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newVerifyFixture(t)
			hashed := "hashed-" + tc.token
			fixture.expectHash(tc.token, hashed)
			fixture.expectGetByToken(hashed, tc.verification, tc.getByTokenErr)
			if tc.verification != nil && tc.getByTokenErr == nil {
				fixture.expectIsExpired(tc.verification, tc.expired)
			}

			// WHEN
			code, err := fixture.useCase.Verify(context.Background(), tc.token, nil, nil)

			// THEN
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErrContains)
			assert.Empty(t, code)
		})
	}
}

func TestVerifyUseCase_Verify_LookupFailures(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name              string
		getByTokenErr     error
		user              *models.User
		getUserErr        error
		passwordLookupErr error
		wantErr           error
		wantErrContains   string
	}{
		{
			name:          "verification lookup error returns the error",
			getByTokenErr: errMockLookup,
			wantErr:       errMockLookup,
		},
		{
			name:       "user lookup error returns the error",
			user:       nil,
			getUserErr: errMockUserLookup,
			wantErr:    errMockUserLookup,
		},
		{
			name:            "user not found is rejected",
			wantErrContains: "user not found",
		},
		{
			name:              "password lookup error returns the error",
			user:              &models.User{ID: "user-1", Email: "test@example.com"},
			passwordLookupErr: errMockLookup,
			wantErr:           errMockLookup,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newVerifyFixture(t)
			verification := newTestVerification("user-1", models.TypeMagicLinkSignInRequest)

			fixture.expectHash("test-token", "hashed-test-token")
			if tc.getByTokenErr != nil {
				fixture.expectGetByToken("hashed-test-token", nil, tc.getByTokenErr)
			} else {
				fixture.expectGetByToken("hashed-test-token", verification, nil)
				fixture.expectIsExpired(verification, false)
				fixture.expectGetUser("user-1", tc.user, tc.getUserErr)
				if tc.user != nil && tc.getUserErr == nil {
					fixture.expectPasswordLookup("user-1", nil, tc.passwordLookupErr)
				}
			}

			// WHEN
			code, err := fixture.useCase.Verify(context.Background(), "test-token", nil, nil)

			// THEN
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
			} else {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErrContains)
			}
			assert.Empty(t, code)
		})
	}
}

func TestVerifyUseCase_Verify_DownstreamFailures(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		updateErr   error
		deleteErr   error
		generateErr error
		createErr   error
		wantErr     error
	}{
		{
			name:      "email verification update failure returns the error",
			updateErr: errMockUpdate,
			wantErr:   errMockUpdate,
		},
		{
			name:      "verification deletion failure returns the error",
			deleteErr: errMockDelete,
			wantErr:   errMockDelete,
		},
		{
			name:        "exchange code generation failure returns the error",
			generateErr: errMockGenerate,
			wantErr:     errMockGenerate,
		},
		{
			name:      "exchange code creation failure returns the error",
			createErr: errMockCreate,
			wantErr:   errMockCreate,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newVerifyFixture(t)
			verification := newTestVerification("user-1", models.TypeMagicLinkSignInRequest)
			user := &models.User{ID: "user-1", Email: "test@example.com"}

			fixture.expectHash("test-token", "hashed-test-token")
			fixture.expectGetByToken("hashed-test-token", verification, nil)
			fixture.expectIsExpired(verification, false)
			fixture.expectGetUser("user-1", user, nil)
			fixture.expectPasswordLookup("user-1", nil, nil)
			fixture.expectUpdateVerified("user-1", tc.updateErr)

			if tc.updateErr == nil {
				fixture.expectDeleteVerification("verif-1", tc.deleteErr)
			}
			if tc.updateErr == nil && tc.deleteErr == nil {
				if tc.generateErr != nil {
					fixture.expectGenerate("", tc.generateErr)
				} else {
					fixture.expectGenerate("new-exchange-code", nil)
					fixture.expectHash("new-exchange-code", "hashed-new-exchange-code")
					fixture.expectCreateExchangeCode("user-1", "hashed-new-exchange-code", "test@example.com", nil, tc.createErr)
				}
			}

			// WHEN
			code, err := fixture.useCase.Verify(context.Background(), "test-token", nil, nil)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			assert.Empty(t, code)
		})
	}
}
