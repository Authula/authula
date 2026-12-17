package tests

import (
	"context"

	"github.com/Authula/authula/plugins/magic-link/types"
	"github.com/stretchr/testify/mock"
)

// Usecases

type MockSignInUseCase struct {
	mock.Mock
}

func (m *MockSignInUseCase) SignIn(ctx context.Context, name *string, email string, callbackURL *string) (*types.MagicLinkSignInResult, error) {
	args := m.Called(ctx, name, email, callbackURL)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*types.MagicLinkSignInResult), args.Error(1)
}

type MockVerifyUseCase struct {
	mock.Mock
}

func (m *MockVerifyUseCase) Verify(ctx context.Context, token string, ipAddress *string, userAgent *string) (string, error) {
	args := m.Called(ctx, token, ipAddress, userAgent)
	if args.Get(0) == nil {
		return "", args.Error(1)
	}
	return args.String(0), args.Error(1)
}

type MockExchangeUseCase struct {
	mock.Mock
}

func (m *MockExchangeUseCase) Exchange(ctx context.Context, token string, ipAddress *string, userAgent *string) (*types.MagicLinkExchangeResult, error) {
	args := m.Called(ctx, token, ipAddress, userAgent)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*types.MagicLinkExchangeResult), args.Error(1)
}
