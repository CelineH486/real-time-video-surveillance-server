package db

import (
	"database/sql"
	"errors"
)

type StreamAuthorization struct {
	AccountRole      string
	UserAuthVersion  int64
	TruckAuthVersion int64
}

func StreamAuthorizationForUser(dbConn *sql.DB, userID, truckID string) (StreamAuthorization, bool, error) {
	var authorization StreamAuthorization
	err := dbConn.QueryRow(`
		SELECT u.account_role, u.auth_version, t.auth_version
		FROM users u
		LEFT JOIN users p ON p.user_id = u.parent_user_id
		JOIN trucks t ON t.truck_id = $2
		WHERE u.user_id = $1
		  AND u.status = 'active'
		  AND (u.parent_user_id IS NULL OR p.status = 'active')
		  AND t.is_enabled = TRUE
		  AND t.lifecycle_state = 'active'
		  AND (
		    u.account_role = 'super_user'
		    OR (
		      u.account_role = 'general_user'
		      AND EXISTS (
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
		    )
		  )
	`, userID, truckID).Scan(&authorization.AccountRole, &authorization.UserAuthVersion, &authorization.TruckAuthVersion)
	if errors.Is(err, sql.ErrNoRows) {
		return StreamAuthorization{}, false, nil
	}
	if err != nil {
		return StreamAuthorization{}, false, err
	}
	return authorization, true, nil
}
