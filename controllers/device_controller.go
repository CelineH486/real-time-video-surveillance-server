package controllers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"real-time-video-surveillance-system/apiresponse"
	"real-time-video-surveillance-system/db"
	"real-time-video-surveillance-system/services"
)

const registrationTokenTTL = 24 * time.Hour

type DeviceController struct {
	database  *sql.DB
	installer *services.InstallerPackageService
}

func NewDeviceController(database *sql.DB, installer *services.InstallerPackageService) *DeviceController {
	return &DeviceController{
		database:  database,
		installer: installer,
	}
}

func (c *DeviceController) DownloadInstallerPackage(w http.ResponseWriter, r *http.Request) {
	if c.installer == nil {
		writeError(w, http.StatusServiceUnavailable, "installer_assets_unavailable", "Installer package service is not configured")
		return
	}
	user, ok := currentUser(w, r)
	if !ok {
		return
	}

	var req struct {
		RevokeExistingCredential bool `json:"revokeExistingCredential"`
	}
	if r.Body != nil {
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidTruckRequest, "Invalid installer package request")
			return
		}
	}

	truckID := r.PathValue("truckID")
	var displayID int
	var customName string
	err := c.database.QueryRow(`SELECT display_id, custom_name FROM trucks WHERE truck_id = $1 AND lifecycle_state = 'active'`, truckID).Scan(&displayID, &customName)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, apiresponse.CodeTruckNotFound, apiresponse.MessageTruckNotFound)
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeTruckUnavailable, apiresponse.MessageTruckUnavailable)
		return
	}

	tokenID, err := newUUIDv4()
	if err != nil {
		writeError(w, http.StatusInternalServerError, apiresponse.CodeTruckUnavailable, apiresponse.MessageTruckUnavailable)
		return
	}
	rawRegToken, err := newAPIToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, apiresponse.CodeTruckUnavailable, apiresponse.MessageTruckUnavailable)
		return
	}
	expiresAt := time.Now().UTC().Add(registrationTokenTTL)
	if err := db.IssueTruckRegistrationToken(c.database, tokenID, truckID, rawRegToken, expiresAt, user.UserID, req.RevokeExistingCredential); err != nil {
		switch {
		case errors.Is(err, db.ErrTruckNotFound):
			writeError(w, http.StatusNotFound, apiresponse.CodeTruckNotFound, apiresponse.MessageTruckNotFound)
		case errors.Is(err, db.ErrDeviceCredentialActive):
			writeError(w, http.StatusConflict, "device_credential_active", "Truck already has an active device credential; revoke it or set revokeExistingCredential=true")
		default:
			writeError(w, http.StatusServiceUnavailable, apiresponse.CodeTruckUnavailable, apiresponse.MessageTruckUnavailable)
		}
		return
	}

	archive, err := c.installer.BuildTarGz(services.InstallerPackageParams{
		TruckID:           truckID,
		DisplayID:         displayID,
		CustomName:        customName,
		RegistrationToken: rawRegToken,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "installer_build_failed", "Failed to generate installer package")
		return
	}

	filename := fmt.Sprintf("truck-%d-installer.tar.gz", displayID)
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(archive)
}

func (c *DeviceController) RevokeCredential(w http.ResponseWriter, r *http.Request) {
	revoked, err := db.RevokeTruckDeviceCredential(c.database, r.PathValue("truckID"))
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeTruckUnavailable, apiresponse.MessageTruckUnavailable)
		return
	}
	if !revoked {
		writeError(w, http.StatusNotFound, "device_credential_not_found", "No active device credential found for this truck")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *DeviceController) Register(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TruckID           string `json:"truckId"`
		RegistrationToken string `json:"registrationToken"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	if dec.Decode(&req) != nil || strings.TrimSpace(req.TruckID) == "" || strings.TrimSpace(req.RegistrationToken) == "" {
		writeError(w, http.StatusBadRequest, "invalid_device_registration", "truckId and registrationToken are required")
		return
	}

	credentialID, err := newUUIDv4()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "device_registration_unavailable", "Unable to issue device credential")
		return
	}
	rawDeviceToken, err := newAPIToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "device_registration_unavailable", "Unable to issue device credential")
		return
	}
	if err := db.RedeemTruckRegistrationToken(c.database, strings.TrimSpace(req.TruckID), strings.TrimSpace(req.RegistrationToken), credentialID, rawDeviceToken, time.Now().UTC()); err != nil {
		switch {
		case errors.Is(err, db.ErrRegistrationTokenInvalid):
			writeError(w, http.StatusUnauthorized, "invalid_registration_token", "Registration token is invalid, expired, used, or revoked")
		case errors.Is(err, db.ErrDeviceCredentialActive):
			writeError(w, http.StatusConflict, "device_credential_active", "Truck already has an active device credential")
		default:
			writeError(w, http.StatusServiceUnavailable, "device_registration_unavailable", "Unable to complete device registration")
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"truckId":      strings.TrimSpace(req.TruckID),
		"credentialId": credentialID,
		"deviceToken":  rawDeviceToken,
	})
}

func (c *DeviceController) GetDesiredState(w http.ResponseWriter, r *http.Request) {
	truckID := r.PathValue("truckID")
	if !c.requireDeviceAuth(w, r, truckID) {
		return
	}
	cameras, err := db.GetDesiredCameraStates(c.database, truckID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "device_state_unavailable", "Unable to load desired camera states")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"truckId":             truckID,
		"pollIntervalSeconds": 10,
		"cameras":             cameras,
	})
}

func (c *DeviceController) ReportState(w http.ResponseWriter, r *http.Request) {
	truckID := r.PathValue("truckID")
	if !c.requireDeviceAuth(w, r, truckID) {
		return
	}
	var req struct {
		Cameras []db.CameraReportedState `json:"cameras"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024))
	dec.DisallowUnknownFields()
	if dec.Decode(&req) != nil {
		writeError(w, http.StatusBadRequest, "invalid_device_state", "Invalid camera state report payload")
		return
	}
	if err := db.ReportCameraStates(c.database, truckID, req.Cameras, time.Now().UTC()); err != nil {
		writeError(w, http.StatusServiceUnavailable, "device_state_unavailable", "Unable to save camera state report")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *DeviceController) requireDeviceAuth(w http.ResponseWriter, r *http.Request, truckID string) bool {
	scheme, token, ok := strings.Cut(strings.TrimSpace(r.Header.Get("Authorization")), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(token) == "" {
		writeError(w, http.StatusUnauthorized, "missing_device_token", "Device Bearer token is required")
		return false
	}
	valid, _, err := db.ValidateTruckDeviceToken(c.database, truckID, strings.TrimSpace(token))
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "device_auth_unavailable", "Unable to verify device token")
		return false
	}
	if !valid {
		writeError(w, http.StatusUnauthorized, "invalid_device_token", "Device token is invalid or revoked")
		return false
	}
	return true
}
