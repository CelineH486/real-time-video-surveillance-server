package services

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"real-time-video-surveillance-system/db"
)

type bootstrapSuperUserSpec struct {
	Email       string `json:"email"`
	DisplayName string `json:"displayName"`
	Password    string `json:"password"`
}

// BootstrapSuperUsers idempotently creates or updates super_user accounts
// declared in BOOTSTRAP_SUPER_USERS (JSON array). It never auto-deletes or
// disables existing super_user accounts omitted from the env var, and never
// includes plaintext passwords in returned errors.
func BootstrapSuperUsers(dbConn *sql.DB, rawJSON string) error {
	trimmed := strings.TrimSpace(rawJSON)
	if trimmed == "" {
		return nil
	}

	var specs []bootstrapSuperUserSpec
	if err := json.Unmarshal([]byte(trimmed), &specs); err != nil {
		return fmt.Errorf("parse BOOTSTRAP_SUPER_USERS: invalid JSON format")
	}
	if len(specs) == 0 {
		return nil
	}

	seen := make(map[string]bool, len(specs))
	for i, spec := range specs {
		email := strings.ToLower(strings.TrimSpace(spec.Email))
		displayName := strings.TrimSpace(spec.DisplayName)
		if email == "" || !strings.Contains(email, "@") {
			return fmt.Errorf("BOOTSTRAP_SUPER_USERS[%d]: invalid email", i)
		}
		if seen[email] {
			return fmt.Errorf("BOOTSTRAP_SUPER_USERS[%d]: duplicate email %q", i, email)
		}
		seen[email] = true
		if len(spec.Password) < 8 || len(spec.Password) > 72 {
			return fmt.Errorf("BOOTSTRAP_SUPER_USERS[%d] (%s): password must be 8-72 characters", i, email)
		}
		if displayName == "" {
			displayName = email
		}

		userID, err := randomUUIDv4()
		if err != nil {
			return fmt.Errorf("BOOTSTRAP_SUPER_USERS[%d] (%s): generate user id: %w", i, email, err)
		}
		hashBytes, err := bcrypt.GenerateFromPassword([]byte(spec.Password), 12)
		if err != nil {
			return fmt.Errorf("BOOTSTRAP_SUPER_USERS[%d] (%s): hash password failed", i, email)
		}

		password := spec.Password
		_, err = db.UpsertBootstrapSuperUser(dbConn, userID, email, displayName, string(hashBytes), func(existingHash string) bool {
			return bcrypt.CompareHashAndPassword([]byte(existingHash), []byte(password)) == nil
		})
		if err != nil {
			if errors.Is(err, db.ErrSuperUserRoleConflict) {
				return fmt.Errorf("BOOTSTRAP_SUPER_USERS[%d] (%s): email already belongs to a non-super_user account", i, email)
			}
			return fmt.Errorf("BOOTSTRAP_SUPER_USERS[%d] (%s): upsert failed: %w", i, email, err)
		}
	}
	return nil
}

func randomUUIDv4() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	encoded := hex.EncodeToString(b[:])
	return encoded[:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:], nil
}
