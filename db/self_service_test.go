package db

import (
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSetGeneralUserEnabled_DisableRevokesAPITokensInTransaction(t *testing.T) {
	databaseConnection, databaseMock := newDatabaseTestConnection(t)
	databaseMock.ExpectBegin()
	databaseMock.ExpectExec(`UPDATE users`).
		WithArgs("disabled", "user-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	databaseMock.ExpectExec(`DELETE FROM user_api_tokens WHERE user_id = \$1`).
		WithArgs("user-1").
		WillReturnResult(sqlmock.NewResult(0, 2))
	databaseMock.ExpectExec(`DELETE FROM user_otps WHERE user_id = \$1`).
		WithArgs("user-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	databaseMock.ExpectCommit()

	found, err := SetGeneralUserEnabled(databaseConnection, "user-1", false)
	if err != nil || !found {
		t.Fatalf("SetGeneralUserEnabled(disable) = (%v, %v), want (true, nil)", found, err)
	}
}

func TestCompleteFirstLoginPasswordReplacesSharedCredentialSessions(t *testing.T) {
	databaseConnection, databaseMock := newDatabaseTestConnection(t)
	expiresAt := time.Now().Add(24 * time.Hour)
	databaseMock.ExpectBegin()
	databaseMock.ExpectExec(`UPDATE users`).
		WithArgs("new-bcrypt-hash", "user-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	databaseMock.ExpectExec(`DELETE FROM user_api_tokens WHERE user_id = \$1`).
		WithArgs("user-1").
		WillReturnResult(sqlmock.NewResult(0, 2))
	databaseMock.ExpectExec(`INSERT INTO user_api_tokens`).
		WithArgs(APITokenHash("fresh-token"), "user-1", expiresAt).
		WillReturnResult(sqlmock.NewResult(1, 1))
	databaseMock.ExpectCommit()

	completed, err := CompleteFirstLoginPassword(databaseConnection, "user-1", "new-bcrypt-hash", "fresh-token", expiresAt)
	if err != nil || !completed {
		t.Fatalf("CompleteFirstLoginPassword = (%v, %v), want (true, nil)", completed, err)
	}
}

func TestSetGeneralUserEnabled_ReenableDoesNotRecreateTokens(t *testing.T) {
	databaseConnection, databaseMock := newDatabaseTestConnection(t)
	databaseMock.ExpectBegin()
	databaseMock.ExpectExec(`UPDATE users`).
		WithArgs("active", "user-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	databaseMock.ExpectCommit()

	found, err := SetGeneralUserEnabled(databaseConnection, "user-1", true)
	if err != nil || !found {
		t.Fatalf("SetGeneralUserEnabled(enable) = (%v, %v), want (true, nil)", found, err)
	}
}

func TestSetTruckEnabled_UpdatesManagementStateWithoutDeletingData(t *testing.T) {
	databaseConnection, databaseMock := newDatabaseTestConnection(t)
	databaseMock.ExpectExec(`UPDATE trucks`).
		WithArgs(false, "truck-1").
		WillReturnResult(sqlmock.NewResult(0, 1))

	found, err := SetTruckEnabled(databaseConnection, "truck-1", false)
	if err != nil || !found {
		t.Fatalf("SetTruckEnabled = (%v, %v), want (true, nil)", found, err)
	}
}

func TestUserCanAccessTruck_RequiresEnabledTruckAndRoleRules(t *testing.T) {
	databaseConnection, databaseMock := newDatabaseTestConnection(t)
	databaseMock.ExpectQuery(`EXISTS`).
		WithArgs("user-1", "truck-1").
		WillReturnRows(sqlmock.NewRows([]string{"allowed"}).AddRow(true))

	allowed, err := UserCanAccessTruck(databaseConnection, "user-1", "truck-1")
	if err != nil || !allowed {
		t.Fatalf("UserCanAccessTruck = (%v, %v), want (true, nil)", allowed, err)
	}
}

func TestListUserTruckAuthorizationsReturnsExistingRelations(t *testing.T) {
	databaseConnection, databaseMock := newDatabaseTestConnection(t)
	databaseMock.ExpectQuery(`FROM user_trucks ut`).
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "email", "truck_id", "display_id"}).
			AddRow("user-a", "a@example.test", "truck-1", 1).
			AddRow("user-a", "a@example.test", "truck-2", 2).
			AddRow("user-b", "b@example.test", "truck-1", 1))

	authorizations, err := ListUserTruckAuthorizations(databaseConnection)
	if err != nil {
		t.Fatalf("ListUserTruckAuthorizations error = %v, want nil", err)
	}
	if len(authorizations) != 3 {
		t.Fatalf("authorization count = %d, want 3", len(authorizations))
	}
	if authorizations[0].UserID != "user-a" || authorizations[0].Email != "a@example.test" || authorizations[0].TruckID != "truck-1" || authorizations[0].DisplayID != 1 {
		t.Errorf("first authorization = %+v, want user-a -> truck-1 (displayId 1)", authorizations[0])
	}
	if authorizations[2].UserID != "user-b" || authorizations[2].Email != "b@example.test" || authorizations[2].TruckID != "truck-1" || authorizations[2].DisplayID != 1 {
		t.Errorf("third authorization = %+v, want user-b -> truck-1 (displayId 1)", authorizations[2])
	}
}
