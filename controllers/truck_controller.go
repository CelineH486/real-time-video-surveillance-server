package controllers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"real-time-video-surveillance-system/apiresponse"
	"real-time-video-surveillance-system/db"
)

type TruckController struct {
	database *sql.DB
}

func NewTruckController(database *sql.DB) *TruckController {
	return &TruckController{database: database}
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
	if !rejectUnexpectedCreateTruckBody(w, r) {
		writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidTruckRequest, apiresponse.MessageInvalidTruckRequest)
		return
	}
	truckID, err := newUUIDv4()
	if err != nil {
		writeError(w, http.StatusInternalServerError, apiresponse.CodeTruckUnavailable, apiresponse.MessageTruckUnavailable)
		return
	}
	created, err := db.CreateTruck(c.database, truckID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeTruckUnavailable, apiresponse.MessageTruckUnavailable)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func rejectUnexpectedCreateTruckBody(w http.ResponseWriter, r *http.Request) bool {
	if r.Body == nil {
		return true
	}
	var request map[string]any
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	err := decoder.Decode(&request)
	if errors.Is(err, io.EOF) {
		return true
	}
	if err != nil || request == nil || len(request) > 0 {
		return false
	}
	return errors.Is(decoder.Decode(&struct{}{}), io.EOF)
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
