package controllers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"real-time-video-surveillance-system/services"
)

type stubPurger struct {
	calledWith []string
	err        error
}

func (s *stubPurger) PurgeTruckRecordings(_ context.Context, truckID string) error {
	s.calledWith = append(s.calledWith, truckID)
	return s.err
}

func TestTruckController_CreateWithCustomName(t *testing.T) {
	conn, mock := newControllerTestDatabase(t)
	mock.ExpectBegin()
	mock.ExpectQuery(`INSERT INTO trucks`).
		WithArgs(sqlmock.AnyArg(), "台北一號巡邏車").
		WillReturnRows(sqlmock.NewRows([]string{"display_id"}).AddRow(12))
	for i := 1; i <= 8; i++ {
		mock.ExpectExec(`INSERT INTO cameras`).
			WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(1, 1))
	}
	mock.ExpectCommit()

	ctrl := NewTruckController(conn)
	req := httptest.NewRequest(http.MethodPost, "/api/admin/trucks", bytes.NewBufferString(`{"customName":"台北一號巡邏車"}`))
	rec := httptest.NewRecorder()
	ctrl.Create(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body = %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["customName"] != "台北一號巡邏車" || body["displayId"] != float64(12) {
		t.Fatalf("unexpected body: %+v", body)
	}
}

func TestTruckController_DeleteTwoPhaseFailureKeepsDeletingState(t *testing.T) {
	conn, mock := newControllerTestDatabase(t)
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE trucks`).WithArgs("truck-del").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE truck_device_credentials`).WithArgs("truck-del").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE truck_registration_tokens`).WithArgs("truck-del").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()
	mock.ExpectExec(`UPDATE trucks SET delete_error = \$1 WHERE truck_id = \$2`).
		WithArgs("gcs delete failed", "truck-del").
		WillReturnResult(sqlmock.NewResult(0, 1))

	purger := &stubPurger{err: errors.New("gcs delete failed")}
	ctrl := NewTruckController(conn)
	ctrl.SetRecordingPurger(purger)

	req := httptest.NewRequest(http.MethodDelete, "/api/admin/trucks/truck-del", nil)
	req.SetPathValue("truckID", "truck-del")
	rec := httptest.NewRecorder()
	ctrl.Delete(rec, req)

	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502; body = %s", rec.Code, rec.Body.String())
	}
}

func TestTruckController_DeleteTwoPhaseSuccessFinalizes(t *testing.T) {
	conn, mock := newControllerTestDatabase(t)
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE trucks`).WithArgs("truck-ok").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE truck_device_credentials`).WithArgs("truck-ok").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE truck_registration_tokens`).WithArgs("truck-ok").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()

	mock.ExpectBegin()
	mock.ExpectExec(`DELETE FROM recordings WHERE truck_id = \$1`).WithArgs("truck-ok").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(`DELETE FROM trucks WHERE truck_id = \$1 AND lifecycle_state = 'deleting'`).WithArgs("truck-ok").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	purger := &stubPurger{}
	ctrl := NewTruckController(conn)
	ctrl.SetRecordingPurger(purger)

	req := httptest.NewRequest(http.MethodDelete, "/api/admin/trucks/truck-ok", nil)
	req.SetPathValue("truckID", "truck-ok")
	rec := httptest.NewRecorder()
	ctrl.Delete(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204; body = %s", rec.Code, rec.Body.String())
	}
	if len(purger.calledWith) != 1 || purger.calledWith[0] != "truck-ok" {
		t.Fatalf("purger calledWith = %v, want [truck-ok]", purger.calledWith)
	}
}

func TestCameraController_ListManagedByTruckExposesPathsWithoutSecrets(t *testing.T) {
	conn, mock := newControllerTestDatabase(t)
	recent := time.Now().Add(-5 * time.Second)
	mock.ExpectQuery(`SELECT device_last_seen_at FROM trucks WHERE truck_id = \$1`).
		WithArgs("truck-1").
		WillReturnRows(sqlmock.NewRows([]string{"device_last_seen_at"}).AddRow(recent))
	mock.ExpectQuery(`SELECT truck_id, camera_id, name, status, is_view_blocked, desired_stream_enabled`).
		WithArgs("truck-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"truck_id", "camera_id", "name", "status", "is_view_blocked", "desired_stream_enabled",
			"reported_stream_state", "reported_error", "reported_at",
		}).AddRow("truck-1", "cam01", "Camera 1", "online", true, false, "streaming", "", recent))

	streams := services.NewStreamService("https://stream.example.com", "signing-secret-key", "super-secret-publish-pass")
	ctrl := NewCameraController(conn, streams)

	req := httptest.NewRequest(http.MethodGet, "/api/admin/trucks/truck-1/cameras", nil)
	req.SetPathValue("truckID", "truck-1")
	rec := httptest.NewRecorder()
	ctrl.ListManagedByTruck(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	raw := rec.Body.String()
	if strings.Contains(raw, "super-secret-publish-pass") || strings.Contains(raw, "signing-secret-key") {
		t.Fatalf("response leaked secret: %s", raw)
	}
	if !strings.Contains(raw, `"publishMainPath":"truck-1/cam01/main"`) ||
		!strings.Contains(raw, `"whepMainUrl":"https://stream.example.com/truck-1/cam01/main/whep"`) ||
		!strings.Contains(raw, `"syncStatus":"pending"`) {
		t.Fatalf("unexpected camera management payload: %s", raw)
	}
}
