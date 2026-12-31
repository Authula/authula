package usecases

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	coreerrors "github.com/Authula/authula/core/errors"
	internaltests "github.com/Authula/authula/internal/tests"
	"github.com/Authula/authula/models"
	"github.com/Authula/authula/plugins/email-password/constants"
	"github.com/Authula/authula/plugins/email-password/services"
	"github.com/Authula/authula/plugins/email-password/types"
)

func expectActiveCurrentFlowSession(f *emailPasswordTestFixture) {
	f.sessionSvc.On("GetByID", mock.Anything, "session-1").Return(&models.Session{
		ID:        "session-1",
		UserID:    "user-1",
		ExpiresAt: time.Now().Add(time.Hour),
	}, nil).Once()
}

func expectCurrentFlowUserAndAccount(f *emailPasswordTestFixture, storedHash *string) {
	f.userSvc.On("GetByID", mock.Anything, "user-1").Return(&models.User{ID: "user-1", Email: "test@example.com"}, nil).Once()
	f.accountSvc.On("GetByUserIDAndProvider", mock.Anything, "user-1", models.AuthProviderEmail.String()).Return(&models.Account{
		ID: "account-1", UserID: "user-1", AccountID: "test@example.com", Password: storedHash,
	}, nil).Once()
}

func TestChangePasswordWithCurrentPassword_SessionFailures(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		userID    string
		sessionID string
		setup     func(*emailPasswordTestFixture)
	}{
		{
			name:      "missing user id",
			userID:    "",
			sessionID: "session-1",
			setup:     func(f *emailPasswordTestFixture) {},
		},
		{
			name:      "missing session id",
			userID:    "user-1",
			sessionID: "",
			setup:     func(f *emailPasswordTestFixture) {},
		},
		{
			name:      "session not found",
			userID:    "user-1",
			sessionID: "session-1",
			setup: func(f *emailPasswordTestFixture) {
				f.sessionSvc.On("GetByID", mock.Anything, "session-1").Return(nil, coreerrors.ErrSessionNotFound).Once()
			},
		},
		{
			name:      "session lookup error",
			userID:    "user-1",
			sessionID: "session-1",
			setup: func(f *emailPasswordTestFixture) {
				f.sessionSvc.On("GetByID", mock.Anything, "session-1").Return(nil, errors.New("db down")).Once()
			},
		},
		{
			name:      "session record missing",
			userID:    "user-1",
			sessionID: "session-1",
			setup: func(f *emailPasswordTestFixture) {
				f.sessionSvc.On("GetByID", mock.Anything, "session-1").Return(nil, nil).Once()
			},
		},
		{
			name:      "session expired",
			userID:    "user-1",
			sessionID: "session-1",
			setup: func(f *emailPasswordTestFixture) {
				f.sessionSvc.On("GetByID", mock.Anything, "session-1").Return(&models.Session{
					ID: "session-1", UserID: "user-1", ExpiresAt: time.Now().Add(-time.Hour),
				}, nil).Once()
			},
		},
		{
			name:      "session belongs to another user",
			userID:    "user-1",
			sessionID: "session-1",
			setup: func(f *emailPasswordTestFixture) {
				f.sessionSvc.On("GetByID", mock.Anything, "session-1").Return(&models.Session{
					ID: "session-1", UserID: "user-2", ExpiresAt: time.Now().Add(time.Hour),
				}, nil).Once()
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			f := newEmailPasswordTestFixture()
			tc.setup(f)

			// WHEN
			err := f.changePasswordUseCase().ChangePasswordWithCurrentPassword(context.Background(), tc.userID, tc.sessionID, "old-secret", "NewPassword1!")

			// THEN
			require.ErrorIs(t, err, constants.ErrInvalidCredentials)
			f.sessionSvc.AssertExpectations(t)
			f.userSvc.AssertExpectations(t)
			f.accountSvc.AssertExpectations(t)
			f.passwordSvc.AssertExpectations(t)
		})
	}
}

func TestChangePasswordWithCurrentPassword_CredentialFailures(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name  string
		setup func(*emailPasswordTestFixture)
	}{
		{
			name: "wrong current password",
			setup: func(f *emailPasswordTestFixture) {
				expectActiveCurrentFlowSession(f)
				expectCurrentFlowUserAndAccount(f, new("oldhash"))
				f.passwordSvc.On("Verify", "wrong-secret", "oldhash").Return(false).Once()
			},
		},
		{
			name: "missing email account",
			setup: func(f *emailPasswordTestFixture) {
				expectActiveCurrentFlowSession(f)
				f.userSvc.On("GetByID", mock.Anything, "user-1").Return(&models.User{ID: "user-1", Email: "test@example.com"}, nil).Once()
				f.accountSvc.On("GetByUserIDAndProvider", mock.Anything, "user-1", models.AuthProviderEmail.String()).Return(nil, nil).Once()
			},
		},
		{
			name: "email account has no password hash",
			setup: func(f *emailPasswordTestFixture) {
				expectActiveCurrentFlowSession(f)
				expectCurrentFlowUserAndAccount(f, nil)
			},
		},
		{
			name: "missing user",
			setup: func(f *emailPasswordTestFixture) {
				expectActiveCurrentFlowSession(f)
				f.userSvc.On("GetByID", mock.Anything, "user-1").Return(nil, nil).Once()
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			f := newEmailPasswordTestFixture()
			tc.setup(f)

			// WHEN
			err := f.changePasswordUseCase().ChangePasswordWithCurrentPassword(context.Background(), "user-1", "session-1", "wrong-secret", "NewPassword1!")

			// THEN
			require.ErrorIs(t, err, constants.ErrInvalidCredentials)
			f.sessionSvc.AssertExpectations(t)
			f.userSvc.AssertExpectations(t)
			f.accountSvc.AssertExpectations(t)
			f.passwordSvc.AssertExpectations(t)
			f.passwordSvc.AssertNotCalled(t, "Hash", mock.Anything)
		})
	}
}

func TestChangePasswordWithCurrentPassword_PasswordPolicy(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name        string
		newPassword string
		setup       func(*emailPasswordTestFixture)
		wantErr     error
	}{
		{
			name:        "weak new password",
			newPassword: "short",
			setup: func(f *emailPasswordTestFixture) {
				expectActiveCurrentFlowSession(f)
				expectCurrentFlowUserAndAccount(f, new("oldhash"))
				f.passwordSvc.On("Verify", "old-secret", "oldhash").Return(true).Once()
			},
			wantErr: constants.ErrInvalidPasswordLength,
		},
		{
			name:        "reused new password",
			newPassword: "NewPassword1!",
			setup: func(f *emailPasswordTestFixture) {
				expectActiveCurrentFlowSession(f)
				expectCurrentFlowUserAndAccount(f, new("oldhash"))
				f.passwordSvc.On("Verify", "old-secret", "oldhash").Return(true).Once()
				f.passwordSvc.On("Verify", "NewPassword1!", "oldhash").Return(true).Once()
			},
			wantErr: constants.ErrPasswordReused,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			f := newEmailPasswordTestFixture()
			tc.setup(f)

			// WHEN
			err := f.changePasswordUseCase().ChangePasswordWithCurrentPassword(context.Background(), "user-1", "session-1", "old-secret", tc.newPassword)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			f.sessionSvc.AssertExpectations(t)
			f.accountSvc.AssertExpectations(t)
			f.passwordSvc.AssertExpectations(t)
			f.passwordSvc.AssertNotCalled(t, "Hash", mock.Anything)
			f.accountSvc.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
		})
	}
}

func TestChangePasswordWithCurrentPassword_Success(t *testing.T) {
	t.Parallel()

	// GIVEN
	f := newEmailPasswordTestFixture()
	logger := new(internaltests.RecordingLogger)
	expectActiveCurrentFlowSession(f)
	expectCurrentFlowUserAndAccount(f, new("oldhash"))
	f.passwordSvc.On("Verify", "old-secret", "oldhash").Return(true).Once()
	f.passwordSvc.On("Verify", "NewPassword1!", "oldhash").Return(false).Once()
	f.passwordSvc.On("Hash", "NewPassword1!").Return("newhash", nil).Once()
	var updatedPassword *string
	f.accountSvc.On("Update", mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) {
			updatedPassword = args.Get(1).(*models.Account).Password
		}).
		Return(&models.Account{ID: "account-1"}, nil).Once()
	f.sessionSvc.On("DeleteAllByUserIDExcept", mock.Anything, "user-1", "session-1").Return(nil).Once()
	f.verificationSvc.On("DeleteByUserIDAndType", mock.Anything, "user-1", models.TypePasswordResetRequest).Return(nil).Once()
	published := make(chan models.Event, 1)
	f.eventBus.On("Publish", mock.Anything).
		Run(func(args mock.Arguments) { published <- args.Get(0).(models.Event) }).
		Return(nil).Once()
	f.pluginConfig.SendChangedPasswordEmail = func(types.SendChangedPasswordEmailParams, *models.RequestContext) error {
		return nil
	}
	uc := NewChangePasswordUseCase(f.globalConfig, logger, f.pluginConfig, f.userSvc, f.accountSvc, f.sessionSvc, f.verificationSvc, f.tokenSvc, f.passwordSvc, f.mailerSvc, f.eventBus, f.tmplMgr, f.hooksExecutor)

	// WHEN
	err := uc.ChangePasswordWithCurrentPassword(context.Background(), "user-1", "session-1", "old-secret", "NewPassword1!")

	// THEN
	require.NoError(t, err)
	require.NotNil(t, updatedPassword)
	require.Equal(t, "newhash", *updatedPassword)
	select {
	case event := <-published:
		require.Equal(t, constants.EventUserChangedPassword, event.Type)
		require.Equal(t, "current_password", event.Metadata["flow"])
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for password changed event")
	}
	f.sessionSvc.AssertExpectations(t)
	f.verificationSvc.AssertExpectations(t)
	f.accountSvc.AssertExpectations(t)
	f.passwordSvc.AssertExpectations(t)
	f.eventBus.AssertExpectations(t)
	f.mailerSvc.AssertNumberOfCalls(t, "SendEmail", 0)
}

func TestChangePasswordWithCurrentPassword_PostCommitFailuresStillSucceed(t *testing.T) {
	t.Parallel()

	errBackend := errors.New("db down")

	testCases := []struct {
		name            string
		revokeErr       error
		cleanupErr      error
		afterHookErr    bool
		wantLogContains string
	}{
		{
			name:            "session revocation failure is logged",
			revokeErr:       errBackend,
			wantLogContains: "failed to revoke other sessions after password change",
		},
		{
			name:            "reset token cleanup failure is logged",
			cleanupErr:      errBackend,
			wantLogContains: "failed to delete password reset tokens after password change",
		},
		{
			name:         "after change password hook failure does not fail the change",
			afterHookErr: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			f := newEmailPasswordTestFixture()
			logger := new(internaltests.RecordingLogger)
			expectActiveCurrentFlowSession(f)
			expectCurrentFlowUserAndAccount(f, new("oldhash"))
			f.passwordSvc.On("Verify", "old-secret", "oldhash").Return(true).Once()
			f.passwordSvc.On("Verify", "NewPassword1!", "oldhash").Return(false).Once()
			f.passwordSvc.On("Hash", "NewPassword1!").Return("newhash", nil).Once()
			f.accountSvc.On("Update", mock.Anything, mock.Anything).Return(&models.Account{ID: "account-1"}, nil).Once()
			f.sessionSvc.On("DeleteAllByUserIDExcept", mock.Anything, "user-1", "session-1").Return(tc.revokeErr).Once()
			f.verificationSvc.On("DeleteByUserIDAndType", mock.Anything, "user-1", models.TypePasswordResetRequest).Return(tc.cleanupErr).Once()
			f.eventBus.On("Publish", mock.Anything).Return(nil).Maybe()
			if tc.afterHookErr {
				f.hooksExecutor = services.NewServiceHookExecutor(&types.EmailPasswordServiceHooksConfig{
					PasswordChange: &types.PasswordChangeServiceHooksConfig{
						AfterChangePassword: func(ctx context.Context, user *models.User) error {
							return errors.New("hook failed")
						},
					},
				}, f.logger, nil, nil)
			}
			f.pluginConfig.SendChangedPasswordEmail = func(types.SendChangedPasswordEmailParams, *models.RequestContext) error {
				return nil
			}
			uc := NewChangePasswordUseCase(f.globalConfig, logger, f.pluginConfig, f.userSvc, f.accountSvc, f.sessionSvc, f.verificationSvc, f.tokenSvc, f.passwordSvc, f.mailerSvc, f.eventBus, f.tmplMgr, f.hooksExecutor)

			// WHEN
			err := uc.ChangePasswordWithCurrentPassword(context.Background(), "user-1", "session-1", "old-secret", "NewPassword1!")

			// THEN
			require.NoError(t, err)
			if tc.wantLogContains != "" {
				require.Contains(t, strings.Join(logger.ErrorCalls, "\n"), tc.wantLogContains)
			}
			f.sessionSvc.AssertExpectations(t)
			f.verificationSvc.AssertExpectations(t)
			f.accountSvc.AssertExpectations(t)
			f.passwordSvc.AssertExpectations(t)
		})
	}
}

func TestChangePasswordWithCurrentPassword_BeforeHookRejects(t *testing.T) {
	t.Parallel()

	// GIVEN
	f := newEmailPasswordTestFixture()
	expectActiveCurrentFlowSession(f)
	expectCurrentFlowUserAndAccount(f, new("oldhash"))
	f.passwordSvc.On("Verify", "old-secret", "oldhash").Return(true).Once()
	f.passwordSvc.On("Verify", "NewPassword1!", "oldhash").Return(false).Once()
	f.hooksExecutor = services.NewServiceHookExecutor(&types.EmailPasswordServiceHooksConfig{
		PasswordChange: &types.PasswordChangeServiceHooksConfig{
			BeforeChangePassword: func(ctx context.Context, user *models.User, newPassword string) error {
				return errors.New("blocked by hook")
			},
		},
	}, f.logger, nil, nil)

	// WHEN
	err := f.changePasswordUseCase().ChangePasswordWithCurrentPassword(context.Background(), "user-1", "session-1", "old-secret", "NewPassword1!")

	// THEN
	require.ErrorContains(t, err, "blocked by hook")
	f.accountSvc.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
	f.sessionSvc.AssertExpectations(t)
	f.passwordSvc.AssertExpectations(t)
}

func TestChangePasswordUseCase_TokenFlowReusedPassword(t *testing.T) {
	t.Parallel()

	// GIVEN
	f := newEmailPasswordTestFixture()
	expectPasswordFlowToken(f, passwordFlowVerification(), nil)
	f.userSvc.On("GetByID", mock.Anything, "user-1").Return(&models.User{ID: "user-1", Email: "test@example.com"}, nil).Once()
	f.accountSvc.On("GetByUserIDAndProvider", mock.Anything, "user-1", models.AuthProviderEmail.String()).Return(&models.Account{
		ID: "account-1", UserID: "user-1", Password: new("oldhash"),
	}, nil).Once()
	f.passwordSvc.On("Verify", "NewPassword1!", "oldhash").Return(true).Once()

	// WHEN
	err := f.changePasswordUseCase().ChangePassword(context.Background(), "token-123", "NewPassword1!")

	// THEN
	require.ErrorIs(t, err, constants.ErrPasswordReused)
	f.passwordSvc.AssertExpectations(t)
	f.passwordSvc.AssertNotCalled(t, "Hash", mock.Anything)
	f.accountSvc.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
}

func TestChangePasswordUseCase_TokenFlowEventFlowMetadata(t *testing.T) {
	t.Parallel()

	// GIVEN
	f := newEmailPasswordTestFixture()
	expectPasswordFlowToken(f, passwordFlowVerification(), nil)
	expectPasswordFlowOwnerAndAccount(f)
	f.passwordSvc.On("Hash", "NewPassword1!").Return("hashed-password", nil).Once()
	f.accountSvc.On("Update", mock.Anything, mock.Anything).Return(&models.Account{ID: "account-1"}, nil).Once()
	f.verificationSvc.On("Delete", mock.Anything, "verif-1").Return(nil).Once()
	published := make(chan models.Event, 1)
	f.eventBus.On("Publish", mock.Anything).
		Run(func(args mock.Arguments) { published <- args.Get(0).(models.Event) }).
		Return(nil).Once()
	f.pluginConfig.SendChangedPasswordEmail = func(types.SendChangedPasswordEmailParams, *models.RequestContext) error {
		return nil
	}

	// WHEN
	err := f.changePasswordUseCase().ChangePassword(context.Background(), "token-123", "NewPassword1!")

	// THEN
	require.NoError(t, err)
	select {
	case event := <-published:
		require.Equal(t, "token", event.Metadata["flow"])
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for password changed event")
	}
	f.eventBus.AssertExpectations(t)
}

func TestChangePasswordWithCurrentPassword_PreservesSurroundingSpacesThroughSignIn(t *testing.T) {
	t.Parallel()

	// GIVEN
	f := newEmailPasswordTestFixture()
	newPassword := "  NewPassword1!  "
	expectActiveCurrentFlowSession(f)
	expectCurrentFlowUserAndAccount(f, new("oldhash"))
	f.passwordSvc.On("Verify", "old-secret", "oldhash").Return(true).Once()
	f.passwordSvc.On("Verify", newPassword, "oldhash").Return(false).Once()
	f.passwordSvc.On("Hash", newPassword).Return("newhash", nil).Once()
	f.accountSvc.On("Update", mock.Anything, mock.Anything).Return(&models.Account{ID: "account-1"}, nil).Once()
	f.sessionSvc.On("DeleteAllByUserIDExcept", mock.Anything, "user-1", "session-1").Return(nil).Once()
	f.verificationSvc.On("DeleteByUserIDAndType", mock.Anything, "user-1", models.TypePasswordResetRequest).Return(nil).Once()
	f.eventBus.On("Publish", mock.Anything).Return(nil).Maybe()
	f.accountSvc.On("GetByUserIDAndProvider", mock.Anything, "user-1", models.AuthProviderEmail.String()).
		Return(&models.Account{ID: "account-1", UserID: "user-1", Password: new("newhash")}, nil).Once()
	f.userSvc.On("GetByEmail", mock.Anything, "test@example.com").
		Return(&models.User{ID: "user-1", Email: "test@example.com"}, nil).Once()
	f.passwordSvc.On("Verify", newPassword, "newhash").Return(true).Once()
	f.tokenSvc.On("Generate").Return("session-token", nil).Once()
	f.tokenSvc.On("Hash", "session-token").Return("hashed-session-token").Once()
	f.sessionSvc.On("Create", mock.Anything, "user-1", "hashed-session-token", (*string)(nil), (*string)(nil), time.Hour).
		Return(&models.Session{ID: "session-2"}, nil).Once()
	f.pluginConfig.SendChangedPasswordEmail = func(types.SendChangedPasswordEmailParams, *models.RequestContext) error {
		return nil
	}

	request := types.SignInRequest{Email: "test@example.com", Password: newPassword}
	require.NoError(t, request.Validate())

	// WHEN
	err := f.changePasswordUseCase().ChangePasswordWithCurrentPassword(context.Background(), "user-1", "session-1", "old-secret", newPassword)
	require.NoError(t, err)

	result, err := f.signInUseCase().SignIn(context.Background(), request.Email, request.Password, nil, nil, nil)

	// THEN
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, "session-2", result.Session.ID)
	f.passwordSvc.AssertExpectations(t)
	f.accountSvc.AssertExpectations(t)
}

func TestChangePasswordWithCurrentPassword_LookupFailures(t *testing.T) {
	t.Parallel()

	errLookup := errors.New("lookup failed")

	testCases := []struct {
		name  string
		setup func(*emailPasswordTestFixture)
	}{
		{
			name: "user lookup error",
			setup: func(f *emailPasswordTestFixture) {
				expectActiveCurrentFlowSession(f)
				f.userSvc.On("GetByID", mock.Anything, "user-1").Return(nil, errLookup).Once()
			},
		},
		{
			name: "account lookup error",
			setup: func(f *emailPasswordTestFixture) {
				expectActiveCurrentFlowSession(f)
				f.userSvc.On("GetByID", mock.Anything, "user-1").
					Return(&models.User{ID: "user-1", Email: "test@example.com"}, nil).Once()
				f.accountSvc.On("GetByUserIDAndProvider", mock.Anything, "user-1", models.AuthProviderEmail.String()).
					Return(nil, errLookup).Once()
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			f := newEmailPasswordTestFixture()
			tc.setup(f)

			// WHEN
			err := f.changePasswordUseCase().ChangePasswordWithCurrentPassword(context.Background(), "user-1", "session-1", "old-secret", "NewPassword1!")

			// THEN
			require.ErrorIs(t, err, errLookup)
			f.sessionSvc.AssertExpectations(t)
			f.userSvc.AssertExpectations(t)
			f.accountSvc.AssertExpectations(t)
			f.passwordSvc.AssertNotCalled(t, "Verify", mock.Anything, mock.Anything)
		})
	}
}
