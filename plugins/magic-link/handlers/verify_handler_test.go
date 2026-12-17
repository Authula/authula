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
	magicconstants "github.com/Authula/authula/plugins/magic-link/constants"
	plugintests "github.com/Authula/authula/plugins/magic-link/tests"
	"github.com/Authula/authula/plugins/magic-link/types"
)

var errMockVerify = errors.New("some error")

type verifyHandlerFixture struct {
	handler *VerifyHandler
	useCase *plugintests.MockVerifyUseCase
}

func newVerifyHandlerFixture(t *testing.T, trustedOrigins []string) *verifyHandlerFixture {
	t.Helper()

	fixture := &verifyHandlerFixture{useCase: new(plugintests.MockVerifyUseCase)}
	fixture.handler = &VerifyHandler{
		UseCase:        fixture.useCase,
		TrustedOrigins: trustedOrigins,
	}

	t.Cleanup(func() {
		fixture.useCase.AssertExpectations(t)
	})

	return fixture
}

func (f *verifyHandlerFixture) expectVerify(token string, exchangeToken string, err error) {
	f.useCase.On("Verify", mock.Anything, token, mock.Anything, mock.Anything).Return(exchangeToken, err).Once()
}

func TestVerifyHandler_Handler(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name            string
		target          string
		trustedHosts    []string
		token           string
		exchangeToken   string
		useCaseErr      error
		expectUseCase   bool
		wantStatus      int
		wantMessage     string
		wantToken       string
		wantRedirectURL string
	}{
		{
			name:            "redirects with code",
			target:          "/magic-link/verify?token=token-123&callback_url=https://app.example.com/welcome",
			trustedHosts:    []string{"https://app.example.com"},
			token:           "token-123",
			exchangeToken:   "token-123",
			expectUseCase:   true,
			wantStatus:      http.StatusFound,
			wantRedirectURL: "https://app.example.com/welcome?token=token-123",
		},
		{
			name:          "returns JSON code",
			target:        "/magic-link/verify?token=abc",
			token:         "abc",
			exchangeToken: "token-123",
			expectUseCase: true,
			wantStatus:    http.StatusOK,
			wantMessage:   "magic link successfully verified",
			wantToken:     "token-123",
		},
		{
			name:        "missing token",
			target:      "/magic-link/verify",
			wantStatus:  http.StatusBadRequest,
			wantMessage: "token is required",
		},
		{
			name:          "invalid callback url",
			target:        "/magic-link/verify?token=abc&callback_url=ht!tp://bad+url",
			token:         "abc",
			exchangeToken: "token-123",
			expectUseCase: true,
			wantStatus:    http.StatusBadRequest,
			wantMessage:   "invalid callback_url",
		},
		{
			name:          "untrusted callback url",
			target:        "/magic-link/verify?token=abc&callback_url=https://evil.com",
			trustedHosts:  []string{"https://trusted.com"},
			token:         "abc",
			exchangeToken: "token-123",
			expectUseCase: true,
			wantStatus:    http.StatusBadRequest,
			wantMessage:   "callback_url is not a trusted origin",
		},
		{
			name:          "use case error",
			target:        "/magic-link/verify?token=abc",
			token:         "abc",
			useCaseErr:    errMockVerify,
			expectUseCase: true,
			wantStatus:    http.StatusBadRequest,
			wantMessage:   "some error",
		},
		{
			name:          "password credential refusal returns bad request",
			target:        "/magic-link/verify?token=abc",
			token:         "abc",
			useCaseErr:    magicconstants.ErrAccountHasPasswordCredential,
			expectUseCase: true,
			wantStatus:    http.StatusBadRequest,
			wantMessage:   magicconstants.ErrAccountHasPasswordCredential.Error(),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// GIVEN
			fixture := newVerifyHandlerFixture(t, tc.trustedHosts)
			if tc.expectUseCase {
				fixture.expectVerify(tc.token, tc.exchangeToken, tc.useCaseErr)
			}

			req, w, reqCtx := internaltests.NewHandlerRequestWithActor(t, http.MethodGet, tc.target, nil, nil)

			// WHEN
			fixture.handler.Handler()(w, req)

			// THEN
			assert.Equal(t, tc.wantStatus, reqCtx.ResponseStatus)
			if tc.wantRedirectURL != "" {
				assert.Equal(t, tc.wantRedirectURL, reqCtx.RedirectURL)
				assert.True(t, reqCtx.Handled)
				return
			}

			var messageResp struct {
				Message string `json:"message"`
			}
			require.NoError(t, json.Unmarshal(reqCtx.ResponseBody, &messageResp))
			assert.Equal(t, tc.wantMessage, messageResp.Message)

			if tc.wantToken != "" {
				var resp types.MagicLinkVerifyResponse
				require.NoError(t, json.Unmarshal(reqCtx.ResponseBody, &resp))
				assert.Equal(t, tc.wantToken, resp.Token)
			}
		})
	}
}
