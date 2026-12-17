package usecases

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	emailtmpl "github.com/Authula/authula/core/email/template"
	coreerrors "github.com/Authula/authula/core/errors"
	"github.com/Authula/authula/models"
	"github.com/Authula/authula/plugins/email-password/constants"
	"github.com/Authula/authula/plugins/email-password/types"
)

const (
	changePasswordTestUserID         = "user-1"
	changePasswordTestEmail          = "test@example.com"
	changePasswordTestToken          = "token-123"
	changePasswordTestHashedToken    = "hashed-token"
	changePasswordTestNewPassword    = "NewPassword1!"
	changePasswordTestHashedPassword = "hashed-password"
	changePasswordTestVerificationID = "verif-1"
	changePasswordTestAccountID      = "account-1"
)

func newTestPasswordResetVerification() *models.Verification {
	return &models.Verification{
		ID:        changePasswordTestVerificationID,
		Type:      models.TypePasswordResetRequest,
		UserID:    new(changePasswordTestUserID),
		ExpiresAt: time.Now().Add(time.Hour),
	}
}

func newTestPasswordResetUser() *models.User {
	return &models.User{
		ID:            changePasswordTestUserID,
		Email:         changePasswordTestEmail,
		EmailVerified: false,
	}
}

func newTestPasswordResetAccount() *models.Account {
	return &models.Account{
		ID:        changePasswordTestAccountID,
		UserID:    changePasswordTestUserID,
		AccountID: changePasswordTestEmail,
		Password:  new("old-password-hash"),
	}
}

func (f *emailPasswordTestFixture) changePasswordUseCaseWithLogger(logger models.Logger) ChangePasswordUseCase {
	return NewChangePasswordUseCase(f.globalConfig, logger, f.pluginConfig, f.userSvc, f.accountSvc, f.sessionSvc, f.verificationSvc, f.tokenSvc, f.passwordSvc, f.mailerSvc, f.eventBus, f.tmplMgr, f.hooksExecutor)
}

func (f *emailPasswordTestFixture) expectResetTokenLookup(verification *models.Verification, err error) {
	f.tokenSvc.On("Hash", changePasswordTestToken).Return(changePasswordTestHashedToken).Once()
	f.verificationSvc.On("GetByToken", mock.Anything, changePasswordTestHashedToken).Return(verification, err).Once()
}

func (f *emailPasswordTestFixture) expectResetUserLookup(user *models.User, err error) {
	f.userSvc.On("GetByID", mock.Anything, changePasswordTestUserID).Return(user, err).Once()
}

func (f *emailPasswordTestFixture) expectResetAccountLookup(account *models.Account, err error) {
	f.accountSvc.On("GetByUserIDAndProvider", mock.Anything, changePasswordTestUserID, models.AuthProviderEmail.String()).Return(account, err).Once()
}

func (f *emailPasswordTestFixture) expectResetPasswordHash(hashedPassword string, err error) {
	f.passwordSvc.On("Hash", changePasswordTestNewPassword).Return(hashedPassword, err).Once()
}

func (f *emailPasswordTestFixture) expectResetAccountPasswordUpdate(err error) {
	var updated *models.Account
	if err == nil {
		updated = newTestPasswordResetAccount()
		updated.Password = new(changePasswordTestHashedPassword)
	}
	f.accountSvc.On("Update", mock.Anything, mock.MatchedBy(func(a *models.Account) bool {
		return a.ID == changePasswordTestAccountID && a.Password != nil && *a.Password == changePasswordTestHashedPassword
	})).
		Run(func(args mock.Arguments) {
			f.callOrder = append(f.callOrder, "account.update")
			f.capturedUpdatedAccount = args.Get(1).(*models.Account)
		}).
		Return(updated, err).
		Once()
}

func (f *emailPasswordTestFixture) expectResetUserVerifiedUpdate(err error) {
	var updated *models.User
	if err == nil {
		updated = newTestPasswordResetUser()
		updated.EmailVerified = true
	}
	f.userSvc.On("Update", mock.Anything, mock.MatchedBy(func(u *models.User) bool {
		return u.ID == changePasswordTestUserID && u.EmailVerified
	})).
		Run(func(args mock.Arguments) {
			f.callOrder = append(f.callOrder, "user.update")
			f.capturedUpdatedUser = args.Get(1).(*models.User)
		}).
		Return(updated, err).
		Once()
}

func (f *emailPasswordTestFixture) expectResetSessionsRevoked(err error) {
	f.sessionSvc.On("DeleteAllByUserID", mock.Anything, changePasswordTestUserID).
		Run(func(mock.Arguments) {
			f.callOrder = append(f.callOrder, "session.deleteAllByUserID")
		}).
		Return(err).
		Once()
}

func (f *emailPasswordTestFixture) expectResetTokenDeleted(err error) {
	f.verificationSvc.On("Delete", mock.Anything, changePasswordTestVerificationID).
		Run(func(mock.Arguments) {
			f.callOrder = append(f.callOrder, "verification.delete")
		}).
		Return(err).
		Once()
}

func (f *emailPasswordTestFixture) expectResetLookups() {
	f.expectResetTokenLookup(newTestPasswordResetVerification(), nil)
	f.expectResetUserLookup(newTestPasswordResetUser(), nil)
	f.expectResetAccountLookup(newTestPasswordResetAccount(), nil)
}

func (f *emailPasswordTestFixture) expectChangedPasswordNotificationsMaybe() {
	f.eventBus.On("Publish", mock.Anything).Return(nil).Maybe()
	f.mailerSvc.On("SendEmail", mock.Anything, changePasswordTestEmail, "Your password has been changed", mock.Anything, mock.Anything).Return(nil).Maybe()
}

func (f *emailPasswordTestFixture) expectSuccessfulPasswordReset() {
	f.expectResetLookups()
	f.expectResetPasswordHash(changePasswordTestHashedPassword, nil)
	f.expectResetAccountPasswordUpdate(nil)
	f.expectResetUserVerifiedUpdate(nil)
	f.expectResetSessionsRevoked(nil)
	f.expectResetTokenDeleted(nil)
	f.expectChangedPasswordNotificationsMaybe()
}

func TestChangePasswordUseCase_ChangePassword_InvalidLength(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		password string
		wantErr  error
	}{
		{name: "rejects password shorter than minimum length", password: "short", wantErr: constants.ErrInvalidPasswordLength},
		{name: "rejects password longer than maximum length", password: strings.Repeat("a", 129), wantErr: constants.ErrInvalidPasswordLength},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newEmailPasswordTestFixtureWithCleanup(t)

			// WHEN
			err := fixture.changePasswordUseCase().ChangePassword(context.Background(), changePasswordTestToken, tc.password)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

func TestChangePasswordUseCase_ChangePassword_TokenVerification(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		lookupErr error
		expired   bool
		wrongType bool
		missing   bool
		wantErr   error
	}{
		{name: "rejects token when verification not found", lookupErr: coreerrors.ErrVerificationNotFound, wantErr: constants.ErrInvalidOrExpiredToken},
		{name: "returns unexpected token lookup error", lookupErr: errPasswordFlowBackend, wantErr: errPasswordFlowBackend},
		{name: "rejects missing verification", missing: true, wantErr: constants.ErrInvalidOrExpiredToken},
		{name: "rejects expired verification", expired: true, wantErr: constants.ErrInvalidOrExpiredToken},
		{name: "rejects verification of wrong type", wrongType: true, wantErr: constants.ErrInvalidOrExpiredToken},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newEmailPasswordTestFixtureWithCleanup(t)
			var verification *models.Verification
			switch {
			case tc.missing:
				verification = nil
			case tc.expired:
				verification = newTestPasswordResetVerification()
				verification.ExpiresAt = time.Now().Add(-time.Hour)
			case tc.wrongType:
				verification = newTestPasswordResetVerification()
				verification.Type = models.TypeEmailResetRequest
			default:
				verification = newTestPasswordResetVerification()
			}
			fixture.expectResetTokenLookup(verification, tc.lookupErr)

			// WHEN
			err := fixture.changePasswordUseCase().ChangePassword(context.Background(), changePasswordTestToken, changePasswordTestNewPassword)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			fixture.userSvc.AssertNotCalled(t, "GetByID", mock.Anything, mock.Anything)
			fixture.verificationSvc.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
		})
	}
}

func TestChangePasswordUseCase_ChangePassword_LookupAndHashErrors(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name    string
		stage   string
		wantErr error
	}{
		{name: "returns user lookup error", stage: "user-error", wantErr: errPasswordFlowBackend},
		{name: "rejects missing user", stage: "missing-user", wantErr: constants.ErrUserNotFound},
		{name: "returns account lookup error", stage: "account-error", wantErr: errPasswordFlowBackend},
		{name: "rejects missing account", stage: "missing-account", wantErr: constants.ErrAccountNotFound},
		{name: "returns password hash error", stage: "hash-error", wantErr: errPasswordFlowBackend},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newEmailPasswordTestFixtureWithCleanup(t)
			fixture.expectResetTokenLookup(newTestPasswordResetVerification(), nil)
			switch tc.stage {
			case "user-error":
				fixture.expectResetUserLookup(nil, errPasswordFlowBackend)
			case "missing-user":
				fixture.expectResetUserLookup(nil, nil)
			case "account-error":
				fixture.expectResetUserLookup(newTestPasswordResetUser(), nil)
				fixture.expectResetAccountLookup(nil, errPasswordFlowBackend)
			case "missing-account":
				fixture.expectResetUserLookup(newTestPasswordResetUser(), nil)
				fixture.expectResetAccountLookup(nil, nil)
			case "hash-error":
				fixture.expectResetUserLookup(newTestPasswordResetUser(), nil)
				fixture.expectResetAccountLookup(newTestPasswordResetAccount(), nil)
				fixture.expectResetPasswordHash("", errPasswordFlowBackend)
			}

			// WHEN
			err := fixture.changePasswordUseCase().ChangePassword(context.Background(), changePasswordTestToken, changePasswordTestNewPassword)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			fixture.verificationSvc.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
			fixture.sessionSvc.AssertNotCalled(t, "DeleteAllByUserID", mock.Anything, mock.Anything)
		})
	}
}

func TestChangePasswordUseCase_ChangePassword_DownstreamFailures(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		failStage string
		wantErr   error
	}{
		{name: "account update failure stops before user update and token delete", failStage: "account-update", wantErr: errPasswordFlowBackend},
		{name: "user update failure stops before session revoke and token delete", failStage: "user-update", wantErr: errPasswordFlowBackend},
		{name: "session revoke failure leaves reset token valid for retry", failStage: "session-revoke", wantErr: errPasswordFlowBackend},
		{name: "verification delete failure is returned", failStage: "token-delete", wantErr: errPasswordFlowBackend},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newEmailPasswordTestFixtureWithCleanup(t)
			fixture.expectResetLookups()
			fixture.expectResetPasswordHash(changePasswordTestHashedPassword, nil)
			switch tc.failStage {
			case "account-update":
				fixture.expectResetAccountPasswordUpdate(errPasswordFlowBackend)
			case "user-update":
				fixture.expectResetAccountPasswordUpdate(nil)
				fixture.expectResetUserVerifiedUpdate(errPasswordFlowBackend)
			case "session-revoke":
				fixture.expectResetAccountPasswordUpdate(nil)
				fixture.expectResetUserVerifiedUpdate(nil)
				fixture.expectResetSessionsRevoked(errPasswordFlowBackend)
			case "token-delete":
				fixture.expectResetAccountPasswordUpdate(nil)
				fixture.expectResetUserVerifiedUpdate(nil)
				fixture.expectResetSessionsRevoked(nil)
				fixture.expectResetTokenDeleted(errPasswordFlowBackend)
			}

			// WHEN
			err := fixture.changePasswordUseCase().ChangePassword(context.Background(), changePasswordTestToken, changePasswordTestNewPassword)

			// THEN
			require.ErrorIs(t, err, tc.wantErr)
			if tc.failStage == "account-update" {
				fixture.userSvc.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
				fixture.sessionSvc.AssertNotCalled(t, "DeleteAllByUserID", mock.Anything, mock.Anything)
				fixture.verificationSvc.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
			}
			if tc.failStage == "user-update" {
				require.NotNil(t, fixture.capturedUpdatedAccount)
				assert.Equal(t, changePasswordTestHashedPassword, *fixture.capturedUpdatedAccount.Password)
				fixture.sessionSvc.AssertNotCalled(t, "DeleteAllByUserID", mock.Anything, mock.Anything)
				fixture.verificationSvc.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
			}
			if tc.failStage == "session-revoke" {
				require.NotNil(t, fixture.capturedUpdatedAccount)
				assert.Equal(t, changePasswordTestHashedPassword, *fixture.capturedUpdatedAccount.Password)
				require.NotNil(t, fixture.capturedUpdatedUser)
				assert.True(t, fixture.capturedUpdatedUser.EmailVerified)
				fixture.verificationSvc.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
			}
			if tc.failStage == "token-delete" {
				assert.Equal(t, []string{"account.update", "user.update", "session.deleteAllByUserID", "verification.delete"}, fixture.callOrder)
			}
		})
	}
}

func TestChangePasswordUseCase_ChangePassword_Success(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newEmailPasswordTestFixtureWithCleanup(t)
	fixture.expectSuccessfulPasswordReset()

	// WHEN
	err := fixture.changePasswordUseCase().ChangePassword(context.Background(), changePasswordTestToken, changePasswordTestNewPassword)

	// THEN
	require.NoError(t, err)
	require.NotNil(t, fixture.capturedUpdatedAccount)
	assert.Equal(t, changePasswordTestAccountID, fixture.capturedUpdatedAccount.ID)
	assert.Equal(t, changePasswordTestHashedPassword, *fixture.capturedUpdatedAccount.Password)
	require.NotNil(t, fixture.capturedUpdatedUser)
	assert.Equal(t, changePasswordTestUserID, fixture.capturedUpdatedUser.ID)
	assert.True(t, fixture.capturedUpdatedUser.EmailVerified)
	assert.Equal(t, []string{"account.update", "user.update", "session.deleteAllByUserID", "verification.delete"}, fixture.callOrder)
}

func TestChangePasswordUseCase_ChangePassword_CallbackSuccessSkipsMailer(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newEmailPasswordTestFixtureWithCleanup(t)
	var callbackEmail string
	var callbackVerified bool
	fixture.pluginConfig.SendChangedPasswordEmail = func(params types.SendChangedPasswordEmailParams, _ *models.RequestContext) error {
		callbackEmail = params.User.Email
		callbackVerified = params.User.EmailVerified
		return nil
	}
	fixture.expectResetLookups()
	fixture.expectResetPasswordHash(changePasswordTestHashedPassword, nil)
	fixture.expectResetAccountPasswordUpdate(nil)
	fixture.expectResetUserVerifiedUpdate(nil)
	fixture.expectResetSessionsRevoked(nil)
	fixture.expectResetTokenDeleted(nil)
	fixture.eventBus.On("Publish", mock.Anything).Return(nil).Maybe()

	// WHEN
	err := fixture.changePasswordUseCase().ChangePassword(context.Background(), changePasswordTestToken, changePasswordTestNewPassword)

	// THEN
	require.NoError(t, err)
	assert.Equal(t, changePasswordTestEmail, callbackEmail)
	assert.True(t, callbackVerified)
	fixture.mailerSvc.AssertNumberOfCalls(t, "SendEmail", 0)
}

func TestChangePasswordUseCase_ChangePassword_CallbackFailureFallsBackToMailer(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newEmailPasswordTestFixtureWithCleanup(t)
	logger := newPasswordFlowLogger()
	sent := make(chan struct{}, 1)
	fixture.pluginConfig.SendChangedPasswordEmail = func(types.SendChangedPasswordEmailParams, *models.RequestContext) error {
		return errPasswordFlowBackend
	}
	fixture.expectResetLookups()
	fixture.expectResetPasswordHash(changePasswordTestHashedPassword, nil)
	fixture.expectResetAccountPasswordUpdate(nil)
	fixture.expectResetUserVerifiedUpdate(nil)
	fixture.expectResetSessionsRevoked(nil)
	fixture.expectResetTokenDeleted(nil)
	fixture.eventBus.On("Publish", mock.Anything).Return(nil).Maybe()
	fixture.mailerSvc.On("SendEmail", mock.Anything, changePasswordTestEmail, "Your password has been changed", mock.Anything, mock.Anything).
		Run(func(mock.Arguments) { close(sent) }).
		Return(nil).
		Once()

	// WHEN
	err := fixture.changePasswordUseCaseWithLogger(logger).ChangePassword(context.Background(), changePasswordTestToken, changePasswordTestNewPassword)

	// THEN
	require.NoError(t, err)
	waitForPasswordFlowSignal(t, sent, "changed password email")
	assert.Contains(t, strings.Join(logger.messages(), "\n"), "failed to send changed password email via plugin callback")
}

func TestChangePasswordUseCase_ChangePassword_BackgroundMailerFailureIsLogged(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newEmailPasswordTestFixtureWithCleanup(t)
	logger := newPasswordFlowLogger()
	fixture.expectResetLookups()
	fixture.expectResetPasswordHash(changePasswordTestHashedPassword, nil)
	fixture.expectResetAccountPasswordUpdate(nil)
	fixture.expectResetUserVerifiedUpdate(nil)
	fixture.expectResetSessionsRevoked(nil)
	fixture.expectResetTokenDeleted(nil)
	fixture.eventBus.On("Publish", mock.Anything).Return(nil).Maybe()
	fixture.mailerSvc.On("SendEmail", mock.Anything, changePasswordTestEmail, "Your password has been changed", mock.Anything, mock.Anything).
		Return(errPasswordFlowBackend).
		Once()

	// WHEN
	err := fixture.changePasswordUseCaseWithLogger(logger).ChangePassword(context.Background(), changePasswordTestToken, changePasswordTestNewPassword)

	// THEN
	require.NoError(t, err)
	waitForPasswordFlowSignal(t, logger.done, "background send error")
	assert.Contains(t, strings.Join(logger.messages(), "\n"), "failed to send changed password email via built-in email service")
}

func TestChangePasswordUseCase_SendChangedPasswordEmail_Success(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newEmailPasswordTestFixtureWithCleanup(t)
	fixture.mailerSvc.On("SendEmail", mock.Anything, changePasswordTestEmail, "Your password has been changed", mock.Anything, mock.Anything).Return(nil).Once()
	uc := fixture.changePasswordUseCaseWithLogger(fixture.logger).(*changePasswordUseCase)

	// WHEN
	err := uc.sendChangedPasswordEmail(context.Background(), &models.User{ID: changePasswordTestUserID, Email: changePasswordTestEmail})

	// THEN
	require.NoError(t, err)
}

func TestChangePasswordUseCase_SendChangedPasswordEmail_RenderFailure(t *testing.T) {
	t.Parallel()

	// GIVEN
	fixture := newEmailPasswordTestFixtureWithCleanup(t)
	logger := newPasswordFlowLogger()
	fixture.tmplMgr = emailtmpl.NewManager()
	uc := fixture.changePasswordUseCaseWithLogger(logger).(*changePasswordUseCase)

	// WHEN
	err := uc.sendChangedPasswordEmail(context.Background(), &models.User{ID: changePasswordTestUserID, Email: changePasswordTestEmail})

	// THEN
	require.ErrorContains(t, err, "not found")
	assert.Contains(t, strings.Join(logger.messages(), "\n"), "failed to render password changed template")
	fixture.mailerSvc.AssertNumberOfCalls(t, "SendEmail", 0)
}
