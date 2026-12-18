package db

import (
	"database/sql"
	"fmt"
	"time"
)

type ManagedUser struct {
	UserID      string    `json:"userId"`
	Email       string    `json:"email"`
	DisplayName string    `json:"displayName"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"createdAt"`
}

type ManagedTruck struct {
	TruckID          string `json:"truckId"`
	DisplayID        int    `json:"displayId"`
	CustomName       string `json:"customName"`
	PlateNo          string `json:"plateNo"`
	Status           string `json:"status"`
	IsEnabled        bool   `json:"isEnabled"`
	LifecycleState   string `json:"lifecycleState"`
	DeleteError      string `json:"deleteError,omitempty"`
	DeviceRegistered bool   `json:"deviceRegistered"`
	DeviceOnline     bool   `json:"deviceOnline"`
}

type UserTruckAuthorization struct {
	UserID    string `json:"userId"`
	Email     string `json:"email"`
	TruckID   string `json:"truckId"`
	DisplayID int    `json:"displayId"`
}

func ListGeneralUsers(dbConn *sql.DB) ([]ManagedUser, error) {
	rows, err := dbConn.Query(`
		SELECT user_id, email, display_name, status, created_at
		FROM users
		WHERE account_role = 'general_user'
		ORDER BY created_at, user_id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	users := make([]ManagedUser, 0)
	for rows.Next() {
		var user ManagedUser
		if err := rows.Scan(&user.UserID, &user.Email, &user.DisplayName, &user.Status, &user.CreatedAt); err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, rows.Err()
}

func CreateGeneralUser(dbConn *sql.DB, userID, email, passwordHash string) error {
	_, err := dbConn.Exec(`
		INSERT INTO users (user_id, email, display_name, password_hash, account_role, must_change_password)
		VALUES ($1, $2, '', $3, 'general_user', TRUE)
	`, userID, email, passwordHash)
	return err
}

func UpdateGeneralUserEmail(dbConn *sql.DB, userID, email string) (bool, error) {
	result, err := dbConn.Exec(`
		UPDATE users SET email = $1
		WHERE user_id = $2 AND account_role = 'general_user'
	`, email, userID)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count > 0, err
}

func UpdateDisplayName(dbConn *sql.DB, userID, displayName string) (bool, error) {
	result, err := dbConn.Exec(`
		UPDATE users SET display_name = $1
		WHERE user_id = $2 AND status = 'active'
	`, displayName, userID)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count > 0, err
}

func SetGeneralUserEnabled(dbConn *sql.DB, userID string, enabled bool) (bool, error) {
	tx, err := dbConn.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	status := "disabled"
	if enabled {
		status = "active"
	}
	result, err := tx.Exec(`
		UPDATE users
		SET auth_version = auth_version + CASE WHEN $1 = 'disabled' AND status <> 'disabled' THEN 1 ELSE 0 END,
		    status = $1
		WHERE user_id = $2 AND account_role = 'general_user'
	`, status, userID)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	if err != nil || count == 0 {
		return false, err
	}
	if !enabled {
		if _, err := tx.Exec(`DELETE FROM user_api_tokens WHERE user_id = $1 OR user_id IN (SELECT user_id FROM users WHERE parent_user_id = $1)`, userID); err != nil {
			return false, err
		}
		if _, err := tx.Exec(`DELETE FROM user_otps WHERE user_id = $1 OR user_id IN (SELECT user_id FROM users WHERE parent_user_id = $1)`, userID); err != nil {
			return false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func ListManagedTrucks(dbConn *sql.DB) ([]ManagedTruck, error) {
	rows, err := dbConn.Query(`
		SELECT
			t.truck_id,
			t.display_id,
			t.custom_name,
			t.plate_no,
			t.status,
			t.is_enabled,
			t.lifecycle_state,
			t.delete_error,
			EXISTS (SELECT 1 FROM truck_device_credentials c WHERE c.truck_id = t.truck_id AND c.revoked_at IS NULL) AS device_registered,
			(t.device_last_seen_at IS NOT NULL AND t.device_last_seen_at >= NOW() - INTERVAL '35 seconds') AS device_online
		FROM trucks t
		ORDER BY t.display_id, t.truck_id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	trucks := make([]ManagedTruck, 0)
	for rows.Next() {
		var truck ManagedTruck
		if err := rows.Scan(
			&truck.TruckID,
			&truck.DisplayID,
			&truck.CustomName,
			&truck.PlateNo,
			&truck.Status,
			&truck.IsEnabled,
			&truck.LifecycleState,
			&truck.DeleteError,
			&truck.DeviceRegistered,
			&truck.DeviceOnline,
		); err != nil {
			return nil, err
		}
		trucks = append(trucks, truck)
	}
	return trucks, rows.Err()
}

func ListUserTruckAuthorizations(dbConn *sql.DB) ([]UserTruckAuthorization, error) {
	rows, err := dbConn.Query(`
		SELECT u.user_id, u.email, t.truck_id, t.display_id
		FROM user_trucks ut
		INNER JOIN users u ON u.user_id = ut.user_id
		INNER JOIN trucks t ON t.truck_id = ut.truck_id
		WHERE u.account_role = 'general_user'
		ORDER BY u.email, t.display_id, t.truck_id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	authorizations := make([]UserTruckAuthorization, 0)
	for rows.Next() {
		var authorization UserTruckAuthorization
		if err := rows.Scan(&authorization.UserID, &authorization.Email, &authorization.TruckID, &authorization.DisplayID); err != nil {
			return nil, err
		}
		authorizations = append(authorizations, authorization)
	}
	return authorizations, rows.Err()
}

func CreateTruck(dbConn *sql.DB, truckID string) (ManagedTruck, error) {
	return CreateTruckWithName(dbConn, truckID, "")
}

func CreateTruckWithName(dbConn *sql.DB, truckID, customName string) (ManagedTruck, error) {
	tx, err := dbConn.Begin()
	if err != nil {
		return ManagedTruck{}, err
	}
	defer tx.Rollback()
	var displayID int
	if err := tx.QueryRow(`
		INSERT INTO trucks (truck_id, custom_name, plate_no, status, is_enabled, auth_version, lifecycle_state)
		VALUES ($1, $2, '', 'offline', TRUE, 1, 'active')
		RETURNING display_id
	`, truckID, customName).Scan(&displayID); err != nil {
		return ManagedTruck{}, err
	}
	for cameraNumber := 1; cameraNumber <= 8; cameraNumber++ {
		cameraID := fmt.Sprintf("cam%02d", cameraNumber)
		if _, err := tx.Exec(`
			INSERT INTO cameras (truck_id, camera_id, name, status)
			VALUES ($1, $2, $3, 'offline')
		`, truckID, cameraID, fmt.Sprintf("Camera %d", cameraNumber)); err != nil {
			return ManagedTruck{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return ManagedTruck{}, err
	}
	return ManagedTruck{
		TruckID:        truckID,
		DisplayID:      displayID,
		CustomName:     customName,
		PlateNo:        "",
		Status:         "offline",
		IsEnabled:      true,
		LifecycleState: "active",
	}, nil
}

func SetTruckEnabled(dbConn *sql.DB, truckID string, enabled bool) (bool, error) {
	result, err := dbConn.Exec(`
		UPDATE trucks
		SET auth_version = auth_version + CASE WHEN is_enabled <> $1 THEN 1 ELSE 0 END,
		    is_enabled = $1
		WHERE truck_id = $2
	`, enabled, truckID)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count > 0, err
}

func TruckIsEnabled(dbConn *sql.DB, truckID string) (bool, bool, error) {
	var enabled bool
	err := dbConn.QueryRow(`SELECT is_enabled FROM trucks WHERE truck_id = $1 AND lifecycle_state = 'active'`, truckID).Scan(&enabled)
	if err == sql.ErrNoRows {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	return enabled, true, nil
}

func SetUserTruckAuthorization(dbConn *sql.DB, userID, truckID string, allowed bool) (bool, error) {
	var validPair bool
	if err := dbConn.QueryRow(`
		SELECT EXISTS (SELECT 1 FROM users WHERE user_id = $1 AND account_role = 'general_user' AND parent_user_id IS NULL)
		   AND EXISTS (SELECT 1 FROM trucks WHERE truck_id = $2 AND lifecycle_state = 'active')
	`, userID, truckID).Scan(&validPair); err != nil {
		return false, err
	}
	if !validPair {
		return false, nil
	}
	if allowed {
		_, err := dbConn.Exec(`
			INSERT INTO user_trucks (user_id, truck_id, role)
			SELECT u.user_id, t.truck_id, 'viewer'
			FROM users u CROSS JOIN trucks t
			WHERE u.user_id = $1 AND u.account_role = 'general_user' AND u.parent_user_id IS NULL
			  AND t.truck_id = $2 AND t.lifecycle_state = 'active'
			ON CONFLICT (user_id, truck_id) DO NOTHING
		`, userID, truckID)
		return err == nil, err
	}
	_, err := dbConn.Exec(`
		DELETE FROM user_trucks ut
		USING users u, trucks t
		WHERE ut.user_id = u.user_id AND ut.truck_id = t.truck_id
		  AND u.user_id = $1 AND u.account_role = 'general_user' AND u.parent_user_id IS NULL AND t.truck_id = $2
	`, userID, truckID)
	if err != nil {
		return false, err
	}
	_, _ = dbConn.Exec(`
		DELETE FROM sub_account_camera_permissions
		WHERE truck_id = $2 AND sub_user_id IN (SELECT user_id FROM users WHERE parent_user_id = $1)
	`, userID, truckID)
	return true, nil
}

func CompleteFirstLoginPassword(dbConn *sql.DB, userID, passwordHash, replacementToken string, expiresAt time.Time) (bool, error) {
	tx, err := dbConn.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	result, err := tx.Exec(`
		UPDATE users
		SET password_hash = $1, must_change_password = FALSE
		WHERE user_id = $2 AND status = 'active' AND must_change_password = TRUE
	`, passwordHash, userID)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	if err != nil || count == 0 {
		return false, err
	}
	if _, err := tx.Exec(`DELETE FROM user_api_tokens WHERE user_id = $1`, userID); err != nil {
		return false, err
	}
	if _, err := tx.Exec(`
		INSERT INTO user_api_tokens (token_hash, user_id, label, expires_at)
		VALUES ($1, $2, 'Password setup', $3)
	`, APITokenHash(replacementToken), userID, expiresAt); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}
