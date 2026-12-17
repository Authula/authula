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
	"github.com/Authula/authula/plugins/email-password/services"
	"github.com/Authula/authula/plugins/email-password/types"
)

func TestSignInUseCase_Hooks(t *testing.T) {
	t.Parallel()

	errBeforeHook := errors.New("before hook rejected")
	errAfterHook := errors.New("after hook rejected")

	testCases := []struct {
		name                     string
		email                    string
		requireEmailVerification bool
		emailVerified            bool
		userPresent              bool
		beforeErr                error
		afterErr                 error
		wantErr                  error
		wantBeforeCalled         bool
		wantBeforeUserID         string
		wantAfterCalled          bool
		wantAfterSessionID       string
		wantAfterSessionToken    string
	}{
		{
			name:                     "fires before hook with user on successful sign in",
			email:                    "test@example.com",
			requireEmailVerification: true,
			emailVerified:            true,
			userPresent:              true,
			wantBeforeCalled:         true,
			wantBeforeUserID:         "user-1",
			wantAfterCalled:          true,
			wantAfterSessionID:       "session-1",
			wantAfterSessionToken:    "token-123",
		},
		{
			name:                     "rejects sign in when before hook fails",
			email:                    "test@example.com",
			requireEmailVerification: true,
			emailVerified:            true,
			userPresent:              true,
			beforeErr:                errBeforeHook,
			wantErr:                  errBeforeHook,
			wantBeforeCalled:         true,
			wantBeforeUserID:         "user-1",
		},
		{
			name:        "skips before hook for nil user",
			email:       "nonexistent@example.com",
			userPresent: false,
			wantErr:     constants.ErrInvalidCredentials,
		},
		{
			name:                     "fires after hook with result on successful sign in",
			email:                    "test@example.com",
			requireEmailVerification: true,
			emailVerified:            true,
			userPresent:              true,
			wantBeforeCalled:         true,
			wantBeforeUserID:         "user-1",
			wantAfterCalled:          true,
			wantAfterSessionID:       "session-1",
			wantAfterSessionToken:    "token-123",
		},
		{
			name:                     "ignores after hook failure and signs in successfully",
			email:                    "test@example.com",
			requireEmailVerification: true,
			emailVerified:            true,
			userPresent:              true,
			afterErr:                 errAfterHook,
			wantBeforeCalled:         true,
			wantBeforeUserID:         "user-1",
			wantAfterCalled:          true,
			wantAfterSessionID:       "session-1",
			wantAfterSessionToken:    "token-123",
		},
		{
			name:                     "skips after hook when unverified user is rejected",
			email:                    "test@example.com",
			requireEmailVerification: true,
			emailVerified:            false,
			userPresent:              true,
			wantErr:                  constants.ErrEmailNotVerified,
			wantBeforeCalled:         true,
			wantBeforeUserID:         "user-1",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newSignInTestFixture(t)
			fixture.pluginConfig.RequireEmailVerification = tc.requireEmailVerification

			var beforeCalled bool
			var beforeUserID string
			var afterCalled bool
			var afterSessionID string
			var afterSessionToken string
			fixture.hooksExecutor = services.NewServiceHookExecutor(&types.EmailPasswordServiceHooksConfig{
				SignIn: &types.SignInServiceHooksConfig{
					BeforeSignIn: func(_ context.Context, user *models.User) error {
						beforeCalled = true
						if user != nil {
							beforeUserID = user.ID
						}
						return tc.beforeErr
					},
					AfterSignIn: func(_ context.Context, result *types.SignInResult) error {
						afterCalled = true
						if result != nil && result.Session != nil {
							afterSessionID = result.Session.ID
						}
						if result != nil {
							afterSessionToken = result.SessionToken
						}
						return tc.afterErr
					},
				},
			}, fixture.logger, nil, nil)

			switch {
			case !tc.userPresent:
				fixture.expectUserByEmail(tc.email, nil, nil)
			default:
				user := &models.User{ID: "user-1", Email: tc.email, EmailVerified: tc.emailVerified}
				fixture.expectUserByEmail(tc.email, user, nil)

				if tc.beforeErr == nil {
					account := &models.Account{ID: "account-1", UserID: "user-1", Password: new("hashed")}
					fixture.expectAccountByUserID("user-1", account, nil)
					fixture.expectPasswordVerify("password123", "hashed", true)

					if !tc.requireEmailVerification || tc.emailVerified {
						fixture.tokenSvc.On("Generate").Return("token-123", nil).Once()
						fixture.tokenSvc.On("Hash", "token-123").Return("hashed-token").Once()
						fixture.sessionSvc.On("Create", mock.Anything, "user-1", "hashed-token", (*string)(nil), (*string)(nil), time.Hour).Return(&models.Session{ID: "session-1", UserID: "user-1"}, nil).Once()
						fixture.expectSignedInEventPublished()
					}
				}
			}

			// WHEN
			result, err := fixture.signInUseCase().SignIn(testRequestContext(), tc.email, "password123", nil, nil, nil)

			// THEN
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, result)
			} else {
				require.NoError(t, err)
				require.NotNil(t, result)
				require.NotNil(t, result.Session)
				assert.Equal(t, "session-1", result.Session.ID)
				assert.Equal(t, "token-123", result.SessionToken)
			}

			assert.Equal(t, tc.wantBeforeCalled, beforeCalled)
			assert.Equal(t, tc.wantBeforeUserID, beforeUserID)
			assert.Equal(t, tc.wantAfterCalled, afterCalled)
			assert.Equal(t, tc.wantAfterSessionID, afterSessionID)
			assert.Equal(t, tc.wantAfterSessionToken, afterSessionToken)

			if errors.Is(tc.wantErr, constants.ErrEmailNotVerified) {
				fixture.tokenSvc.AssertNotCalled(t, "Generate")
				fixture.sessionSvc.AssertNotCalled(t, "Create", mock.Anything, "user-1", "hashed-token", (*string)(nil), (*string)(nil), time.Hour)
			}
		})
	}
}
