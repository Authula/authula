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
	"github.com/Authula/authula/plugins/email-password/services"
	"github.com/Authula/authula/plugins/email-password/types"
)

var errBeforeSignUpHook = errors.New("hook rejected")

func TestSignUpUseCase_Hooks(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name             string
		beforeSignUpErr  error
		afterSignUpErr   error
		hookRegistered   bool
		wantBeforeCalled bool
		wantAfterCalled  bool
		wantSession      bool
		wantErr          error
	}{
		{
			name:             "before sign up hook fires with the unverified user",
			hookRegistered:   true,
			wantBeforeCalled: true,
			wantAfterCalled:  true,
			wantSession:      true,
		},
		{
			name:             "before sign up hook error rejects sign up",
			hookRegistered:   true,
			beforeSignUpErr:  errBeforeSignUpHook,
			wantBeforeCalled: true,
			wantErr:          errBeforeSignUpHook,
		},
		{
			name:             "after sign up hook error does not fail sign up",
			hookRegistered:   true,
			afterSignUpErr:   errors.New("after hook failed"),
			wantBeforeCalled: true,
			wantAfterCalled:  true,
			wantSession:      true,
		},
		{
			name:        "sign up succeeds without hooks",
			wantSession: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newSignUpUseCaseFixture(t)
			fixture.pluginConfig.RequireEmailVerification = false
			fixture.pluginConfig.AutoSignIn = true

			if tc.hookRegistered {
				fixture.hooksExecutor = services.NewServiceHookExecutor(&types.EmailPasswordServiceHooksConfig{
					SignUp: &types.SignUpServiceHooksConfig{
						BeforeSignUp: func(_ context.Context, user *models.User) error {
							fixture.beforeSignUpUser = user
							return tc.beforeSignUpErr
						},
						AfterSignUp: func(_ context.Context, result *types.SignUpResult) error {
							fixture.afterSignUpResult = result
							return tc.afterSignUpErr
						},
					},
				}, fixture.logger, nil, nil)
			}

			if tc.beforeSignUpErr != nil {
				fixture.expectGetByEmailNotFound()
			} else {
				fixture.expectGetByEmailNotFound()
				fixture.expectCreateUserSuccessWithoutMetadata()
				fixture.passwordSvc.On("Hash", "password123").Return("hashed-password", nil).Once()
				fixture.accountSvc.On("Create", mock.Anything, signUpTestUserID, signUpTestEmail, models.AuthProviderEmail.String(), new("hashed-password")).
					Return(&models.Account{ID: "account-1", UserID: signUpTestUserID}, nil).Once()
				fixture.tokenSvc.On("Generate").Return(signUpTestToken, nil).Once()
				fixture.tokenSvc.On("Hash", signUpTestToken).Return("hashed-session-token").Once()
				fixture.sessionSvc.On("Create", mock.Anything, signUpTestUserID, "hashed-session-token", (*string)(nil), (*string)(nil), time.Hour).
					Return(&models.Session{ID: "session-1", UserID: signUpTestUserID}, nil).Once()
				fixture.expectSignedUpEventPublished()
			}

			// WHEN
			result, err := fixture.signUpUseCase().SignUp(
				context.Background(),
				signUpTestName,
				signUpTestEmail,
				"password123",
				nil,
				nil,
				nil,
				nil,
				nil,
			)

			// THEN
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, result)
			} else {
				require.NoError(t, err)
				require.NotNil(t, result)
				require.NotNil(t, result.User)
				assert.Equal(t, signUpTestUserID, result.User.ID)
				if tc.wantSession {
					require.NotNil(t, result.Session)
					assert.Equal(t, "session-1", result.Session.ID)
				} else {
					assert.Nil(t, result.Session)
				}
			}

			if tc.wantBeforeCalled {
				require.NotNil(t, fixture.beforeSignUpUser)
				assert.Equal(t, signUpTestName, fixture.beforeSignUpUser.Name)
				assert.Equal(t, signUpTestEmail, fixture.beforeSignUpUser.Email)
				assert.False(t, fixture.beforeSignUpUser.EmailVerified)
			} else {
				assert.Nil(t, fixture.beforeSignUpUser)
			}

			if tc.wantAfterCalled {
				require.NotNil(t, fixture.afterSignUpResult)
				require.NotNil(t, fixture.afterSignUpResult.User)
				assert.Equal(t, signUpTestUserID, fixture.afterSignUpResult.User.ID)
				require.NotNil(t, fixture.afterSignUpResult.Session)
				assert.Equal(t, "session-1", fixture.afterSignUpResult.Session.ID)
				assert.Equal(t, signUpTestToken, fixture.afterSignUpResult.SessionToken)
			} else {
				assert.Nil(t, fixture.afterSignUpResult)
			}
		})
	}
}
