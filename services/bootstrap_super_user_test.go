package services

import (
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"golang.org/x/crypto/bcrypt"
)

func TestBootstrapSuperUsers_EmptyEnvIsNoOp(t *testing.T) {
	conn, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer conn.Close()

	if err := BootstrapSuperUsers(conn, ""); err != nil {
		t.Fatalf("BootstrapSuperUsers('') error = %v, want nil", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unexpected DB queries: %v", err)
	}
}

func TestBootstrapSuperUsers_CreatesNewSuperUserIdempotently(t *testing.T) {
	conn, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer conn.Close()

	raw := `[{"email":"admin@example.com","displayName":"系統管理員","password":"SuperUser2026!"}]`

	// First run: does not exist -> INSERT
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT user_id, account_role, password_hash FROM users WHERE LOWER\(email\) = LOWER\(\$1\) FOR UPDATE`).
		WithArgs("admin@example.com").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "account_role", "password_hash"}))
	mock.ExpectExec(`INSERT INTO users`).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	if err := BootstrapSuperUsers(conn, raw); err != nil {
		t.Fatalf("first BootstrapSuperUsers error = %v", err)
	}

	// Second run: already exists with same password -> UPDATE display_name only
	existingHash, _ := bcrypt.GenerateFromPassword([]byte("SuperUser2026!"), bcrypt.MinCost)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT user_id, account_role, password_hash FROM users WHERE LOWER\(email\) = LOWER\(\$1\) FOR UPDATE`).
		WithArgs("admin@example.com").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "account_role", "password_hash"}).
			AddRow("super-1", "super_user", string(existingHash)))
	mock.ExpectExec(`UPDATE users SET display_name = \$1, status = 'active'`).
		WithArgs("系統管理員", "super-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	if err := BootstrapSuperUsers(conn, raw); err != nil {
		t.Fatalf("second BootstrapSuperUsers error = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestBootstrapSuperUsers_RejectsRoleConflictWithoutLeakingPassword(t *testing.T) {
	conn, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer conn.Close()

	secret := "VerySecretPass99!"
	raw := `[{"email":"driver@example.com","displayName":"Driver","password":"` + secret + `"}]`

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT user_id, account_role, password_hash FROM users WHERE LOWER\(email\) = LOWER\(\$1\) FOR UPDATE`).
		WithArgs("driver@example.com").
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "account_role", "password_hash"}).
			AddRow("user-1", "general_user", "hash"))
	mock.ExpectRollback()

	err = BootstrapSuperUsers(conn, raw)
	if err == nil {
		t.Fatal("expected error on role conflict, got nil")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("error leaked password: %v", err)
	}
}
