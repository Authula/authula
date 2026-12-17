package usecases

import (
	"context"
	"errors"
	"fmt"

	coreerrors "github.com/Authula/authula/core/errors"
	"github.com/Authula/authula/models"
	magicconstants "github.com/Authula/authula/plugins/magic-link/constants"
	"github.com/Authula/authula/plugins/magic-link/types"
	rootservices "github.com/Authula/authula/services"
)

type ExchangeUseCaseImpl struct {
	GlobalConfig        *models.Config
	PluginConfig        *types.MagicLinkPluginConfig
	Logger              models.Logger
	UserService         rootservices.UserService
	AccountService      rootservices.AccountService
	SessionService      rootservices.SessionService
	VerificationService rootservices.VerificationService
	TokenService        rootservices.TokenService
}

func (uc *ExchangeUseCaseImpl) Exchange(
	ctx context.Context,
	token string,
	ipAddress *string,
	userAgent *string,
) (*types.MagicLinkExchangeResult, error) {
	hashedToken := uc.TokenService.Hash(token)
	verification, err := uc.VerificationService.GetByToken(ctx, hashedToken)
	if err != nil {
		if errors.Is(err, coreerrors.ErrVerificationNotFound) {
			return nil, fmt.Errorf("invalid or expired token")
		}
		return nil, err
	}

	if verification == nil || uc.VerificationService.IsExpired(verification) {
		return nil, fmt.Errorf("invalid or expired token")
	}

	if verification.Type != models.TypeMagicLinkExchangeCode {
		return nil, fmt.Errorf("invalid token type")
	}

	user, err := uc.UserService.GetByID(ctx, *verification.UserID)
	if err != nil {
		return nil, err
	}

	if user == nil {
		return nil, fmt.Errorf("user not found")
	}

	hasPassword, err := hasPasswordCredential(ctx, uc.AccountService, user.ID)
	if err != nil {
		return nil, err
	}
	if hasPassword {
		return nil, magicconstants.ErrAccountHasPasswordCredential
	}

	if err := uc.VerificationService.Delete(ctx, verification.ID); err != nil {
		return nil, err
	}

	sessionToken, err := uc.TokenService.Generate()
	if err != nil {
		return nil, err
	}
	hashedSessionToken := uc.TokenService.Hash(sessionToken)
	session, err := uc.SessionService.Create(
		ctx,
		user.ID,
		hashedSessionToken,
		ipAddress,
		userAgent,
		uc.GlobalConfig.Session.ExpiresIn,
	)
	if err != nil {
		return nil, err
	}

	return &types.MagicLinkExchangeResult{
		User:         user,
		Session:      session,
		SessionToken: sessionToken,
	}, nil
}
