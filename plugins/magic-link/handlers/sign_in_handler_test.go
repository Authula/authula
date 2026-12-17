package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	internaltests "github.com/Authula/authula/internal/tests"
	"github.com/Authula/authula/models"
	magicconstants "github.com/Authula/authula/plugins/magic-link/constants"
	plugintests "github.com/Authula/authula/plugins/magic-link/tests"
	"github.com/Authula/authula/plugins/magic-link/types"
)

var errMockSignInDatabase = errors.New("database error")

type signInHandlerFixture struct {
	handler *SignInHandler
	useCase *plugintests.MockSignInUseCase
}

func newSignInHandlerFixture(t *testing.T) *signInHandlerFixture {
	t.Helper()

	fixture := &signInHandlerFixture{useCase: new(plugintests.MockSignInUseCase)}
	fixture.handler = &SignInHandler{UseCase: fixture.useCase}

	t.Cleanup(func() {
		fixture.useCase.AssertExpectations(t)
	})

	return fixture
}

func (f *signInHandlerFixture) expectSignIn(email string, result *types.MagicLinkSignInResult, err error) {
	f.useCase.On("SignIn", mock.Anything, (*string)(nil), email, (*string)(nil)).Return(result, err).Once()
}

func TestSignInHandler(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name          string
		requestBody   []byte
		actor         *models.Actor
		useCaseErr    error
		expectUseCase bool
		wantStatus    int
		wantMessage   string
	}{
		{
			name:          "valid request returns the generic success response",
			requestBody:   internaltests.MarshalToJSON(t, types.MagicLinkSignInRequest{Email: "test@example.com"}),
			expectUseCase: true,
			wantStatus:    http.StatusOK,
			wantMessage:   "if an account exists for this email, a magic link has been sent.",
		},
		{
			name:          "password credential refusal returns the identical generic success response",
			requestBody:   internaltests.MarshalToJSON(t, types.MagicLinkSignInRequest{Email: "test@example.com"}),
			useCaseErr:    magicconstants.ErrAccountHasPasswordCredential,
			expectUseCase: true,
			wantStatus:    http.StatusOK,
			wantMessage:   "if an account exists for this email, a magic link has been sent.",
		},
		{
			name:        "invalid json",
			requestBody: []byte("{invalid"),
			wantStatus:  http.StatusUnprocessableEntity,
			wantMessage: "invalid character 'i' looking for beginning of object key string",
		},
		{
			name:          "use case error returns bad request",
			requestBody:   internaltests.MarshalToJSON(t, types.MagicLinkSignInRequest{Email: "test@example.com"}),
			useCaseErr:    errMockSignInDatabase,
			expectUseCase: true,
			wantStatus:    http.StatusBadRequest,
			wantMessage:   "database error",
		},
		{
			name:        "already authenticated returns bad request",
			requestBody: internaltests.MarshalToJSON(t, types.MagicLinkSignInRequest{Email: "test@example.com"}),
			actor:       &models.Actor{ID: "user-123", Type: models.ActorUser},
			wantStatus:  http.StatusBadRequest,
			wantMessage: "you're already authenticated.",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newSignInHandlerFixture(t)
			if tc.expectUseCase {
				var result *types.MagicLinkSignInResult
				if tc.useCaseErr == nil {
					result = &types.MagicLinkSignInResult{Token: "token-123"}
				}
				fixture.expectSignIn("test@example.com", result, tc.useCaseErr)
			}

			req, w, reqCtx := internaltests.NewHandlerRequestWithActor(t, http.MethodPost, "/magic-link/sign-in", tc.requestBody, tc.actor)

			// WHEN
			fixture.handler.Handler()(w, req)

			// THEN
			if tc.wantStatus != http.StatusOK {
				assert.True(t, reqCtx.Handled)
			}
			assert.Equal(t, tc.wantStatus, reqCtx.ResponseStatus)

			var resp types.MagicLinkSignInResponse
			require.NoError(t, json.Unmarshal(reqCtx.ResponseBody, &resp))
			assert.Equal(t, tc.wantMessage, resp.Message)
		})
	}
}
