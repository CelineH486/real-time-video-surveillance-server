package controllers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"real-time-video-surveillance-system/apiresponse"
	"real-time-video-surveillance-system/db"
	"real-time-video-surveillance-system/models"
	"real-time-video-surveillance-system/services"
)

var fixedLocationTime = time.Date(2026, time.October, 26, 12, 0, 0, 0, time.UTC)

func newLocationMock(t *testing.T) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()
	database, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("create SQL mock: %v", err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet SQL expectations: %v", err)
		}
		_ = database.Close()
	})
	return database, mock
}

func expectLocationAuthentication(mock sqlmock.Sqlmock, allowed bool) {
	expectLocationAuthenticationAs(mock, "general_user", allowed)
}

func expectLocationAuthenticationAs(mock sqlmock.Sqlmock, accountRole string, allowed bool) {
	mock.ExpectQuery(`FROM user_api_tokens t\s+INNER JOIN users u`).
		WithArgs(db.APITokenHash("test-token"), sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "email", "display_name", "account_role", "must_change_password"}).
			AddRow("user-1", "driver@example.com", "Test Driver", accountRole, false))
	mock.ExpectQuery(`(?s)SELECT EXISTS\s*\(\s*SELECT 1\s+FROM users u\s+INNER JOIN trucks t ON t\.truck_id = \$2 AND t\.is_enabled = TRUE.*u\.status = 'active'.*u\.account_role = 'super_user'`).
		WithArgs("user-1", "truck-1").
		WillReturnRows(sqlmock.NewRows([]string{"allowed"}).AddRow(allowed))
}

func locationRows(location models.TruckLocation) *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"truck_id", "latitude", "longitude", "altitude_m", "speed_kmh",
		"heading_degrees", "accuracy_m", "satellites", "fix_quality",
		"recorded_at", "received_at", "stopped_since",
		"stop_anchor_latitude", "stop_anchor_longitude",
	}).AddRow(
		location.TruckID, location.Latitude, location.Longitude, location.AltitudeM,
		location.SpeedKmh, location.HeadingDegrees, location.AccuracyM,
		location.Satellites, location.FixQuality, location.RecordedAt,
		location.ReceivedAt, location.StoppedSince, location.StopAnchorLatitude,
		location.StopAnchorLongitude,
	)
}

func locationRequest(method, target, body string) *http.Request {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.SetPathValue("truckID", "truck-1")
	req.Header.Set("Authorization", "Bearer test-token")
	return req
}

func assertLocationError(t *testing.T, recorder *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if recorder.Code != status {
		t.Fatalf("status = %d, want %d; body = %s", recorder.Code, status, recorder.Body.String())
	}
	var response apiresponse.ErrorBody
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if response.Error.Code != code {
		t.Errorf("error code = %q, want %q", response.Error.Code, code)
	}
}

func TestNewLocationController(t *testing.T) {
	// Arrange
	var database *sql.DB

	// Act
	controller := NewLocationController(database)

	// Assert
	if controller == nil {
		t.Fatal("NewLocationController returned nil")
	}
	if controller.now == nil {
		t.Error("controller clock is nil")
	}
	if controller.subscribers == nil {
		t.Error("controller subscriber map is nil")
	}
}

func TestLocationControllerCurrentRequiresAuthentication(t *testing.T) {
	// Arrange
	controller := NewLocationController(nil)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/trucks/truck-1/location", nil)
	req.SetPathValue("truckID", "truck-1")

	// Act
	controller.Current(recorder, req)

	// Assert
	assertLocationError(t, recorder, http.StatusUnauthorized, apiresponse.CodeAuthenticationRequired)
}

func TestLocationControllerCurrent_ReturnsCurrentLocation(t *testing.T) {
	// Arrange
	database, mock := newLocationMock(t)
	expectLocationAuthentication(mock, true)

	stoppedSince := fixedLocationTime.Add(-90 * time.Second)
	mock.ExpectQuery(`FROM truck_location_state`).WithArgs("truck-1").
		WillReturnRows(locationRows(models.TruckLocation{
			TruckID: "truck-1", Latitude: 25.033, Longitude: 121.5654,
			SpeedKmh: 0, FixQuality: 1, RecordedAt: fixedLocationTime.Add(-time.Minute),
			ReceivedAt: fixedLocationTime.Add(-time.Minute), StoppedSince: &stoppedSince,
		}))

	controller := NewLocationController(database)
	controller.now = func() time.Time { return fixedLocationTime }
	recorder := httptest.NewRecorder()
	req := locationRequest(http.MethodGet, "/trucks/truck-1/location", "")

	handler := services.NewAuthService(database).Middleware(controller.Current)

	// Act
	handler(recorder, req)

	// Assert
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var location models.TruckLocation
	if err := json.Unmarshal(recorder.Body.Bytes(), &location); err != nil {
		t.Fatalf("decode location response: %v", err)
	}
	if location.TruckID != "truck-1" || location.StoppedSeconds == nil || *location.StoppedSeconds != 90 {
		t.Errorf("unexpected current location: %+v", location)
	}
}

func TestLocationControllerCurrent_ReturnsNotFound(t *testing.T) {
	// Arrange
	database, mock := newLocationMock(t)
	expectLocationAuthentication(mock, true)

	mock.ExpectQuery(`FROM truck_location_state`).WithArgs("truck-1").
		WillReturnError(sql.ErrNoRows)

	controller := NewLocationController(database)
	controller.now = func() time.Time { return fixedLocationTime }
	recorder := httptest.NewRecorder()
	req := locationRequest(http.MethodGet, "/trucks/truck-1/location", "")

	handler := services.NewAuthService(database).Middleware(controller.Current)

	// Act
	handler(recorder, req)

	// Assert
	assertLocationError(t, recorder, http.StatusNotFound, apiresponse.CodeLocationNotFound)
}

func TestLocationControllerCurrent_ReportsDatabaseFailure(t *testing.T) {
	// Arrange
	database, mock := newLocationMock(t)
	expectLocationAuthentication(mock, true)

	mock.ExpectQuery(`FROM truck_location_state`).WithArgs("truck-1").
		WillReturnError(errors.New("database unavailable"))

	controller := NewLocationController(database)
	controller.now = func() time.Time { return fixedLocationTime }
	recorder := httptest.NewRecorder()
	req := locationRequest(http.MethodGet, "/trucks/truck-1/location", "")

	handler := services.NewAuthService(database).Middleware(controller.Current)

	// Act
	handler(recorder, req)

	// Assert
	assertLocationError(t, recorder, http.StatusServiceUnavailable, apiresponse.CodeLocationUnavailable)
}

func TestLocationControllerCurrentRejectsUnassignedTruck(t *testing.T) {
	// Arrange
	database, mock := newLocationMock(t)
	expectLocationAuthentication(mock, false)
	controller := NewLocationController(database)
	recorder := httptest.NewRecorder()
	req := locationRequest(http.MethodGet, "/trucks/truck-1/location", "")

	handler := services.NewAuthService(database).Middleware(controller.Current)

	// Act
	handler(recorder, req)

	// Assert
	assertLocationError(t, recorder, http.StatusForbidden, apiresponse.CodeTruckAccessDenied)
}

func TestLocationEndpointsRejectTruckWithoutCurrentAccess(t *testing.T) {
	tests := []struct {
		name    string
		method  string
		target  string
		body    string
		handler func(*LocationController) http.HandlerFunc
	}{
		{
			name:   "current location",
			method: http.MethodGet, target: "/api/trucks/truck-1/location",
			handler: func(controller *LocationController) http.HandlerFunc { return controller.Current },
		},
		{
			name:   "history",
			method: http.MethodGet, target: "/api/trucks/truck-1/locations/history?date=2026-10-26",
			handler: func(controller *LocationController) http.HandlerFunc { return controller.History },
		},
		{
			name:   "websocket stream",
			method: http.MethodGet, target: "/api/trucks/truck-1/locations/ws",
			handler: func(controller *LocationController) http.HandlerFunc { return controller.Stream },
		},
		{
			name:   "location ingestion",
			method: http.MethodPost, target: "/api/trucks/truck-1/locations",
			body:    `{"latitude":25.033,"longitude":121.5654,"fixQuality":1}`,
			handler: func(controller *LocationController) http.HandlerFunc { return controller.Create },
		},
	}

	for _, role := range []string{"general_user", "super_user"} {
		for _, test := range tests {
			t.Run(role+"/"+test.name, func(t *testing.T) {
				database, mock := newLocationMock(t)
				expectLocationAuthenticationAs(mock, role, false)
				controller := NewLocationController(database)
				recorder := httptest.NewRecorder()
				request := locationRequest(test.method, test.target, test.body)

				services.NewAuthService(database).Middleware(test.handler(controller))(recorder, request)

				assertLocationError(t, recorder, http.StatusForbidden, apiresponse.CodeTruckAccessDenied)
			})
		}
	}
}

func TestLocationControllerCreateRejectsInvalidInput_MalformedJSON(t *testing.T) {
	// Arrange
	database, mock := newLocationMock(t)
	expectLocationAuthentication(mock, true)
	controller := NewLocationController(database)
	controller.now = func() time.Time { return fixedLocationTime }
	recorder := httptest.NewRecorder()
	req := locationRequest(http.MethodPost, "/trucks/truck-1/location", `{"latitude":`)

	handler := services.NewAuthService(database).Middleware(controller.Create)

	// Act
	handler(recorder, req)

	// Assert
	assertLocationError(t, recorder, http.StatusBadRequest, apiresponse.CodeInvalidLocation)
}

func TestLocationControllerCreateRejectsInvalidInput_UnknownField(t *testing.T) {
	// Arrange
	database, mock := newLocationMock(t)
	expectLocationAuthentication(mock, true)
	controller := NewLocationController(database)
	controller.now = func() time.Time { return fixedLocationTime }
	recorder := httptest.NewRecorder()
	req := locationRequest(http.MethodPost, "/trucks/truck-1/location", `{"latitude":25,"longitude":121,"speedKmh":5,"fixQuality":1,"extra":true}`)

	handler := services.NewAuthService(database).Middleware(controller.Create)

	// Act
	handler(recorder, req)

	// Assert
	assertLocationError(t, recorder, http.StatusBadRequest, apiresponse.CodeInvalidLocation)
}

func TestLocationControllerCreateRejectsInvalidInput_InvalidCoordinates(t *testing.T) {
	// Arrange
	database, mock := newLocationMock(t)
	expectLocationAuthentication(mock, true)
	controller := NewLocationController(database)
	controller.now = func() time.Time { return fixedLocationTime }
	recorder := httptest.NewRecorder()
	req := locationRequest(http.MethodPost, "/trucks/truck-1/location", `{"latitude":91,"longitude":121,"speedKmh":5,"fixQuality":1}`)

	handler := services.NewAuthService(database).Middleware(controller.Create)

	// Act
	handler(recorder, req)

	// Assert
	assertLocationError(t, recorder, http.StatusBadRequest, apiresponse.CodeInvalidLocation)
}

func TestLocationControllerCreateReportsReadAndWriteFailures_CurrentLocationReadFails(t *testing.T) {
	// Arrange
	database, mock := newLocationMock(t)
	expectLocationAuthentication(mock, true)

	mock.ExpectQuery(`FROM truck_location_state`).WithArgs("truck-1").
		WillReturnError(errors.New("read failed"))

	controller := NewLocationController(database)
	controller.now = func() time.Time { return fixedLocationTime }
	recorder := httptest.NewRecorder()
	req := locationRequest(http.MethodPost, "/trucks/truck-1/location", `{"latitude":25.033,"longitude":121.5654,"speedKmh":8,"fixQuality":1}`)

	handler := services.NewAuthService(database).Middleware(controller.Create)

	// Act
	handler(recorder, req)

	// Assert
	assertLocationError(t, recorder, http.StatusServiceUnavailable, apiresponse.CodeLocationUnavailable)
}

func TestLocationControllerCreateReportsReadAndWriteFailures_LocationWriteFails(t *testing.T) {
	// Arrange
	database, mock := newLocationMock(t)
	expectLocationAuthentication(mock, true)

	mock.ExpectQuery(`FROM truck_location_state`).WithArgs("truck-1").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectBegin().WillReturnError(errors.New("begin failed"))

	controller := NewLocationController(database)
	controller.now = func() time.Time { return fixedLocationTime }
	recorder := httptest.NewRecorder()
	req := locationRequest(http.MethodPost, "/trucks/truck-1/location", `{"latitude":25.033,"longitude":121.5654,"speedKmh":8,"fixQuality":1}`)

	handler := services.NewAuthService(database).Middleware(controller.Create)

	// Act
	handler(recorder, req)

	// Assert
	assertLocationError(t, recorder, http.StatusServiceUnavailable, apiresponse.CodeLocationUnavailable)
}

func TestLocationControllerCreateSavesAndBroadcastsLocation(t *testing.T) {
	// Arrange
	database, mock := newLocationMock(t)
	expectLocationAuthentication(mock, true)
	recordedAt := fixedLocationTime.Add(-30 * time.Second)
	stoppedSince := fixedLocationTime.Add(-2 * time.Minute)
	anchorLat, anchorLon := 25.033, 121.5654
	previous := models.TruckLocation{
		TruckID: "truck-1", Latitude: anchorLat, Longitude: anchorLon,
		SpeedKmh: 0, FixQuality: 1, RecordedAt: fixedLocationTime.Add(-time.Minute),
		ReceivedAt: fixedLocationTime.Add(-time.Minute), StoppedSince: &stoppedSince,
		StopAnchorLatitude: &anchorLat, StopAnchorLongitude: &anchorLon,
	}
	saved := previous
	saved.Latitude = 25.03301
	saved.Longitude = 121.56541
	saved.RecordedAt = recordedAt
	saved.ReceivedAt = fixedLocationTime

	mock.ExpectQuery(`FROM truck_location_state`).WithArgs("truck-1").WillReturnRows(locationRows(previous))
	mock.ExpectBegin()
	mock.ExpectExec(`INSERT INTO truck_locations`).WithArgs(
		"truck-1", saved.Latitude, saved.Longitude, nil, float64(0), nil, nil, nil, 1,
		recordedAt, fixedLocationTime,
	).WillReturnResult(sqlmock.NewResult(1, 1))
	// Verify that the stop anchor calculated from the previous location reaches persistence.
	mock.ExpectExec(`INSERT INTO truck_location_state`).WithArgs(
		"truck-1", saved.Latitude, saved.Longitude, nil, float64(0), nil, nil, nil, 1,
		recordedAt, fixedLocationTime, anchorLat, anchorLon, stoppedSince,
	).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`DELETE FROM truck_locations WHERE recorded_at < \$1`).
		WithArgs(time.Date(2026, time.October, 19, 16, 0, 0, 0, time.UTC)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()
	mock.ExpectQuery(`FROM truck_location_state`).WithArgs("truck-1").WillReturnRows(locationRows(saved))

	controller := NewLocationController(database)
	controller.now = func() time.Time { return fixedLocationTime }
	subscriber, unsubscribe := controller.subscribe("user-1", "truck-1")
	defer unsubscribe()
	recorder := httptest.NewRecorder()
	body := `{"latitude":25.03301,"longitude":121.56541,"speedKmh":0,"fixQuality":1,"recordedAt":"` + recordedAt.Format(time.RFC3339) + `"}`
	req := locationRequest(http.MethodPost, "/trucks/truck-1/location", body)

	handler := services.NewAuthService(database).Middleware(controller.Create)

	// Act
	handler(recorder, req)

	// Assert
	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body = %s", recorder.Code, http.StatusCreated, recorder.Body.String())
	}
	var response models.TruckLocation
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode created location: %v", err)
	}
	if response.TruckID != "truck-1" || response.Latitude != saved.Latitude {
		t.Errorf("unexpected created location: %+v", response)
	}
	select {
	case update := <-subscriber.updates:
		if update.RecordedAt != recordedAt {
			t.Errorf("broadcast recordedAt = %v, want %v", update.RecordedAt, recordedAt)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for created location broadcast")
	}
}

func TestLocationBroadcastKeepsNewestUpdate(t *testing.T) {
	// Arrange
	controller := NewLocationController(nil)
	subscriber, unsubscribe := controller.subscribe("user-1", "truck-1")
	defer unsubscribe()

	// Act
	controller.broadcast(models.TruckLocation{TruckID: "other-truck", Latitude: 1})
	controller.broadcast(models.TruckLocation{TruckID: "truck-1", Latitude: 24.1})
	controller.broadcast(models.TruckLocation{TruckID: "truck-1", Latitude: 24.2})

	// Assert
	select {
	case location := <-subscriber.updates:
		if location.Latitude != 24.2 {
			t.Fatalf("latitude = %f, want newest latitude 24.2", location.Latitude)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for location update")
	}
}

func TestLocationHistoryCleanupSchedulesInitialCleanup(t *testing.T) {
	// Arrange
	controller := &LocationController{}
	now := time.Date(2026, 10, 14, 1, 0, 0, 0, time.UTC)

	// Act
	cutoff := controller.locationHistoryCleanupCutoff(now)

	// Assert
	if cutoff.IsZero() {
		t.Fatal("expected first location update to schedule cleanup")
	}
}

func TestLocationHistoryCleanupSkipsSecondCleanupOnSameTaiwanDay(t *testing.T) {
	// Arrange
	controller := &LocationController{
		lastCleanup: time.Date(2026, 10, 7, 16, 0, 0, 0, time.UTC),
	}
	now := time.Date(2026, 10, 14, 2, 0, 0, 0, time.UTC)

	// Act
	cutoff := controller.locationHistoryCleanupCutoff(now)

	// Assert
	if !cutoff.IsZero() {
		t.Fatal("expected same-day cleanup to be skipped")
	}
}

func TestLocationHistoryCleanupSchedulesCleanupOnNextTaiwanDay(t *testing.T) {
	// Arrange
	controller := &LocationController{
		lastCleanup: time.Date(2026, 10, 7, 16, 0, 0, 0, time.UTC),
	}
	now := time.Date(2026, 10, 15, 1, 0, 0, 0, time.UTC)

	// Act
	cutoff := controller.locationHistoryCleanupCutoff(now)

	// Assert
	if cutoff.IsZero() {
		t.Fatal("expected next-day location update to schedule cleanup")
	}
}

func TestLocationSubscribeUnsubscribeRemovesEmptyTruckEntry(t *testing.T) {
	// Arrange
	controller := NewLocationController(nil)
	first, unsubscribeFirst := controller.subscribe("user-1", "truck-1")
	second, unsubscribeSecond := controller.subscribe("user-2", "truck-1")

	// Act
	unsubscribeFirst()
	remainingSubscribers := len(controller.subscribers["truck-1"])
	unsubscribeSecond()
	_, exists := controller.subscribers["truck-1"]

	// Assert
	if remainingSubscribers != 1 {
		t.Fatalf("subscriber count = %d, want 1", remainingSubscribers)
	}
	if first.userID != "user-1" || first.truckID != "truck-1" || second.userID != "user-2" || second.truckID != "truck-1" {
		t.Errorf("subscriber identities were not retained: first=(%q,%q), second=(%q,%q)", first.userID, first.truckID, second.userID, second.truckID)
	}
	if exists {
		t.Error("truck subscriber entry still exists after the last unsubscribe")
	}
}

func TestLocationControllerStreamSendsBroadcast(t *testing.T) {
	// Arrange
	database, mock := newLocationMock(t)
	expectLocationAuthentication(mock, true)
	// No initial location keeps this test focused on subsequent broadcasts.
	mock.ExpectQuery(`FROM truck_location_state`).WithArgs("truck-1").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(`(?s)SELECT EXISTS\s*\(\s*SELECT 1\s+FROM users u\s+INNER JOIN trucks t`).
		WithArgs("user-1", "truck-1").
		WillReturnRows(sqlmock.NewRows([]string{"allowed"}).AddRow(true))
	controller := NewLocationController(database)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /trucks/{truckID}/stream", services.NewAuthService(database).Middleware(controller.Stream))
	server := httptest.NewServer(mux)
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	streamURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/trucks/truck-1/stream"
	want := models.TruckLocation{
		TruckID: "truck-1", Latitude: 25.033, Longitude: 121.5654,
		SpeedKmh: 12, FixQuality: 1, RecordedAt: fixedLocationTime, ReceivedAt: fixedLocationTime,
	}
	var got models.TruckLocation

	// Act
	conn, _, err := websocket.Dial(ctx, streamURL, &websocket.DialOptions{
		Subprotocols: []string{"bearer", "test-token"},
	})
	if err != nil {
		t.Fatalf("connect to location stream: %v", err)
	}
	defer conn.CloseNow()

	// Wait until the handler has registered the subscriber before broadcasting.
	deadline := time.Now().Add(time.Second)
	for {
		controller.mu.Lock()
		count := len(controller.subscribers["truck-1"])
		controller.mu.Unlock()
		if count == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("stream subscriber was not registered")
		}
		time.Sleep(5 * time.Millisecond)
	}

	controller.broadcast(want)
	readErr := wsjson.Read(ctx, conn, &got)
	closeErr := conn.Close(websocket.StatusNormalClosure, "test complete")

	// Assert
	if readErr != nil {
		t.Fatalf("read streamed location: %v", readErr)
	}
	if got.TruckID != want.TruckID || got.Latitude != want.Latitude {
		t.Errorf("streamed location = %+v, want %+v", got, want)
	}
	if closeErr != nil {
		t.Fatalf("close location stream: %v", closeErr)
	}
}

func TestLocationControllerStreamRevokesOnlyUserWithoutTruckAccess(t *testing.T) {
	database, mock := newLocationMock(t)
	mock.MatchExpectationsInOrder(false)

	expectStreamUser := func(token, userID string) {
		mock.ExpectQuery(`FROM user_api_tokens t\s+INNER JOIN users u`).
			WithArgs(db.APITokenHash(token), sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{"user_id", "email", "display_name", "account_role", "must_change_password"}).
				AddRow(userID, userID+"@example.com", userID, "general_user", false))
		mock.ExpectQuery(`(?s)SELECT EXISTS\s*\(\s*SELECT 1\s+FROM users u\s+INNER JOIN trucks t`).
			WithArgs(userID, "truck-1").
			WillReturnRows(sqlmock.NewRows([]string{"allowed"}).AddRow(true))
		mock.ExpectQuery(`FROM truck_location_state`).WithArgs("truck-1").
			WillReturnError(sql.ErrNoRows)
	}
	expectStreamUser("token-a", "user-a")
	expectStreamUser("token-b", "user-b")
	for _, userID := range []string{"user-a", "user-b"} {
		mock.ExpectQuery(`(?s)SELECT EXISTS\s*\(\s*SELECT 1\s+FROM users u\s+INNER JOIN trucks t`).
			WithArgs(userID, "truck-1").
			WillReturnRows(sqlmock.NewRows([]string{"allowed"}).AddRow(true))
	}
	mock.ExpectQuery(`(?s)SELECT EXISTS\s*\(\s*SELECT 1\s+FROM users u\s+INNER JOIN trucks t`).
		WithArgs("user-a", "truck-1").
		WillReturnRows(sqlmock.NewRows([]string{"allowed"}).AddRow(false))
	mock.ExpectQuery(`(?s)SELECT EXISTS\s*\(\s*SELECT 1\s+FROM users u\s+INNER JOIN trucks t`).
		WithArgs("user-b", "truck-1").
		WillReturnRows(sqlmock.NewRows([]string{"allowed"}).AddRow(true))

	controller := NewLocationController(database)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /trucks/{truckID}/stream", services.NewAuthService(database).Middleware(controller.Stream))
	server := httptest.NewServer(mux)
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	streamURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/trucks/truck-1/stream"
	connect := func(token string) *websocket.Conn {
		t.Helper()
		conn, _, err := websocket.Dial(ctx, streamURL, &websocket.DialOptions{
			Subprotocols: []string{"bearer", token},
		})
		if err != nil {
			t.Fatalf("connect %s location stream: %v", token, err)
		}
		return conn
	}
	connA := connect("token-a")
	defer connA.CloseNow()
	connB := connect("token-b")
	defer connB.CloseNow()

	deadline := time.Now().Add(time.Second)
	for {
		controller.mu.Lock()
		count := len(controller.subscribers["truck-1"])
		controller.mu.Unlock()
		if count == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("registered subscriber count did not reach 2; got %d", count)
		}
		time.Sleep(5 * time.Millisecond)
	}

	type readResult struct {
		status websocket.StatusCode
		err    error
	}
	closedA := make(chan readResult, 1)
	go func() {
		_, _, err := connA.Read(ctx)
		closedA <- readResult{status: websocket.CloseStatus(err), err: err}
	}()
	select {
	case result := <-closedA:
		if result.status != websocket.StatusPolicyViolation {
			t.Fatalf("revoked User A close status = %v (error %v), want policy violation", result.status, result.err)
		}
	case <-ctx.Done():
		t.Fatal("timed out waiting for User A stream to close after access revocation")
	}

	want := models.TruckLocation{TruckID: "truck-1", Latitude: 25.033, Longitude: 121.5654, RecordedAt: fixedLocationTime}
	controller.broadcast(want)
	var got models.TruckLocation
	if err := wsjson.Read(ctx, connB, &got); err != nil {
		t.Fatalf("User B stream was interrupted with User A: %v", err)
	}
	if got.TruckID != want.TruckID || got.Latitude != want.Latitude {
		t.Errorf("User B received location = %+v, want %+v", got, want)
	}
	time.Sleep(100 * time.Millisecond)
}
