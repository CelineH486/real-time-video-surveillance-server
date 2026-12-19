package db

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

const MaxSubAccountsPerMainAccount = 3

var (
	ErrSubAccountLimitReached   = errors.New("sub-account limit reached")
	ErrSubAccountDisabled       = errors.New("sub-account capability is disabled for this account")
	ErrInvalidParentAccount     = errors.New("invalid parent account")
	ErrSuperUserProtected       = errors.New("super_user accounts cannot be modified or deleted via management API")
	ErrSuperUserRoleConflict    = errors.New("email already belongs to a non-super_user account")
	ErrTruckNotFound            = errors.New("truck not found")
	ErrDeviceCredentialActive   = errors.New("truck already has an active device credential")
	ErrRegistrationTokenInvalid = errors.New("registration token is invalid, expired, used, or revoked")
	ErrSubAccountNotFound       = errors.New("sub-account not found for this parent account")
	ErrUnauthorizedTruckScope   = errors.New("requested truck is not authorized for the parent account")
)

type SubAccountCameraPermission struct {
	TruckID  string `json:"truckId"`
	CameraID string `json:"cameraId"`
}

type SubAccountCameraOption struct {
	CameraID      string `json:"cameraId"`
	Name          string `json:"name"`
	IsViewBlocked bool   `json:"isViewBlocked"`
	Granted       bool   `json:"granted"`
}

type SubAccountTruckPermissionGroup struct {
	TruckID    string                   `json:"truckId"`
	DisplayID  int                      `json:"displayId"`
	CustomName string                   `json:"customName"`
	Cameras    []SubAccountCameraOption `json:"cameras"`
}

type AdminUserRecord struct {
	UserID            string    `json:"userId"`
	Email             string    `json:"email"`
	DisplayName       string    `json:"displayName"`
	AccountRole       string    `json:"accountRole"`
	Status            string    `json:"status"`
	ParentUserID      *string   `json:"parentUserId,omitempty"`
	ParentDisplayName string    `json:"parentDisplayName,omitempty"`
	ParentEmail       string    `json:"parentEmail,omitempty"`
	IsSubAccount      bool      `json:"isSubAccount"`
	SubAccountEnabled bool      `json:"subAccountEnabled"`
	SubAccountCount   int       `json:"subAccountCount"`
	SubAccountLimit   int       `json:"subAccountLimit"`
	CreatedAt         time.Time `json:"createdAt"`
}

type ManagedCameraControl struct {
	TruckID              string     `json:"truckId"`
	CameraID             string     `json:"cameraId"`
	Name                 string     `json:"name"`
	Status               string     `json:"status"`
	IsViewBlocked        bool       `json:"isViewBlocked"`
	DesiredStreamEnabled bool       `json:"desiredStreamEnabled"`
	ReportedStreamState  string     `json:"reportedStreamState"`
	ReportedError        string     `json:"reportedError,omitempty"`
	ReportedAt           *time.Time `json:"reportedAt,omitempty"`
	SyncStatus           string     `json:"syncStatus"`
	PublishMainPath      string     `json:"publishMainPath"`
	PublishSubPath       string     `json:"publishSubPath"`
	WhepMainURL          string     `json:"whepMainUrl"`
	WhepSubURL           string     `json:"whepSubUrl"`
}

type CameraReportedState struct {
	CameraID string `json:"cameraId"`
	State    string `json:"state"`
	Error    string `json:"error,omitempty"`
}

type DeviceDesiredCameraState struct {
	CameraID             string `json:"cameraId"`
	DesiredStreamEnabled bool   `json:"desiredStreamEnabled"`
}

// UpsertBootstrapSuperUser idempotently creates or updates a super_user account
// from startup environment configuration. It never modifies or disables other
// super_user accounts and refuses to overwrite a general_user account.
func UpsertBootstrapSuperUser(dbConn *sql.DB, newUserID, email, displayName, passwordHash string, passwordMatches func(existingHash string) bool) (bool, error) {
	tx, err := dbConn.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	var existingID, existingRole string
	var existingHash sql.NullString
	err = tx.QueryRow(`
		SELECT user_id, account_role, password_hash
		FROM users
		WHERE LOWER(email) = LOWER($1)
		FOR UPDATE
	`, email).Scan(&existingID, &existingRole, &existingHash)
	if errors.Is(err, sql.ErrNoRows) {
		if _, err := tx.Exec(`
			INSERT INTO users (user_id, email, display_name, status, password_hash, account_role, auth_version, must_change_password)
			VALUES ($1, LOWER($2), $3, 'active', $4, 'super_user', 1, FALSE)
		`, newUserID, email, displayName, passwordHash); err != nil {
			return false, err
		}
		return true, tx.Commit()
	}
	if err != nil {
		return false, err
	}
	if existingRole != "super_user" {
		return false, ErrSuperUserRoleConflict
	}

	passwordChanged := !existingHash.Valid || (passwordMatches != nil && !passwordMatches(existingHash.String))
	if passwordChanged {
		if _, err := tx.Exec(`
			UPDATE users
			SET display_name = $1, password_hash = $2, status = 'active', must_change_password = FALSE, auth_version = auth_version + 1
			WHERE user_id = $3
		`, displayName, passwordHash, existingID); err != nil {
			return false, err
		}
	} else {
		if _, err := tx.Exec(`
			UPDATE users
			SET display_name = $1, status = 'active', must_change_password = FALSE
			WHERE user_id = $2
		`, displayName, existingID); err != nil {
			return false, err
		}
	}
	return false, tx.Commit()
}

func ListAdminUsers(dbConn *sql.DB, search string) ([]AdminUserRecord, error) {
	trimmed := strings.TrimSpace(search)
	pattern := "%" + strings.ToLower(trimmed) + "%"
	rows, err := dbConn.Query(`
		SELECT
			u.user_id,
			u.email,
			u.display_name,
			u.account_role,
			u.status,
			u.parent_user_id,
			COALESCE(p.display_name, ''),
			COALESCE(p.email, ''),
			u.sub_account_enabled,
			(SELECT COUNT(*) FROM users sub WHERE sub.parent_user_id = u.user_id) AS sub_count,
			u.created_at
		FROM users u
		LEFT JOIN users p ON p.user_id = u.parent_user_id
		WHERE ($1 = '' OR LOWER(u.display_name) LIKE $2 OR LOWER(u.email) LIKE $2)
		ORDER BY
			CASE WHEN u.account_role = 'super_user' THEN 0 ELSE 1 END,
			COALESCE(u.parent_user_id, u.user_id),
			CASE WHEN u.parent_user_id IS NULL THEN 0 ELSE 1 END,
			u.created_at,
			u.user_id
	`, trimmed, pattern)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	records := make([]AdminUserRecord, 0)
	for rows.Next() {
		var rec AdminUserRecord
		var parentID sql.NullString
		if err := rows.Scan(
			&rec.UserID,
			&rec.Email,
			&rec.DisplayName,
			&rec.AccountRole,
			&rec.Status,
			&parentID,
			&rec.ParentDisplayName,
			&rec.ParentEmail,
			&rec.SubAccountEnabled,
			&rec.SubAccountCount,
			&rec.CreatedAt,
		); err != nil {
			return nil, err
		}
		if parentID.Valid && parentID.String != "" {
			v := parentID.String
			rec.ParentUserID = &v
			rec.IsSubAccount = true
		}
		rec.SubAccountLimit = MaxSubAccountsPerMainAccount
		records = append(records, rec)
	}
	return records, rows.Err()
}

func SetSubAccountCapability(dbConn *sql.DB, userID string, enabled bool) (bool, error) {
	var role string
	var parentID sql.NullString
	err := dbConn.QueryRow(`SELECT account_role, parent_user_id FROM users WHERE user_id = $1`, userID).Scan(&role, &parentID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if role == "super_user" {
		return false, ErrSuperUserProtected
	}
	if parentID.Valid && parentID.String != "" {
		return false, ErrInvalidParentAccount
	}
	res, err := dbConn.Exec(`UPDATE users SET sub_account_enabled = $1 WHERE user_id = $2`, enabled, userID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func ListSubAccounts(dbConn *sql.DB, parentUserID string) ([]AdminUserRecord, error) {
	rows, err := dbConn.Query(`
		SELECT user_id, email, display_name, account_role, status, parent_user_id, created_at
		FROM users
		WHERE parent_user_id = $1
		ORDER BY created_at, user_id
	`, parentUserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	records := make([]AdminUserRecord, 0)
	for rows.Next() {
		var rec AdminUserRecord
		var parentID sql.NullString
		if err := rows.Scan(&rec.UserID, &rec.Email, &rec.DisplayName, &rec.AccountRole, &rec.Status, &parentID, &rec.CreatedAt); err != nil {
			return nil, err
		}
		if parentID.Valid {
			v := parentID.String
			rec.ParentUserID = &v
			rec.IsSubAccount = true
		}
		rec.SubAccountLimit = MaxSubAccountsPerMainAccount
		records = append(records, rec)
	}
	return records, rows.Err()
}

func CreateSubAccount(dbConn *sql.DB, parentUserID, subUserID, email, passwordHash string) error {
	tx, err := dbConn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var role, status string
	var parentOfParent sql.NullString
	var subEnabled bool
	err = tx.QueryRow(`
		SELECT account_role, status, parent_user_id, sub_account_enabled
		FROM users
		WHERE user_id = $1
		FOR UPDATE
	`, parentUserID).Scan(&role, &status, &parentOfParent, &subEnabled)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidParentAccount
	}
	if err != nil {
		return err
	}
	if role != "general_user" || status != "active" || (parentOfParent.Valid && parentOfParent.String != "") {
		return ErrInvalidParentAccount
	}
	if !subEnabled {
		return ErrSubAccountDisabled
	}

	var currentCount int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM users WHERE parent_user_id = $1`, parentUserID).Scan(&currentCount); err != nil {
		return err
	}
	if currentCount >= MaxSubAccountsPerMainAccount {
		return ErrSubAccountLimitReached
	}

	if _, err := tx.Exec(`
		INSERT INTO users (user_id, email, display_name, password_hash, account_role, must_change_password, parent_user_id, sub_account_enabled)
		VALUES ($1, $2, '', $3, 'general_user', TRUE, $4, FALSE)
	`, subUserID, email, passwordHash, parentUserID); err != nil {
		return err
	}
	return tx.Commit()
}

func SetSubAccountEnabledByParent(dbConn *sql.DB, parentUserID, subUserID string, enabled bool) (bool, error) {
	tx, err := dbConn.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	status := "disabled"
	if enabled {
		status = "active"
	}
	res, err := tx.Exec(`
		UPDATE users
		SET auth_version = auth_version + CASE WHEN $1 = 'disabled' AND status <> 'disabled' THEN 1 ELSE 0 END,
		    status = $1
		WHERE user_id = $2 AND parent_user_id = $3 AND account_role = 'general_user'
	`, status, subUserID, parentUserID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return false, err
	}
	if !enabled {
		if _, err := tx.Exec(`DELETE FROM user_api_tokens WHERE user_id = $1`, subUserID); err != nil {
			return false, err
		}
		if _, err := tx.Exec(`DELETE FROM user_otps WHERE user_id = $1`, subUserID); err != nil {
			return false, err
		}
	}
	return true, tx.Commit()
}

func DeleteSubAccountByParent(dbConn *sql.DB, parentUserID, subUserID string) (bool, error) {
	tx, err := dbConn.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	res, err := tx.Exec(`
		DELETE FROM users
		WHERE user_id = $1 AND parent_user_id = $2 AND account_role = 'general_user'
	`, subUserID, parentUserID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return false, err
	}
	return true, tx.Commit()
}

func GetSubAccountPermissionsForParent(dbConn *sql.DB, parentUserID, subUserID string) ([]SubAccountTruckPermissionGroup, error) {
	var belongs bool
	if err := dbConn.QueryRow(`
		SELECT EXISTS (
			SELECT 1 FROM users WHERE user_id = $1 AND parent_user_id = $2 AND account_role = 'general_user'
		)
	`, subUserID, parentUserID).Scan(&belongs); err != nil {
		return nil, err
	}
	if !belongs {
		return nil, ErrSubAccountNotFound
	}

	rows, err := dbConn.Query(`
		SELECT
			t.truck_id,
			t.display_id,
			t.custom_name,
			c.camera_id,
			c.name,
			(c.is_view_blocked OR EXISTS (SELECT 1 FROM user_camera_blocks b WHERE (b.user_id,b.truck_id,b.camera_id) = ($1,c.truck_id,c.camera_id))),
			(sp.camera_id IS NOT NULL) AS granted
		FROM user_trucks ut
		INNER JOIN trucks t ON t.truck_id = ut.truck_id AND t.is_enabled = TRUE AND t.lifecycle_state = 'active'
		INNER JOIN cameras c ON c.truck_id = t.truck_id
		LEFT JOIN sub_account_camera_permissions sp
			ON sp.sub_user_id = $2 AND sp.truck_id = c.truck_id AND sp.camera_id = c.camera_id
		WHERE ut.user_id = $1
		ORDER BY t.display_id, t.truck_id, c.camera_id
	`, parentUserID, subUserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	groups := make([]SubAccountTruckPermissionGroup, 0)
	indexByTruck := map[string]int{}
	for rows.Next() {
		var truckID, customName, cameraID, cameraName string
		var displayID int
		var viewBlocked, granted bool
		if err := rows.Scan(&truckID, &displayID, &customName, &cameraID, &cameraName, &viewBlocked, &granted); err != nil {
			return nil, err
		}
		idx, exists := indexByTruck[truckID]
		if !exists {
			idx = len(groups)
			indexByTruck[truckID] = idx
			groups = append(groups, SubAccountTruckPermissionGroup{
				TruckID:    truckID,
				DisplayID:  displayID,
				CustomName: customName,
				Cameras:    make([]SubAccountCameraOption, 0, 8),
			})
		}
		groups[idx].Cameras = append(groups[idx].Cameras, SubAccountCameraOption{
			CameraID:      cameraID,
			Name:          cameraName,
			IsViewBlocked: viewBlocked,
			Granted:       granted,
		})
	}
	return groups, rows.Err()
}

func ReplaceSubAccountPermissions(dbConn *sql.DB, parentUserID, subUserID string, permissions []SubAccountCameraPermission) error {
	tx, err := dbConn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var belongs bool
	if err := tx.QueryRow(`
		SELECT EXISTS (
			SELECT 1 FROM users WHERE user_id = $1 AND parent_user_id = $2 AND account_role = 'general_user'
		)
	`, subUserID, parentUserID).Scan(&belongs); err != nil {
		return err
	}
	if !belongs {
		return ErrSubAccountNotFound
	}

	// Verify every requested truck is currently authorized to the parent account
	checkedTrucks := map[string]bool{}
	for _, perm := range permissions {
		if checkedTrucks[perm.TruckID] {
			continue
		}
		var allowed bool
		if err := tx.QueryRow(`
			SELECT EXISTS (
				SELECT 1 FROM user_trucks ut
				INNER JOIN trucks t ON t.truck_id = ut.truck_id AND t.lifecycle_state = 'active'
				WHERE ut.user_id = $1 AND ut.truck_id = $2
			)
		`, parentUserID, perm.TruckID).Scan(&allowed); err != nil {
			return err
		}
		if !allowed {
			return ErrUnauthorizedTruckScope
		}
		checkedTrucks[perm.TruckID] = true
	}

	if _, err := tx.Exec(`DELETE FROM sub_account_camera_permissions WHERE sub_user_id = $1`, subUserID); err != nil {
		return err
	}
	for _, perm := range permissions {
		if _, err := tx.Exec(`
			INSERT INTO sub_account_camera_permissions (sub_user_id, truck_id, camera_id)
			VALUES ($1, $2, $3)
			ON CONFLICT (sub_user_id, truck_id, camera_id) DO NOTHING
		`, subUserID, perm.TruckID, perm.CameraID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE users SET auth_version = auth_version + 1 WHERE user_id = $1`, subUserID); err != nil {
		return err
	}
	return tx.Commit()
}

func GetCamerasByTruckIDForUser(dbConn *sql.DB, userID, truckID string) ([]map[string]string, error) {
	rows, err := dbConn.Query(`
		SELECT c.camera_id, c.truck_id, c.name, c.status
		FROM cameras c
		INNER JOIN users u ON u.user_id = $2
		WHERE c.truck_id = $1
		  AND (
		    u.account_role = 'super_user'
		    OR (
		      EXISTS (SELECT 1 FROM visible_user_cameras v WHERE (v.user_id,v.truck_id,v.camera_id) = (u.user_id,c.truck_id,c.camera_id))
		      AND (
		        u.parent_user_id IS NULL
		        OR EXISTS (
		          SELECT 1 FROM sub_account_camera_permissions sp
		          WHERE sp.sub_user_id = u.user_id AND sp.truck_id = c.truck_id AND sp.camera_id = c.camera_id
		        )
		      )
		    )
		  )
		ORDER BY c.camera_id
	`, truckID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cameras := make([]map[string]string, 0)
	for rows.Next() {
		var cameraID, tID, name, status string
		if err := rows.Scan(&cameraID, &tID, &name, &status); err != nil {
			return nil, err
		}
		cameras = append(cameras, map[string]string{
			"cameraId": cameraID,
			"truckId":  tID,
			"name":     name,
			"status":   status,
		})
	}
	return cameras, rows.Err()
}

// DeleteUserAccount deletes a general_user (main account + cascading sub-accounts)
// or a single sub-account. Refuses to delete super_user accounts.
func DeleteUserAccount(dbConn *sql.DB, userID string) (bool, error) {
	tx, err := dbConn.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	var role string
	err = tx.QueryRow(`SELECT account_role FROM users WHERE user_id = $1 FOR UPDATE`, userID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if role == "super_user" {
		return false, ErrSuperUserProtected
	}

	// Explicitly revoke tokens for the target and any child sub-accounts before delete
	if _, err := tx.Exec(`
		DELETE FROM user_api_tokens
		WHERE user_id = $1 OR user_id IN (SELECT user_id FROM users WHERE parent_user_id = $1)
	`, userID); err != nil {
		return false, err
	}
	if _, err := tx.Exec(`
		DELETE FROM user_otps
		WHERE user_id = $1 OR user_id IN (SELECT user_id FROM users WHERE parent_user_id = $1)
	`, userID); err != nil {
		return false, err
	}
	res, err := tx.Exec(`DELETE FROM users WHERE user_id = $1`, userID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return false, err
	}
	return true, tx.Commit()
}

func UserRoleByID(dbConn *sql.DB, userID string) (string, bool, error) {
	var role string
	err := dbConn.QueryRow(`SELECT account_role FROM users WHERE user_id = $1`, userID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return role, true, nil
}

// Truck Custom Name & Two-Phase Hard Deletion

func UpdateTruckCustomName(dbConn *sql.DB, truckID, customName string) (bool, error) {
	res, err := dbConn.Exec(`
		UPDATE trucks
		SET custom_name = $1
		WHERE truck_id = $2 AND lifecycle_state = 'active'
	`, customName, truckID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func BeginTruckDeletion(dbConn *sql.DB, truckID string) (bool, error) {
	tx, err := dbConn.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	res, err := tx.Exec(`
		UPDATE trucks
		SET lifecycle_state = 'deleting',
		    is_enabled = FALSE,
		    auth_version = auth_version + 1,
		    delete_error = ''
		WHERE truck_id = $1
	`, truckID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return false, err
	}
	if _, err := tx.Exec(`
		UPDATE truck_device_credentials SET revoked_at = NOW()
		WHERE truck_id = $1 AND revoked_at IS NULL
	`, truckID); err != nil {
		return false, err
	}
	if _, err := tx.Exec(`
		UPDATE truck_registration_tokens SET revoked_at = NOW()
		WHERE truck_id = $1 AND used_at IS NULL AND revoked_at IS NULL
	`, truckID); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

func RecordTruckDeleteError(dbConn *sql.DB, truckID, errMsg string) error {
	_, err := dbConn.Exec(`UPDATE trucks SET delete_error = $1 WHERE truck_id = $2`, errMsg, truckID)
	return err
}

func FinalizeTruckDeletion(dbConn *sql.DB, truckID string) error {
	tx, err := dbConn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM recordings WHERE truck_id = $1`, truckID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM trucks WHERE truck_id = $1 AND lifecycle_state = 'deleting'`, truckID); err != nil {
		return err
	}
	return tx.Commit()
}

// Camera Dual Independent Controls

func SetCameraViewBlocked(dbConn *sql.DB, truckID, cameraID string, viewBlocked bool) (bool, error) {
	tx, err := dbConn.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	res, err := tx.Exec(`UPDATE cameras SET is_view_blocked = $1 WHERE truck_id = $2 AND camera_id = $3`, viewBlocked, truckID, cameraID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return false, err
	}
	if viewBlocked {
		if _, err := tx.Exec(`UPDATE trucks SET auth_version = auth_version + 1 WHERE truck_id = $1`, truckID); err != nil {
			return false, err
		}
	}
	return true, tx.Commit()
}

func SetCameraDesiredStreamEnabled(dbConn *sql.DB, truckID, cameraID string, enabled bool) (bool, error) {
	res, err := dbConn.Exec(`UPDATE cameras SET desired_stream_enabled = $1 WHERE truck_id = $2 AND camera_id = $3`, enabled, truckID, cameraID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func CameraIsViewBlocked(dbConn *sql.DB, truckID, cameraID string) (bool, bool, error) {
	var blocked bool
	err := dbConn.QueryRow(`SELECT is_view_blocked FROM cameras WHERE truck_id = $1 AND camera_id = $2`, truckID, cameraID).Scan(&blocked)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	return blocked, true, nil
}

func ListManagedCamerasByTruck(dbConn *sql.DB, truckID string, deviceOnline bool) ([]ManagedCameraControl, error) {
	rows, err := dbConn.Query(`
		SELECT truck_id, camera_id, name, status, is_view_blocked, desired_stream_enabled, reported_stream_state, reported_error, reported_at
		FROM cameras
		WHERE truck_id = $1
		ORDER BY camera_id
	`, truckID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cameras := make([]ManagedCameraControl, 0)
	for rows.Next() {
		var c ManagedCameraControl
		var reportedAt sql.NullTime
		if err := rows.Scan(
			&c.TruckID,
			&c.CameraID,
			&c.Name,
			&c.Status,
			&c.IsViewBlocked,
			&c.DesiredStreamEnabled,
			&c.ReportedStreamState,
			&c.ReportedError,
			&reportedAt,
		); err != nil {
			return nil, err
		}
		if reportedAt.Valid {
			t := reportedAt.Time
			c.ReportedAt = &t
		}
		c.SyncStatus = ComputeCameraSyncStatus(deviceOnline, c.DesiredStreamEnabled, c.ReportedStreamState)
		cameras = append(cameras, c)
	}
	return cameras, rows.Err()
}

func ComputeCameraSyncStatus(deviceOnline bool, desiredEnabled bool, reportedState string) string {
	if reportedState == "error" {
		return "error"
	}
	if !deviceOnline {
		return "offline_pending"
	}
	if (desiredEnabled && reportedState == "streaming") || (!desiredEnabled && reportedState == "stopped") {
		return "synced"
	}
	return "pending"
}

func GetTruckDeviceLastSeen(dbConn *sql.DB, truckID string) (*time.Time, bool, error) {
	var lastSeen sql.NullTime
	err := dbConn.QueryRow(`SELECT device_last_seen_at FROM trucks WHERE truck_id = $1`, truckID).Scan(&lastSeen)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if !lastSeen.Valid {
		return nil, true, nil
	}
	t := lastSeen.Time
	return &t, true, nil
}

// Device Provisioning & Formal Per-Truck Credentials

func IssueTruckRegistrationToken(dbConn *sql.DB, tokenID, truckID, rawToken string, expiresAt time.Time, createdBy string, revokeExistingCredential bool) error {
	tx, err := dbConn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var truckExists bool
	if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM trucks WHERE truck_id = $1 AND lifecycle_state = 'active')`, truckID).Scan(&truckExists); err != nil {
		return err
	}
	if !truckExists {
		return ErrTruckNotFound
	}

	var hasActiveCred bool
	if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM truck_device_credentials WHERE truck_id = $1 AND revoked_at IS NULL)`, truckID).Scan(&hasActiveCred); err != nil {
		return err
	}
	if hasActiveCred {
		if !revokeExistingCredential {
			return ErrDeviceCredentialActive
		}
		if _, err := tx.Exec(`UPDATE truck_device_credentials SET revoked_at = NOW() WHERE truck_id = $1 AND revoked_at IS NULL`, truckID); err != nil {
			return err
		}
	}

	// Automatically invalidate any prior unused registration tokens for this truck
	if _, err := tx.Exec(`
		UPDATE truck_registration_tokens SET revoked_at = NOW()
		WHERE truck_id = $1 AND used_at IS NULL AND revoked_at IS NULL
	`, truckID); err != nil {
		return err
	}

	var creator any = nil
	if strings.TrimSpace(createdBy) != "" {
		creator = createdBy
	}
	if _, err := tx.Exec(`
		INSERT INTO truck_registration_tokens (token_id, truck_id, token_hash, expires_at, created_by)
		VALUES ($1, $2, $3, $4, $5)
	`, tokenID, truckID, APITokenHash(rawToken), expiresAt, creator); err != nil {
		return err
	}
	return tx.Commit()
}

func RedeemTruckRegistrationToken(dbConn *sql.DB, truckID, rawRegToken, credentialID, rawDeviceToken string, now time.Time) error {
	tx, err := dbConn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var tokenID, tokenTruckID string
	var expiresAt time.Time
	var usedAt, revokedAt sql.NullTime
	err = tx.QueryRow(`
		SELECT token_id, truck_id, expires_at, used_at, revoked_at
		FROM truck_registration_tokens
		WHERE token_hash = $1
		FOR UPDATE
	`, APITokenHash(rawRegToken)).Scan(&tokenID, &tokenTruckID, &expiresAt, &usedAt, &revokedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrRegistrationTokenInvalid
	}
	if err != nil {
		return err
	}
	if tokenTruckID != truckID || usedAt.Valid || revokedAt.Valid || !expiresAt.After(now) {
		return ErrRegistrationTokenInvalid
	}

	var activeTruck bool
	if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM trucks WHERE truck_id = $1 AND lifecycle_state = 'active')`, truckID).Scan(&activeTruck); err != nil {
		return err
	}
	if !activeTruck {
		return ErrRegistrationTokenInvalid
	}

	var hasActiveCred bool
	if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM truck_device_credentials WHERE truck_id = $1 AND revoked_at IS NULL)`, truckID).Scan(&hasActiveCred); err != nil {
		return err
	}
	if hasActiveCred {
		return ErrDeviceCredentialActive
	}

	if _, err := tx.Exec(`UPDATE truck_registration_tokens SET used_at = $1 WHERE token_id = $2`, now, tokenID); err != nil {
		return err
	}
	if _, err := tx.Exec(`
		INSERT INTO truck_device_credentials (credential_id, truck_id, token_hash)
		VALUES ($1, $2, $3)
	`, credentialID, truckID, APITokenHash(rawDeviceToken)); err != nil {
		return err
	}
	return tx.Commit()
}

func RevokeTruckDeviceCredential(dbConn *sql.DB, truckID string) (bool, error) {
	tx, err := dbConn.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	res, err := tx.Exec(`
		UPDATE truck_device_credentials SET revoked_at = NOW()
		WHERE truck_id = $1 AND revoked_at IS NULL
	`, truckID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if _, err := tx.Exec(`UPDATE trucks SET auth_version = auth_version + 1 WHERE truck_id = $1`, truckID); err != nil {
		return false, err
	}
	return n > 0, tx.Commit()
}

// ValidateTruckDeviceToken checks whether rawToken is the active formal credential
// for truckID on an active, enabled truck. Also returns whether the truck has ever
// had a device credential (so callers know not to fall back to legacy shared password).
func ValidateTruckDeviceToken(dbConn *sql.DB, truckID, rawToken string) (valid bool, hasProvisionedCredential bool, err error) {
	var anyCount int
	if err := dbConn.QueryRow(`SELECT COUNT(*) FROM truck_device_credentials WHERE truck_id = $1`, truckID).Scan(&anyCount); err != nil {
		return false, false, err
	}
	hasProvisionedCredential = anyCount > 0
	if !hasProvisionedCredential || strings.TrimSpace(rawToken) == "" {
		return false, hasProvisionedCredential, nil
	}

	var matched bool
	err = dbConn.QueryRow(`
		SELECT EXISTS (
			SELECT 1
			FROM truck_device_credentials c
			INNER JOIN trucks t ON t.truck_id = c.truck_id
			WHERE c.truck_id = $1
			  AND c.token_hash = $2
			  AND c.revoked_at IS NULL
			  AND t.lifecycle_state = 'active'
		)
	`, truckID, APITokenHash(rawToken)).Scan(&matched)
	if err != nil {
		return false, hasProvisionedCredential, err
	}
	if matched {
		_, _ = dbConn.Exec(`UPDATE truck_device_credentials SET last_used_at = NOW() WHERE truck_id = $1 AND token_hash = $2 AND revoked_at IS NULL`, truckID, APITokenHash(rawToken))
	}
	return matched, true, nil
}

func GetDesiredCameraStates(dbConn *sql.DB, truckID string) ([]DeviceDesiredCameraState, error) {
	if _, err := dbConn.Exec(`UPDATE trucks SET device_last_seen_at = NOW() WHERE truck_id = $1 AND lifecycle_state = 'active'`, truckID); err != nil {
		return nil, err
	}
	rows, err := dbConn.Query(`
		SELECT camera_id, desired_stream_enabled
		FROM cameras
		WHERE truck_id = $1
		ORDER BY camera_id
	`, truckID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	states := make([]DeviceDesiredCameraState, 0)
	for rows.Next() {
		var s DeviceDesiredCameraState
		if err := rows.Scan(&s.CameraID, &s.DesiredStreamEnabled); err != nil {
			return nil, err
		}
		states = append(states, s)
	}
	return states, rows.Err()
}

func ReportCameraStates(dbConn *sql.DB, truckID string, reports []CameraReportedState, now time.Time) error {
	tx, err := dbConn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`UPDATE trucks SET device_last_seen_at = $1 WHERE truck_id = $2 AND lifecycle_state = 'active'`, now, truckID); err != nil {
		return err
	}
	for _, r := range reports {
		state := r.State
		switch state {
		case "streaming", "stopped", "error", "unknown":
		default:
			state = "unknown"
		}
		if _, err := tx.Exec(`
			UPDATE cameras
			SET reported_stream_state = $1, reported_error = $2, reported_at = $3
			WHERE truck_id = $4 AND camera_id = $5
		`, state, r.Error, now, truckID, r.CameraID); err != nil {
			return err
		}
	}
	return tx.Commit()
}
