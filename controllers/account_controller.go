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
	users, err := db.ListAdminUsers(c.database, r.URL.Query().Get("q"))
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

func (c *AccountController) DeleteUser(w http.ResponseWriter, r *http.Request) {
	deleted, err := db.DeleteUserAccount(c.database, r.PathValue("userID"))
	if err != nil {
		if errors.Is(err, db.ErrSuperUserProtected) {
			writeError(w, http.StatusForbidden, "super_user_protected", "Super User accounts cannot be modified or deleted via management API")
			return
		}
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeAccountUnavailable, apiresponse.MessageAccountUnavailable)
		return
	}
	if !deleted {
		writeError(w, http.StatusNotFound, apiresponse.CodeAccountNotFound, apiresponse.MessageAccountNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *AccountController) SetSubAccountCapability(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Enabled *bool `json:"enabled"`
	}
	if !decodeAccountRequest(w, r, &request) || request.Enabled == nil {
		writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidAccountRequest, apiresponse.MessageInvalidAccountRequest)
		return
	}
	updated, err := db.SetSubAccountCapability(c.database, r.PathValue("userID"), *request.Enabled)
	if err != nil {
		if errors.Is(err, db.ErrSuperUserProtected) {
			writeError(w, http.StatusForbidden, "super_user_protected", "Super User accounts cannot be modified via management API")
			return
		}
		if errors.Is(err, db.ErrInvalidParentAccount) {
			writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidAccountRequest, "Sub-account capability can only be toggled on top-level general users")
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

func (c *AccountController) ListSubAccounts(w http.ResponseWriter, r *http.Request) {
	user, ok := currentUser(w, r)
	if !ok {
		return
	}
	if user.AccountRole != "general_user" || user.IsSubAccount || user.ParentUserID != nil {
		writeError(w, http.StatusForbidden, "main_account_required", "Only top-level general users may manage sub-accounts")
		return
	}
	subs, err := db.ListSubAccounts(c.database, user.UserID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeAccountUnavailable, apiresponse.MessageAccountUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"subAccounts": subs,
		"count":       len(subs),
		"limit":       db.MaxSubAccountsPerMainAccount,
	})
}

func (c *AccountController) CreateSubAccount(w http.ResponseWriter, r *http.Request) {
	user, ok := currentUser(w, r)
	if !ok {
		return
	}
	if user.AccountRole != "general_user" || user.IsSubAccount || user.ParentUserID != nil {
		writeError(w, http.StatusForbidden, "main_account_required", "Only enabled top-level general users may create sub-accounts")
		return
	}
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
	subID, err := newUUIDv4()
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
	if err := db.CreateSubAccount(c.database, user.UserID, subID, email, string(passwordHash)); err != nil {
		switch {
		case errors.Is(err, db.ErrSubAccountDisabled):
			writeError(w, http.StatusForbidden, "sub_account_disabled", "Sub-account feature is not enabled for this account")
		case errors.Is(err, db.ErrInvalidParentAccount):
			writeError(w, http.StatusForbidden, "main_account_required", "Only enabled top-level general users may create sub-accounts")
		case errors.Is(err, db.ErrSubAccountLimitReached):
			writeError(w, http.StatusConflict, "sub_account_limit_reached", "Maximum of 3 sub-accounts reached")
		case isUniqueViolation(err):
			writeError(w, http.StatusConflict, apiresponse.CodeAccountConflict, apiresponse.MessageAccountConflict)
		default:
			writeError(w, http.StatusServiceUnavailable, apiresponse.CodeAccountUnavailable, apiresponse.MessageAccountUnavailable)
		}
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"userId":       subID,
		"email":        email,
		"status":       "active",
		"parentUserId": user.UserID,
		"isSubAccount": true,
	})
}

func (c *AccountController) SetSubAccountEnabled(w http.ResponseWriter, r *http.Request) {
	user, ok := currentUser(w, r)
	if !ok {
		return
	}
	if user.AccountRole != "general_user" || user.IsSubAccount || user.ParentUserID != nil {
		writeError(w, http.StatusForbidden, "main_account_required", "Only top-level general users may manage sub-accounts")
		return
	}
	var request struct {
		Enabled *bool `json:"enabled"`
	}
	if !decodeAccountRequest(w, r, &request) || request.Enabled == nil {
		writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidAccountRequest, apiresponse.MessageInvalidAccountRequest)
		return
	}
	found, err := db.SetSubAccountEnabledByParent(c.database, user.UserID, r.PathValue("subID"), *request.Enabled)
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

func (c *AccountController) DeleteSubAccount(w http.ResponseWriter, r *http.Request) {
	user, ok := currentUser(w, r)
	if !ok {
		return
	}
	if user.AccountRole != "general_user" || user.IsSubAccount || user.ParentUserID != nil {
		writeError(w, http.StatusForbidden, "main_account_required", "Only top-level general users may manage sub-accounts")
		return
	}
	deleted, err := db.DeleteSubAccountByParent(c.database, user.UserID, r.PathValue("subID"))
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeAccountUnavailable, apiresponse.MessageAccountUnavailable)
		return
	}
	if !deleted {
		writeError(w, http.StatusNotFound, apiresponse.CodeAccountNotFound, apiresponse.MessageAccountNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *AccountController) GetSubAccountPermissions(w http.ResponseWriter, r *http.Request) {
	user, ok := currentUser(w, r)
	if !ok {
		return
	}
	if user.AccountRole != "general_user" || user.IsSubAccount || user.ParentUserID != nil {
		writeError(w, http.StatusForbidden, "main_account_required", "Only top-level general users may manage sub-account permissions")
		return
	}
	groups, err := db.GetSubAccountPermissionsForParent(c.database, user.UserID, r.PathValue("subID"))
	if err != nil {
		if errors.Is(err, db.ErrSubAccountNotFound) {
			writeError(w, http.StatusNotFound, apiresponse.CodeAccountNotFound, apiresponse.MessageAccountNotFound)
			return
		}
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeAccountUnavailable, apiresponse.MessageAccountUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"trucks": groups})
}

func (c *AccountController) UpdateSubAccountPermissions(w http.ResponseWriter, r *http.Request) {
	user, ok := currentUser(w, r)
	if !ok {
		return
	}
	if user.AccountRole != "general_user" || user.IsSubAccount || user.ParentUserID != nil {
		writeError(w, http.StatusForbidden, "main_account_required", "Only top-level general users may manage sub-account permissions")
		return
	}
	var req struct {
		Permissions []db.SubAccountCameraPermission `json:"permissions"`
	}
	if !decodeAccountRequest(w, r, &req) {
		writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidAccountRequest, apiresponse.MessageInvalidAccountRequest)
		return
	}
	for _, perm := range req.Permissions {
		if strings.TrimSpace(perm.TruckID) == "" || strings.TrimSpace(perm.CameraID) == "" {
			writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidAccountRequest, "truckId and cameraId are required")
			return
		}
	}
	if err := db.ReplaceSubAccountPermissions(c.database, user.UserID, r.PathValue("subID"), req.Permissions); err != nil {
		switch {
		case errors.Is(err, db.ErrSubAccountNotFound):
			writeError(w, http.StatusNotFound, apiresponse.CodeAccountNotFound, apiresponse.MessageAccountNotFound)
		case errors.Is(err, db.ErrUnauthorizedTruckScope):
			writeError(w, http.StatusForbidden, "truck_scope_exceeded", "Cannot grant permissions for trucks not authorized to the main account")
		default:
			writeError(w, http.StatusServiceUnavailable, apiresponse.CodeAccountUnavailable, apiresponse.MessageAccountUnavailable)
		}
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
