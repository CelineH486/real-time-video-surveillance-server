package controllers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"real-time-video-surveillance-system/db"
	"real-time-video-surveillance-system/services"
)

const (
	recordingTruckID  = "truck001"
	recordingCameraID = "cam01"
	recordingUserID   = "user001"
	recordingToken    = "recording-test-token"
	recordingStart    = "2026-10-20T08:00:00Z"
)

var recordingStartTime = time.Date(2026, time.October, 20, 8, 0, 0, 0, time.UTC)

func newRecordingMock(t *testing.T) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()

	database, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("create SQL mock: %v", err)
	}

	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet SQL expectations: %v", err)
		}

		mock.ExpectClose()

		if err := database.Close(); err != nil {
			t.Errorf("close SQL mock: %v", err)
		}
	})

	return database, mock
}

func expectRecordingUser(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(`FROM user_api_tokens t\s+INNER JOIN users u`).
		WithArgs(db.APITokenHash(recordingToken), sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "email", "display_name", "account_role", "must_change_password"}).
			AddRow("user001", "test@example.com", "Test User", "general_user", false))
}

func expectRecordingAccess(mock sqlmock.Sqlmock, allowed bool, queryErr error) {
	expected := mock.ExpectQuery(`SELECT EXISTS`).
		WithArgs("user001", recordingTruckID)
	if queryErr != nil {
		expected.WillReturnError(queryErr)
		return
	}
	expected.WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(allowed))
}

func expectRecordingCamera(mock sqlmock.Sqlmock, exists bool, queryErr error) {
	expected := mock.ExpectQuery(`FROM cameras WHERE truck_id = \$1 AND camera_id = \$2`).
		WithArgs(recordingTruckID, recordingCameraID)
	if queryErr != nil {
		expected.WillReturnError(queryErr)
		return
	}
	expected.WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(exists))
}

func expectRecordingStreamAuthorization(mock sqlmock.Sqlmock, userVersion, truckVersion int64) {
	mock.ExpectQuery(`SELECT u\.account_role, u\.auth_version, t\.auth_version`).
		WithArgs(recordingUserID, recordingTruckID, recordingCameraID).
		WillReturnRows(sqlmock.NewRows([]string{"account_role", "user_auth_version", "truck_auth_version"}).
			AddRow("general_user", userVersion, truckVersion))
}

func recordingStreamService() *services.StreamService {
	return services.NewStreamService("https://stream.example", "recording-test-signing-key", "publish-password")
}

func signRecordingAccess(streams *services.StreamService, truckID, cameraID string, start time.Time, duration float64, expires time.Time) string {
	return streams.SignRecordingAccess(recordingUserID, truckID, cameraID, 1, 1, start, duration, expires)
}

func recordingServices(baseURL string) (*services.RecordingService, *services.StreamService) {
	streams := recordingStreamService()
	return services.NewRecordingService(baseURL, "https://api.example", streams), streams
}

func recordingRequest(method, target, body string) *http.Request {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.SetPathValue("truckID", recordingTruckID)
	req.SetPathValue("cameraID", recordingCameraID)
	req.Header.Set("Authorization", "Bearer "+recordingToken)
	return req
}

func recordingAuthorizedRequest(database *sql.DB, next http.HandlerFunc, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	services.NewAuthService(database).Middleware(next)(rec, req)
	return rec
}

func expectRecordingStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, want, rec.Body.String())
	}
}

func TestNewRecordingController(t *testing.T) {
	// Arrange
	var database *sql.DB

	// Act
	controller := NewRecordingController(database, nil, nil)

	// Assert
	if controller == nil {
		t.Fatal("NewRecordingController returned nil")
	}
}

func TestRecordingController_List_Unauthorized(t *testing.T) {
	// Arrange
	controller := NewRecordingController(nil, nil, nil)
	req := recordingRequest(http.MethodGet, "/api/trucks/truck001/recordings?cameraId=cam01", "")
	rec := httptest.NewRecorder()

	// Act
	controller.List(rec, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusUnauthorized)
}

func TestRecordingController_Play_Unauthorized(t *testing.T) {
	// Arrange
	controller := NewRecordingController(nil, nil, nil)
	req := recordingRequest(http.MethodPost, "/api/trucks/truck001/cameras/cam01/play", "")
	rec := httptest.NewRecorder()

	// Act
	controller.Play(rec, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusUnauthorized)
}

func TestRecordingController_List_AccessErrors_Forbidden(t *testing.T) {
	// Arrange
	database, mock := newRecordingMock(t)
	expectRecordingUser(mock)
	expectRecordingAccess(mock, false, nil)
	controller := NewRecordingController(database, nil, nil)
	req := recordingRequest(http.MethodGet, "/api/trucks/truck001/recordings?cameraId=cam01", "")

	// Act
	rec := recordingAuthorizedRequest(database, controller.List, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusForbidden)
}

func TestRecordingController_List_AccessErrors_AccessDatabaseError(t *testing.T) {
	// Arrange
	database, mock := newRecordingMock(t)
	expectRecordingUser(mock)
	expectRecordingAccess(mock, false, errors.New("truck access query failed"))
	controller := NewRecordingController(database, nil, nil)
	req := recordingRequest(http.MethodGet, "/api/trucks/truck001/recordings?cameraId=cam01", "")

	// Act
	rec := recordingAuthorizedRequest(database, controller.List, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusServiceUnavailable)
}

func TestRecordingController_List_Validation_MissingCameraID(t *testing.T) {
	// Arrange
	database, mock := newRecordingMock(t)
	expectRecordingUser(mock)
	expectRecordingAccess(mock, true, nil)

	controller := NewRecordingController(database, nil, nil)
	target := "/api/trucks/truck001/recordings"
	req := recordingRequest(http.MethodGet, target, "")

	// Act
	rec := recordingAuthorizedRequest(database, controller.List, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusBadRequest)
}

func TestRecordingController_List_Validation_CameraNotFound(t *testing.T) {
	// Arrange
	database, mock := newRecordingMock(t)
	expectRecordingUser(mock)
	expectRecordingAccess(mock, true, nil)

	expectRecordingCamera(mock, false, nil)

	controller := NewRecordingController(database, nil, nil)
	target := "/api/trucks/truck001/recordings"

	target += "?" + "cameraId=cam01"
	req := recordingRequest(http.MethodGet, target, "")

	// Act
	rec := recordingAuthorizedRequest(database, controller.List, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusNotFound)
}

func TestRecordingController_List_Validation_CameraLookupError(t *testing.T) {
	// Arrange
	database, mock := newRecordingMock(t)
	expectRecordingUser(mock)
	expectRecordingAccess(mock, true, nil)

	expectRecordingCamera(mock, false, errors.New("camera lookup failed"))

	controller := NewRecordingController(database, nil, nil)
	target := "/api/trucks/truck001/recordings"

	target += "?" + "cameraId=cam01"
	req := recordingRequest(http.MethodGet, target, "")

	// Act
	rec := recordingAuthorizedRequest(database, controller.List, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusInternalServerError)
}

func TestRecordingController_List_Validation_InvalidStart(t *testing.T) {
	// Arrange
	database, mock := newRecordingMock(t)
	expectRecordingUser(mock)
	expectRecordingAccess(mock, true, nil)

	expectRecordingCamera(mock, true, nil)
	expectRecordingStreamAuthorization(mock, 1, 1)

	controller := NewRecordingController(database, nil, nil)
	target := "/api/trucks/truck001/recordings"

	target += "?" + "cameraId=cam01&start=bad-time"
	req := recordingRequest(http.MethodGet, target, "")

	// Act
	rec := recordingAuthorizedRequest(database, controller.List, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusBadRequest)
}

func TestRecordingController_List_Validation_InvalidEnd(t *testing.T) {
	// Arrange
	database, mock := newRecordingMock(t)
	expectRecordingUser(mock)
	expectRecordingAccess(mock, true, nil)

	expectRecordingCamera(mock, true, nil)
	expectRecordingStreamAuthorization(mock, 1, 1)

	controller := NewRecordingController(database, nil, nil)
	target := "/api/trucks/truck001/recordings"

	target += "?" + "cameraId=cam01&end=bad-time"
	req := recordingRequest(http.MethodGet, target, "")

	// Act
	rec := recordingAuthorizedRequest(database, controller.List, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusBadRequest)
}

func TestRecordingController_List_Success(t *testing.T) {
	// Arrange
	var upstreamCalled bool
	// The local server verifies the exact request forwarded to MediaMTX.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamCalled = true
		if r.URL.Path != "/list" || r.Method != http.MethodGet {
			t.Errorf("MediaMTX request = %s %s, want GET /list", r.Method, r.URL.Path)
		}
		if got := r.URL.Query().Get("path"); got != "truck001/cam01/main" {
			t.Errorf("MediaMTX path = %q, want %q", got, "truck001/cam01/main")
		}
		if got := r.URL.Query().Get("segments"); got != "true" {
			t.Errorf("segments = %q, want %q", got, "true")
		}
		if got := r.URL.Query().Get("start"); got != recordingStart {
			t.Errorf("start = %q, want %q", got, recordingStart)
		}
		if got := r.URL.Query().Get("end"); got != "2026-10-20T09:00:00Z" {
			t.Errorf("end = %q, want %q", got, "2026-10-20T09:00:00Z")
		}
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			t.Error("MediaMTX request is missing a Bearer token")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"start":"2026-10-20T08:00:00Z","duration":30.5}]`))
	}))
	defer server.Close()

	database, mock := newRecordingMock(t)
	expectRecordingUser(mock)
	expectRecordingAccess(mock, true, nil)
	expectRecordingCamera(mock, true, nil)
	expectRecordingStreamAuthorization(mock, 1, 1)
	recordings, streams := recordingServices(server.URL)
	controller := NewRecordingController(database, recordings, streams)
	target := "/api/trucks/truck001/recordings?cameraId=cam01&start=" +
		url.QueryEscape(recordingStart) + "&end=" + url.QueryEscape("2026-10-20T09:00:00Z")
	req := recordingRequest(http.MethodGet, target, "")

	// Act
	rec := recordingAuthorizedRequest(database, controller.List, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusOK)
	if !upstreamCalled {
		t.Fatal("RecordingService did not call the MediaMTX test server")
	}
	var spans []services.RecordingSpan
	if err := json.Unmarshal(rec.Body.Bytes(), &spans); err != nil {
		t.Fatalf("decode recording list response: %v", err)
	}
	if len(spans) != 1 || spans[0].Duration != 30.5 || spans[0].Start.Format(time.RFC3339) != recordingStart {
		t.Fatalf("unexpected recording spans: %+v", spans)
	}
}

func TestRecordingController_List_UpstreamError_MediaMTXUnavailable(t *testing.T) {
	// Arrange
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"error":"unavailable"}`))
	}))
	defer server.Close()
	database, mock := newRecordingMock(t)
	expectRecordingUser(mock)
	expectRecordingAccess(mock, true, nil)
	expectRecordingCamera(mock, true, nil)
	expectRecordingStreamAuthorization(mock, 1, 1)
	recordings, streams := recordingServices(server.URL)
	controller := NewRecordingController(database, recordings, streams)
	req := recordingRequest(http.MethodGet, "/api/trucks/truck001/recordings?cameraId=cam01", "")

	// Act
	rec := recordingAuthorizedRequest(database, controller.List, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusBadGateway)
}

func TestRecordingController_List_UpstreamError_InvalidMediaMTXJSON(t *testing.T) {
	// Arrange
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`not-json`))
	}))
	defer server.Close()
	database, mock := newRecordingMock(t)
	expectRecordingUser(mock)
	expectRecordingAccess(mock, true, nil)
	expectRecordingCamera(mock, true, nil)
	expectRecordingStreamAuthorization(mock, 1, 1)
	recordings, streams := recordingServices(server.URL)
	controller := NewRecordingController(database, recordings, streams)
	req := recordingRequest(http.MethodGet, "/api/trucks/truck001/recordings?cameraId=cam01", "")

	// Act
	rec := recordingAuthorizedRequest(database, controller.List, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusBadGateway)
}

func TestRecordingController_Play_Validation_InvalidJSON(t *testing.T) {
	// Arrange
	database, mock := newRecordingMock(t)
	expectRecordingUser(mock)
	expectRecordingAccess(mock, true, nil)

	controller := NewRecordingController(database, nil, nil)
	req := recordingRequest(http.MethodPost, "/api/trucks/truck001/cameras/cam01/play", `not-json`)

	// Act
	rec := recordingAuthorizedRequest(database, controller.Play, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusBadRequest)
}

func TestRecordingController_Play_Validation_MissingStart(t *testing.T) {
	// Arrange
	database, mock := newRecordingMock(t)
	expectRecordingUser(mock)
	expectRecordingAccess(mock, true, nil)

	controller := NewRecordingController(database, nil, nil)
	req := recordingRequest(http.MethodPost, "/api/trucks/truck001/cameras/cam01/play", `{"durationSeconds":30}`)

	// Act
	rec := recordingAuthorizedRequest(database, controller.Play, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusBadRequest)
}

func TestRecordingController_Play_Validation_InvalidStart(t *testing.T) {
	// Arrange
	database, mock := newRecordingMock(t)
	expectRecordingUser(mock)
	expectRecordingAccess(mock, true, nil)

	controller := NewRecordingController(database, nil, nil)
	req := recordingRequest(http.MethodPost, "/api/trucks/truck001/cameras/cam01/play", `{"start":"wrong","durationSeconds":30}`)

	// Act
	rec := recordingAuthorizedRequest(database, controller.Play, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusBadRequest)
}

func TestRecordingController_Play_Validation_ZeroDuration(t *testing.T) {
	// Arrange
	database, mock := newRecordingMock(t)
	expectRecordingUser(mock)
	expectRecordingAccess(mock, true, nil)

	controller := NewRecordingController(database, nil, nil)
	req := recordingRequest(http.MethodPost, "/api/trucks/truck001/cameras/cam01/play", `{"start":"`+recordingStart+`","durationSeconds":0}`)

	// Act
	rec := recordingAuthorizedRequest(database, controller.Play, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusBadRequest)
}

func TestRecordingController_Play_Validation_NegativeDuration(t *testing.T) {
	// Arrange
	database, mock := newRecordingMock(t)
	expectRecordingUser(mock)
	expectRecordingAccess(mock, true, nil)

	controller := NewRecordingController(database, nil, nil)
	req := recordingRequest(http.MethodPost, "/api/trucks/truck001/cameras/cam01/play", `{"start":"`+recordingStart+`","durationSeconds":-1}`)

	// Act
	rec := recordingAuthorizedRequest(database, controller.Play, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusBadRequest)
}

func TestRecordingController_Play_Validation_TooLongDuration(t *testing.T) {
	// Arrange
	database, mock := newRecordingMock(t)
	expectRecordingUser(mock)
	expectRecordingAccess(mock, true, nil)

	controller := NewRecordingController(database, nil, nil)
	req := recordingRequest(http.MethodPost, "/api/trucks/truck001/cameras/cam01/play", `{"start":"`+recordingStart+`","durationSeconds":86401}`)

	// Act
	rec := recordingAuthorizedRequest(database, controller.Play, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusBadRequest)
}

func TestRecordingController_Play_Validation_CameraNotFound(t *testing.T) {
	// Arrange
	database, mock := newRecordingMock(t)
	expectRecordingUser(mock)
	expectRecordingAccess(mock, true, nil)

	expectRecordingCamera(mock, false, nil)

	controller := NewRecordingController(database, nil, nil)
	req := recordingRequest(http.MethodPost, "/api/trucks/truck001/cameras/cam01/play", `{"start":"`+recordingStart+`","durationSeconds":30}`)

	// Act
	rec := recordingAuthorizedRequest(database, controller.Play, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusNotFound)
}

func TestRecordingController_Play_Validation_CameraLookupError(t *testing.T) {
	// Arrange
	database, mock := newRecordingMock(t)
	expectRecordingUser(mock)
	expectRecordingAccess(mock, true, nil)

	expectRecordingCamera(mock, false, errors.New("camera lookup failed"))

	controller := NewRecordingController(database, nil, nil)
	req := recordingRequest(http.MethodPost, "/api/trucks/truck001/cameras/cam01/play", `{"start":"`+recordingStart+`","durationSeconds":30}`)

	// Act
	rec := recordingAuthorizedRequest(database, controller.Play, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusInternalServerError)
}

func TestRecordingController_Play_BodyTooLarge(t *testing.T) {
	// Arrange
	database, mock := newRecordingMock(t)
	expectRecordingUser(mock)
	expectRecordingAccess(mock, true, nil)
	controller := NewRecordingController(database, nil, nil)
	body := strings.Repeat("x", 65*1024)
	req := recordingRequest(http.MethodPost, "/api/trucks/truck001/cameras/cam01/play", body)

	// Act
	rec := recordingAuthorizedRequest(database, controller.Play,
		req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusBadRequest)
}

func TestRecordingController_Play_Success(t *testing.T) {
	// Arrange
	database, mock := newRecordingMock(t)
	expectRecordingUser(mock)
	expectRecordingAccess(mock, true, nil)
	expectRecordingCamera(mock, true, nil)
	expectRecordingStreamAuthorization(mock, 4, 7)
	recordings, streams := recordingServices("http://127.0.0.1:1")
	controller := NewRecordingController(database, recordings, streams)
	body := `{"start":"` + recordingStart + `","durationSeconds":30.5}`
	before := time.Now()
	req := recordingRequest(http.MethodPost, "/api/trucks/truck001/cameras/cam01/play", body)

	// Act
	rec := recordingAuthorizedRequest(database, controller.Play,
		req)
	after := time.Now()

	// Assert
	expectRecordingStatus(t, rec, http.StatusOK)

	var result struct {
		URL         string    `json:"url"`
		AccessToken string    `json:"accessToken"`
		ExpiresAt   time.Time `json:"expiresAt"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode play response: %v", err)
	}
	if result.URL == "" || result.AccessToken == "" {
		t.Fatalf("play URL or access token is missing: %+v", result)
	}
	parsed, err := url.Parse(result.URL)
	if err != nil {
		t.Fatalf("parse play URL: %v", err)
	}
	wantPath := "/api/trucks/truck001/cameras/cam01/recordings/content"
	if parsed.Scheme != "https" || parsed.Host != "api.example" || parsed.Path != wantPath {
		t.Errorf("play URL = %q, want HTTPS api.example%s", result.URL, wantPath)
	}
	if parsed.Query().Get("token") != result.AccessToken ||
		parsed.Query().Get("start") != recordingStart || parsed.Query().Get("duration") != "30.5" {
		t.Errorf("unexpected play URL query parameters: %s", result.URL)
	}
	claims, err := streams.ValidateRecordingAccess(result.AccessToken, before)
	if err != nil {
		t.Fatalf("validate playback token: %v", err)
	}
	if claims.UserID != recordingUserID || claims.UserAuthVersion != 4 || claims.TruckAuthVersion != 7 ||
		claims.TruckID != recordingTruckID || claims.CameraID != recordingCameraID ||
		!claims.Start.Equal(recordingStartTime) || claims.Duration != 30.5 {
		t.Errorf("unexpected playback token claims: %+v", claims)
	}
	minimumExpiry := services.RecordingAccessExpiry(before, 30.5)
	maximumExpiry := services.RecordingAccessExpiry(after, 30.5)
	if result.ExpiresAt.Before(minimumExpiry) || result.ExpiresAt.After(maximumExpiry) {
		t.Errorf("expiresAt = %v, want between %v and %v", result.ExpiresAt, minimumExpiry, maximumExpiry)
	}
}

func recordingContentRequest(token, start, duration string) *http.Request {
	query := url.Values{}
	query.Set("token", token)
	query.Set("start", start)
	query.Set("duration", duration)
	return recordingRequest(http.MethodGet,
		"/api/trucks/truck001/cameras/cam01/recordings/content?"+query.Encode(), "")
}

func newEnabledRecordingController(t *testing.T, recordings *services.RecordingService, streams *services.StreamService) *RecordingController {
	return newEnabledRecordingControllerCalls(t, recordings, streams, 1)
}

func newEnabledRecordingControllerCalls(t *testing.T, recordings *services.RecordingService, streams *services.StreamService, calls int) *RecordingController {
	t.Helper()
	database, mock := newRecordingMock(t)
	for range calls {
		mock.ExpectQuery(`SELECT is_enabled FROM trucks`).WithArgs(recordingTruckID).
			WillReturnRows(sqlmock.NewRows([]string{"is_enabled"}).AddRow(true))
		mock.ExpectQuery(`SELECT u\.account_role, u\.auth_version, t\.auth_version`).
			WithArgs(recordingUserID, recordingTruckID, recordingCameraID).
			WillReturnRows(sqlmock.NewRows([]string{"account_role", "user_auth_version", "truck_auth_version"}).
				AddRow("general_user", int64(1), int64(1)))
	}
	return NewRecordingController(database, recordings, streams)
}

func TestRecordingController_Content_RejectsDisabledTruck(t *testing.T) {
	database, mock := newRecordingMock(t)
	mock.ExpectQuery(`SELECT is_enabled FROM trucks`).WithArgs(recordingTruckID).
		WillReturnRows(sqlmock.NewRows([]string{"is_enabled"}).AddRow(false))
	streams := recordingStreamService()
	token := signRecordingAccess(streams, recordingTruckID, recordingCameraID, recordingStartTime, 30, time.Now().Add(time.Hour))
	controller := NewRecordingController(database, nil, streams)
	recorder := httptest.NewRecorder()
	request := recordingContentRequest(token, recordingStart, "30")

	controller.Content(recorder, request)

	expectRecordingStatus(t, recorder, http.StatusForbidden)
}

func TestRecordingController_Content_RejectsStaleAuthVersionsForRangeRequest(t *testing.T) {
	for _, testCase := range []struct {
		name            string
		currentUserVer  int64
		currentTruckVer int64
	}{
		{name: "user version changed", currentUserVer: 2, currentTruckVer: 1},
		{name: "truck version changed", currentUserVer: 1, currentTruckVer: 2},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			database, mock := newRecordingMock(t)
			mock.ExpectQuery(`SELECT is_enabled FROM trucks`).WithArgs(recordingTruckID).
				WillReturnRows(sqlmock.NewRows([]string{"is_enabled"}).AddRow(true))
			expectRecordingStreamAuthorization(mock, testCase.currentUserVer, testCase.currentTruckVer)
			streams := recordingStreamService()
			token := streams.SignRecordingAccess(recordingUserID, recordingTruckID, recordingCameraID, 1, 1,
				recordingStartTime, 30, time.Now().Add(time.Hour))
			controller := NewRecordingController(database, nil, streams)
			recorder := httptest.NewRecorder()
			request := recordingContentRequest(token, recordingStart, "30")
			request.Header.Set("Range", "bytes=0-3")

			controller.Content(recorder, request)

			expectRecordingStatus(t, recorder, http.StatusUnauthorized)
		})
	}
}

func TestRecordingController_Content_RejectsRemovedTruckAuthorization(t *testing.T) {
	database, mock := newRecordingMock(t)
	mock.ExpectQuery(`SELECT is_enabled FROM trucks`).WithArgs(recordingTruckID).
		WillReturnRows(sqlmock.NewRows([]string{"is_enabled"}).AddRow(true))
	mock.ExpectQuery(`SELECT u\.account_role, u\.auth_version, t\.auth_version`).
		WithArgs(recordingUserID, recordingTruckID, recordingCameraID).
		WillReturnRows(sqlmock.NewRows([]string{"account_role", "user_auth_version", "truck_auth_version"}))
	streams := recordingStreamService()
	token := signRecordingAccess(streams, recordingTruckID, recordingCameraID, recordingStartTime, 30, time.Now().Add(time.Hour))
	controller := NewRecordingController(database, nil, streams)
	recorder := httptest.NewRecorder()
	request := recordingContentRequest(token, recordingStart, "30")
	request.Header.Set("Range", "bytes=0-3")

	controller.Content(recorder, request)

	expectRecordingStatus(t, recorder, http.StatusForbidden)
}

func TestRecordingController_Content_Unauthorized_MissingToken(t *testing.T) {
	// Arrange
	streams := recordingStreamService()

	controller := NewRecordingController(nil, nil, streams)
	rec := httptest.NewRecorder()
	req := recordingContentRequest("", recordingStart, "30")

	// Act
	controller.Content(rec, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusUnauthorized)
}

func TestRecordingController_Content_Unauthorized_InvalidSignature(t *testing.T) {
	// Arrange
	streams := recordingStreamService()

	controller := NewRecordingController(nil, nil, streams)
	rec := httptest.NewRecorder()
	req := recordingContentRequest("invalid-token", recordingStart, "30")

	// Act
	controller.Content(rec, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusUnauthorized)
}

func TestRecordingController_Content_Unauthorized_WrongTruck(t *testing.T) {
	// Arrange
	streams := recordingStreamService()
	wrongTruck := signRecordingAccess(streams, "other-truck", recordingCameraID, recordingStartTime, 30, time.Now().Add(time.Hour))

	controller := NewRecordingController(nil, nil, streams)
	rec := httptest.NewRecorder()
	req := recordingContentRequest(wrongTruck, recordingStart, "30")

	// Act
	controller.Content(rec, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusUnauthorized)
}

func TestRecordingController_Content_Unauthorized_WrongCamera(t *testing.T) {
	// Arrange
	streams := recordingStreamService()

	wrongCamera := signRecordingAccess(streams, recordingTruckID, "other-camera", recordingStartTime, 30, time.Now().Add(time.Hour))

	controller := NewRecordingController(nil, nil, streams)
	rec := httptest.NewRecorder()
	req := recordingContentRequest(wrongCamera, recordingStart, "30")

	// Act
	controller.Content(rec, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusUnauthorized)
}

func TestRecordingController_Content_Unauthorized_WrongRecordingWindow(t *testing.T) {
	// Arrange
	streams := recordingStreamService()

	wrongWindow := signRecordingAccess(streams, recordingTruckID, recordingCameraID, recordingStartTime.Add(-time.Hour), 30, time.Now().Add(time.Hour))

	controller := NewRecordingController(nil, nil, streams)
	rec := httptest.NewRecorder()
	req := recordingContentRequest(wrongWindow, recordingStart, "30")

	// Act
	controller.Content(rec, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusUnauthorized)
}

func TestRecordingController_Content_Unauthorized_ExpiredToken(t *testing.T) {
	// Arrange
	streams := recordingStreamService()

	expired := signRecordingAccess(streams, recordingTruckID, recordingCameraID, recordingStartTime, 30, time.Now().Add(-time.Minute))

	controller := NewRecordingController(nil, nil, streams)
	rec := httptest.NewRecorder()
	req := recordingContentRequest(expired, recordingStart, "30")

	// Act
	controller.Content(rec, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusUnauthorized)
}

func TestRecordingController_Content_Validation_MissingStart(t *testing.T) {
	// Arrange
	streams := recordingStreamService()
	token := signRecordingAccess(streams, recordingTruckID, recordingCameraID, recordingStartTime, 30, time.Now().Add(time.Hour))

	controller := NewRecordingController(nil, nil, streams)
	rec := httptest.NewRecorder()
	req := recordingContentRequest(token, "", "30")

	// Act
	controller.Content(rec, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusBadRequest)
}

func TestRecordingController_Content_Validation_InvalidStart(t *testing.T) {
	// Arrange
	streams := recordingStreamService()
	token := signRecordingAccess(streams, recordingTruckID, recordingCameraID, recordingStartTime, 30, time.Now().Add(time.Hour))

	controller := NewRecordingController(nil, nil, streams)
	rec := httptest.NewRecorder()
	req := recordingContentRequest(token, "wrong", "30")

	// Act
	controller.Content(rec, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusBadRequest)
}

func TestRecordingController_Content_Validation_MissingDuration(t *testing.T) {
	// Arrange
	streams := recordingStreamService()
	token := signRecordingAccess(streams, recordingTruckID, recordingCameraID, recordingStartTime, 30, time.Now().Add(time.Hour))

	controller := NewRecordingController(nil, nil, streams)
	rec := httptest.NewRecorder()
	req := recordingContentRequest(token, recordingStart, "")

	// Act
	controller.Content(rec, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusBadRequest)
}

func TestRecordingController_Content_Validation_InvalidDuration(t *testing.T) {
	// Arrange
	streams := recordingStreamService()
	token := signRecordingAccess(streams, recordingTruckID, recordingCameraID, recordingStartTime, 30, time.Now().Add(time.Hour))

	controller := NewRecordingController(nil, nil, streams)
	rec := httptest.NewRecorder()
	req := recordingContentRequest(token, recordingStart, "abc")

	// Act
	controller.Content(rec, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusBadRequest)
}

func TestRecordingController_Content_Validation_ZeroDuration(t *testing.T) {
	// Arrange
	streams := recordingStreamService()
	token := signRecordingAccess(streams, recordingTruckID, recordingCameraID, recordingStartTime, 30, time.Now().Add(time.Hour))

	controller := NewRecordingController(nil, nil, streams)
	rec := httptest.NewRecorder()
	req := recordingContentRequest(token, recordingStart, "0")

	// Act
	controller.Content(rec, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusBadRequest)
}

func TestRecordingController_Content_Validation_NegativeDuration(t *testing.T) {
	// Arrange
	streams := recordingStreamService()
	token := signRecordingAccess(streams, recordingTruckID, recordingCameraID, recordingStartTime, 30, time.Now().Add(time.Hour))

	controller := NewRecordingController(nil, nil, streams)
	rec := httptest.NewRecorder()
	req := recordingContentRequest(token, recordingStart, "-10")

	// Act
	controller.Content(rec, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusBadRequest)
}

func TestRecordingController_Content_Validation_TooLongDuration(t *testing.T) {
	// Arrange
	streams := recordingStreamService()
	token := signRecordingAccess(streams, recordingTruckID, recordingCameraID, recordingStartTime, 30, time.Now().Add(time.Hour))

	controller := NewRecordingController(nil, nil, streams)
	rec := httptest.NewRecorder()
	req := recordingContentRequest(token, recordingStart, "86401")

	// Act
	controller.Content(rec, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusBadRequest)
}

func TestRecordingController_Content_UpstreamErrors_ConnectionFailed(t *testing.T) {
	// Arrange
	recordings, streams := recordingServices("http://127.0.0.1:1")
	token := signRecordingAccess(streams, recordingTruckID, recordingCameraID, recordingStartTime, 30, time.Now().Add(time.Hour))
	controller := newEnabledRecordingController(t, recordings, streams)
	rec := httptest.NewRecorder()
	req := recordingContentRequest(token, recordingStart, "30")

	// Act
	controller.Content(rec, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusBadGateway)
}

func TestRecordingController_Content_UpstreamErrors_MediaMTXRejected(t *testing.T) {
	// Arrange
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(server.Close)
	recordings, streams := recordingServices(server.URL)
	token := signRecordingAccess(streams, recordingTruckID, recordingCameraID, recordingStartTime, 30, time.Now().Add(time.Hour))
	controller := newEnabledRecordingController(t, recordings, streams)
	rec := httptest.NewRecorder()
	req := recordingContentRequest(token, recordingStart, "30")

	// Act
	controller.Content(rec, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusBadGateway)
}

func TestRecordingController_Content_Success_FullFile200(t *testing.T) {
	// Arrange
	var upstreamCalled bool
	// Exercise full and ranged responses from materialized recording content.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamCalled = true
		if r.Method != http.MethodGet || r.URL.Path != "/get" || r.URL.Query().Get("path") != "truck001/cam01/main" {
			t.Errorf("unexpected MediaMTX /get request: %s", r.URL.String())
		}
		if r.URL.Query().Get("start") != recordingStart || r.URL.Query().Get("duration") != "30" || r.URL.Query().Get("format") != "mp4" {
			t.Errorf("unexpected MediaMTX recording parameters: %s", r.URL.RawQuery)
		}
		if r.Header.Get("Range") != "" {
			t.Errorf("upstream Range header = %q, want empty", r.Header.Get("Range"))
		}
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			t.Error("MediaMTX /get request is missing a Bearer token")
		}
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("Content-Length", "4")

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ABCD"))
	}))
	defer server.Close()
	recordings, streams := recordingServices(server.URL)
	token := signRecordingAccess(streams, recordingTruckID, recordingCameraID, recordingStartTime, 30, time.Now().Add(time.Hour))
	controller := newEnabledRecordingController(t, recordings, streams)
	req := recordingContentRequest(token, recordingStart, "30")

	rec := httptest.NewRecorder()

	// Act
	controller.Content(rec, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusOK)
	if !upstreamCalled || rec.Body.String() != "ABCD" {
		t.Errorf("response body = %q, want %q", rec.Body.String(), "ABCD")
	}
	if rec.Header().Get("Content-Type") != "video/mp4" || rec.Header().Get("Accept-Ranges") != "bytes" ||
		rec.Header().Get("Content-Length") != "4" || rec.Header().Get("Cache-Control") != "private, no-store" {
		t.Errorf("recording response headers were not forwarded: %+v", rec.Header())
	}
}

func TestRecordingController_Content_Success_PartialFile206(t *testing.T) {
	// Arrange
	var upstreamCalled bool
	// Exercise full and ranged responses from materialized recording content.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamCalled = true
		if r.Method != http.MethodGet || r.URL.Path != "/get" || r.URL.Query().Get("path") != "truck001/cam01/main" {
			t.Errorf("unexpected MediaMTX /get request: %s", r.URL.String())
		}
		if r.URL.Query().Get("start") != recordingStart || r.URL.Query().Get("duration") != "30" || r.URL.Query().Get("format") != "mp4" {
			t.Errorf("unexpected MediaMTX recording parameters: %s", r.URL.RawQuery)
		}
		if r.Header.Get("Range") != "" {
			t.Errorf("upstream Range header = %q, want empty", r.Header.Get("Range"))
		}
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			t.Error("MediaMTX /get request is missing a Bearer token")
		}
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("Content-Length", "4")

		w.Header().Set("Content-Range", "bytes 0-3/100")

		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write([]byte("ABCD"))
	}))
	defer server.Close()
	recordings, streams := recordingServices(server.URL)
	token := signRecordingAccess(streams, recordingTruckID, recordingCameraID, recordingStartTime, 30, time.Now().Add(time.Hour))
	controller := newEnabledRecordingController(t, recordings, streams)
	req := recordingContentRequest(token, recordingStart, "30")

	req.Header.Set("Range", "bytes=0-3")

	rec := httptest.NewRecorder()

	// Act
	controller.Content(rec, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusPartialContent)
	if !upstreamCalled || rec.Body.String() != "ABCD" {
		t.Errorf("response body = %q, want %q", rec.Body.String(), "ABCD")
	}
	if rec.Header().Get("Content-Type") != "video/mp4" || rec.Header().Get("Accept-Ranges") != "bytes" ||
		rec.Header().Get("Content-Length") != "4" || rec.Header().Get("Cache-Control") != "private, no-store" {
		t.Errorf("recording response headers were not forwarded: %+v", rec.Header())
	}
	if rec.Header().Get("Content-Range") != "bytes 0-3/4" {
		t.Errorf("Content-Range = %q, want %q", rec.Header().Get("Content-Range"), "bytes 0-3/4")
	}
}

func TestRecordingController_Content_ErrorResponseJSON(t *testing.T) {
	// Arrange
	controller := NewRecordingController(nil, nil, recordingStreamService())
	rec := httptest.NewRecorder()
	req := recordingContentRequest("invalid", recordingStart, "30")

	// Act
	controller.Content(rec, req)

	// Assert
	expectRecordingStatus(t, rec, http.StatusUnauthorized)
	if !json.Valid(rec.Body.Bytes()) {
		t.Errorf("error response is not valid JSON: %q", rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); !strings.Contains(got, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
}
