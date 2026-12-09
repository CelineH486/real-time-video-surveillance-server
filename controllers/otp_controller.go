package controllers

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"real-time-video-surveillance-system/apiresponse"
	"real-time-video-surveillance-system/db"
	"real-time-video-surveillance-system/services"
)

type OTPController struct {
	database *sql.DB
	service  *services.OTPService
	clientIP *services.ClientIPResolver
}

func NewOTPController(database *sql.DB, service *services.OTPService, clientIP *services.ClientIPResolver) *OTPController {
	return &OTPController{database: database, service: service, clientIP: clientIP}
}

func (c *OTPController) RequestPasswordChangeOTP(w http.ResponseWriter, r *http.Request) {
	user, ok := currentUser(w, r)
	if !ok {
		return
	}
	if user.AccountRole != "general_user" {
		writeError(w, http.StatusForbidden, apiresponse.CodePasswordOTPUnavailable, apiresponse.MessagePasswordOTPUnavailable)
		return
	}
	if err := c.issue(r, user.UserID, user.Email, services.OTPPurposePasswordChange); err != nil {
		c.writeIssueError(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (c *OTPController) RequestForgotPasswordOTP(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Email string `json:"email"`
	}
	if !decodeAccountRequest(w, r, &request) || !ValidLoginEmail(request.Email) {
		writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidAccountRequest, apiresponse.MessageInvalidAccountRequest)
		return
	}
	email := strings.ToLower(strings.TrimSpace(request.Email))
	user, found, err := db.UserByEmail(c.database, email)
	if err != nil && err != sql.ErrNoRows {
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeOTPUnavailable, apiresponse.MessageOTPUnavailable)
		return
	}
	userID := ""
	if found && user.AccountRole == "general_user" {
		userID = user.UserID
	}
	if err := c.issue(r, userID, email, services.OTPPurposeForgotPassword); err != nil {
		c.writeIssueError(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (c *OTPController) ChangePassword(w http.ResponseWriter, r *http.Request) {
	user, ok := currentUser(w, r)
	if !ok {
		return
	}
	if user.AccountRole != "general_user" {
		writeError(w, http.StatusForbidden, apiresponse.CodePasswordOTPUnavailable, apiresponse.MessagePasswordOTPUnavailable)
		return
	}
	var request struct {
		OTP         string `json:"otp"`
		NewPassword string `json:"newPassword"`
	}
	if !decodeAccountRequest(w, r, &request) || !ValidLoginPassword(request.NewPassword) {
		writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidPasswordFormat, apiresponse.MessageInvalidPasswordFormat)
		return
	}
	c.changePassword(w, r, user.UserID, user.Email, services.OTPPurposePasswordChange, request.OTP, request.NewPassword)
}

func (c *OTPController) ResetForgottenPassword(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Email       string `json:"email"`
		OTP         string `json:"otp"`
		NewPassword string `json:"newPassword"`
	}
	if !decodeAccountRequest(w, r, &request) || !ValidLoginEmail(request.Email) || !ValidLoginPassword(request.NewPassword) {
		writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidAccountRequest, apiresponse.MessageInvalidAccountRequest)
		return
	}
	email := strings.ToLower(strings.TrimSpace(request.Email))
	user, found, err := db.UserByEmail(c.database, email)
	if err != nil && err != sql.ErrNoRows {
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeOTPUnavailable, apiresponse.MessageOTPUnavailable)
		return
	}
	if !found || user.AccountRole != "general_user" {
		writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidOTP, apiresponse.MessageInvalidOTP)
		return
	}
	c.changePassword(w, r, user.UserID, email, services.OTPPurposeForgotPassword, request.OTP, request.NewPassword)
}

func (c *OTPController) issue(r *http.Request, userID, email, purpose string) error {
	if c.clientIP == nil || c.service == nil {
		return services.ErrOTPUnavailable
	}
	clientIP := c.clientIP.ClientIP(r)
	if clientIP == nil {
		return services.ErrOTPUnavailable
	}
	return c.service.Issue(r.Context(), userID, email, purpose, clientIP)
}

func (c *OTPController) changePassword(w http.ResponseWriter, r *http.Request, userID, email, purpose, code, newPassword string) {
	if c.service == nil {
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeOTPUnavailable, apiresponse.MessageOTPUnavailable)
		return
	}
	if len(code) != 6 {
		writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidOTP, apiresponse.MessageInvalidOTP)
		return
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, apiresponse.CodeOTPUnavailable, apiresponse.MessageOTPUnavailable)
		return
	}
	if err := c.service.ChangePassword(r.Context(), userID, email, purpose, code, string(passwordHash)); err != nil {
		if errors.Is(err, services.ErrInvalidOTP) {
			writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidOTP, apiresponse.MessageInvalidOTP)
			return
		}
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeOTPUnavailable, apiresponse.MessageOTPUnavailable)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *OTPController) writeIssueError(w http.ResponseWriter, err error) {
	if errors.Is(err, services.ErrOTPRateLimited) {
		writeError(w, http.StatusTooManyRequests, apiresponse.CodeOTPRateLimited, apiresponse.MessageOTPRateLimited)
		return
	}
	writeError(w, http.StatusServiceUnavailable, apiresponse.CodeOTPUnavailable, apiresponse.MessageOTPUnavailable)
}
