package controllers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestCameraSnapshotRejectsUnauthenticatedRequests(t *testing.T) {
	c := NewCameraController(nil, nil)
	r := httptest.NewRequest(http.MethodGet, "/api/trucks/truck/cameras/cam/snapshot", nil)
	r.SetPathValue("truckID", "truck")
	r.SetPathValue("cameraID", "cam")
	w := httptest.NewRecorder()
	c.Snapshot(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", w.Code)
	}
}

func TestCameraSnapshotRejectsBlockedCamera(t *testing.T) {
	database, mock := newControllerTestDatabase(t)
	r := newAuthenticatedControllerTestRequest(t, database, mock, http.MethodGet, "/api/trucks/truck/cameras/cam/snapshot")
	r.SetPathValue("truckID", "truck")
	r.SetPathValue("cameraID", "cam")
	mock.ExpectQuery(`SELECT EXISTS`).WithArgs(controllerTestUserID, "truck").WillReturnRows(sqlmock.NewRows([]string{"allowed"}).AddRow(true))
	mock.ExpectQuery(`SELECT u.account_role`).WithArgs(controllerTestUserID, "truck", "cam").WillReturnRows(sqlmock.NewRows([]string{"account_role", "user_version", "truck_version"}))
	w := httptest.NewRecorder()
	NewCameraController(database, nil).Snapshot(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d", w.Code)
	}
}
