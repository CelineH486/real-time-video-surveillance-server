package db

import (
	"fmt"
	"testing"
	"time"
)

func TestSelfServicePostgresManagementPreservesAccessRulesAndData(t *testing.T) {
	database := migrationTestDatabase(t)
	if err := Migrate(t.Context(), database); err != nil {
		t.Fatalf("migrate isolated PostgreSQL schema: %v", err)
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	userOne := "phase2-user-one-" + suffix
	userTwo := "phase2-user-two-" + suffix
	superUser := "phase2-super-user-" + suffix
	truckOne := "phase2-truck-one-" + suffix
	truckTwo := "phase2-truck-two-" + suffix

	if err := CreateGeneralUser(database, userOne, userOne+"@example.test", "initial-hash"); err != nil {
		t.Fatalf("create first General User: %v", err)
	}
	if err := CreateGeneralUser(database, userTwo, userTwo+"@example.test", "initial-hash"); err != nil {
		t.Fatalf("create second General User: %v", err)
	}
	initialToken := "phase2-initial-token-" + suffix
	if err := CreateAPIToken(database, userOne, initialToken, "shared initial password", time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("create initial API token fixture: %v", err)
	}
	var mustChangePassword bool
	if err := database.QueryRow(`SELECT must_change_password FROM users WHERE user_id = $1`, userOne).Scan(&mustChangePassword); err != nil || !mustChangePassword {
		t.Fatalf("new General User must_change_password = (%t, %v), want true", mustChangePassword, err)
	}
	firstLoginToken := "phase2-first-login-token-" + suffix
	if completed, err := CompleteFirstLoginPassword(database, userOne, "first-login-password-hash", firstLoginToken, time.Now().Add(24*time.Hour)); err != nil || !completed {
		t.Fatalf("complete first-login password setup = (%t, %v), want (true, nil)", completed, err)
	}
	if _, found, err := UserByAPIToken(database, initialToken, time.Now()); err != nil || found {
		t.Fatalf("shared initial-password token = (found %t, %v), want revoked", found, err)
	}
	if user, found, err := UserByAPIToken(database, firstLoginToken, time.Now()); err != nil || !found || user.MustChangePassword {
		t.Fatalf("first-login replacement token = (%+v, found %t, %v), want active setup-complete user", user, found, err)
	}
	if _, err := database.Exec(`
		INSERT INTO users (user_id, email, display_name, status, password_hash, account_role)
		VALUES ($1, $2, 'Administrator', 'active', 'initial-hash', 'super_user')
	`, superUser, superUser+"@example.test"); err != nil {
		t.Fatalf("create Super User fixture: %v", err)
	}

	if updated, err := UpdateGeneralUserEmail(database, userOne, "changed-"+suffix+"@example.test"); err != nil || !updated {
		t.Fatalf("update General User email = (%t, %v), want (true, nil)", updated, err)
	}
	if updated, err := UpdateDisplayName(database, userOne, "Updated name"); err != nil || !updated {
		t.Fatalf("update display name = (%t, %v), want (true, nil)", updated, err)
	}
	profileUser, found, err := UserByAPIToken(database, firstLoginToken, time.Now())
	if err != nil || !found || profileUser.Email != "changed-"+suffix+"@example.test" || profileUser.DisplayName != "Updated name" || profileUser.AccountRole != "general_user" {
		t.Fatalf("profile edit result = (%+v, found %t, %v), want updated profile with token and role intact", profileUser, found, err)
	}
	if updated, err := UpdateGeneralUserEmail(database, superUser, "blocked-"+suffix+"@example.test"); err != nil || updated {
		t.Fatalf("update Super User email = (%t, %v), want (false, nil)", updated, err)
	}
	users, err := ListGeneralUsers(database)
	if err != nil || len(users) != 2 {
		t.Fatalf("list General Users = (%d, %v), want two users", len(users), err)
	}

	for index, truckID := range []string{truckOne, truckTwo} {
		createdTruck, err := CreateTruck(database, truckID)
		if err != nil {
			t.Fatalf("create Truck %q: %v", truckID, err)
		}
		wantDisplayID := index + 1
		if createdTruck.TruckID != truckID || createdTruck.DisplayID != wantDisplayID || createdTruck.PlateNo != "" {
			t.Errorf("CreateTruck(%q) = %+v, want truckId=%q displayId=%d empty plateNo", truckID, createdTruck, truckID, wantDisplayID)
		}
		var plateNo, status string
		var enabled bool
		var authVersion int64
		var displayID int
		if err := database.QueryRow(`SELECT display_id, plate_no, status, is_enabled, auth_version FROM trucks WHERE truck_id = $1`, truckID).
			Scan(&displayID, &plateNo, &status, &enabled, &authVersion); err != nil {
			t.Fatalf("read new Truck %q: %v", truckID, err)
		}
		if displayID != wantDisplayID || plateNo != "" || status != "offline" || !enabled || authVersion != 1 {
			t.Errorf("new Truck %q values = (displayId=%d, %q, %q, %t, %d), want displayId=%d, empty plate, offline, enabled, version 1", truckID, displayID, plateNo, status, enabled, authVersion, wantDisplayID)
		}
	}
	var cameraCount int
	if err := database.QueryRow(`SELECT COUNT(*) FROM cameras WHERE truck_id = $1`, truckOne).Scan(&cameraCount); err != nil || cameraCount != 8 {
		t.Fatalf("Truck camera count = (%d, %v), want eight cameras", cameraCount, err)
	}
	trucks, err := ListManagedTrucks(database)
	if err != nil || len(trucks) != 2 || trucks[0].DisplayID != 1 || trucks[1].DisplayID != 2 {
		t.Fatalf("list managed Trucks = (%+v, %v), want two Trucks with displayId 1, 2", trucks, err)
	}

	for _, pair := range [][2]string{{userOne, truckOne}, {userOne, truckTwo}, {userTwo, truckOne}} {
		if changed, err := SetUserTruckAuthorization(database, pair[0], pair[1], true); err != nil || !changed {
			t.Fatalf("grant %s access to %s = (%t, %v), want (true, nil)", pair[0], pair[1], changed, err)
		}
	}
	for _, pair := range [][2]string{{userOne, truckOne}, {userOne, truckTwo}, {userTwo, truckOne}, {superUser, truckTwo}} {
		if allowed, err := UserCanAccessTruck(database, pair[0], pair[1]); err != nil || !allowed {
			t.Fatalf("access for %s to %s = (%t, %v), want allowed", pair[0], pair[1], allowed, err)
		}
	}
	for _, test := range []struct {
		userID string
		count  int
	}{{userOne, 2}, {userTwo, 1}, {superUser, 2}} {
		visibleTrucks, err := GetTrucksForUser(database, test.userID)
		if err != nil || len(visibleTrucks) != test.count {
			t.Errorf("trucks visible to %s = (%d, %v), want %d", test.userID, len(visibleTrucks), err, test.count)
		}
	}

	if _, err := database.Exec(`
		INSERT INTO truck_locations (truck_id, latitude, longitude, fix_quality, recorded_at)
		VALUES ($1, 25.033, 121.5654, 1, NOW())
	`, truckTwo); err != nil {
		t.Fatalf("create Truck GPS history fixture: %v", err)
	}
	if changed, err := SetTruckEnabled(database, truckTwo, false); err != nil || !changed {
		t.Fatalf("disable Truck = (%t, %v), want (true, nil)", changed, err)
	}
	if changed, err := SetTruckEnabled(database, truckTwo, false); err != nil || !changed {
		t.Fatalf("repeat Truck disable = (%t, %v), want (true, nil)", changed, err)
	}
	var truckVersion, historyCount int64
	if err := database.QueryRow(`SELECT auth_version FROM trucks WHERE truck_id = $1`, truckTwo).Scan(&truckVersion); err != nil || truckVersion != 2 {
		t.Fatalf("disabled Truck auth_version = (%d, %v), want 2 after one transition", truckVersion, err)
	}
	if err := database.QueryRow(`SELECT COUNT(*) FROM truck_locations WHERE truck_id = $1`, truckTwo).Scan(&historyCount); err != nil || historyCount != 1 {
		t.Fatalf("GPS history after Truck disable = (%d, %v), want one preserved row", historyCount, err)
	}
	for _, userID := range []string{userOne, superUser} {
		if allowed, err := UserCanAccessTruck(database, userID, truckTwo); err != nil || allowed {
			t.Errorf("disabled Truck access for %s = (%t, %v), want denied", userID, allowed, err)
		}
	}
	for _, userID := range []string{userOne, userTwo, superUser} {
		visibleTrucks, err := GetTrucksForUser(database, userID)
		if err != nil || len(visibleTrucks) != 1 {
			t.Errorf("trucks visible while Truck disabled for %s = (%d, %v), want one enabled Truck", userID, len(visibleTrucks), err)
		}
	}
	if changed, err := SetTruckEnabled(database, truckTwo, true); err != nil || !changed {
		t.Fatalf("reenable Truck = (%t, %v), want (true, nil)", changed, err)
	}
	if allowed, err := UserCanAccessTruck(database, userOne, truckTwo); err != nil || !allowed {
		t.Fatalf("authorized User after Truck reenable = (%t, %v), want access restored", allowed, err)
	}

	if changed, err := SetUserTruckAuthorization(database, userOne, truckOne, false); err != nil || !changed {
		t.Fatalf("revoke one User-Truck relation = (%t, %v), want (true, nil)", changed, err)
	}
	if allowed, err := UserCanAccessTruck(database, userOne, truckOne); err != nil || allowed {
		t.Errorf("revoked User-Truck relation access = (%t, %v), want denied", allowed, err)
	}
	for _, pair := range [][2]string{{userOne, truckTwo}, {userTwo, truckOne}} {
		if allowed, err := UserCanAccessTruck(database, pair[0], pair[1]); err != nil || !allowed {
			t.Errorf("unrelated authorization for %s to %s = (%t, %v), want preserved", pair[0], pair[1], allowed, err)
		}
	}
	visibleAfterRevoke, err := GetTrucksForUser(database, userOne)
	if err != nil || len(visibleAfterRevoke) != 1 || visibleAfterRevoke[0].TruckID != truckTwo || visibleAfterRevoke[0].DisplayID != 2 {
		t.Errorf("User visible Trucks after one relation removed = (%v, %v), want only the other Truck (displayId 2)", visibleAfterRevoke, err)
	}

	if _, err := database.Exec(`
		INSERT INTO user_otps (user_id, purpose, verifier, expires_at)
		VALUES ($1, 'password_change', 'test-verifier', NOW() + INTERVAL '5 minutes')
	`, userOne); err != nil {
		t.Fatalf("create OTP fixture: %v", err)
	}
	if changed, err := SetGeneralUserEnabled(database, userOne, false); err != nil || !changed {
		t.Fatalf("disable General User = (%t, %v), want (true, nil)", changed, err)
	}
	if changed, err := SetGeneralUserEnabled(database, userOne, false); err != nil || !changed {
		t.Fatalf("repeat General User disable = (%t, %v), want (true, nil)", changed, err)
	}
	var userVersion int64
	if err := database.QueryRow(`SELECT auth_version FROM users WHERE user_id = $1`, userOne).Scan(&userVersion); err != nil || userVersion != 2 {
		t.Fatalf("disabled User auth_version = (%d, %v), want 2 after one transition", userVersion, err)
	}
	for name, query := range map[string]string{
		"API token": `SELECT COUNT(*) FROM user_api_tokens WHERE user_id = $1`,
		"OTP":       `SELECT COUNT(*) FROM user_otps WHERE user_id = $1`,
	} {
		var count int
		if err := database.QueryRow(query, userOne).Scan(&count); err != nil || count != 0 {
			t.Errorf("%s rows after User disable = (%d, %v), want zero", name, count, err)
		}
	}
	if _, found, err := UserByAPIToken(database, firstLoginToken, time.Now()); err != nil || found {
		t.Errorf("old API token after User disable = (found %t, %v), want rejected", found, err)
	}
	if changed, err := SetGeneralUserEnabled(database, userOne, true); err != nil || !changed {
		t.Fatalf("reenable General User = (%t, %v), want (true, nil)", changed, err)
	}
	if err := database.QueryRow(`SELECT auth_version FROM users WHERE user_id = $1`, userOne).Scan(&userVersion); err != nil || userVersion != 2 {
		t.Fatalf("reenabled User auth_version = (%d, %v), want unchanged version 2", userVersion, err)
	}
	if _, found, err := UserByAPIToken(database, firstLoginToken, time.Now()); err != nil || found {
		t.Errorf("old API token after User reenable = (found %t, %v), want rejected", found, err)
	}
	if allowed, err := UserCanAccessTruck(database, userOne, truckTwo); err != nil || !allowed {
		t.Errorf("existing Truck authorization after User reenable = (%t, %v), want restored", allowed, err)
	}
}
