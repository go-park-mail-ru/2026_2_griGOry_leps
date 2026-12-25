package delivery

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-park-mail-ru/2026_2_griGOry_leps/internal/domain"
)

type PasswordResetHandler struct {
	resets PasswordResetUsecase
}

func NewPasswordResetHandler(resets PasswordResetUsecase) *PasswordResetHandler {
	return &PasswordResetHandler{resets: resets}
}

//easyjson:json
type forgotPasswordRequest struct {
	Login string `json:"login"`
}

//easyjson:json
type resetPasswordRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

func (h *PasswordResetHandler) Forgot(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)

	var req forgotPasswordRequest
	if err := readJSON(r.Body, &req); err != nil {
		writeError(r.Context(), w, http.StatusBadRequest, "invalid request body")
		return
	}

	err := h.resets.RequestReset(r.Context(), req.Login)
	switch {
	case err == nil:
		writeJSON(r.Context(), w, http.StatusOK, statusResponse{Status: "ok"})
	case errors.Is(err, domain.ErrInvalidContact):
		writeFieldError(r.Context(), w, http.StatusBadRequest, "login", err.Error())
	default:
		slog.ErrorContext(r.Context(), "request password reset", "err", err)
		writeError(r.Context(), w, http.StatusInternalServerError, "internal error")
	}
}

func (h *PasswordResetHandler) Check(w http.ResponseWriter, r *http.Request) {
	token, ok := decodeToken(w, r)
	if !ok {
		return
	}
	email, err := h.resets.CheckToken(r.Context(), token)
	switch {
	case err == nil:
		writeJSON(r.Context(), w, http.StatusOK, stringResponse{"email": email})
	case errors.Is(err, domain.ErrInvalidResetToken):
		writeFieldError(r.Context(), w, http.StatusBadRequest, "token", err.Error())
	default:
		slog.ErrorContext(r.Context(), "check reset token", "err", err)
		writeError(r.Context(), w, http.StatusInternalServerError, "internal error")
	}
}

func (h *PasswordResetHandler) Reset(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)

	var req resetPasswordRequest
	if err := readJSON(r.Body, &req); err != nil {
		writeError(r.Context(), w, http.StatusBadRequest, "invalid request body")
		return
	}

	err := h.resets.ResetPassword(r.Context(), req.Token, req.Password)
	switch {
	case err == nil:
		writeJSON(r.Context(), w, http.StatusOK, statusResponse{Status: "ok"})
	case errors.Is(err, domain.ErrInvalidResetToken):
		writeFieldError(r.Context(), w, http.StatusBadRequest, "token", err.Error())
	case errors.Is(err, domain.ErrWeakPassword), errors.Is(err, domain.ErrPasswordTooLong):
		writeFieldError(r.Context(), w, http.StatusBadRequest, "password", err.Error())
	default:
		slog.ErrorContext(r.Context(), "reset password", "err", err)
		writeError(r.Context(), w, http.StatusInternalServerError, "internal error")
	}
}
