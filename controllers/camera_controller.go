package controllers

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"time"

	"real-time-video-surveillance-system/apiresponse"
	"real-time-video-surveillance-system/db"
	"real-time-video-surveillance-system/services"
)

const deviceOnlineThreshold = 35 * time.Second

type CameraController struct {
	database  *sql.DB
	streams   *services.StreamService
	snapshots *services.SnapshotService
}

func NewCameraController(database *sql.DB, streams *services.StreamService) *CameraController {
	return &CameraController{database: database, streams: streams, snapshots: services.NewSnapshotService()}
}

func (c *CameraController) Snapshot(w http.ResponseWriter, r *http.Request) {
	truckID, cameraID := r.PathValue("truckID"), r.PathValue("cameraID")
	if _, _, _, valid := services.StreamPathParts(truckID + "/" + cameraID + "/main"); !valid {
		http.Error(w, "invalid camera path", http.StatusBadRequest)
		return
	}
	user, ok := requireTruckAccess(c.database, w, r, truckID)
	if !ok {
		return
	}
	authorization, ok := requireStreamAuthorization(c.database, w, user.UserID, truckID, cameraID)
	if !ok {
		return
	}
	token := c.streams.SignSnapshotAccess(user.UserID, truckID, cameraID, authorization.UserAuthVersion, authorization.TruckAuthVersion, time.Now().Add(time.Minute))
	data, at, err := c.snapshots.Get(r.Context(), truckID, cameraID, user.UserID, token)
	if err != nil {
		http.Error(w, "snapshot unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Access-Control-Expose-Headers", "X-Snapshot-Time")
	w.Header().Set("X-Snapshot-Time", at.UTC().Format(time.RFC3339))
	_, _ = w.Write(data)
}

func (c *CameraController) List(w http.ResponseWriter, r *http.Request) {
	user, ok := currentUser(w, r)
	if !ok {
		return
	}
	cameras, err := db.GetCamerasForUser(c.database, user.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, apiresponse.CodeCamerasUnavailable, apiresponse.MessageCamerasUnavailableForUser)
		return
	}
	writeJSON(w, http.StatusOK, cameras)
}

func (c *CameraController) ListByTruck(w http.ResponseWriter, r *http.Request) {
	truckID := r.PathValue("truckID")
	user, ok := requireTruckAccess(c.database, w, r, truckID)
	if !ok {
		return
	}
	cameras, err := db.GetCamerasByTruckIDForUser(c.database, user.UserID, truckID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, apiresponse.CodeCamerasUnavailable, apiresponse.MessageCamerasUnavailableForTruck)
		return
	}
	authorization, allowed, err := db.StreamAuthorizationForUser(c.database, user.UserID, truckID)
	if err != nil {
		writeError(w, 503, apiresponse.CodeAuthorizationUnavailable, apiresponse.MessageAuthorizationUnavailable)
		return
	}
	if !allowed {
		writeError(w, 403, apiresponse.CodeTruckAccessDenied, apiresponse.MessageTruckAccessDenied)
		return
	}
	expires := time.Now().Add(5 * time.Minute)
	for _, camera := range cameras {
		cameraID := camera["cameraId"]
		camera["userId"] = user.UserID
		camera["subUrl"] = c.streams.CameraURL(truckID, cameraID, "sub")
		camera["subToken"] = c.streams.SignAccess(
			user.UserID,
			truckID,
			cameraID,
			"sub",
			authorization.UserAuthVersion,
			authorization.TruckAuthVersion,
			expires,
		)
		camera["expiresAt"] = expires.Format(time.RFC3339)
	}
	writeJSON(w, http.StatusOK, cameras)
}

func (c *CameraController) ListManagedByTruck(w http.ResponseWriter, r *http.Request) {
	truckID := r.PathValue("truckID")
	lastSeen, exists, err := db.GetTruckDeviceLastSeen(c.database, truckID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeCamerasUnavailable, apiresponse.MessageCamerasUnavailableForTruck)
		return
	}
	if !exists {
		writeError(w, http.StatusNotFound, apiresponse.CodeTruckNotFound, apiresponse.MessageTruckNotFound)
		return
	}
	deviceOnline := lastSeen != nil && time.Since(*lastSeen) <= deviceOnlineThreshold
	cameras, err := db.ListManagedCamerasByTruck(c.database, truckID, deviceOnline)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeCamerasUnavailable, apiresponse.MessageCamerasUnavailableForTruck)
		return
	}
	for i := range cameras {
		camID := cameras[i].CameraID
		cameras[i].PublishMainPath = truckID + "/" + camID + "/main"
		cameras[i].PublishSubPath = truckID + "/" + camID + "/sub"
		if c.streams != nil {
			cameras[i].WhepMainURL = c.streams.CameraURL(truckID, camID, "main")
			cameras[i].WhepSubURL = c.streams.CameraURL(truckID, camID, "sub")
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"truckId":          truckID,
		"deviceOnline":     deviceOnline,
		"deviceLastSeenAt": lastSeen,
		"cameras":          cameras,
	})
}

func (c *CameraController) SetViewAccess(w http.ResponseWriter, r *http.Request) {
	var request struct {
		ViewBlocked *bool `json:"viewBlocked"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil || request.ViewBlocked == nil {
		writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidTruckRequest, "viewBlocked boolean is required")
		return
	}
	found, err := db.SetCameraViewBlocked(c.database, r.PathValue("truckID"), r.PathValue("cameraID"), *request.ViewBlocked)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeCamerasUnavailable, apiresponse.MessageCamerasUnavailableForTruck)
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, apiresponse.CodeCameraNotFound, apiresponse.MessageCameraNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *CameraController) SetStreamControl(w http.ResponseWriter, r *http.Request) {
	var request struct {
		StreamEnabled *bool `json:"streamEnabled"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil || request.StreamEnabled == nil {
		writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidTruckRequest, "streamEnabled boolean is required")
		return
	}
	found, err := db.SetCameraDesiredStreamEnabled(c.database, r.PathValue("truckID"), r.PathValue("cameraID"), *request.StreamEnabled)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeCamerasUnavailable, apiresponse.MessageCamerasUnavailableForTruck)
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, apiresponse.CodeCameraNotFound, apiresponse.MessageCameraNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *CameraController) UserCameraAccess(w http.ResponseWriter, r *http.Request) {
	user, truck := r.PathValue("userID"), r.PathValue("truckID")
	if r.Method == http.MethodGet {
		rows, err := c.database.QueryContext(r.Context(), `SELECT c.camera_id, b.camera_id IS NOT NULL FROM cameras c
    JOIN user_trucks ut ON ut.truck_id=c.truck_id AND ut.user_id=$1
    LEFT JOIN user_camera_blocks b ON (b.user_id,b.truck_id,b.camera_id)=(ut.user_id,c.truck_id,c.camera_id)
    WHERE c.truck_id=$2 ORDER BY c.camera_id`, user, truck)
		if err != nil {
			http.Error(w, "camera permissions unavailable", 503)
			return
		}
		defer rows.Close()
		permissions := map[string]bool{}
		for rows.Next() {
			var id string
			var blocked bool
			if err := rows.Scan(&id, &blocked); err != nil {
				http.Error(w, "camera permissions unavailable", 503)
				return
			}
			permissions[id] = blocked
		}
		if rows.Err() != nil {
			http.Error(w, "camera permissions unavailable", 503)
			return
		}
		writeJSON(w, 200, permissions)
		return
	}
	var input struct {
		Blocked *bool `json:"blocked"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input) != nil || input.Blocked == nil {
		http.Error(w, "blocked is required", 400)
		return
	}
	query := `DELETE FROM user_camera_blocks WHERE user_id=$1 AND truck_id=$2 AND camera_id=$3`
	if *input.Blocked {
		query = `INSERT INTO user_camera_blocks(user_id,truck_id,camera_id) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`
	}
	if _, err := c.database.ExecContext(r.Context(), query, user, truck, r.PathValue("cameraID")); err != nil {
		http.Error(w, "unable to change camera permission", 409)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
