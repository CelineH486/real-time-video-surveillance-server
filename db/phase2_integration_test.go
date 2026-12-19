package db

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestPhase2PostgresSubAccountsTruckDeleteCameraAndDeviceProvisioning(t *testing.T) {
	testDB := migrationTestDatabasePool(t, 12)
	if err := Migrate(t.Context(), testDB); err != nil {
		t.Fatalf("Migrate(000..009): %v", err)
	}
	assertMigrationCount(t, testDB, 10)

	// 1. Bootstrap Super User idempotently & protect from deletion
	created, err := UpsertBootstrapSuperUser(testDB, "su-1", "admin@example.com", "系統管理員", "hash-v1", func(h string) bool { return h == "hash-v1" })
	if err != nil || !created {
		t.Fatalf("first UpsertBootstrapSuperUser = (%v, %v), want (true, nil)", created, err)
	}
	created, err = UpsertBootstrapSuperUser(testDB, "su-2", "admin@example.com", "系統管理員 Updated", "hash-v1", func(h string) bool { return h == "hash-v1" })
	if err != nil || created {
		t.Fatalf("second UpsertBootstrapSuperUser = (%v, %v), want (false, nil)", created, err)
	}
	if _, err := DeleteUserAccount(testDB, "su-1"); !errors.Is(err, ErrSuperUserProtected) {
		t.Fatalf("DeleteUserAccount(super_user) = %v, want ErrSuperUserProtected", err)
	}

	// 2. Main account + sub-account capability + concurrent limit <= 3
	if err := CreateGeneralUser(testDB, "main-1", "main1@example.com", "hash"); err != nil {
		t.Fatalf("CreateGeneralUser: %v", err)
	}
	// Disabled by default
	if err := CreateSubAccount(testDB, "main-1", "sub-0", "sub0@example.com", "hash"); !errors.Is(err, ErrSubAccountDisabled) {
		t.Fatalf("CreateSubAccount while disabled = %v, want ErrSubAccountDisabled", err)
	}
	if ok, err := SetSubAccountCapability(testDB, "main-1", true); err != nil || !ok {
		t.Fatalf("SetSubAccountCapability = (%v, %v), want (true, nil)", ok, err)
	}

	// Race 6 concurrent sub-account creations; strictly 3 must succeed
	const racers = 6
	start := make(chan struct{})
	var wg sync.WaitGroup
	results := make(chan error, racers)
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			results <- CreateSubAccount(testDB, "main-1", fmt.Sprintf("sub-%d", idx), fmt.Sprintf("sub%d@example.com", idx), "hash")
		}(i)
	}
	close(start)
	wg.Wait()
	close(results)

	succeeded := 0
	limitErrors := 0
	for err := range results {
		if err == nil {
			succeeded++
		} else if errors.Is(err, ErrSubAccountLimitReached) {
			limitErrors++
		} else {
			t.Fatalf("unexpected concurrent CreateSubAccount error: %v", err)
		}
	}
	if succeeded != 3 || limitErrors != 3 {
		t.Fatalf("concurrent sub-account results: succeeded=%d limitErrors=%d, want 3/3", succeeded, limitErrors)
	}

	// Pick one created sub-account
	subs, err := ListSubAccounts(testDB, "main-1")
	if err != nil || len(subs) != 3 {
		t.Fatalf("ListSubAccounts = (%d, %v), want 3", len(subs), err)
	}
	firstSubID := subs[0].UserID

	// Disabling a sub-account still occupies its slot (4th must fail)
	if ok, err := SetSubAccountEnabledByParent(testDB, "main-1", firstSubID, false); err != nil || !ok {
		t.Fatalf("disable sub-account = (%v, %v)", ok, err)
	}
	if err := CreateSubAccount(testDB, "main-1", "sub-extra", "extra@example.com", "hash"); !errors.Is(err, ErrSubAccountLimitReached) {
		t.Fatalf("CreateSubAccount with disabled sub = %v, want ErrSubAccountLimitReached", err)
	}

	// Deleting the disabled sub-account frees a slot
	if ok, err := DeleteSubAccountByParent(testDB, "main-1", firstSubID); err != nil || !ok {
		t.Fatalf("delete sub-account = (%v, %v)", ok, err)
	}
	if err := CreateSubAccount(testDB, "main-1", "sub-replacement", "rep@example.com", "hash"); err != nil {
		t.Fatalf("CreateSubAccount after delete = %v, want nil", err)
	}

	// DB Trigger must reject assigning truck directly to a sub-account
	truck1, err := CreateTruckWithName(testDB, "truck-uuid-1", "台北一號巡邏車")
	if err != nil {
		t.Fatalf("CreateTruckWithName: %v", err)
	}
	if truck1.DisplayID != 1 || truck1.CustomName != "台北一號巡邏車" {
		t.Fatalf("unexpected truck1: %+v", truck1)
	}
	if _, err := testDB.Exec(`INSERT INTO user_trucks (user_id, truck_id, role) VALUES ('sub-replacement', 'truck-uuid-1', 'viewer')`); err == nil {
		t.Fatal("expected DB trigger to reject truck authorization directly on sub-account")
	}

	// Authorize main-1 -> sub-replacement has 0 cameras by default until main-1 grants specific cameras
	if ok, err := SetUserTruckAuthorization(testDB, "main-1", "truck-uuid-1", true); err != nil || !ok {
		t.Fatalf("SetUserTruckAuthorization: (%v, %v)", ok, err)
	}
	if allowed, err := UserCanAccessTruck(testDB, "sub-replacement", "truck-uuid-1"); err != nil || allowed {
		t.Fatalf("sub-account UserCanAccessTruck before grant = (%v, %v), want (false, nil)", allowed, err)
	}
	// Main account grants cam01 and cam02 on truck-uuid-1 to sub-replacement
	if err := ReplaceSubAccountPermissions(testDB, "main-1", "sub-replacement", []SubAccountCameraPermission{
		{TruckID: "truck-uuid-1", CameraID: "cam01"},
		{TruckID: "truck-uuid-1", CameraID: "cam02"},
	}); err != nil {
		t.Fatalf("ReplaceSubAccountPermissions: %v", err)
	}
	if allowed, err := UserCanAccessTruck(testDB, "sub-replacement", "truck-uuid-1"); err != nil || !allowed {
		t.Fatalf("sub-account UserCanAccessTruck after grant = (%v, %v), want (true, nil)", allowed, err)
	}
	camsBeforeBlock, err := GetCamerasForUser(testDB, "sub-replacement")
	if err != nil || len(camsBeforeBlock) != 2 {
		t.Fatalf("sub-account visible cameras after granting 2 = (%d, %v), want 2", len(camsBeforeBlock), err)
	}

	// Camera dual independent control: view-blocked hides cam01 from sub-account without changing desired_stream_enabled
	if ok, err := SetCameraViewBlocked(testDB, "truck-uuid-1", "cam01", true); err != nil || !ok {
		t.Fatalf("SetCameraViewBlocked: (%v, %v)", ok, err)
	}
	camsForSub, err := GetCamerasForUser(testDB, "sub-replacement")
	if err != nil {
		t.Fatalf("GetCamerasForUser(sub): %v", err)
	}
	if len(camsForSub) != 1 || camsForSub[0]["cameraId"] != "cam02" {
		t.Fatalf("sub-account visible cameras after blocking cam01 = %+v, want only cam02", camsForSub)
	}
	managedCams, err := ListManagedCamerasByTruck(testDB, "truck-uuid-1", false)
	if err != nil || len(managedCams) != 8 {
		t.Fatalf("ListManagedCamerasByTruck = (%d, %v), want 8", len(managedCams), err)
	}
	if !managedCams[0].IsViewBlocked || !managedCams[0].DesiredStreamEnabled || managedCams[0].SyncStatus != "offline_pending" {
		t.Fatalf("cam01 state = %+v, want viewBlocked=true desiredStream=true syncStatus=offline_pending", managedCams[0])
	}

	// 3. Hybrid Device Provisioning: issue -> redeem once -> validate -> revoke
	now := time.Now().UTC()
	if err := IssueTruckRegistrationToken(testDB, "reg-1", "truck-uuid-1", "raw-reg-1", now.Add(24*time.Hour), "su-1", false); err != nil {
		t.Fatalf("IssueTruckRegistrationToken: %v", err)
	}
	if err := RedeemTruckRegistrationToken(testDB, "truck-uuid-1", "raw-reg-1", "cred-1", "raw-dev-1", now); err != nil {
		t.Fatalf("RedeemTruckRegistrationToken: %v", err)
	}
	// Replay must fail
	if err := RedeemTruckRegistrationToken(testDB, "truck-uuid-1", "raw-reg-1", "cred-2", "raw-dev-2", now); !errors.Is(err, ErrRegistrationTokenInvalid) {
		t.Fatalf("replay RedeemTruckRegistrationToken = %v, want ErrRegistrationTokenInvalid", err)
	}
	if valid, provisioned, err := ValidateTruckDeviceToken(testDB, "truck-uuid-1", "raw-dev-1"); err != nil || !valid || !provisioned {
		t.Fatalf("ValidateTruckDeviceToken = (%v, %v, %v), want (true, true, nil)", valid, provisioned, err)
	}
	if revoked, err := RevokeTruckDeviceCredential(testDB, "truck-uuid-1"); err != nil || !revoked {
		t.Fatalf("RevokeTruckDeviceCredential = (%v, %v)", revoked, err)
	}
	if valid, provisioned, err := ValidateTruckDeviceToken(testDB, "truck-uuid-1", "raw-dev-1"); err != nil || valid || !provisioned {
		t.Fatalf("ValidateTruckDeviceToken after revoke = (%v, %v, %v), want (false, true, nil)", valid, provisioned, err)
	}

	// 4. Two-phase truck hard delete does not reuse display_id
	if ok, err := BeginTruckDeletion(testDB, "truck-uuid-1"); err != nil || !ok {
		t.Fatalf("BeginTruckDeletion = (%v, %v)", ok, err)
	}
	if allowed, err := UserCanAccessTruck(testDB, "main-1", "truck-uuid-1"); err != nil || allowed {
		t.Fatalf("UserCanAccessTruck during deleting = (%v, %v), want (false, nil)", allowed, err)
	}
	if err := FinalizeTruckDeletion(testDB, "truck-uuid-1"); err != nil {
		t.Fatalf("FinalizeTruckDeletion: %v", err)
	}
	truck2, err := CreateTruckWithName(testDB, "truck-uuid-2", "")
	if err != nil {
		t.Fatalf("CreateTruckWithName(truck-uuid-2): %v", err)
	}
	if truck2.DisplayID != 2 {
		t.Fatalf("truck2.DisplayID after deleting displayId 1 = %d, want 2 (no reuse)", truck2.DisplayID)
	}

	// 5. Deleting main account cascades to all sub-accounts & revokes tokens
	if err := CreateAPIToken(testDB, "sub-replacement", "sub-tok", "test", now.Add(time.Hour)); err != nil {
		t.Fatalf("CreateAPIToken(sub): %v", err)
	}
	if deleted, err := DeleteUserAccount(testDB, "main-1"); err != nil || !deleted {
		t.Fatalf("DeleteUserAccount(main-1) = (%v, %v)", deleted, err)
	}
	if _, found, err := UserByAPIToken(testDB, "sub-tok", now); err != nil || found {
		t.Fatalf("sub-account token after main delete = (%v, %v), want (false, nil)", found, err)
	}
	var remainingSubs int
	if err := testDB.QueryRow(`SELECT COUNT(*) FROM users WHERE parent_user_id = 'main-1'`).Scan(&remainingSubs); err != nil {
		t.Fatalf("count remaining subs: %v", err)
	}
	if remainingSubs != 0 {
		t.Fatalf("remaining orphan sub-accounts = %d, want 0", remainingSubs)
	}
}
