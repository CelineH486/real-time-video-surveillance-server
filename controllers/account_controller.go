package controllers

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"

	"real-time-video-surveillance-system/apiresponse"
	"real-time-video-surveillance-system/db"
)

type AccountController struct {
	database            *sql.DB
	initialUserPassword string
}

func NewAccountController(database *sql.DB, initialUserPassword string) *AccountController {
	return &AccountController{database: database, initialUserPassword: initialUserPassword}
}

func (c *AccountController) ListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := db.ListGeneralUsers(c.database)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeAccountUnavailable, apiresponse.MessageAccountUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, users)
}

func (c *AccountController) CreateUser(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Email string `json:"email"`
	}
	if !decodeAccountRequest(w, r, &request) || !ValidLoginEmail(request.Email) {
		writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidAccountRequest, apiresponse.MessageInvalidAccountRequest)
		return
	}
	if !ValidLoginPassword(c.initialUserPassword) {
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeAccountUnavailable, apiresponse.MessageAccountUnavailable)
		return
	}
	userID, err := newUUIDv4()
	if err != nil {
		writeError(w, http.StatusInternalServerError, apiresponse.CodeAccountUnavailable, apiresponse.MessageAccountUnavailable)
		return
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(c.initialUserPassword), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, apiresponse.CodeAccountUnavailable, apiresponse.MessageAccountUnavailable)
		return
	}
	email := strings.ToLower(strings.TrimSpace(request.Email))
	if err := db.CreateGeneralUser(c.database, userID, email, string(passwordHash)); err != nil {
		if isUniqueViolation(err) {
			writeError(w, http.StatusConflict, apiresponse.CodeAccountConflict, apiresponse.MessageAccountConflict)
			return
		}
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeAccountUnavailable, apiresponse.MessageAccountUnavailable)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"userId": userID, "email": email, "status": "active"})
}

func (c *AccountController) UpdateEmail(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Email string `json:"email"`
	}
	if !decodeAccountRequest(w, r, &request) || !ValidLoginEmail(request.Email) {
		writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidAccountRequest, apiresponse.MessageInvalidAccountRequest)
		return
	}
	updated, err := db.UpdateGeneralUserEmail(c.database, r.PathValue("userID"), strings.ToLower(strings.TrimSpace(request.Email)))
	if err != nil {
		if isUniqueViolation(err) {
			writeError(w, http.StatusConflict, apiresponse.CodeAccountConflict, apiresponse.MessageAccountConflict)
			return
		}
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeAccountUnavailable, apiresponse.MessageAccountUnavailable)
		return
	}
	if !updated {
		writeError(w, http.StatusNotFound, apiresponse.CodeAccountNotFound, apiresponse.MessageAccountNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *AccountController) SetUserEnabled(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Enabled *bool `json:"enabled"`
	}
	if !decodeAccountRequest(w, r, &request) || request.Enabled == nil {
		writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidAccountRequest, apiresponse.MessageInvalidAccountRequest)
		return
	}
	found, err := db.SetGeneralUserEnabled(c.database, r.PathValue("userID"), *request.Enabled)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeAccountUnavailable, apiresponse.MessageAccountUnavailable)
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, apiresponse.CodeAccountNotFound, apiresponse.MessageAccountNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *AccountController) UpdateDisplayName(w http.ResponseWriter, r *http.Request) {
	user, ok := currentUser(w, r)
	if !ok {
		return
	}
	if user.AccountRole != "general_user" {
		writeError(w, http.StatusForbidden, apiresponse.CodeInvalidAccountRequest, apiresponse.MessageInvalidAccountRequest)
		return
	}
	var request struct {
		DisplayName string `json:"displayName"`
	}
	if !decodeAccountRequest(w, r, &request) || strings.TrimSpace(request.DisplayName) == "" {
		writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidAccountRequest, apiresponse.MessageInvalidAccountRequest)
		return
	}
	updated, err := db.UpdateDisplayName(c.database, user.UserID, strings.TrimSpace(request.DisplayName))
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeAccountUnavailable, apiresponse.MessageAccountUnavailable)
		return
	}
	if !updated {
		writeError(w, http.StatusNotFound, apiresponse.CodeAccountNotFound, apiresponse.MessageAccountNotFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"displayName": strings.TrimSpace(request.DisplayName)})
}

func (c *AccountController) SetFirstLoginPassword(w http.ResponseWriter, r *http.Request) {
	user, ok := currentUser(w, r)
	if !ok {
		return
	}
	var request struct {
		NewPassword string `json:"newPassword"`
	}
	if !decodeAccountRequest(w, r, &request) || !ValidLoginPassword(request.NewPassword) || user.AccountRole != "general_user" || !user.MustChangePassword {
		writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidPasswordFormat, apiresponse.MessageInvalidPasswordFormat)
		return
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(request.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, apiresponse.CodeAccountUnavailable, apiresponse.MessageAccountUnavailable)
		return
	}
	newToken, err := newAPIToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, apiresponse.CodeAccountUnavailable, apiresponse.MessageAccountUnavailable)
		return
	}
	expiresAt := time.Now().Add(24 * time.Hour)
	completed, err := db.CompleteFirstLoginPassword(c.database, user.UserID, string(passwordHash), newToken, expiresAt)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeAccountUnavailable, apiresponse.MessageAccountUnavailable)
		return
	}
	if !completed {
		writeError(w, http.StatusConflict, apiresponse.CodeInvalidAccountRequest, apiresponse.MessageInvalidAccountRequest)
		return
	}
	user.MustChangePassword = false
	writeJSON(w, http.StatusOK, map[string]any{"token": newToken, "expiresAt": expiresAt, "user": user})
}

func decodeAccountRequest(w http.ResponseWriter, r *http.Request, destination any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	return decoder.Decode(destination) == nil
}

func isUniqueViolation(err error) bool {
	var postgresError *pq.Error
	return errors.As(err, &postgresError) && postgresError.Code == "23505"
}

func newUUIDv4() (string, error) {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", err
	}
	bytes[6] = (bytes[6] & 0x0f) | 0x40
	bytes[8] = (bytes[8] & 0x3f) | 0x80
	encoded := hex.EncodeToString(bytes[:])
	return encoded[:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:], nil
}

func newAPIToken() (string, error) {
	var bytes [32]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(bytes[:]), nil
}
