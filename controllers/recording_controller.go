package controllers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"strconv"
	"time"

	"real-time-video-surveillance-system/apiresponse"
	"real-time-video-surveillance-system/db"
	"real-time-video-surveillance-system/services"
)

type recordingPlayRequest struct {
	Start    time.Time `json:"start"`
	Duration float64   `json:"durationSeconds"`
}

type RecordingController struct {
	database   *sql.DB
	recordings *services.RecordingService
	streams    *services.StreamService
}

func NewRecordingController(database *sql.DB, recordings *services.RecordingService, streams *services.StreamService) *RecordingController {
	return &RecordingController{database: database, recordings: recordings, streams: streams}
}

func (c *RecordingController) List(w http.ResponseWriter, r *http.Request) {
	truckID, cameraID := r.PathValue("truckID"), r.URL.Query().Get("cameraId")
	user, ok := requireTruckAccess(c.database, w, r, truckID)
	if !ok {
		return
	}
	if cameraID == "" {
		writeError(w, http.StatusBadRequest, apiresponse.CodeCameraIDRequired, apiresponse.MessageCameraIDRequired)
		return
	}
	if !c.cameraExists(w, truckID, cameraID) {
		return
	}
	if _, ok := requireStreamAuthorization(c.database, w, user.UserID, truckID, cameraID); !ok {
		return
	}
	for _, parameter := range []string{"start", "end"} {
		if value := r.URL.Query().Get(parameter); value != "" {
			if _, err := time.Parse(time.RFC3339, value); err != nil {
				writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidTimeFormat, fmt.Sprintf(apiresponse.MessageQueryTimeFormat, parameter))
				return
			}
		}
	}
	recordings, err := c.recordings.List(r.Context(), truckID, cameraID, r.URL.Query().Get("start"), r.URL.Query().Get("end"))
	if err != nil {
		writeError(w, http.StatusBadGateway, apiresponse.CodeRecordingServiceUnavailable, apiresponse.MessageRecordingListUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, recordings)
}

func (c *RecordingController) Play(w http.ResponseWriter, r *http.Request) {
	truckID, cameraID := r.PathValue("truckID"), r.PathValue("cameraID")
	user, ok := requireTruckAccess(c.database, w, r, truckID)
	if !ok {
		return
	}
	var request recordingPlayRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&request); err != nil || request.Start.IsZero() {
		writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidRecordingPlayRequest, apiresponse.MessageInvalidRecordingPlayRequest)
		return
	}
	if request.Duration <= 0 || request.Duration > 24*60*60 {
		writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidRecordingDuration, apiresponse.MessageInvalidRecordingDuration)
		return
	}
	if !c.cameraExists(w, truckID, cameraID) {
		return
	}
	authorization, ok := requireStreamAuthorization(c.database, w, user.UserID, truckID, cameraID)
	if !ok {
		return
	}
	if c.recordings.SimulationEnabled() {
		ready, err := c.recordings.DownloadReady(r.Context(), truckID, cameraID, request.Start, request.Duration)
		if err != nil {
			http.Error(w, "recording status unavailable", http.StatusServiceUnavailable)
			return
		}
		if !ready {
			http.Error(w, "recording is not ready", http.StatusConflict)
			return
		}
	}
	expires := services.RecordingAccessExpiry(time.Now(), request.Duration)
	token := c.streams.SignRecordingAccess(
		user.UserID, truckID, cameraID,
		authorization.UserAuthVersion, authorization.TruckAuthVersion,
		request.Start, request.Duration, expires,
	)
	writeJSON(w, http.StatusOK, map[string]any{
		"url":         c.recordings.PublicURL(truckID, cameraID, request.Start, request.Duration, token),
		"accessToken": token, "expiresAt": expires,
	})
}

func (c *RecordingController) Content(w http.ResponseWriter, r *http.Request) {
	truckID, cameraID, token := r.PathValue("truckID"), r.PathValue("cameraID"), r.URL.Query().Get("token")
	claims, err := c.streams.ValidateRecordingAccess(token, time.Now())
	if err != nil || claims.TruckID != truckID || claims.CameraID != cameraID {
		writeError(w, http.StatusUnauthorized, apiresponse.CodeRecordingAccessDenied, apiresponse.MessageRecordingAccessDenied)
		return
	}
	start, err := time.Parse(time.RFC3339, r.URL.Query().Get("start"))
	if err != nil {
		writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidTimeFormat, fmt.Sprintf(apiresponse.MessageQueryTimeFormat, "start"))
		return
	}
	duration, err := strconv.ParseFloat(r.URL.Query().Get("duration"), 64)
	if err != nil || duration <= 0 || duration > 24*60*60 {
		writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidRecordingDuration, apiresponse.MessageQueryDurationRange)
		return
	}
	if !claims.Allows(truckID, cameraID, start, duration) {
		writeError(w, http.StatusUnauthorized, apiresponse.CodeRecordingAccessDenied, apiresponse.MessageRecordingAccessDenied)
		return
	}
	enabled, found, err := db.TruckIsEnabled(c.database, truckID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeDatabaseUnavailable, apiresponse.MessageDatabaseUnavailable)
		return
	}
	if !found || !enabled {
		writeError(w, http.StatusForbidden, apiresponse.CodeTruckDisabled, apiresponse.MessageTruckDisabled)
		return
	}
	authorization, ok := requireStreamAuthorization(c.database, w, claims.UserID, truckID, cameraID)
	if !ok {
		return
	}
	if claims.UserAuthVersion != authorization.UserAuthVersion || claims.TruckAuthVersion != authorization.TruckAuthVersion {
		writeError(w, http.StatusUnauthorized, apiresponse.CodeRecordingAccessDenied, apiresponse.MessageRecordingAccessDenied)
		return
	}
	if c.recordings.SimulationEnabled() || r.URL.Query().Get("download") == "1" {
		ready, err := c.recordings.DownloadReady(r.Context(), truckID, cameraID, start, duration)
		if err != nil {
			http.Error(w, "recording status unavailable", http.StatusServiceUnavailable)
			return
		}
		if !ready {
			http.Error(w, "recording is not ready for download", http.StatusConflict)
			return
		}
	}
	w.Header().Set("Cache-Control", "private, no-store")
	if r.URL.Query().Get("download") == "1" {
		filename := fmt.Sprintf("recording-%s-%s-%s.mp4", truckID, cameraID, start.UTC().Format("20060102T150405Z"))
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
	}
	if err := c.recordings.Serve(w, r, truckID, cameraID, start, duration); err != nil {
		writeError(w, http.StatusBadGateway, apiresponse.CodeRecordingServiceUnavailable, apiresponse.MessageRecordingOpenUnavailable)
	}
}

func (c *RecordingController) cameraExists(w http.ResponseWriter, truckID, cameraID string) bool {
	exists, err := db.CameraExists(c.database, truckID, cameraID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, apiresponse.CodeCameraLookupFailed, apiresponse.MessageCameraLookupFailed)
		return false
	}
	if !exists {
		writeError(w, http.StatusNotFound, apiresponse.CodeCameraNotFound, apiresponse.MessageCameraNotFound)
		return false
	}
	return true
}
