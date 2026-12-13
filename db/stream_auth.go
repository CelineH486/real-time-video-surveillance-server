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
		JOIN trucks t ON t.truck_id = $2
		WHERE u.user_id = $1
		  AND u.status = 'active'
		  AND t.is_enabled = TRUE
		  AND (
		    u.account_role = 'super_user'
		    OR (
		      u.account_role = 'general_user'
		      AND EXISTS (
		        SELECT 1 FROM user_trucks ut
		        WHERE ut.user_id = u.user_id AND ut.truck_id = t.truck_id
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
