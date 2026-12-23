package controllers

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DATA-DOG/go-sqlmock"
	"golang.org/x/crypto/bcrypt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCreateUserReportsEmailDelivery(t *testing.T) {
	for _, sent := range []bool{true, false} {
		t.Run(fmt.Sprint(sent), func(t *testing.T) {
			conn, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			mock.ExpectExec(`INSERT INTO users`).WithArgs(sqlmock.AnyArg(), "driver@example.com", pendingPasswordHash).WillReturnResult(sqlmock.NewResult(1, 1))
			controller := NewAccountController(conn)
			controller.SetPasswordSetupSender(func(_ *http.Request, id, email string) error {
				if id == "" || email != "driver@example.com" {
					t.Fatal("invalid sender arguments")
				}
				if !sent {
					return errors.New("mail unavailable")
				}
				return nil
			})
			req := httptest.NewRequest(http.MethodPost, "/api/admin/users", strings.NewReader(`{"email":"driver@example.com"}`))
			rec := httptest.NewRecorder()
			controller.CreateUser(rec, req)
			if rec.Code != http.StatusCreated {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			var body struct {
				SetupEmailSent bool `json:"setupEmailSent"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.SetupEmailSent != sent {
				t.Fatalf("body=%s err=%v", rec.Body.String(), err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNewUUIDv4UsesRandomUUIDVersion(t *testing.T) {
	truckID, err := newUUIDv4()
	if err != nil {
		t.Fatalf("newUUIDv4: %v", err)
	}
	if len(truckID) != 36 || truckID[14] != '4' || (truckID[19] != '8' && truckID[19] != '9' && truckID[19] != 'a' && truckID[19] != 'b') {
		t.Errorf("UUID = %q, want UUID v4 format", truckID)
	}
}

func TestPendingPasswordCannotAuthenticate(t *testing.T) {
	if bcrypt.CompareHashAndPassword([]byte(pendingPasswordHash), []byte("AnyPassword123")) == nil {
		t.Fatal("pending account unexpectedly accepted a password")
	}
}
