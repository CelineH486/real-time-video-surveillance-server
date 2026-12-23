package controllers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"real-time-video-surveillance-system/db"
	"real-time-video-surveillance-system/services"
)

func TestDeviceController_DownloadInstallerPackageRejectsActiveCredentialWithoutFlag(t *testing.T) {
	conn, mock := newControllerTestDatabase(t)
	mock.ExpectQuery(`SELECT display_id, custom_name FROM trucks WHERE truck_id = \$1 AND lifecycle_state = 'active'`).
		WithArgs("truck-1").
		WillReturnRows(sqlmock.NewRows([]string{"display_id", "custom_name"}).AddRow(3, "北區一號"))
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT EXISTS`).WithArgs("truck-1").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery(`SELECT EXISTS`).WithArgs("truck-1").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectRollback()

	dir := t.TempDir()
	for _, file := range []string{"bin/vehicle-agent", "bin/gps-agent", "scripts/camera-agent", "scripts/camera-agent-lib.sh", "scripts/configure-wifi.sh", "scripts/configure-cellular.sh"} {
		path := filepath.Join(dir, file)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	installer := services.NewInstallerPackageService("https://api.example.com", "rtsp://stream.example.com:8554", dir)
	ctrl := NewDeviceController(conn, installer)

	req := httptest.NewRequest(http.MethodPost, "/api/admin/trucks/truck-1/installer-package", nil)
	req.SetPathValue("truckID", "truck-1")
	req = req.WithContext(services.WithCurrentUser(req.Context(), db.AuthenticatedUser{UserID: "super-1", AccountRole: "super_user"}))
	rec := httptest.NewRecorder()
	ctrl.DownloadInstallerPackage(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409; body = %s", rec.Code, rec.Body.String())
	}
}

func TestDeviceController_RegisterExchangesOneTimeTokenForFormalCredential(t *testing.T) {
	conn, mock := newControllerTestDatabase(t)
	expires := time.Now().Add(12 * time.Hour)

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT token_id, truck_id, expires_at, used_at, revoked_at FROM truck_registration_tokens`).
		WithArgs(db.APITokenHash("valid-reg-token")).
		WillReturnRows(sqlmock.NewRows([]string{"token_id", "truck_id", "expires_at", "used_at", "revoked_at"}).
			AddRow("reg-1", "truck-1", expires, nil, nil))
	mock.ExpectQuery(`SELECT EXISTS`).WithArgs("truck-1").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery(`SELECT EXISTS`).WithArgs("truck-1").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectExec(`UPDATE truck_registration_tokens SET used_at = \$1 WHERE token_id = \$2`).
		WithArgs(sqlmock.AnyArg(), "reg-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO truck_device_credentials`).
		WithArgs(sqlmock.AnyArg(), "truck-1", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	ctrl := NewDeviceController(conn, nil)
	req := httptest.NewRequest(http.MethodPost, "/api/device/register", bytes.NewBufferString(`{"truckId":"truck-1","registrationToken":"valid-reg-token"}`))
	rec := httptest.NewRecorder()
	ctrl.Register(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Register status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	token, _ := resp["deviceToken"].(string)
	if len(token) < 32 {
		t.Fatalf("expected non-empty deviceToken, got %q", token)
	}
}

func TestDeviceController_RegisterRejectsExpiredOrWrongTruckToken(t *testing.T) {
	conn, mock := newControllerTestDatabase(t)
	expired := time.Now().Add(-1 * time.Hour)

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT token_id, truck_id, expires_at, used_at, revoked_at FROM truck_registration_tokens`).
		WithArgs(db.APITokenHash("expired-token")).
		WillReturnRows(sqlmock.NewRows([]string{"token_id", "truck_id", "expires_at", "used_at", "revoked_at"}).
			AddRow("reg-old", "truck-1", expired, nil, nil))
	mock.ExpectRollback()

	ctrl := NewDeviceController(conn, nil)
	req := httptest.NewRequest(http.MethodPost, "/api/device/register", bytes.NewBufferString(`{"truckId":"truck-1","registrationToken":"expired-token"}`))
	rec := httptest.NewRecorder()
	ctrl.Register(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expired Register status = %d, want 401; body = %s", rec.Code, rec.Body.String())
	}
}

func TestDeviceController_DesiredStateRejectsRevokedToken(t *testing.T) {
	conn, mock := newControllerTestDatabase(t)
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM truck_device_credentials WHERE truck_id = \$1`).
		WithArgs("truck-1").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery(`SELECT EXISTS`).
		WithArgs("truck-1", db.APITokenHash("revoked-token")).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))

	ctrl := NewDeviceController(conn, nil)
	req := httptest.NewRequest(http.MethodGet, "/api/device/trucks/truck-1/desired-state", nil)
	req.SetPathValue("truckID", "truck-1")
	req.Header.Set("Authorization", "Bearer revoked-token")
	rec := httptest.NewRecorder()
	ctrl.GetDesiredState(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("GetDesiredState(revoked) status = %d, want 401; body = %s", rec.Code, rec.Body.String())
	}
}
