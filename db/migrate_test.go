package db

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func migrationTestDatabase(t *testing.T) *sql.DB {
	t.Helper()

	dsn := os.Getenv("MIGRATION_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("MIGRATION_TEST_DATABASE_URL must point to a disposable PostgreSQL database")
	}

	adminDB, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open test PostgreSQL: %v", err)
	}
	t.Cleanup(func() { _ = adminDB.Close() })
	if err := adminDB.Ping(); err != nil {
		t.Fatalf("connect to test PostgreSQL: %v", err)
	}

	randomBytes := make([]byte, 8)
	if _, err := rand.Read(randomBytes); err != nil {
		t.Fatalf("generate isolated schema name: %v", err)
	}
	schema := "migration_test_" + hex.EncodeToString(randomBytes)
	if _, err := adminDB.Exec(`CREATE SCHEMA ` + schema); err != nil {
		t.Fatalf("create isolated schema: %v", err)
	}
	t.Cleanup(func() {
		if _, err := adminDB.Exec(`DROP SCHEMA ` + schema + ` CASCADE`); err != nil {
			t.Errorf("drop isolated schema %s: %v", schema, err)
		}
	})

	testDB, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open isolated schema connection: %v", err)
	}
	testDB.SetMaxOpenConns(1)
	conn, err := testDB.Conn(t.Context())
	if err != nil {
		t.Fatalf("open isolated schema session: %v", err)
	}
	if _, err := conn.ExecContext(t.Context(), `SET search_path TO `+schema+`, public`); err != nil {
		_ = conn.Close()
		testDB.Close()
		t.Fatalf("select isolated schema: %v", err)
	}
	if err := conn.Close(); err != nil {
		t.Fatalf("release isolated schema session: %v", err)
	}
	t.Cleanup(func() { _ = testDB.Close() })
	return testDB
}

func migrationTestDatabasePool(t *testing.T, maxConns int) *sql.DB {
	t.Helper()

	dsn := os.Getenv("MIGRATION_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("MIGRATION_TEST_DATABASE_URL must point to a disposable PostgreSQL database")
	}

	adminDB, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open test PostgreSQL: %v", err)
	}
	t.Cleanup(func() { _ = adminDB.Close() })
	if err := adminDB.Ping(); err != nil {
		t.Fatalf("connect to test PostgreSQL: %v", err)
	}

	randomBytes := make([]byte, 8)
	if _, err := rand.Read(randomBytes); err != nil {
		t.Fatalf("generate isolated schema name: %v", err)
	}
	schema := "migration_test_" + hex.EncodeToString(randomBytes)
	if _, err := adminDB.Exec(`CREATE SCHEMA ` + schema); err != nil {
		t.Fatalf("create isolated schema: %v", err)
	}
	t.Cleanup(func() {
		if _, err := adminDB.Exec(`DROP SCHEMA ` + schema + ` CASCADE`); err != nil {
			t.Errorf("drop isolated schema %s: %v", schema, err)
		}
	})

	poolDSN := dsnWithSearchPath(dsn, schema+",public")
	testDB, err := sql.Open("postgres", poolDSN)
	if err != nil {
		t.Fatalf("open isolated schema pool: %v", err)
	}
	testDB.SetMaxOpenConns(maxConns)
	testDB.SetMaxIdleConns(maxConns)
	if err := testDB.Ping(); err != nil {
		_ = testDB.Close()
		t.Fatalf("ping isolated schema pool: %v", err)
	}
	t.Cleanup(func() { _ = testDB.Close() })
	return testDB
}

func dsnWithSearchPath(dsn, searchPath string) string {
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		parsed, err := url.Parse(dsn)
		if err == nil {
			query := parsed.Query()
			query.Set("search_path", searchPath)
			parsed.RawQuery = query.Encode()
			return parsed.String()
		}
	}
	return dsn + " search_path=" + searchPath
}

func TestMigrateInitializesEmptyDatabaseAndRunsSeedAfterward(t *testing.T) {
	testDB := migrationTestDatabase(t)

	if err := Migrate(t.Context(), testDB); err != nil {
		t.Fatalf("apply migrations to empty database: %v", err)
	}
	assertMigrationCount(t, testDB, 11)

	var userCount int
	if err := testDB.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&userCount); err != nil {
		t.Fatalf("count users before Seed: %v", err)
	}
	if userCount != 0 {
		t.Fatalf("users before Seed = %d, want 0", userCount)
	}

	seed, err := os.ReadFile("dev-seed.sql")
	if err != nil {
		t.Fatalf("read development Seed: %v", err)
	}
	if _, err := testDB.Exec(string(seed)); err != nil {
		t.Fatalf("run Seed after migrations: %v", err)
	}

	var userRole string
	var userVersion int64
	if err := testDB.QueryRow(`SELECT account_role, auth_version FROM users WHERE user_id = 'dev-user'`).Scan(&userRole, &userVersion); err != nil {
		t.Fatalf("query seeded user: %v", err)
	}
	if userRole != "general_user" || userVersion != 1 {
		t.Fatalf("seeded user defaults = (%q, %d), want (general_user, 1)", userRole, userVersion)
	}

	var enabled bool
	var truckVersion int64
	var displayID int
	if err := testDB.QueryRow(`SELECT is_enabled, auth_version, display_id FROM trucks WHERE truck_id = 'truck001'`).Scan(&enabled, &truckVersion, &displayID); err != nil {
		t.Fatalf("query seeded truck: %v", err)
	}
	if !enabled || truckVersion != 1 || displayID != 1 {
		t.Fatalf("seeded truck defaults = (%t, %d, %d), want (true, 1, 1)", enabled, truckVersion, displayID)
	}

	var nextDisplayID int
	if err := testDB.QueryRow(`
		INSERT INTO trucks (truck_id, plate_no, status, is_enabled, auth_version)
		VALUES ('truck002', '', 'offline', TRUE, 1)
		RETURNING display_id
	`).Scan(&nextDisplayID); err != nil {
		t.Fatalf("insert second truck after seed: %v", err)
	}
	if nextDisplayID != 2 {
		t.Fatalf("next truck display_id after seed = %d, want 2", nextDisplayID)
	}

	var cameraCount int
	if err := testDB.QueryRow(`SELECT COUNT(*) FROM cameras WHERE truck_id = 'truck001'`).Scan(&cameraCount); err != nil {
		t.Fatalf("count seeded cameras: %v", err)
	}
	if cameraCount != 8 {
		t.Fatalf("seeded camera count = %d, want 8", cameraCount)
	}
}

func TestMigrateUpgradesLegacyDatabaseAndPreservesData(t *testing.T) {
	testDB := migrationTestDatabase(t)

	legacyMigrations := []string{
		"000_base.sql",
		"001_streaming.sql",
		"002_composite_camera_key.sql",
		"003_user_authorization.sql",
		"004_password_login.sql",
		"005_gps_locations.sql",
	}
	for _, name := range legacyMigrations {
		contents, err := os.ReadFile(filepath.Join("migrations", name))
		if err != nil {
			t.Fatalf("read legacy migration %s: %v", name, err)
		}
		if _, err := testDB.Exec(string(contents)); err != nil {
			t.Fatalf("apply legacy migration %s: %v", name, err)
		}
	}

	startedAt := time.Now().UTC().Truncate(time.Second)
	endedAt := startedAt.Add(time.Minute)
	legacyStatements := []struct {
		query string
		args  []any
	}{
		{query: `INSERT INTO trucks (truck_id, plate_no, status) VALUES ('legacy-truck', 'OLD-PLATE', 'online')`},
		{query: `INSERT INTO cameras (truck_id, camera_id, name, status) VALUES ('legacy-truck', 'cam01', 'Front', 'online')`},
		{query: `INSERT INTO users (user_id, email, display_name, status, password_hash) VALUES ('legacy-user', 'legacy@example.test', 'Legacy User', 'active', crypt('Test1234', gen_salt('bf', 12)))`},
		{query: `INSERT INTO user_api_tokens (token_hash, user_id, label) VALUES ('legacy-token-hash', 'legacy-user', 'legacy')`},
		{query: `INSERT INTO user_trucks (user_id, truck_id, role) VALUES ('legacy-user', 'legacy-truck', 'viewer')`},
		{query: `INSERT INTO recordings (truck_id, camera_id, started_at, ended_at, file_path, file_size) VALUES ('legacy-truck', 'cam01', $1, $2, '/recordings/legacy.mp4', 1234)`, args: []any{startedAt, endedAt}},
		{query: `INSERT INTO truck_locations (truck_id, latitude, longitude, speed_kmh, fix_quality, recorded_at) VALUES ('legacy-truck', 25.033, 121.5654, 0, 1, $1)`, args: []any{startedAt}},
		{query: `INSERT INTO truck_location_state (truck_id, latitude, longitude, speed_kmh, fix_quality, recorded_at, received_at) VALUES ('legacy-truck', 25.033, 121.5654, 0, 1, $1, $1)`, args: []any{startedAt}},
	}
	for _, statement := range legacyStatements {
		if _, err := testDB.Exec(statement.query, statement.args...); err != nil {
			t.Fatalf("insert legacy data with %q: %v", statement.query, err)
		}
	}

	if err := Migrate(t.Context(), testDB); err != nil {
		t.Fatalf("upgrade legacy database: %v", err)
	}
	assertMigrationCount(t, testDB, 11)

	var role string
	var userVersion int64
	if err := testDB.QueryRow(`SELECT account_role, auth_version FROM users WHERE user_id = 'legacy-user'`).Scan(&role, &userVersion); err != nil {
		t.Fatalf("query upgraded legacy user: %v", err)
	}
	if role != "general_user" || userVersion != 1 {
		t.Fatalf("legacy user defaults = (%q, %d), want (general_user, 1)", role, userVersion)
	}

	var enabled bool
	var truckVersion int64
	var plate string
	var displayID int
	if err := testDB.QueryRow(`SELECT is_enabled, auth_version, plate_no, display_id FROM trucks WHERE truck_id = 'legacy-truck'`).Scan(&enabled, &truckVersion, &plate, &displayID); err != nil {
		t.Fatalf("query upgraded legacy truck: %v", err)
	}
	if !enabled || truckVersion != 1 || plate != "OLD-PLATE" || displayID != 1 {
		t.Fatalf("legacy truck values = (%t, %d, %q, %d), want (true, 1, OLD-PLATE, 1)", enabled, truckVersion, plate, displayID)
	}

	for _, query := range []struct {
		name string
		sql  string
	}{
		{name: "camera", sql: `SELECT COUNT(*) FROM cameras WHERE truck_id = 'legacy-truck' AND camera_id = 'cam01'`},
		{name: "authorization", sql: `SELECT COUNT(*) FROM user_trucks WHERE user_id = 'legacy-user' AND truck_id = 'legacy-truck'`},
		{name: "API token", sql: `SELECT COUNT(*) FROM user_api_tokens WHERE user_id = 'legacy-user'`},
		{name: "recording", sql: `SELECT COUNT(*) FROM recordings WHERE truck_id = 'legacy-truck'`},
		{name: "GPS history", sql: `SELECT COUNT(*) FROM truck_locations WHERE truck_id = 'legacy-truck'`},
		{name: "GPS state", sql: `SELECT COUNT(*) FROM truck_location_state WHERE truck_id = 'legacy-truck'`},
	} {
		var count int
		if err := testDB.QueryRow(query.sql).Scan(&count); err != nil {
			t.Fatalf("query legacy %s: %v", query.name, err)
		}
		if count != 1 {
			t.Fatalf("legacy %s count = %d, want 1", query.name, count)
		}
	}
}

func assertMigrationCount(t *testing.T, testDB *sql.DB, want int) {
	t.Helper()

	var count int
	if err := testDB.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&count); err != nil {
		t.Fatalf("count migration history: %v", err)
	}
	if count != want {
		t.Fatalf("migration history contains %d versions, want %d", count, want)
	}
}

func TestMigrateRejectsMissingAppliedVersion(t *testing.T) {
	testDB := migrationTestDatabase(t)
	if _, err := testDB.Exec(`CREATE TABLE schema_migrations (version TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW())`); err != nil {
		t.Fatalf("create migration history: %v", err)
	}
	if _, err := testDB.Exec(`INSERT INTO schema_migrations (version) VALUES ('002')`); err != nil {
		t.Fatalf("insert deliberately incomplete migration history: %v", err)
	}

	err := Migrate(t.Context(), testDB)
	if err == nil || !strings.Contains(err.Error(), "000") {
		t.Fatalf("Migrate error = %v, want missing version 000 to be reported", err)
	}
}

func TestMigrateDoesNotReapplyRecordedVersions(t *testing.T) {
	testDB := migrationTestDatabase(t)
	if err := Migrate(t.Context(), testDB); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}
	var appliedBefore int
	if err := testDB.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&appliedBefore); err != nil {
		t.Fatalf("count applied migrations: %v", err)
	}
	if err := Migrate(t.Context(), testDB); err != nil {
		t.Fatalf("rerun migration command: %v", err)
	}
	var appliedAfter int
	if err := testDB.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&appliedAfter); err != nil {
		t.Fatalf("count migrations after rerun: %v", err)
	}
	if appliedBefore != appliedAfter {
		t.Fatalf("applied migration count changed from %d to %d after rerun", appliedBefore, appliedAfter)
	}
}

func TestMigrateBackfillsMultipleExistingTrucksInLexicographicalOrder(t *testing.T) {
	testDB := migrationTestDatabase(t)

	preDisplayMigrations := []string{
		"000_base.sql",
		"001_streaming.sql",
		"002_composite_camera_key.sql",
		"003_user_authorization.sql",
		"004_password_login.sql",
		"005_gps_locations.sql",
		"006_self_service_access.sql",
		"007_account_otp.sql",
	}
	for _, name := range preDisplayMigrations {
		contents, err := os.ReadFile(filepath.Join("migrations", name))
		if err != nil {
			t.Fatalf("read migration %s: %v", name, err)
		}
		if _, err := testDB.Exec(string(contents)); err != nil {
			t.Fatalf("apply migration %s: %v", name, err)
		}
	}

	for _, truck := range []struct {
		id      string
		plate   string
		enabled bool
	}{
		{id: "truck-z", plate: "ZZZ-999", enabled: false},
		{id: "truck-a", plate: "AAA-111", enabled: true},
		{id: "truck-m", plate: "MMM-555", enabled: true},
	} {
		if _, err := testDB.Exec(`
			INSERT INTO trucks (truck_id, plate_no, status, is_enabled, auth_version)
			VALUES ($1, $2, 'offline', $3, 1)
		`, truck.id, truck.plate, truck.enabled); err != nil {
			t.Fatalf("insert existing truck %s: %v", truck.id, err)
		}
		if _, err := testDB.Exec(`
			INSERT INTO cameras (truck_id, camera_id, name, status)
			VALUES ($1, 'cam01', 'Camera 1', 'offline')
		`, truck.id); err != nil {
			t.Fatalf("insert camera for %s: %v", truck.id, err)
		}
	}

	if err := Migrate(t.Context(), testDB); err != nil {
		t.Fatalf("apply migration 008: %v", err)
	}
	assertMigrationCount(t, testDB, 11)

	expected := map[string]int{
		"truck-a": 1,
		"truck-m": 2,
		"truck-z": 3,
	}
	for truckID, wantDisplayID := range expected {
		var gotDisplayID int
		if err := testDB.QueryRow(`SELECT display_id FROM trucks WHERE truck_id = $1`, truckID).Scan(&gotDisplayID); err != nil {
			t.Fatalf("query backfilled display_id for %s: %v", truckID, err)
		}
		if gotDisplayID != wantDisplayID {
			t.Fatalf("truck %s display_id = %d, want %d", truckID, gotDisplayID, wantDisplayID)
		}
	}

	if _, err := testDB.Exec(`INSERT INTO trucks (truck_id, plate_no, display_id) VALUES ('bad-null', '', NULL)`); err == nil {
		t.Fatal("expected NOT NULL constraint to reject NULL display_id")
	}
	if _, err := testDB.Exec(`INSERT INTO trucks (truck_id, plate_no, display_id) VALUES ('bad-dup', '', 1)`); err == nil {
		t.Fatal("expected UNIQUE constraint to reject duplicate display_id")
	}

	var nextDisplayID int
	if err := testDB.QueryRow(`
		INSERT INTO trucks (truck_id, plate_no, status, is_enabled, auth_version)
		VALUES ('truck-new-4', '', 'offline', TRUE, 1)
		RETURNING display_id
	`).Scan(&nextDisplayID); err != nil {
		t.Fatalf("insert truck after backfill: %v", err)
	}
	if nextDisplayID != 4 {
		t.Fatalf("next display_id after 3 backfilled trucks = %d, want 4", nextDisplayID)
	}

	tx, err := testDB.Begin()
	if err != nil {
		t.Fatalf("begin rollback test tx: %v", err)
	}
	var rolledBackID int
	if err := tx.QueryRow(`
		INSERT INTO trucks (truck_id, plate_no, status, is_enabled, auth_version)
		VALUES ('truck-rolled-back', '', 'offline', TRUE, 1)
		RETURNING display_id
	`).Scan(&rolledBackID); err != nil {
		_ = tx.Rollback()
		t.Fatalf("insert in rolled back tx: %v", err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("rollback tx: %v", err)
	}
	if rolledBackID != 5 {
		t.Fatalf("rolled back tx got display_id = %d, want 5", rolledBackID)
	}

	var afterRollbackID int
	if err := testDB.QueryRow(`
		INSERT INTO trucks (truck_id, plate_no, status, is_enabled, auth_version)
		VALUES ('truck-after-rollback', '', 'offline', TRUE, 1)
		RETURNING display_id
	`).Scan(&afterRollbackID); err != nil {
		t.Fatalf("insert after rollback: %v", err)
	}
	if afterRollbackID != 6 {
		t.Fatalf("display_id after rollback = %d, want 6 (sequence must not reuse rolled-back value)", afterRollbackID)
	}
}

func TestCreateTruckConcurrentDisplayIDsAreUnique(t *testing.T) {
	testDB := migrationTestDatabasePool(t, 12)
	if err := Migrate(t.Context(), testDB); err != nil {
		t.Fatalf("migrate isolated pool: %v", err)
	}

	const workers = 12
	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	ids := make(chan int, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			truckID := fmt.Sprintf("concurrent-truck-%02d", idx)
			truck, err := CreateTruck(testDB, truckID)
			if err != nil {
				errs <- fmt.Errorf("CreateTruck(%s): %w", truckID, err)
				return
			}
			ids <- truck.DisplayID
		}(i)
	}
	close(start)
	wg.Wait()
	close(errs)
	close(ids)

	for err := range errs {
		t.Fatal(err)
	}
	seen := make(map[int]bool, workers)
	for id := range ids {
		if id < 1 || id > workers {
			t.Fatalf("unexpected concurrent displayId %d, want in 1..%d", id, workers)
		}
		if seen[id] {
			t.Fatalf("duplicate concurrent displayId %d", id)
		}
		seen[id] = true
	}
	if len(seen) != workers {
		t.Fatalf("unique displayId count = %d, want %d", len(seen), workers)
	}
}
