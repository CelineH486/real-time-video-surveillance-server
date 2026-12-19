package controllers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"real-time-video-surveillance-system/apiresponse"
	"real-time-video-surveillance-system/db"
)

type TruckRecordingPurger interface {
	PurgeTruckRecordings(ctx context.Context, truckID string) error
}

type TruckController struct {
	database *sql.DB
	purger   TruckRecordingPurger
}

func NewTruckController(database *sql.DB) *TruckController {
	return &TruckController{database: database}
}

func (c *TruckController) SetRecordingPurger(purger TruckRecordingPurger) {
	c.purger = purger
}

func (c *TruckController) List(w http.ResponseWriter, r *http.Request) {
	user, ok := currentUser(w, r)
	if !ok {
		return
	}
	trucks, err := db.GetTrucksForUser(c.database, user.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, apiresponse.CodeTrucksUnavailable, apiresponse.MessageTrucksUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, trucks)
}

func (c *TruckController) ListManaged(w http.ResponseWriter, r *http.Request) {
	trucks, err := db.ListManagedTrucks(c.database)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeTruckUnavailable, apiresponse.MessageTruckUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, trucks)
}

func (c *TruckController) ListUserTruckAuthorizations(w http.ResponseWriter, _ *http.Request) {
	authorizations, err := db.ListUserTruckAuthorizations(c.database)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeTruckUnavailable, apiresponse.MessageTruckUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, authorizations)
}

func (c *TruckController) Create(w http.ResponseWriter, r *http.Request) {
	customName, ok := parseCreateTruckCustomName(w, r)
	if !ok {
		writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidTruckRequest, apiresponse.MessageInvalidTruckRequest)
		return
	}
	truckID, err := newUUIDv4()
	if err != nil {
		writeError(w, http.StatusInternalServerError, apiresponse.CodeTruckUnavailable, apiresponse.MessageTruckUnavailable)
		return
	}
	created, err := db.CreateTruckWithName(c.database, truckID, customName)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeTruckUnavailable, apiresponse.MessageTruckUnavailable)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func parseCreateTruckCustomName(w http.ResponseWriter, r *http.Request) (string, bool) {
	if r.Body == nil {
		return "", true
	}
	var request map[string]any
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	err := decoder.Decode(&request)
	if errors.Is(err, io.EOF) {
		return "", true
	}
	if err != nil || request == nil {
		return "", false
	}
	if !errors.Is(decoder.Decode(&struct{}{}), io.EOF) {
		return "", false
	}
	if len(request) == 0 {
		return "", true
	}
	if len(request) > 1 {
		return "", false
	}
	raw, exists := request["customName"]
	if !exists {
		return "", false
	}
	name, isStr := raw.(string)
	if !isStr {
		return "", false
	}
	name = strings.TrimSpace(name)
	if len([]rune(name)) > 64 {
		return "", false
	}
	return name, true
}

func (c *TruckController) UpdateName(w http.ResponseWriter, r *http.Request) {
	var request struct {
		CustomName *string `json:"customName"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil || request.CustomName == nil {
		writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidTruckRequest, apiresponse.MessageInvalidTruckRequest)
		return
	}
	name := strings.TrimSpace(*request.CustomName)
	if len([]rune(name)) > 64 {
		writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidTruckRequest, "Custom name must be 64 characters or fewer")
		return
	}
	found, err := db.UpdateTruckCustomName(c.database, r.PathValue("truckID"), name)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeTruckUnavailable, apiresponse.MessageTruckUnavailable)
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, apiresponse.CodeTruckNotFound, apiresponse.MessageTruckNotFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"truckId": r.PathValue("truckID"), "customName": name})
}

func (c *TruckController) Delete(w http.ResponseWriter, r *http.Request) {
	truckID := r.PathValue("truckID")
	found, err := db.BeginTruckDeletion(c.database, truckID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeTruckUnavailable, apiresponse.MessageTruckUnavailable)
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, apiresponse.CodeTruckNotFound, apiresponse.MessageTruckNotFound)
		return
	}
	if c.purger != nil {
		if err := c.purger.PurgeTruckRecordings(r.Context(), truckID); err != nil {
			_ = db.RecordTruckDeleteError(c.database, truckID, err.Error())
			writeError(w, http.StatusBadGateway, "truck_delete_storage_failed", "Failed to purge recordings; truck remains locked in deleting state and can be retried")
			return
		}
	}
	if err := db.FinalizeTruckDeletion(c.database, truckID); err != nil {
		_ = db.RecordTruckDeleteError(c.database, truckID, err.Error())
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeTruckUnavailable, apiresponse.MessageTruckUnavailable)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *TruckController) SetEnabled(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Enabled *bool `json:"enabled"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil || request.Enabled == nil {
		writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidTruckRequest, apiresponse.MessageInvalidTruckRequest)
		return
	}
	found, err := db.SetTruckEnabled(c.database, r.PathValue("truckID"), *request.Enabled)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeTruckUnavailable, apiresponse.MessageTruckUnavailable)
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, apiresponse.CodeTruckNotFound, apiresponse.MessageTruckNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *TruckController) SetUserAuthorization(w http.ResponseWriter, r *http.Request, allowed bool) {
	found, err := db.SetUserTruckAuthorization(c.database, r.PathValue("userID"), r.PathValue("truckID"), allowed)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeTruckUnavailable, apiresponse.MessageTruckUnavailable)
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, apiresponse.CodeAccountNotFound, apiresponse.MessageAccountNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
