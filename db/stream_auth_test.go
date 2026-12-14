package db

import (
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestStreamAuthorizationForUserReturnsRoleAndVersions(t *testing.T) {
	for _, testCase := range []struct {
		name string
		role string
	}{
		{name: "general user with current truck assignment", role: "general_user"},
		{name: "super user without a truck assignment", role: "super_user"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			databaseConnection, databaseMock := newDatabaseTestConnection(t)
			databaseMock.ExpectQuery(`SELECT u\.account_role, u\.auth_version, t\.auth_version`).
				WithArgs("user-1", "truck-1").
				WillReturnRows(sqlmock.NewRows([]string{"account_role", "user_auth_version", "truck_auth_version"}).AddRow(testCase.role, int64(3), int64(8)))

			authorization, allowed, err := StreamAuthorizationForUser(databaseConnection, "user-1", "truck-1")
			if err != nil || !allowed {
				t.Fatalf("StreamAuthorizationForUser = (%+v, %v, %v), want allowed", authorization, allowed, err)
			}
			if authorization.AccountRole != testCase.role || authorization.UserAuthVersion != 3 || authorization.TruckAuthVersion != 8 {
				t.Fatalf("authorization = %+v, want role %q and versions 3/8", authorization, testCase.role)
			}
		})
	}
}

func TestStreamAuthorizationForUserPropagatesDatabaseError(t *testing.T) {
	databaseConnection, databaseMock := newDatabaseTestConnection(t)
	expectedError := errors.New("stream authorization lookup failed")
	databaseMock.ExpectQuery(`SELECT u\.account_role, u\.auth_version, t\.auth_version`).
		WithArgs("user-1", "truck-1").
		WillReturnError(expectedError)

	authorization, allowed, err := StreamAuthorizationForUser(databaseConnection, "user-1", "truck-1")
	if !errors.Is(err, expectedError) || allowed || authorization != (StreamAuthorization{}) {
		t.Fatalf("StreamAuthorizationForUser = (%+v, %v, %v), want empty result and database error", authorization, allowed, err)
	}
}

func TestStreamAuthorizationForUserReturnsDeniedWhenNoAuthorizedRowExists(t *testing.T) {
	databaseConnection, databaseMock := newDatabaseTestConnection(t)
	databaseMock.ExpectQuery(`SELECT u\.account_role, u\.auth_version, t\.auth_version`).
		WithArgs("user-1", "truck-1").
		WillReturnRows(sqlmock.NewRows([]string{"account_role", "user_auth_version", "truck_auth_version"}))

	authorization, allowed, err := StreamAuthorizationForUser(databaseConnection, "user-1", "truck-1")
	if err != nil || allowed || authorization != (StreamAuthorization{}) {
		t.Fatalf("StreamAuthorizationForUser = (%+v, %v, %v), want denied without error", authorization, allowed, err)
	}
}
