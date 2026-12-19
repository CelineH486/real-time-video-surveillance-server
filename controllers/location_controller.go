package controllers

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"real-time-video-surveillance-system/apiresponse"
	"real-time-video-surveillance-system/db"
	"real-time-video-surveillance-system/models"
	"real-time-video-surveillance-system/services"
)

type LocationController struct {
	database    *sql.DB
	now         func() time.Time
	subscribers map[string]map[*locationSubscriber]struct{}
	mu          sync.Mutex
	cleanupMu   sync.Mutex
	lastCleanup time.Time
}

const locationAuthorizationRecheckInterval = time.Second

type locationSubscriber struct {
	userID  string
	truckID string
	updates chan models.TruckLocation
}

func (c *LocationController) locationHistoryCleanupCutoff(now time.Time) time.Time {
	cutoff := services.LocationHistoryCutoff(now)
	c.cleanupMu.Lock()
	defer c.cleanupMu.Unlock()
	if !c.lastCleanup.Before(cutoff) {
		return time.Time{}
	}
	c.lastCleanup = cutoff
	return cutoff
}

func (c *LocationController) History(w http.ResponseWriter, r *http.Request) {
	truckID := r.PathValue("truckID")
	if _, ok := requireTruckAccess(c.database, w, r, truckID); !ok {
		return
	}
	start, end, err := services.LocationHistoryDayRange(r.URL.Query().Get("date"), c.now())
	if err != nil {
		writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidLocationHistoryDate, apiresponse.MessageInvalidLocationHistoryDate)
		return
	}
	locations, err := db.TruckLocationHistory(c.database, truckID, start, end)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeLocationUnavailable, apiresponse.MessageLocationUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, locations)
}

func NewLocationController(database *sql.DB) *LocationController {
	return &LocationController{
		database: database, now: time.Now,
		subscribers: make(map[string]map[*locationSubscriber]struct{}),
	}
}

func (c *LocationController) Current(w http.ResponseWriter, r *http.Request) {
	truckID := r.PathValue("truckID")
	if _, ok := requireTruckAccess(c.database, w, r, truckID); !ok {
		return
	}
	location, found, err := db.CurrentTruckLocation(c.database, truckID, c.now())
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeLocationUnavailable, apiresponse.MessageLocationUnavailable)
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, apiresponse.CodeLocationNotFound, apiresponse.MessageLocationNotFound)
		return
	}
	writeJSON(w, http.StatusOK, location)
}

func (c *LocationController) Stream(w http.ResponseWriter, r *http.Request) {
	truckID := r.PathValue("truckID")
	user, ok := requireTruckAccess(c.database, w, r, truckID)
	if !ok {
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{"bearer"}})
	if err != nil {
		return
	}
	defer conn.CloseNow()

	ctx := conn.CloseRead(context.Background())
	subscriber, unsubscribe := c.subscribe(user.UserID, truckID)
	defer unsubscribe()

	location, found, err := db.CurrentTruckLocation(c.database, truckID, c.now())
	if err != nil {
		conn.Close(websocket.StatusInternalError, "location unavailable")
		return
	}
	allowed, err := db.UserCanAccessTruck(c.database, user.UserID, truckID)
	if err != nil {
		conn.Close(websocket.StatusInternalError, "authorization unavailable")
		return
	}
	if !allowed {
		conn.Close(websocket.StatusPolicyViolation, "truck access revoked")
		return
	}
	if found {
		writeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := wsjson.Write(writeCtx, conn, location)
		cancel()
		if err != nil {
			return
		}
	}

	accessTicker := time.NewTicker(locationAuthorizationRecheckInterval)
	defer accessTicker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case location := <-subscriber.updates:
			writeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			err := wsjson.Write(writeCtx, conn, location)
			cancel()
			if err != nil {
				return
			}
		case <-accessTicker.C:
			allowed, err := db.UserCanAccessTruck(c.database, subscriber.userID, subscriber.truckID)
			if err != nil {
				conn.Close(websocket.StatusInternalError, "authorization unavailable")
				return
			}
			if !allowed {
				conn.Close(websocket.StatusPolicyViolation, "truck access revoked")
				return
			}
		}
	}
}

func (c *LocationController) subscribe(userID, truckID string) (*locationSubscriber, func()) {
	subscriber := &locationSubscriber{
		userID: userID, truckID: truckID,
		updates: make(chan models.TruckLocation, 1),
	}
	c.mu.Lock()
	if c.subscribers[truckID] == nil {
		c.subscribers[truckID] = make(map[*locationSubscriber]struct{})
	}
	c.subscribers[truckID][subscriber] = struct{}{}
	c.mu.Unlock()
	return subscriber, func() {
		c.mu.Lock()
		delete(c.subscribers[truckID], subscriber)
		if len(c.subscribers[truckID]) == 0 {
			delete(c.subscribers, truckID)
		}
		c.mu.Unlock()
	}
}

func (c *LocationController) broadcast(location models.TruckLocation) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for subscriber := range c.subscribers[location.TruckID] {
		select {
		case subscriber.updates <- location:
		default:
			select {
			case <-subscriber.updates:
			default:
			}
			select {
			case subscriber.updates <- location:
			default:
			}
		}
	}
}

func (c *LocationController) Create(w http.ResponseWriter, r *http.Request) {
	truckID := r.PathValue("truckID")
	if services.AuthenticatedDeviceTruckID(r.Context()) != truckID {
		if _, ok := requireTruckAccess(c.database, w, r, truckID); !ok {
			return
		}
	}
	var input models.LocationInput
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidLocation, apiresponse.MessageInvalidLocation)
		return
	}
	now := c.now().UTC()
	if err := services.ValidateLocation(input, now); err != nil {
		writeError(w, http.StatusBadRequest, apiresponse.CodeInvalidLocation, apiresponse.MessageInvalidLocation)
		return
	}
	recordedAt := now
	if input.RecordedAt != nil {
		recordedAt = input.RecordedAt.UTC()
	}
	previous, found, err := db.CurrentTruckLocation(c.database, truckID, now)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeLocationUnavailable, apiresponse.MessageLocationUnavailable)
		return
	}
	var previousPtr *models.TruckLocation
	if found && !recordedAt.Before(previous.RecordedAt) {
		previousPtr = &previous
	}
	anchorLat, anchorLon, stoppedSince := services.StopState(previousPtr, input, recordedAt)
	location, err := db.SaveTruckLocation(
		c.database, truckID, input, recordedAt, now,
		c.locationHistoryCleanupCutoff(now), anchorLat, anchorLon, stoppedSince,
	)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, apiresponse.CodeLocationUnavailable, apiresponse.MessageLocationUnavailable)
		return
	}
	c.broadcast(location)
	writeJSON(w, http.StatusCreated, location)
}
