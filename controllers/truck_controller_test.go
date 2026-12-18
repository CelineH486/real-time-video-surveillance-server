package controllers

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"real-time-video-surveillance-system/apiresponse"
)

func TestNewTruckController(t *testing.T) {
	// Arrange
	databaseConnection, _ := newControllerTestDatabase(t)

	// Act
	truckController := NewTruckController(databaseConnection)

	// Assert
	if truckController == nil {
		t.Fatal("NewTruckController returned nil")
	}
	if truckController.database != databaseConnection {
		t.Error("controller did not retain the supplied database connection")
	}
}

func TestTruckController_List_Unauthenticated(t *testing.T) {
	// Arrange
	truckController := NewTruckController(nil)
	unauthenticatedRequest := httptest.NewRequest(http.MethodGet, "/api/trucks", nil)
	responseRecorder := httptest.NewRecorder()

	// Act
	truckController.List(responseRecorder, unauthenticatedRequest)

	// Assert
	assertControllerErrorResponse(t, responseRecorder, http.StatusUnauthorized,
		apiresponse.CodeAuthenticationRequired, apiresponse.MessageAuthenticationRequired)
}

func TestTruckController_List_DatabaseError(t *testing.T) {
	// Arrange
	databaseConnection, databaseMock := newControllerTestDatabase(t)
	authenticatedRequest := newAuthenticatedControllerTestRequest(t, databaseConnection, databaseMock, http.MethodGet, "/api/trucks")
	databaseMock.ExpectQuery(`FROM trucks t\s+INNER JOIN users u`).
		WithArgs(controllerTestUserID).
		WillReturnError(errors.New("truck list query failed"))
	truckController := NewTruckController(databaseConnection)
	responseRecorder := httptest.NewRecorder()

	// Act
	truckController.List(responseRecorder, authenticatedRequest)

	// Assert
	assertControllerErrorResponse(t, responseRecorder, http.StatusInternalServerError,
		apiresponse.CodeTrucksUnavailable, apiresponse.MessageTrucksUnavailable)
}

func TestTruckController_List_Success(t *testing.T) {
	// Arrange
	databaseConnection, databaseMock := newControllerTestDatabase(t)
	authenticatedRequest := newAuthenticatedControllerTestRequest(t, databaseConnection, databaseMock, http.MethodGet, "/api/trucks")
	assignedTruckRows := sqlmock.NewRows([]string{"truck_id", "display_id", "custom_name", "plate_no", "status"}).
		AddRow("truck001", 1, "巡邏車一號", "ABC-1234", "online").
		AddRow("truck002", 2, "", "XYZ-5678", "offline")
	databaseMock.ExpectQuery(`FROM trucks t\s+INNER JOIN users u`).
		WithArgs(controllerTestUserID).
		WillReturnRows(assignedTruckRows)
	truckController := NewTruckController(databaseConnection)
	responseRecorder := httptest.NewRecorder()

	// Act
	truckController.List(responseRecorder, authenticatedRequest)

	// Assert
	if responseRecorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", responseRecorder.Code, http.StatusOK, responseRecorder.Body.String())
	}
	var returnedTrucks []map[string]any
	if decodeError := json.Unmarshal(responseRecorder.Body.Bytes(), &returnedTrucks); decodeError != nil {
		t.Fatalf("decode truck list response: %v", decodeError)
	}
	if len(returnedTrucks) != 2 {
		t.Fatalf("truck count = %d, want 2", len(returnedTrucks))
	}
	if returnedTrucks[0]["truckId"] != "truck001" || returnedTrucks[0]["displayId"] != float64(1) || returnedTrucks[0]["plateNo"] != "ABC-1234" || returnedTrucks[0]["status"] != "online" {
		t.Errorf("unexpected first truck: %+v", returnedTrucks[0])
	}
	if returnedTrucks[1]["truckId"] != "truck002" || returnedTrucks[1]["displayId"] != float64(2) || returnedTrucks[1]["plateNo"] != "XYZ-5678" || returnedTrucks[1]["status"] != "offline" {
		t.Errorf("unexpected second truck: %+v", returnedTrucks[1])
	}
}

func TestTruckController_List_NoAssignedTrucks(t *testing.T) {
	// Arrange
	databaseConnection, databaseMock := newControllerTestDatabase(t)
	authenticatedRequest := newAuthenticatedControllerTestRequest(t, databaseConnection, databaseMock, http.MethodGet, "/api/trucks")
	databaseMock.ExpectQuery(`FROM trucks t\s+INNER JOIN users u`).
		WithArgs(controllerTestUserID).
		WillReturnRows(sqlmock.NewRows([]string{"truck_id", "display_id", "plate_no", "status"}))
	truckController := NewTruckController(databaseConnection)
	responseRecorder := httptest.NewRecorder()

	// Act
	truckController.List(responseRecorder, authenticatedRequest)

	// Assert
	if responseRecorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", responseRecorder.Code, http.StatusOK, responseRecorder.Body.String())
	}
	var returnedTrucks []map[string]any
	if decodeError := json.Unmarshal(responseRecorder.Body.Bytes(), &returnedTrucks); decodeError != nil {
		t.Fatalf("decode truck list response: %v", decodeError)
	}
	if len(returnedTrucks) != 0 {
		t.Errorf("truck count = %d, want 0", len(returnedTrucks))
	}
}

func TestTruckController_ListManaged_IncludesDisplayID(t *testing.T) {
	databaseConnection, databaseMock := newControllerTestDatabase(t)
	databaseMock.ExpectQuery(`FROM trucks`).
		WillReturnRows(sqlmock.NewRows([]string{"truck_id", "display_id", "custom_name", "plate_no", "status", "is_enabled", "lifecycle_state", "delete_error", "device_registered", "device_online"}).
			AddRow("uuid-1", 1, "台北一號", "OLD-1", "online", true, "active", "", true, true).
			AddRow("uuid-2", 2, "", "", "offline", false, "active", "", false, false))
	truckController := NewTruckController(databaseConnection)
	responseRecorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/admin/trucks", nil)

	truckController.ListManaged(responseRecorder, request)

	if responseRecorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", responseRecorder.Code, responseRecorder.Body.String())
	}
	var trucks []map[string]any
	if err := json.Unmarshal(responseRecorder.Body.Bytes(), &trucks); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(trucks) != 2 {
		t.Fatalf("truck count = %d, want 2", len(trucks))
	}
	if trucks[0]["truckId"] != "uuid-1" || trucks[0]["displayId"] != float64(1) || trucks[0]["plateNo"] != "OLD-1" || trucks[0]["isEnabled"] != true {
		t.Errorf("first managed truck = %+v", trucks[0])
	}
	if trucks[1]["truckId"] != "uuid-2" || trucks[1]["displayId"] != float64(2) || trucks[1]["plateNo"] != "" || trucks[1]["isEnabled"] != false {
		t.Errorf("second managed truck = %+v", trucks[1])
	}
}

func TestTruckController_Create_Success(t *testing.T) {
	databaseConnection, databaseMock := newControllerTestDatabase(t)
	databaseMock.ExpectBegin()
	databaseMock.ExpectQuery(`INSERT INTO trucks`).
		WithArgs(sqlmock.AnyArg(), "").
		WillReturnRows(sqlmock.NewRows([]string{"display_id"}).AddRow(7))
	for i := 1; i <= 8; i++ {
		databaseMock.ExpectExec(`INSERT INTO cameras`).
			WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(1, 1))
	}
	databaseMock.ExpectCommit()

	truckController := NewTruckController(databaseConnection)
	responseRecorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/admin/trucks", nil)

	truckController.Create(responseRecorder, request)

	if responseRecorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body = %s", responseRecorder.Code, responseRecorder.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(responseRecorder.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	truckID, _ := created["truckId"].(string)
	if len(truckID) != 36 || truckID[14] != '4' {
		t.Errorf("truckId = %q, want UUID v4", truckID)
	}
	if created["displayId"] != float64(7) {
		t.Errorf("displayId = %v, want 7", created["displayId"])
	}
	if created["plateNo"] != "" || created["status"] != "offline" || created["isEnabled"] != true {
		t.Errorf("unexpected created truck fields: %+v", created)
	}
}

func TestTruckController_Create_RejectsClientSpecifiedFields(t *testing.T) {
	for _, body := range []string{
		`{"displayId":99}`,
		`{"truckId":"manual-id"}`,
		`{"plateNo":"ABC-1234"}`,
		`{invalid`,
	} {
		truckController := NewTruckController(nil)
		responseRecorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/api/admin/trucks", strings.NewReader(body))

		truckController.Create(responseRecorder, request)

		assertControllerErrorResponse(t, responseRecorder, http.StatusBadRequest,
			apiresponse.CodeInvalidTruckRequest, apiresponse.MessageInvalidTruckRequest)
	}
}

func TestTruckController_SetEnabled_RejectsDisplayID(t *testing.T) {
	truckController := NewTruckController(nil)
	responseRecorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPut, "/api/admin/trucks/truck-1/status", strings.NewReader(`{"enabled":false,"displayId":5}`))
	request.SetPathValue("truckID", "truck-1")

	truckController.SetEnabled(responseRecorder, request)

	assertControllerErrorResponse(t, responseRecorder, http.StatusBadRequest,
		apiresponse.CodeInvalidTruckRequest, apiresponse.MessageInvalidTruckRequest)
}

func TestTruckController_ListUserTruckAuthorizations(t *testing.T) {
	databaseConnection, databaseMock := newControllerTestDatabase(t)
	databaseMock.ExpectQuery(`FROM user_trucks ut`).
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "email", "truck_id", "display_id"}).
			AddRow("user-a", "a@example.test", "truck-1", 1).
			AddRow("user-b", "b@example.test", "truck-1", 1))
	truckController := NewTruckController(databaseConnection)
	responseRecorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/admin/user-truck-authorizations", nil)

	truckController.ListUserTruckAuthorizations(responseRecorder, request)

	if responseRecorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", responseRecorder.Code, http.StatusOK, responseRecorder.Body.String())
	}
	var authorizations []map[string]any
	if err := json.Unmarshal(responseRecorder.Body.Bytes(), &authorizations); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(authorizations) != 2 || authorizations[0]["userId"] != "user-a" || authorizations[0]["truckId"] != "truck-1" || authorizations[0]["displayId"] != float64(1) || authorizations[1]["userId"] != "user-b" {
		t.Fatalf("authorizations = %+v, want both users assigned to truck-1 with displayId 1", authorizations)
	}
}
