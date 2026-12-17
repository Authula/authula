package usecases

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/Authula/authula/models"
	"github.com/Authula/authula/plugins/email-password/services"
	"github.com/Authula/authula/plugins/email-password/types"
)

var (
	errChangePasswordBeforeHookRejected = errors.New("password in history")
	errChangePasswordAfterHookRejected  = errors.New("after hook rejected")
)

func TestChangePasswordUseCase_ChangePassword_Hooks(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name                string
		withBeforeHook      bool
		withAfterHook       bool
		beforeHookErr       error
		afterHookErr        error
		wantErr             error
		wantBeforeCallCount int
		wantAfterCallCount  int
	}{
		{name: "before hook fires with new password and allows the change", withBeforeHook: true, wantBeforeCallCount: 1},
		{name: "before hook rejects the change", withBeforeHook: true, withAfterHook: true, beforeHookErr: errChangePasswordBeforeHookRejected, wantErr: errChangePasswordBeforeHookRejected, wantBeforeCallCount: 1},
		{name: "after hook fires and sees the verified user", withAfterHook: true, wantAfterCallCount: 1},
		{name: "after hook rejection is logged and does not fail the change", withAfterHook: true, afterHookErr: errChangePasswordAfterHookRejected, wantAfterCallCount: 1},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newEmailPasswordTestFixtureWithCleanup(t)
			hooksConfig := &types.PasswordChangeServiceHooksConfig{}
			if tc.withBeforeHook {
				hooksConfig.BeforeChangePassword = func(_ context.Context, user *models.User, newPassword string) error {
					fixture.hookBeforeCallCount++
					fixture.hookBeforeUserID = user.ID
					fixture.hookBeforePassword = newPassword
					return tc.beforeHookErr
				}
			}
			if tc.withAfterHook {
				hooksConfig.AfterChangePassword = func(_ context.Context, user *models.User) error {
					fixture.hookAfterCallCount++
					fixture.hookAfterUserID = user.ID
					fixture.hookAfterVerified = user.EmailVerified
					return tc.afterHookErr
				}
			}
			fixture.hooksExecutor = services.NewServiceHookExecutor(&types.EmailPasswordServiceHooksConfig{
				PasswordChange: hooksConfig,
			}, fixture.logger, nil, nil)
			fixture.expectResetTokenLookup(newTestPasswordResetVerification(), nil)
			fixture.expectResetUserLookup(newTestPasswordResetUser(), nil)
			fixture.expectResetAccountLookup(newTestPasswordResetAccount(), nil)
			if tc.beforeHookErr == nil {
				fixture.passwordSvc.On("Hash", "newpassword123").Return("newhash", nil).Once()
				fixture.accountSvc.On("Update", mock.Anything, mock.MatchedBy(func(a *models.Account) bool {
					return a.Password != nil && *a.Password == "newhash"
				})).Return(&models.Account{ID: changePasswordTestAccountID, Password: new("newhash")}, nil).Once()
				fixture.expectResetUserVerifiedUpdate(nil)
				fixture.sessionSvc.On("DeleteAllByUserID", mock.Anything, changePasswordTestUserID).Return(nil).Once()
				fixture.verificationSvc.On("Delete", mock.Anything, changePasswordTestVerificationID).Return(nil).Once()
				fixture.eventBus.On("Publish", mock.Anything).Return(nil).Maybe()
				fixture.mailerSvc.On("SendEmail", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
			}

			// WHEN
			err := fixture.changePasswordUseCase().ChangePassword(testRequestContext(), changePasswordTestToken, "newpassword123")

			// THEN
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
			}
			assert.Equal(t, tc.wantBeforeCallCount, fixture.hookBeforeCallCount)
			assert.Equal(t, tc.wantAfterCallCount, fixture.hookAfterCallCount)
			if tc.wantBeforeCallCount > 0 {
				assert.Equal(t, changePasswordTestUserID, fixture.hookBeforeUserID)
				assert.Equal(t, "newpassword123", fixture.hookBeforePassword)
			}
			if tc.wantAfterCallCount > 0 {
				assert.Equal(t, changePasswordTestUserID, fixture.hookAfterUserID)
				assert.True(t, fixture.hookAfterVerified)
			}
			if tc.beforeHookErr != nil {
				fixture.accountSvc.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
				fixture.sessionSvc.AssertNotCalled(t, "DeleteAllByUserID", mock.Anything, mock.Anything)
				fixture.verificationSvc.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
			}
		})
	}
}
