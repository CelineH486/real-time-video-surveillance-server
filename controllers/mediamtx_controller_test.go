package controllers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"real-time-video-surveillance-system/services"
)

func TestMediaMTXRejectsReadForDisabledTruck(t *testing.T) {
	streams := services.NewStreamService("http://localhost:8889", "test-signing-key", "publish-password")
	for _, action := range []string{"publish", "read", "playback"} {
		t.Run(action, func(t *testing.T) {
			database, mock := newControllerTestDatabase(t)
			requestData := mediaMTXAuthRequest{Action: action, Path: "truck001/cam01/main"}
			switch action {
			case "publish":
				mock.ExpectQuery(`SELECT is_enabled FROM trucks`).WithArgs("truck001").
					WillReturnRows(sqlmock.NewRows([]string{"is_enabled"}).AddRow(false))
				requestData.User = "truck001"
				requestData.Password = "publish-password"
			case "read":
				mock.ExpectQuery(`SELECT u\.account_role, u\.auth_version, t\.auth_version`).
					WithArgs("user001", "truck001", "cam01").
					WillReturnRows(sqlmock.NewRows([]string{"account_role", "user_auth_version", "truck_auth_version"}))
				requestData.User = "user001"
				requestData.Password = streams.SignAccess("user001", "truck001", "cam01", "main", 1, 1, time.Now().Add(time.Hour))
			case "playback":
				mock.ExpectQuery(`SELECT is_enabled FROM trucks`).WithArgs("truck001").
					WillReturnRows(sqlmock.NewRows([]string{"is_enabled"}).AddRow(false))
				requestData.Token = streams.SignRecordingServiceAccess("truck001", "cam01", time.Now().Add(time.Hour))
			}
			body, err := json.Marshal(requestData)
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(http.MethodPost, "/internal/mediamtx/auth", bytes.NewReader(body))
			response := httptest.NewRecorder()
			NewMediaMTXController(database, streams).Auth(response, request)
			if response.Code != http.StatusForbidden {
				t.Fatalf("disabled Truck %s status = %d, want 403; body=%s", action, response.Code, response.Body.String())
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("SQL expectations: %v", err)
			}
		})
	}
}

func TestSnapshotRTSPTokenIsScopedAndRechecksPermissions(t *testing.T) {
	streams := services.NewStreamService("http://localhost:8889", "test-signing-key", "publish-password")
	for _, tc := range []struct {
		name, protocol, path string
		token                func() string
		allowed              bool
		status               int
	}{
		{"valid", "rtsp", "truck001/cam01/main", func() string {
			return streams.SignSnapshotAccess("user001", "truck001", "cam01", 4, 7, time.Now().Add(time.Minute))
		}, true, http.StatusNoContent},
		{"permission revoked", "rtsp", "truck001/cam01/main", func() string {
			return streams.SignSnapshotAccess("user001", "truck001", "cam01", 4, 7, time.Now().Add(time.Minute))
		}, false, http.StatusForbidden},
		{"wrong camera", "rtsp", "truck001/cam02/main", func() string {
			return streams.SignSnapshotAccess("user001", "truck001", "cam01", 4, 7, time.Now().Add(time.Minute))
		}, false, http.StatusUnauthorized},
		{"expired", "rtsp", "truck001/cam01/main", func() string {
			return streams.SignSnapshotAccess("user001", "truck001", "cam01", 4, 7, time.Now().Add(-time.Second))
		}, false, http.StatusUnauthorized},
		{"tampered", "rtsp", "truck001/cam01/main", func() string {
			return streams.SignSnapshotAccess("user001", "truck001", "cam01", 4, 7, time.Now().Add(time.Minute)) + "x"
		}, false, http.StatusUnauthorized},
		{"not webrtc", "webrtc", "truck001/cam01/main", func() string {
			return streams.SignSnapshotAccess("user001", "truck001", "cam01", 4, 7, time.Now().Add(time.Minute))
		}, false, http.StatusUnauthorized},
		{"normal stream token not accepted", "rtsp", "truck001/cam01/main", func() string {
			return streams.SignAccess("user001", "truck001", "cam01", "main", 4, 7, time.Now().Add(time.Minute))
		}, false, http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			database, mock := newControllerTestDatabase(t)
			if tc.name == "valid" || tc.name == "permission revoked" {
				rows := sqlmock.NewRows([]string{"account_role", "user_auth_version", "truck_auth_version"})
				if tc.allowed {
					rows.AddRow("general_user", int64(4), int64(7))
				}
				mock.ExpectQuery(`SELECT u\.account_role, u\.auth_version, t\.auth_version`).WithArgs("user001", "truck001", "cam01").WillReturnRows(rows)
			}
			body, _ := json.Marshal(mediaMTXAuthRequest{Action: "read", Protocol: tc.protocol, Path: tc.path, Token: tc.token()})
			w := httptest.NewRecorder()
			NewMediaMTXController(database, streams).Auth(w, httptest.NewRequest(http.MethodPost, "/internal/mediamtx/auth", bytes.NewReader(body)))
			if w.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", w.Code, tc.status, w.Body.String())
			}
		})
	}
}

func TestMediaMTXSeparatesLiveAndRecordingTokens_LiveTokenReadsLiveStream(t *testing.T) {
	// Arrange
	database, mock := newControllerTestDatabase(t)
	mock.ExpectQuery(`SELECT u\.account_role, u\.auth_version, t\.auth_version`).
		WithArgs("user001", "truck001", "cam01").
		WillReturnRows(sqlmock.NewRows([]string{"account_role", "user_auth_version", "truck_auth_version"}).AddRow("general_user", int64(4), int64(7)))
	streams := services.NewStreamService("http://localhost:8889", "test-signing-key", "publish-password")
	controller := NewMediaMTXController(database, streams)
	now := time.Now()
	liveToken := streams.SignAccess("user001", "truck001", "cam01", "main", 4, 7, now.Add(time.Hour))

	body, err := json.Marshal(mediaMTXAuthRequest{
		Action:   "read",
		User:     "user001",
		Password: liveToken,
		Path:     "truck001/cam01/main",
	})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/internal/mediamtx/auth", bytes.NewReader(body))
	response := httptest.NewRecorder()

	// Act
	controller.Auth(response, request)

	// Assert
	if response.Code != http.StatusNoContent {
		t.Fatalf("got status %d, want %d: %s", response.Code, http.StatusNoContent, response.Body.String())
	}
}

func TestMediaMTXReadBindsBasicUsernameToSignedTokenIdentity(t *testing.T) {
	streams := services.NewStreamService("http://localhost:8889", "test-signing-key", "publish-password")
	for _, testCase := range []struct {
		name     string
		username string
		owner    string
		status   int
	}{
		{name: "matching identity", username: "user-a", owner: "user-a", status: http.StatusNoContent},
		{name: "user A token cannot impersonate user C", username: "user-c", owner: "user-a", status: http.StatusUnauthorized},
		{name: "user C token cannot claim user A", username: "user-a", owner: "user-c", status: http.StatusUnauthorized},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			database, mock := newControllerTestDatabase(t)
			if testCase.username == testCase.owner {
				mock.ExpectQuery(`SELECT u\.account_role, u\.auth_version, t\.auth_version`).
					WithArgs(testCase.username, "truck001", "cam01").
					WillReturnRows(sqlmock.NewRows([]string{"account_role", "user_auth_version", "truck_auth_version"}).AddRow("general_user", int64(2), int64(3)))
			}
			token := streams.SignAccess(testCase.owner, "truck001", "cam01", "main", 2, 3, time.Now().Add(time.Hour))
			body, err := json.Marshal(mediaMTXAuthRequest{
				Action: "read", User: testCase.username, Password: token, Path: "truck001/cam01/main",
			})
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(http.MethodPost, "/internal/mediamtx/auth", bytes.NewReader(body))
			response := httptest.NewRecorder()

			NewMediaMTXController(database, streams).Auth(response, request)

			if response.Code != testCase.status {
				t.Fatalf("status = %d, want %d: %s", response.Code, testCase.status, response.Body.String())
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("SQL expectations: %v", err)
			}
		})
	}
}

func TestMediaMTXReadRejectsBearerAndInvalidBasicTokens(t *testing.T) {
	streams := services.NewStreamService("http://localhost:8889", "test-signing-key", "publish-password")
	validToken := streams.SignAccess("user-a", "truck001", "cam01", "main", 2, 3, time.Now().Add(time.Hour))
	for _, testCase := range []struct {
		name string
		data mediaMTXAuthRequest
	}{
		{
			name: "legacy bearer field is not used for read authorization",
			data: mediaMTXAuthRequest{Action: "read", User: "user-a", Token: validToken, Path: "truck001/cam01/main"},
		},
		{
			name: "invalid basic password token is rejected",
			data: mediaMTXAuthRequest{Action: "read", User: "user-a", Password: "invalid-token", Path: "truck001/cam01/main"},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			database, mock := newControllerTestDatabase(t)
			body, err := json.Marshal(testCase.data)
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(http.MethodPost, "/internal/mediamtx/auth", bytes.NewReader(body))
			response := httptest.NewRecorder()

			NewMediaMTXController(database, streams).Auth(response, request)

			if response.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusUnauthorized, response.Body.String())
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("SQL expectations: %v", err)
			}
		})
	}
}

func TestMediaMTXReadChecksCurrentPermissionAndAuthVersions(t *testing.T) {
	streams := services.NewStreamService("http://localhost:8889", "test-signing-key", "publish-password")
	for _, testCase := range []struct {
		name          string
		role          string
		userV         int64
		truckV        int64
		currentUserV  int64
		currentTruckV int64
		row           bool
		want          int
	}{
		{name: "general user assignment and versions are current", role: "general_user", userV: 2, truckV: 3, currentUserV: 2, currentTruckV: 3, row: true, want: http.StatusNoContent},
		{name: "super user may view enabled truck without assignment", role: "super_user", userV: 2, truckV: 3, currentUserV: 2, currentTruckV: 3, row: true, want: http.StatusNoContent},
		{name: "disabled user", want: http.StatusForbidden},
		{name: "disabled truck", want: http.StatusForbidden},
		{name: "general user has no truck assignment", want: http.StatusForbidden},
		{name: "stale user auth version", role: "general_user", userV: 2, truckV: 3, currentUserV: 3, currentTruckV: 3, row: true, want: http.StatusUnauthorized},
		{name: "stale truck auth version", role: "general_user", userV: 2, truckV: 3, currentUserV: 2, currentTruckV: 4, row: true, want: http.StatusUnauthorized},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			database, mock := newControllerTestDatabase(t)
			if testCase.row {
				mock.ExpectQuery(`SELECT u\.account_role, u\.auth_version, t\.auth_version`).
					WithArgs("user-a", "truck001", "cam01").
					WillReturnRows(sqlmock.NewRows([]string{"account_role", "user_auth_version", "truck_auth_version"}).AddRow(testCase.role, testCase.currentUserV, testCase.currentTruckV))
			} else {
				mock.ExpectQuery(`SELECT u\.account_role, u\.auth_version, t\.auth_version`).
					WithArgs("user-a", "truck001", "cam01").
					WillReturnRows(sqlmock.NewRows([]string{"account_role", "user_auth_version", "truck_auth_version"}))
			}
			token := streams.SignAccess("user-a", "truck001", "cam01", "main", 2, 3, time.Now().Add(time.Hour))
			body, err := json.Marshal(mediaMTXAuthRequest{
				Action: "read", User: "user-a", Password: token, Path: "truck001/cam01/main",
			})
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(http.MethodPost, "/internal/mediamtx/auth", bytes.NewReader(body))
			response := httptest.NewRecorder()

			NewMediaMTXController(database, streams).Auth(response, request)

			if response.Code != testCase.want {
				t.Fatalf("status = %d, want %d: %s", response.Code, testCase.want, response.Body.String())
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("SQL expectations: %v", err)
			}
		})
	}
}

func TestMediaMTXSeparatesLiveAndRecordingTokens_RecordingTokenPlaysRecording(t *testing.T) {
	// Arrange
	database, mock := newControllerTestDatabase(t)
	mock.ExpectQuery(`SELECT is_enabled FROM trucks`).WithArgs("truck001").
		WillReturnRows(sqlmock.NewRows([]string{"is_enabled"}).AddRow(true))
	streams := services.NewStreamService("http://localhost:8889", "test-signing-key", "publish-password")
	controller := NewMediaMTXController(database, streams)
	now := time.Now()

	recordingToken := streams.SignRecordingServiceAccess("truck001", "cam01", now.Add(time.Hour))

	body, err := json.Marshal(mediaMTXAuthRequest{
		Action: "playback",
		Path:   "truck001/cam01/main",
		Token:  recordingToken,
	})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/internal/mediamtx/auth", bytes.NewReader(body))
	response := httptest.NewRecorder()

	// Act
	controller.Auth(response, request)

	// Assert
	if response.Code != http.StatusNoContent {
		t.Fatalf("got status %d, want %d: %s", response.Code, http.StatusNoContent, response.Body.String())
	}
}

func TestMediaMTXSeparatesLiveAndRecordingTokens_RecordingTokenCannotReadLiveStream(t *testing.T) {
	// Arrange
	streams := services.NewStreamService("http://localhost:8889", "test-signing-key", "publish-password")
	controller := NewMediaMTXController(nil, streams)
	now := time.Now()

	recordingToken := streams.SignRecordingAccess("user001", "truck001", "cam01", 1, 1, now, 1800, now.Add(time.Hour))

	body, err := json.Marshal(mediaMTXAuthRequest{
		Action:   "read",
		Path:     "truck001/cam01/main",
		User:     "user001",
		Password: recordingToken,
	})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/internal/mediamtx/auth", bytes.NewReader(body))
	response := httptest.NewRecorder()

	// Act
	controller.Auth(response, request)

	// Assert
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("got status %d, want %d: %s", response.Code, http.StatusUnauthorized, response.Body.String())
	}
}

func TestMediaMTXSeparatesLiveAndRecordingTokens_LiveTokenCannotPlayRecording(t *testing.T) {
	// Arrange
	streams := services.NewStreamService("http://localhost:8889", "test-signing-key", "publish-password")
	controller := NewMediaMTXController(nil, streams)
	now := time.Now()
	liveToken := streams.SignAccess("user001", "truck001", "cam01", "main", 1, 1, now.Add(time.Hour))

	body, err := json.Marshal(mediaMTXAuthRequest{
		Action: "playback",
		Path:   "truck001/cam01/main",
		Token:  liveToken,
	})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/internal/mediamtx/auth", bytes.NewReader(body))
	response := httptest.NewRecorder()

	// Act
	controller.Auth(response, request)

	// Assert
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("got status %d, want %d: %s", response.Code, http.StatusUnauthorized, response.Body.String())
	}
}
