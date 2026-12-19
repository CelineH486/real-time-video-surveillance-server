package controllers

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"real-time-video-surveillance-system/db"
	"real-time-video-surveillance-system/services"
)

func withAuthUser(r *http.Request, user db.AuthenticatedUser) *http.Request {
	return r.WithContext(services.WithCurrentUser(r.Context(), user))
}

func TestAccountController_DeleteUserProtectsSuperUser(t *testing.T) {
	conn, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer conn.Close()

	controller := NewAccountController(conn, "QaInitial2026!")

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT account_role FROM users WHERE user_id = \$1 FOR UPDATE`).
		WithArgs("super-2").
		WillReturnRows(sqlmock.NewRows([]string{"account_role"}).AddRow("super_user"))
	mock.ExpectRollback()

	req := httptest.NewRequest(http.MethodDelete, "/api/admin/users/super-2", nil)
	req.SetPathValue("userID", "super-2")
	rec := httptest.NewRecorder()

	controller.DeleteUser(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("DeleteUser(super_user) status = %d, want 403", rec.Code)
	}
}

func TestAccountController_CreateSubAccountRejectsSuperUserAndSubAccount(t *testing.T) {
	conn, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer conn.Close()

	controller := NewAccountController(conn, "QaInitial2026!")
	parentID := "main-1"

	for _, tc := range []struct {
		name string
		user db.AuthenticatedUser
	}{
		{
			name: "super_user cannot create sub-account",
			user: db.AuthenticatedUser{UserID: "super-1", AccountRole: "super_user"},
		},
		{
			name: "sub-account cannot create sub-account",
			user: db.AuthenticatedUser{UserID: "sub-1", AccountRole: "general_user", ParentUserID: &parentID, IsSubAccount: true},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/users/me/sub-accounts", bytes.NewBufferString(`{"email":"newsub@example.com"}`))
			req = withAuthUser(req, tc.user)
			rec := httptest.NewRecorder()
			controller.CreateSubAccount(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want 403", rec.Code)
			}
		})
	}
}

func TestAccountController_CreateSubAccountEnforcesLimit(t *testing.T) {
	conn, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer conn.Close()

	controller := NewAccountController(conn, "QaInitial2026!")

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT account_role, status, parent_user_id, sub_account_enabled FROM users WHERE user_id = \$1 FOR UPDATE`).
		WithArgs("main-1").
		WillReturnRows(sqlmock.NewRows([]string{"account_role", "status", "parent_user_id", "sub_account_enabled"}).
			AddRow("general_user", "active", nil, true))
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM users WHERE parent_user_id = \$1`).
		WithArgs("main-1").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))
	mock.ExpectRollback()

	req := httptest.NewRequest(http.MethodPost, "/api/users/me/sub-accounts", bytes.NewBufferString(`{"email":"sub4@example.com"}`))
	req = withAuthUser(req, db.AuthenticatedUser{UserID: "main-1", AccountRole: "general_user", SubAccountEnabled: true})
	rec := httptest.NewRecorder()
	controller.CreateSubAccount(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("CreateSubAccount at limit status = %d, want 409", rec.Code)
	}
}
