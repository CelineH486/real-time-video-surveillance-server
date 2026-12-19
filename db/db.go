package db

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"time"

	_ "github.com/lib/pq"

	"real-time-video-surveillance-system/models"
)

type AuthenticatedUser struct {
	UserID             string  `json:"UserID"`
	Email              string  `json:"Email"`
	DisplayName        string  `json:"DisplayName"`
	AccountRole        string  `json:"accountRole"`
	MustChangePassword bool    `json:"mustChangePassword"`
	ParentUserID       *string `json:"parentUserId,omitempty"`
	IsSubAccount       bool    `json:"isSubAccount"`
	SubAccountEnabled  bool    `json:"subAccountEnabled"`
}

type PasswordUser struct {
	AuthenticatedUser
	PasswordHash string
}

func Connect() (*sql.DB, error) {

	connStr := os.Getenv("DATABASE_URL")
	if connStr == "" {
		connStr = "host=localhost port=5432 user=postgres password=123456 dbname=mydb sslmode=disable"
	}

	db, err := sql.Open("postgres", connStr)
	if err != nil {
		return nil, err
	}

	err = db.Ping()
	if err != nil {
		return nil, err
	}

	fmt.Println("PostgreSQL Connected")

	return db, nil
}

func GetCameras(dbConn *sql.DB) ([]map[string]string, error) {

	rows, err := dbConn.Query(`
		SELECT
			camera_id,
			truck_id,
			name,
			status
		FROM cameras
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var cameras []map[string]string

	for rows.Next() {

		var cameraID string
		var truckID string
		var name string
		var status string

		err := rows.Scan(
			&cameraID,
			&truckID,
			&name,
			&status,
		)
		if err != nil {
			return nil, err
		}

		cameras = append(cameras, map[string]string{
			"cameraId": cameraID,
			"truckId":  truckID,
			"name":     name,
			"status":   status,
		})
	}

	return cameras, nil
}

func GetCamerasForUser(dbConn *sql.DB, userID string) ([]map[string]string, error) {
	rows, err := dbConn.Query(`
		SELECT
			c.camera_id,
			c.truck_id,
			c.name,
			c.status
		FROM cameras c
		INNER JOIN trucks t ON t.truck_id = c.truck_id
		INNER JOIN users u ON u.user_id = $1 AND u.status = 'active'
		LEFT JOIN users p ON p.user_id = u.parent_user_id
		WHERE t.is_enabled = TRUE
		  AND t.lifecycle_state = 'active'
		  AND (u.parent_user_id IS NULL OR p.status = 'active')
		  AND (u.account_role = 'super_user' OR (
		      EXISTS (SELECT 1 FROM visible_user_cameras v WHERE (v.user_id,v.truck_id,v.camera_id) = (u.user_id,c.truck_id,c.camera_id))
		      AND EXISTS (
		          SELECT 1 FROM user_trucks ut
		          WHERE ut.user_id = COALESCE(u.parent_user_id, u.user_id) AND ut.truck_id = t.truck_id
		      )
		      AND (
		          u.parent_user_id IS NULL
		          OR EXISTS (
		              SELECT 1 FROM sub_account_camera_permissions sp
		              WHERE sp.sub_user_id = u.user_id AND sp.truck_id = c.truck_id AND sp.camera_id = c.camera_id
		          )
		      )
		  ))
		ORDER BY c.truck_id, c.camera_id
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var cameras []map[string]string
	for rows.Next() {
		var cameraID string
		var truckID string
		var name string
		var status string
		if err := rows.Scan(&cameraID, &truckID, &name, &status); err != nil {
			return nil, err
		}
		cameras = append(cameras, map[string]string{
			"cameraId": cameraID,
			"truckId":  truckID,
			"name":     name,
			"status":   status,
		})
	}
	return cameras, rows.Err()
}

func GetTrucks(dbConn *sql.DB) ([]models.Truck, error) {

	rows, err := dbConn.Query(`
		SELECT
			truck_id,
			display_id,
			plate_no,
			status
		FROM trucks
		ORDER BY display_id, truck_id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	trucks := make([]models.Truck, 0)

	for rows.Next() {

		var truck models.Truck

		err := rows.Scan(
			&truck.TruckID,
			&truck.DisplayID,
			&truck.PlateNo,
			&truck.Status,
		)
		if err != nil {
			return nil, err
		}

		trucks = append(trucks, truck)
	}

	return trucks, rows.Err()
}

func GetTrucksForUser(dbConn *sql.DB, userID string) ([]models.Truck, error) {
	rows, err := dbConn.Query(`
		SELECT
			t.truck_id,
			t.display_id,
			t.custom_name,
			t.plate_no,
			t.status
		FROM trucks t
		INNER JOIN users u ON u.user_id = $1 AND u.status = 'active'
		LEFT JOIN users p ON p.user_id = u.parent_user_id
		WHERE t.is_enabled = TRUE
		  AND t.lifecycle_state = 'active'
		  AND (u.parent_user_id IS NULL OR p.status = 'active')
		  AND (u.account_role = 'super_user' OR (
		      EXISTS (
		          SELECT 1 FROM user_trucks ut
		          WHERE ut.user_id = COALESCE(u.parent_user_id, u.user_id) AND ut.truck_id = t.truck_id
		      )
		      AND (
		          u.parent_user_id IS NULL
		          OR EXISTS (
		              SELECT 1 FROM sub_account_camera_permissions sp
		              WHERE sp.sub_user_id = u.user_id AND sp.truck_id = t.truck_id
		          )
		      )
		  ))
		ORDER BY t.display_id, t.truck_id
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	trucks := make([]models.Truck, 0)
	for rows.Next() {
		var truck models.Truck
		if err := rows.Scan(&truck.TruckID, &truck.DisplayID, &truck.CustomName, &truck.PlateNo, &truck.Status); err != nil {
			return nil, err
		}
		trucks = append(trucks, truck)
	}
	return trucks, rows.Err()
}

func CurrentTruckLocation(dbConn *sql.DB, truckID string, now time.Time) (models.TruckLocation, bool, error) {
	var location models.TruckLocation
	err := dbConn.QueryRow(`
		SELECT truck_id, latitude, longitude, altitude_m, speed_kmh,
		       heading_degrees, accuracy_m, satellites, fix_quality,
		       recorded_at, received_at, stopped_since,
		       stop_anchor_latitude, stop_anchor_longitude
		FROM truck_location_state
		WHERE truck_id = $1
	`, truckID).Scan(
		&location.TruckID, &location.Latitude, &location.Longitude, &location.AltitudeM,
		&location.SpeedKmh, &location.HeadingDegrees, &location.AccuracyM,
		&location.Satellites, &location.FixQuality, &location.RecordedAt,
		&location.ReceivedAt, &location.StoppedSince, &location.StopAnchorLatitude,
		&location.StopAnchorLongitude,
	)
	if err == sql.ErrNoRows {
		return models.TruckLocation{}, false, nil
	}
	if err != nil {
		return models.TruckLocation{}, false, err
	}
	if location.StoppedSince != nil {
		seconds := int64(now.Sub(*location.StoppedSince).Seconds())
		if seconds < 0 {
			seconds = 0
		}
		location.StoppedSeconds = &seconds
	}
	return location, true, nil
}

func TruckLocationHistory(dbConn *sql.DB, truckID string, start, end time.Time) ([]models.TruckLocation, error) {
	rows, err := dbConn.Query(`
		SELECT truck_id, latitude, longitude, altitude_m, speed_kmh,
		       heading_degrees, accuracy_m, satellites, fix_quality,
		       recorded_at, received_at
		FROM truck_locations
		WHERE truck_id = $1 AND recorded_at >= $2 AND recorded_at < $3
		ORDER BY recorded_at ASC, location_id ASC
	`, truckID, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	locations := make([]models.TruckLocation, 0)
	for rows.Next() {
		var location models.TruckLocation
		if err := rows.Scan(
			&location.TruckID, &location.Latitude, &location.Longitude,
			&location.AltitudeM, &location.SpeedKmh, &location.HeadingDegrees,
			&location.AccuracyM, &location.Satellites, &location.FixQuality,
			&location.RecordedAt, &location.ReceivedAt,
		); err != nil {
			return nil, err
		}
		locations = append(locations, location)
	}
	return locations, rows.Err()
}

func SaveTruckLocation(dbConn *sql.DB, truckID string, input models.LocationInput, recordedAt time.Time, receivedAt time.Time, retentionCutoff time.Time, anchorLat, anchorLon *float64, stoppedSince *time.Time) (models.TruckLocation, error) {
	tx, err := dbConn.Begin()
	if err != nil {
		return models.TruckLocation{}, err
	}
	defer tx.Rollback()

	_, err = tx.Exec(`
		INSERT INTO truck_locations (
			truck_id, latitude, longitude, altitude_m, speed_kmh, heading_degrees,
			accuracy_m, satellites, fix_quality, recorded_at, received_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
	`, truckID, input.Latitude, input.Longitude, input.AltitudeM, input.SpeedKmh,
		input.HeadingDegrees, input.AccuracyM, input.Satellites, input.FixQuality,
		recordedAt, receivedAt)
	if err != nil {
		return models.TruckLocation{}, err
	}

	_, err = tx.Exec(`
		INSERT INTO truck_location_state (
			truck_id, latitude, longitude, altitude_m, speed_kmh, heading_degrees,
			accuracy_m, satellites, fix_quality, recorded_at, received_at,
			stop_anchor_latitude, stop_anchor_longitude, stopped_since
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		ON CONFLICT (truck_id) DO UPDATE SET
			latitude = EXCLUDED.latitude, longitude = EXCLUDED.longitude,
			altitude_m = EXCLUDED.altitude_m, speed_kmh = EXCLUDED.speed_kmh,
			heading_degrees = EXCLUDED.heading_degrees, accuracy_m = EXCLUDED.accuracy_m,
			satellites = EXCLUDED.satellites, fix_quality = EXCLUDED.fix_quality,
			recorded_at = EXCLUDED.recorded_at, received_at = EXCLUDED.received_at,
			stop_anchor_latitude = EXCLUDED.stop_anchor_latitude,
			stop_anchor_longitude = EXCLUDED.stop_anchor_longitude,
			stopped_since = EXCLUDED.stopped_since
		WHERE truck_location_state.recorded_at <= EXCLUDED.recorded_at
	`, truckID, input.Latitude, input.Longitude, input.AltitudeM, input.SpeedKmh,
		input.HeadingDegrees, input.AccuracyM, input.Satellites, input.FixQuality,
		recordedAt, receivedAt, anchorLat, anchorLon, stoppedSince)
	if err != nil {
		return models.TruckLocation{}, err
	}
	if !retentionCutoff.IsZero() {
		if _, err = tx.Exec(`DELETE FROM truck_locations WHERE recorded_at < $1`, retentionCutoff); err != nil {
			return models.TruckLocation{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return models.TruckLocation{}, err
	}
	location, _, err := CurrentTruckLocation(dbConn, truckID, receivedAt)
	return location, err
}

func GetCamerasByTruckID(dbConn *sql.DB, truckID string) ([]map[string]string, error) {
	rows, err := dbConn.Query(`
		SELECT
			camera_id,
			truck_id,
			name,
			status
		FROM cameras
		WHERE truck_id = $1
		ORDER BY camera_id
	`, truckID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var cameras []map[string]string

	for rows.Next() {
		var cameraID string
		var truckID string
		var name string
		var status string

		err := rows.Scan(&cameraID, &truckID, &name, &status)
		if err != nil {
			return nil, err
		}

		cameras = append(cameras, map[string]string{
			"cameraId": cameraID,
			"truckId":  truckID,
			"name":     name,
			"status":   status,
		})
	}

	return cameras, nil
}

func UpdateTruckStatus(dbConn *sql.DB, truckID string, status string) error {
	_, err := dbConn.Exec(`
		UPDATE trucks
		SET status = $1
		WHERE truck_id = $2
	`, status, truckID)

	return err
}

func UpdateCameraStatus(dbConn *sql.DB, cameraID string, truckID string, status string) error {
	_, err := dbConn.Exec(`
		UPDATE cameras
		SET status = $1, last_seen_at = NOW()
		WHERE camera_id = $2 AND truck_id = $3
	`, status, cameraID, truckID)

	return err
}

func MarkStaleCamerasOffline(dbConn *sql.DB, timeout string) (int64, error) {
	result, err := dbConn.Exec(`
		UPDATE cameras
		SET status = 'offline'
		WHERE status <> 'offline'
		  AND last_seen_at IS NOT NULL
		  AND last_seen_at < NOW() - $1::interval
	`, timeout)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func RefreshTruckStatusesFromCameras(dbConn *sql.DB) error {
	_, err := dbConn.Exec(`
		UPDATE trucks t
		SET status = CASE WHEN EXISTS (
			SELECT 1 FROM cameras c
			WHERE c.truck_id = t.truck_id AND c.status = 'online'
		) THEN 'online' ELSE 'offline' END
	`)
	return err
}

func CameraExists(dbConn *sql.DB, truckID string, cameraID string) (bool, error) {
	var exists bool
	err := dbConn.QueryRow(`
		SELECT EXISTS (
			SELECT 1 FROM cameras WHERE truck_id = $1 AND camera_id = $2
		)
	`, truckID, cameraID).Scan(&exists)
	return exists, err
}

func UserByAPIToken(dbConn *sql.DB, token string, now time.Time) (AuthenticatedUser, bool, error) {
	tokenHash := APITokenHash(token)
	var user AuthenticatedUser
	err := dbConn.QueryRow(`
		SELECT u.user_id, u.email, u.display_name, u.account_role, u.must_change_password
		FROM user_api_tokens t
		INNER JOIN users u ON u.user_id = t.user_id
		WHERE t.token_hash = $1
		  AND u.status = 'active'
		  AND (t.expires_at IS NULL OR t.expires_at > $2)
	`, tokenHash, now).Scan(&user.UserID, &user.Email, &user.DisplayName, &user.AccountRole, &user.MustChangePassword)
	if err == sql.ErrNoRows {
		return AuthenticatedUser{}, false, nil
	}
	if err != nil {
		return AuthenticatedUser{}, false, err
	}
	return user, true, nil
}

func UserByEmail(dbConn *sql.DB, email string) (PasswordUser, bool, error) {
	var user PasswordUser
	var parentID sql.NullString
	err := dbConn.QueryRow(`
		SELECT user_id, email, display_name, password_hash, account_role, must_change_password, parent_user_id, sub_account_enabled
		FROM users
		WHERE LOWER(email) = LOWER($1) AND status = 'active' AND password_hash IS NOT NULL
	`, email).Scan(&user.UserID, &user.Email, &user.DisplayName, &user.PasswordHash, &user.AccountRole, &user.MustChangePassword, &parentID, &user.SubAccountEnabled)
	if err == sql.ErrNoRows {
		return PasswordUser{}, false, nil
	}
	if err != nil {
		return PasswordUser{}, false, err
	}
	if parentID.Valid && parentID.String != "" {
		v := parentID.String
		user.ParentUserID = &v
		user.IsSubAccount = true
	}
	return user, true, nil
}

func CreateAPIToken(dbConn *sql.DB, userID, token, label string, expiresAt time.Time) error {
	_, err := dbConn.Exec(`
		INSERT INTO user_api_tokens (token_hash, user_id, label, expires_at)
		VALUES ($1, $2, $3, $4)
	`, APITokenHash(token), userID, label, expiresAt)
	return err
}

func DeleteAPIToken(dbConn *sql.DB, token string) error {
	_, err := dbConn.Exec(`DELETE FROM user_api_tokens WHERE token_hash = $1`, APITokenHash(token))
	return err
}

func UserCanAccessTruck(dbConn *sql.DB, userID string, truckID string) (bool, error) {
	var allowed bool
	err := dbConn.QueryRow(`
		SELECT EXISTS (
			SELECT 1
			FROM users u
			INNER JOIN trucks t ON t.truck_id = $2 AND t.is_enabled = TRUE
			LEFT JOIN users p ON p.user_id = u.parent_user_id
			WHERE u.user_id = $1 AND u.status = 'active'
			  AND t.lifecycle_state = 'active'
			  AND (u.parent_user_id IS NULL OR p.status = 'active')
			  AND (u.account_role = 'super_user' OR (
			      u.account_role = 'general_user' AND EXISTS (
			          SELECT 1 FROM user_trucks ut
			          WHERE ut.user_id = COALESCE(u.parent_user_id, u.user_id) AND ut.truck_id = t.truck_id
			      )
			      AND (
			          u.parent_user_id IS NULL
			          OR EXISTS (
			              SELECT 1 FROM sub_account_camera_permissions sp
			              WHERE sp.sub_user_id = u.user_id AND sp.truck_id = t.truck_id
			          )
			      )
			  ))
		)
	`, userID, truckID).Scan(&allowed)
	return allowed, err
}

func APITokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func GetRecordings(dbConn *sql.DB, truckID string, cameraID string) ([]models.Recording, error) {
	rows, err := dbConn.Query(`
		SELECT recording_id, truck_id, camera_id, started_at, ended_at,
		       file_path, file_size, status
		FROM recordings
		WHERE truck_id = $1 AND ($2 = '' OR camera_id = $2)
		ORDER BY started_at DESC
	`, truckID, cameraID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	recordings := make([]models.Recording, 0)
	for rows.Next() {
		var recording models.Recording
		if err := rows.Scan(
			&recording.RecordingID, &recording.TruckID, &recording.CameraID,
			&recording.StartedAt, &recording.EndedAt, &recording.FilePath,
			&recording.FileSize, &recording.Status,
		); err != nil {
			return nil, err
		}
		recordings = append(recordings, recording)
	}
	return recordings, rows.Err()
}
