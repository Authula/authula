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

var errMockExchange = errors.New("exchange failed")

type exchangeHandlerFixture struct {
	handler    *ExchangeHandler
	useCase    *plugintests.MockExchangeUseCase
	capturedIP *string
	capturedUA *string
}

func newExchangeHandlerFixture(t *testing.T) *exchangeHandlerFixture {
	t.Helper()

	fixture := &exchangeHandlerFixture{useCase: new(plugintests.MockExchangeUseCase)}
	fixture.handler = &ExchangeHandler{UseCase: fixture.useCase}

	t.Cleanup(func() {
		fixture.useCase.AssertExpectations(t)
	})

	return fixture
}

func (f *exchangeHandlerFixture) expectExchange(token string, result *types.MagicLinkExchangeResult, err error) {
	f.useCase.On("Exchange", mock.Anything, token, mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) {
			f.capturedIP, _ = args.Get(2).(*string)
			f.capturedUA, _ = args.Get(3).(*string)
		}).
		Return(result, err).
		Once()
}

func successExchangeResult() *types.MagicLinkExchangeResult {
	return &types.MagicLinkExchangeResult{
		User:         &models.User{ID: "user-123", Email: "user@example.com"},
		Session:      &models.Session{ID: "sess-456", UserID: "user-123"},
		SessionToken: "session-token",
	}
}

func TestExchangeHandler(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name          string
		body          []byte
		actor         *models.Actor
		useCaseErr    error
		expectUseCase bool
		wantStatus    int
		wantMessage   string
		wantSession   bool
		wantMetadata  bool
	}{
		{
			name:          "success sets session context",
			body:          internaltests.MarshalToJSON(t, types.MagicLinkExchangeRequest{Token: "token-123"}),
			expectUseCase: true,
			wantStatus:    http.StatusOK,
			wantSession:   true,
		},
		{
			name:        "missing token",
			body:        []byte("{}"),
			wantStatus:  http.StatusUnprocessableEntity,
			wantMessage: "token is required",
		},
		{
			name:        "invalid json",
			body:        []byte("{invalid"),
			wantStatus:  http.StatusUnprocessableEntity,
			wantMessage: "invalid character 'i' looking for beginning of object key string",
		},
		{
			name:          "use case error",
			body:          internaltests.MarshalToJSON(t, types.MagicLinkExchangeRequest{Token: "token-123"}),
			useCaseErr:    errMockExchange,
			expectUseCase: true,
			wantStatus:    http.StatusBadRequest,
			wantMessage:   "exchange failed",
		},
		{
			name:          "password credential refusal returns bad request without a session",
			body:          internaltests.MarshalToJSON(t, types.MagicLinkExchangeRequest{Token: "token-123"}),
			useCaseErr:    magicconstants.ErrAccountHasPasswordCredential,
			expectUseCase: true,
			wantStatus:    http.StatusBadRequest,
			wantMessage:   magicconstants.ErrAccountHasPasswordCredential.Error(),
		},
		{
			name:          "passes request metadata to use case",
			body:          internaltests.MarshalToJSON(t, types.MagicLinkExchangeRequest{Token: "token-123"}),
			expectUseCase: true,
			wantStatus:    http.StatusOK,
			wantSession:   true,
			wantMetadata:  true,
		},
		{
			name:        "already authenticated returns bad request",
			body:        internaltests.MarshalToJSON(t, types.MagicLinkExchangeRequest{Token: "token-123"}),
			actor:       &models.Actor{ID: "user-123", Type: models.ActorUser},
			wantStatus:  http.StatusBadRequest,
			wantMessage: "you're already authenticated.",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newExchangeHandlerFixture(t)
			if tc.expectUseCase {
				var result *types.MagicLinkExchangeResult
				if tc.useCaseErr == nil {
					result = successExchangeResult()
				}
				fixture.expectExchange("token-123", result, tc.useCaseErr)
			}

			req, w, reqCtx := internaltests.NewHandlerRequestWithActor(t, http.MethodPost, "/magic-link/exchange", tc.body, tc.actor)
			if tc.wantMetadata {
				req.Header.Set("User-Agent", "TestAgent/1.0")
				reqCtx.ClientIP = "127.0.0.1"
			}

			// WHEN
			fixture.handler.Handler()(w, req)

			// THEN
			assert.Equal(t, tc.wantStatus, reqCtx.ResponseStatus)

			if tc.wantSession {
				require.NotNil(t, reqCtx.Actor)
				assert.Equal(t, "user-123", reqCtx.Actor.ID)
				assert.Equal(t, "sess-456", reqCtx.Values[models.ContextSessionID.String()])
				assert.Equal(t, "session-token", reqCtx.Values[models.ContextSessionToken.String()])
				assert.Equal(t, true, reqCtx.Values[models.ContextAuthSuccess.String()])

				var resp types.MagicLinkExchangeResponse
				require.NoError(t, json.Unmarshal(reqCtx.ResponseBody, &resp))
				require.NotNil(t, resp.User)
				require.NotNil(t, resp.Session)
				assert.Equal(t, "user-123", resp.User.ID)
				assert.Equal(t, "sess-456", resp.Session.ID)
			} else {
				if tc.actor == nil {
					assert.Nil(t, reqCtx.Actor)
				}
				assert.NotEqual(t, true, reqCtx.Values[models.ContextAuthSuccess.String()])
			}

			if tc.wantMessage != "" {
				var messageResp struct {
					Message string `json:"message"`
				}
				require.NoError(t, json.Unmarshal(reqCtx.ResponseBody, &messageResp))
				assert.Equal(t, tc.wantMessage, messageResp.Message)
			}

			if tc.wantMetadata {
				require.NotNil(t, fixture.capturedIP)
				require.NotNil(t, fixture.capturedUA)
				assert.Equal(t, "127.0.0.1", *fixture.capturedIP)
				assert.Equal(t, "TestAgent/1.0", *fixture.capturedUA)
			}
		})
	}
}
