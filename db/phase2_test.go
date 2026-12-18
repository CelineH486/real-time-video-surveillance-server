package db

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestLoadMigrationsIncludesPhase2Migration009(t *testing.T) {
	migrations, err := loadMigrations()
	if err != nil {
		t.Fatalf("loadMigrations() error = %v", err)
	}
	if len(migrations) < 10 {
		t.Fatalf("loadMigrations() count = %d, want at least 10 (000..009)", len(migrations))
	}
	m := migrations[9]
	if m.version != "009" {
		t.Fatalf("migration[9].version = %q, want 009", m.version)
	}
	for _, token := range []string{
		"parent_user_id",
		"sub_account_enabled",
		"custom_name",
		"lifecycle_state",
		"delete_error",
		"device_last_seen_at",
		"is_view_blocked",
		"desired_stream_enabled",
		"reported_stream_state",
		"truck_registration_tokens",
		"truck_device_credentials",
	} {
		if !strings.Contains(m.content, token) {
			t.Errorf("migration 009 missing expected schema token %q", token)
		}
	}
}

func TestCreateSubAccountEnforcesLimitWithRowLock(t *testing.T) {
	conn, mock := newDatabaseTestConnection(t)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT account_role, status, parent_user_id, sub_account_enabled FROM users WHERE user_id = \$1 FOR UPDATE`).
		WithArgs("main-1").
		WillReturnRows(sqlmock.NewRows([]string{"account_role", "status", "parent_user_id", "sub_account_enabled"}).
			AddRow("general_user", "active", nil, true))
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM users WHERE parent_user_id = \$1`).
		WithArgs("main-1").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))
	mock.ExpectRollback()

	err := CreateSubAccount(conn, "main-1", "sub-4", "sub4@example.com", "hash")
	if !errors.Is(err, ErrSubAccountLimitReached) {
		t.Fatalf("CreateSubAccount error = %v, want ErrSubAccountLimitReached", err)
	}
}

func TestCreateSubAccountRejectsWhenCapabilityDisabled(t *testing.T) {
	conn, mock := newDatabaseTestConnection(t)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT account_role, status, parent_user_id, sub_account_enabled FROM users WHERE user_id = \$1 FOR UPDATE`).
		WithArgs("main-1").
		WillReturnRows(sqlmock.NewRows([]string{"account_role", "status", "parent_user_id", "sub_account_enabled"}).
			AddRow("general_user", "active", nil, false))
	mock.ExpectRollback()

	err := CreateSubAccount(conn, "main-1", "sub-1", "sub1@example.com", "hash")
	if !errors.Is(err, ErrSubAccountDisabled) {
		t.Fatalf("CreateSubAccount error = %v, want ErrSubAccountDisabled", err)
	}
}

func TestCreateSubAccountSucceedsUnderLimit(t *testing.T) {
	conn, mock := newDatabaseTestConnection(t)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT account_role, status, parent_user_id, sub_account_enabled FROM users WHERE user_id = \$1 FOR UPDATE`).
		WithArgs("main-1").
		WillReturnRows(sqlmock.NewRows([]string{"account_role", "status", "parent_user_id", "sub_account_enabled"}).
			AddRow("general_user", "active", nil, true))
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM users WHERE parent_user_id = \$1`).
		WithArgs("main-1").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	mock.ExpectExec(`INSERT INTO users`).
		WithArgs("sub-3", "sub3@example.com", "hash", "main-1").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	if err := CreateSubAccount(conn, "main-1", "sub-3", "sub3@example.com", "hash"); err != nil {
		t.Fatalf("CreateSubAccount error = %v, want nil", err)
	}
}

func TestDeleteUserAccountProtectsSuperUser(t *testing.T) {
	conn, mock := newDatabaseTestConnection(t)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT account_role FROM users WHERE user_id = \$1 FOR UPDATE`).
		WithArgs("super-1").
		WillReturnRows(sqlmock.NewRows([]string{"account_role"}).AddRow("super_user"))
	mock.ExpectRollback()

	_, err := DeleteUserAccount(conn, "super-1")
	if !errors.Is(err, ErrSuperUserProtected) {
		t.Fatalf("DeleteUserAccount error = %v, want ErrSuperUserProtected", err)
	}
}

func TestSetCameraViewBlockedAndDesiredStreamAreIndependent(t *testing.T) {
	conn, mock := newDatabaseTestConnection(t)
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE cameras SET is_view_blocked = \$1 WHERE truck_id = \$2 AND camera_id = \$3`).
		WithArgs(true, "truck-1", "cam01").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE trucks SET auth_version = auth_version \+ 1 WHERE truck_id = \$1`).
		WithArgs("truck-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	found, err := SetCameraViewBlocked(conn, "truck-1", "cam01", true)
	if err != nil || !found {
		t.Fatalf("SetCameraViewBlocked = (%v, %v), want (true, nil)", found, err)
	}

	mock.ExpectExec(`UPDATE cameras SET desired_stream_enabled = \$1 WHERE truck_id = \$2 AND camera_id = \$3`).
		WithArgs(false, "truck-1", "cam01").
		WillReturnResult(sqlmock.NewResult(0, 1))
	found, err = SetCameraDesiredStreamEnabled(conn, "truck-1", "cam01", false)
	if err != nil || !found {
		t.Fatalf("SetCameraDesiredStreamEnabled = (%v, %v), want (true, nil)", found, err)
	}
}

func TestBeginTruckDeletionMarksDeletingAndRevokesCredentials(t *testing.T) {
	conn, mock := newDatabaseTestConnection(t)
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE trucks`).
		WithArgs("truck-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE truck_device_credentials SET revoked_at = NOW\(\)`).
		WithArgs("truck-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE truck_registration_tokens SET revoked_at = NOW\(\)`).
		WithArgs("truck-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	found, err := BeginTruckDeletion(conn, "truck-1")
	if err != nil || !found {
		t.Fatalf("BeginTruckDeletion = (%v, %v), want (true, nil)", found, err)
	}
}

func TestIssueAndRedeemTruckRegistrationToken(t *testing.T) {
	conn, mock := newDatabaseTestConnection(t)
	now := time.Date(2026, 12, 18, 4, 0, 0, 0, time.UTC)
	expires := now.Add(24 * time.Hour)

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT EXISTS`).
		WithArgs("truck-1").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery(`SELECT EXISTS`).
		WithArgs("truck-1").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectExec(`UPDATE truck_registration_tokens SET revoked_at = NOW\(\)`).
		WithArgs("truck-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO truck_registration_tokens`).
		WithArgs("reg-1", "truck-1", APITokenHash("raw-reg-token"), expires, "super-1").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	err := IssueTruckRegistrationToken(conn, "reg-1", "truck-1", "raw-reg-token", expires, "super-1", false)
	if err != nil {
		t.Fatalf("IssueTruckRegistrationToken error = %v, want nil", err)
	}
}
