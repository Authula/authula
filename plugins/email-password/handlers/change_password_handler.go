package handlers

import (
	"net/http"

	"github.com/Authula/authula/models"
	"github.com/Authula/authula/plugins/email-password/types"
	"github.com/Authula/authula/plugins/email-password/usecases"
	"github.com/Authula/authula/util"
)

type ChangePasswordHandler struct {
	UseCase usecases.ChangePasswordUseCase
}

func (h *ChangePasswordHandler) Handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		reqCtx, ok := models.GetRequestContext(ctx)
		if !ok || reqCtx == nil {
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}

		var request types.ChangePasswordRequest
		if err := util.ParseJSON(r, &request); err != nil {
			reqCtx.SetJSONResponse(http.StatusUnprocessableEntity, map[string]any{
				"message": err.Error(),
			})
			reqCtx.Handled = true
			return
		}
		if err := request.Validate(); err != nil {
			reqCtx.SetJSONResponse(http.StatusUnprocessableEntity, map[string]any{"message": err.Error()})
			reqCtx.Handled = true
			return
		}

		newPassword := request.NewPassword
		if newPassword == "" {
			newPassword = request.Password
		}

		var err error
		if request.CurrentPassword != "" {
			userID := ""
			if reqCtx.Actor != nil && reqCtx.Actor.Type != models.ActorMachine {
				userID = reqCtx.Actor.ID
			}
			sessionID := ""
			if id, ok := reqCtx.Values[models.ContextSessionID.String()].(string); ok {
				sessionID = id
			}
			if sessionID == "" {
				if id, ok := ctx.Value(models.ContextSessionID).(string); ok {
					sessionID = id
				}
			}
			err = h.UseCase.ChangePasswordWithCurrentPassword(ctx, userID, sessionID, request.CurrentPassword, newPassword)
		} else {
			tokenValue := request.VerificationToken
			if tokenValue == "" {
				tokenValue = request.Token
			}
			err = h.UseCase.ChangePassword(ctx, tokenValue, newPassword)
		}
		if err != nil {
			writeUseCaseError(reqCtx, err)
			return
		}

		reqCtx.SetJSONResponse(http.StatusOK, map[string]any{
			"message": "password updated",
		})
	}
}
