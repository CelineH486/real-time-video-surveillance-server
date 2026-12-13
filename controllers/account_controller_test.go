package controllers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAccountControllerCreateUserRequiresConfiguredInitialPassword(t *testing.T) {
	controller := NewAccountController(nil, "")
	request := httptest.NewRequest(http.MethodPost, "/api/admin/users", strings.NewReader(`{"email":"driver@example.com"}`))
	response := httptest.NewRecorder()

	controller.CreateUser(response, request)

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("create user status = %d, want 503; body=%s", response.Code, response.Body.String())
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
