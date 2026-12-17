package usecases

import (
	"context"
	"time"

	"github.com/Authula/authula/models"
	"github.com/Authula/authula/plugins/email-password/constants"
	"github.com/Authula/authula/plugins/email-password/services"
	"github.com/Authula/authula/plugins/email-password/types"
	rootservices "github.com/Authula/authula/services"
	"github.com/Authula/authula/util"
)

type signInUseCase struct {
	GlobalConfig    *models.Config
	PluginConfig    types.EmailPasswordPluginConfig
	Logger          models.Logger
	UserService     rootservices.UserService
	AccountService  rootservices.AccountService
	SessionService  rootservices.SessionService
	TokenService    rootservices.TokenService
	PasswordService rootservices.PasswordService
	EventBus        models.EventBus
	hooks           *services.ServiceHookExecutor
}

func NewSignInUseCase(
	globalConfig *models.Config,
	pluginConfig types.EmailPasswordPluginConfig,
	logger models.Logger,
	userService rootservices.UserService,
	accountService rootservices.AccountService,
	sessionService rootservices.SessionService,
	tokenService rootservices.TokenService,
	passwordService rootservices.PasswordService,
	eventBus models.EventBus,
	hooks ...*services.ServiceHookExecutor,
) SignInUseCase {
	var h *services.ServiceHookExecutor
	if len(hooks) > 0 {
		h = hooks[0]
	}
	return &signInUseCase{GlobalConfig: globalConfig, PluginConfig: pluginConfig, Logger: logger, UserService: userService, AccountService: accountService, SessionService: sessionService, TokenService: tokenService, PasswordService: passwordService, EventBus: eventBus, hooks: h}
}

func (uc *signInUseCase) SignIn(
	ctx context.Context,
	email string,
	password string,
	callbackURL *string,
	ipAddress *string,
	userAgent *string,
) (*types.SignInResult, error) {
	user, err := uc.UserService.GetByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, constants.ErrInvalidCredentials
	}

	if uc.hooks != nil {
		if err := uc.hooks.BeforeSignIn(ctx, user); err != nil {
			return nil, err
		}
	}

	account, err := uc.AccountService.GetByUserIDAndProvider(ctx, user.ID, models.AuthProviderEmail.String())
	if err != nil {
		return nil, err
	}
	if account == nil || account.Password == nil || !uc.PasswordService.Verify(password, *account.Password) {
		return nil, constants.ErrInvalidCredentials
	}

	if uc.PluginConfig.RequireEmailVerification && !user.EmailVerified {
		return nil, constants.ErrEmailNotVerified
	}

	token, err := uc.TokenService.Generate()
	if err != nil {
		uc.Logger.Error("failed to generate session token", "error", err)
		return nil, err
	}

	hashedToken := uc.TokenService.Hash(token)

	newSession, err := uc.SessionService.Create(
		ctx,
		user.ID,
		hashedToken,
		ipAddress,
		userAgent,
		uc.GlobalConfig.Session.ExpiresIn,
	)
	if err != nil {
		uc.Logger.Error("failed to create session", "error", err)
		return nil, err
	}

	if uc.hooks != nil {
		if err := uc.hooks.AfterSignIn(ctx, &types.SignInResult{
			User:         user,
			Session:      newSession,
			SessionToken: token,
		}); err != nil {
			return nil, err
		}
	}

	uc.publishSignedInEvent(user)

	return &types.SignInResult{
		User:         user,
		Session:      newSession,
		SessionToken: token,
	}, nil
}

func (uc *signInUseCase) publishSignedInEvent(user *models.User) {
	util.PublishEventAsync(
		uc.EventBus,
		uc.Logger,
		models.Event{
			ID:        util.GenerateUUID(),
			Type:      constants.EventUserSignedIn,
			Payload:   util.ToMap(user),
			Metadata:  nil,
			Timestamp: time.Now().UTC(),
		},
	)
}

func (uc *signInUseCase) GetSessionByID(ctx context.Context, sessionID string) (*models.Session, error) {
	return uc.SessionService.GetByID(ctx, sessionID)
}

func (uc *signInUseCase) GetUserByID(ctx context.Context, userID string) (*models.User, error) {
	return uc.UserService.GetByID(ctx, userID)
}
