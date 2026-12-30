package handlers

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	internaltests "github.com/Authula/authula/internal/tests"
	"github.com/Authula/authula/models"
	"github.com/Authula/authula/plugins/email-password/constants"
	plugintests "github.com/Authula/authula/plugins/email-password/tests"
	"github.com/Authula/authula/plugins/email-password/types"
)

func TestChangePasswordHandler(t *testing.T) {
	t.Parallel()

	tokenBody := internaltests.MarshalToJSON(t, types.ChangePasswordRequest{Token: "token", Password: "password123"})
	currentBody := []byte(`{"current_password":"old-secret","new_password":"new-secret"}`)

	tests := []struct {
		name           string
		withContext    bool
		body           []byte
		userID         *string
		sessionID      string
		prepare        func(*plugintests.MockChangePasswordUseCase)
		expectedStatus int
	}{
		{name: "missing_request_context", withContext: false, body: tokenBody, expectedStatus: http.StatusInternalServerError},
		{name: "invalid_json", withContext: true, body: []byte("{"), expectedStatus: http.StatusUnprocessableEntity},
		{
			name: "both credential types rejected before use case", withContext: true,
			body:           []byte(`{"verification_token":"token","current_password":"old-secret","new_password":"new-secret123"}`),
			expectedStatus: http.StatusUnprocessableEntity,
		},
		{
			name: "missing credential rejected before use case", withContext: true,
			body:           []byte(`{"new_password":"new-secret123"}`),
			expectedStatus: http.StatusUnprocessableEntity,
		},
		{
			name: "token flow usecase error", withContext: true, body: tokenBody,
			prepare: func(m *plugintests.MockChangePasswordUseCase) {
				m.On("ChangePassword", mock.Anything, "token", "password123").Return(errors.New("some error")).Once()
			},
			expectedStatus: http.StatusInternalServerError,
		},
		{
			name: "token flow invalid or expired token", withContext: true, body: tokenBody,
			prepare: func(m *plugintests.MockChangePasswordUseCase) {
				m.On("ChangePassword", mock.Anything, "token", "password123").Return(constants.ErrInvalidOrExpiredToken).Once()
			},
			expectedStatus: http.StatusBadRequest,
		},
		{
			name: "token flow succeeds without authentication", withContext: true, body: tokenBody,
			prepare: func(m *plugintests.MockChangePasswordUseCase) {
				m.On("ChangePassword", mock.Anything, "token", "password123").Return(nil).Once()
			},
			expectedStatus: http.StatusOK,
		},
		{
			name: "canonical token flow succeeds without authentication", withContext: true,
			body: []byte(`{"verification_token":"token","new_password":"password123"}`),
			prepare: func(m *plugintests.MockChangePasswordUseCase) {
				m.On("ChangePassword", mock.Anything, "token", "password123").Return(nil).Once()
			},
			expectedStatus: http.StatusOK,
		},
		{
			name: "current password flow passes actor and session from context", withContext: true, body: currentBody,
			userID: new("user-1"), sessionID: "session-1",
			prepare: func(m *plugintests.MockChangePasswordUseCase) {
				m.On("ChangePasswordWithCurrentPassword", mock.Anything, "user-1", "session-1", "old-secret", "new-secret").Return(nil).Once()
			},
			expectedStatus: http.StatusOK,
		},
		{
			name: "current password flow without session passes empty session id", withContext: true, body: currentBody,
			userID: new("user-1"),
			prepare: func(m *plugintests.MockChangePasswordUseCase) {
				m.On("ChangePasswordWithCurrentPassword", mock.Anything, "user-1", "", "old-secret", "new-secret").Return(constants.ErrInvalidCredentials).Once()
			},
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name: "current password flow without actor passes empty user id", withContext: true, body: currentBody,
			sessionID: "session-1",
			prepare: func(m *plugintests.MockChangePasswordUseCase) {
				m.On("ChangePasswordWithCurrentPassword", mock.Anything, "", "session-1", "old-secret", "new-secret").Return(constants.ErrInvalidCredentials).Once()
			},
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name: "weak password is unprocessable", withContext: true, body: currentBody,
			userID: new("user-1"), sessionID: "session-1",
			prepare: func(m *plugintests.MockChangePasswordUseCase) {
				m.On("ChangePasswordWithCurrentPassword", mock.Anything, "user-1", "session-1", "old-secret", "new-secret").Return(constants.ErrInvalidPasswordLength).Once()
			},
			expectedStatus: http.StatusUnprocessableEntity,
		},
		{
			name: "reused password is unprocessable", withContext: true, body: tokenBody,
			prepare: func(m *plugintests.MockChangePasswordUseCase) {
				m.On("ChangePassword", mock.Anything, "token", "password123").Return(constants.ErrPasswordReused).Once()
			},
			expectedStatus: http.StatusUnprocessableEntity,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			uc := &plugintests.MockChangePasswordUseCase{}
			if tt.prepare != nil {
				tt.prepare(uc)
			}
			handler := &ChangePasswordHandler{UseCase: uc}
			req, _, reqCtx := internaltests.NewHandlerRequest(t, http.MethodPost, "/email-password/change-password", tt.body, tt.userID)
			if tt.sessionID != "" {
				reqCtx.Values[models.ContextSessionID.String()] = tt.sessionID
			}
			if !tt.withContext {
				req = req.WithContext(context.Background())
			}
			handler.Handler().ServeHTTP(reqCtx.ResponseWriter, req)
			if tt.withContext {
				require.Equal(t, tt.expectedStatus, reqCtx.ResponseStatus)
			}
			uc.AssertExpectations(t)
		})
	}
}

func TestChangePasswordHandler_SessionIDFromContext(t *testing.T) {
	t.Parallel()

	uc := &plugintests.MockChangePasswordUseCase{}
	uc.On("ChangePasswordWithCurrentPassword", mock.Anything, "user-1", "session-ctx", "old-secret", "new-secret").Return(nil).Once()
	handler := &ChangePasswordHandler{UseCase: uc}

	body := []byte(`{"current_password":"old-secret","new_password":"new-secret"}`)
	req, _, reqCtx := internaltests.NewHandlerRequest(t, http.MethodPost, "/email-password/change-password", body, new("user-1"))
	ctx := context.WithValue(req.Context(), models.ContextSessionID, "session-ctx")
	req = req.WithContext(ctx)
	reqCtx.Request = req

	handler.Handler().ServeHTTP(reqCtx.ResponseWriter, req)

	require.Equal(t, http.StatusOK, reqCtx.ResponseStatus)
	uc.AssertExpectations(t)
}
