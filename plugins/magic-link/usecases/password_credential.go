package usecases

import (
	"context"

	"github.com/Authula/authula/models"
	rootservices "github.com/Authula/authula/services"
)

func hasPasswordCredential(ctx context.Context, accountService rootservices.AccountService, userID string) (bool, error) {
	account, err := accountService.GetByUserIDAndProvider(ctx, userID, models.AuthProviderEmail.String())
	if err != nil {
		return false, err
	}
	return account != nil && account.Password != nil, nil
}
