package services

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net"
	"strings"
	"time"
)

const (
	OTPPurposePasswordChange = "password_change"
	OTPPurposeForgotPassword = "forgot_password"
)

var (
	ErrOTPUnavailable = errors.New("OTP service unavailable")
	ErrOTPRateLimited = errors.New("OTP send limit reached")
	ErrInvalidOTP     = errors.New("OTP invalid or expired")
)

type OTPMailer interface {
	SendOTP(recipient, purpose, code string) error
}

type OTPService struct {
	database *sql.DB
	mailer   OTPMailer
	key      []byte
	now      func() time.Time
}

func NewOTPService(database *sql.DB, mailer OTPMailer, signingKey string) *OTPService {
	return &OTPService{database: database, mailer: mailer, key: []byte(signingKey), now: time.Now}
}

func (s *OTPService) Issue(ctx context.Context, userID, email, purpose string, clientIP net.IP) error {
	if s.database == nil || s.mailer == nil || len(s.key) < 32 || !validOTPPurpose(purpose) || clientIP == nil {
		return ErrOTPUnavailable
	}
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return ErrOTPUnavailable
	}
	if clientIP.To16() == nil {
		return ErrOTPUnavailable
	}
	ipText := clientIP.String()
	code := ""
	verifier := ""
	if userID != "" {
		var err error
		code, err = generateOTP()
		if err != nil {
			return fmt.Errorf("generate OTP: %w", err)
		}
		verifier = otpVerifier(s.key, userID, email, purpose, code)
	}

	tx, err := s.database.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin OTP send: %w", err)
	}
	defer tx.Rollback()
	for _, lockKey := range []string{"otp-email:" + email, "otp-ip:" + ipText} {
		var ignored string
		if err := tx.QueryRowContext(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, lockKey).Scan(&ignored); err != nil {
			return fmt.Errorf("lock OTP rate limit: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM otp_send_events WHERE sent_at < NOW() - INTERVAL '1 hour'`); err != nil {
		return fmt.Errorf("clean OTP send history: %w", err)
	}
	var emailCount, ipCount int
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM otp_send_events
		WHERE email_normalized = $1 AND sent_at > NOW() - INTERVAL '1 hour'
	`, email).Scan(&emailCount); err != nil {
		return fmt.Errorf("count OTP email sends: %w", err)
	}
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM otp_send_events
		WHERE client_ip = $1::inet AND sent_at > NOW() - INTERVAL '10 minutes'
	`, ipText).Scan(&ipCount); err != nil {
		return fmt.Errorf("count OTP IP sends: %w", err)
	}
	var recentlySent bool
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM otp_send_events
			WHERE email_normalized = $1 AND sent_at > NOW() - INTERVAL '60 seconds'
		)
	`, email).Scan(&recentlySent); err != nil {
		return fmt.Errorf("check OTP email cooldown: %w", err)
	}
	if emailCount >= 5 || ipCount >= 5 || recentlySent {
		return ErrOTPRateLimited
	}

	var eligible bool
	if userID != "" {
		if err := tx.QueryRowContext(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM users
				WHERE user_id = $1 AND LOWER(email) = $2
				  AND status = 'active' AND account_role = 'general_user'
			)
		`, userID, email).Scan(&eligible); err != nil {
			return fmt.Errorf("check OTP account: %w", err)
		}
	}
	if eligible {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO user_otps (user_id, purpose, verifier, expires_at, failed_attempts, created_at)
			VALUES ($1, $2, $3, NOW() + INTERVAL '5 minutes', 0, NOW())
			ON CONFLICT (user_id, purpose) DO UPDATE SET
				verifier = EXCLUDED.verifier,
				expires_at = EXCLUDED.expires_at,
				failed_attempts = 0,
				created_at = EXCLUDED.created_at
		`, userID, purpose, verifier); err != nil {
			return fmt.Errorf("store OTP verifier: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO otp_send_events (email_normalized, client_ip) VALUES ($1, $2::inet)
	`, email, ipText); err != nil {
		return fmt.Errorf("record OTP send: %w", err)
	}
	if eligible {
		if err := s.mailer.SendOTP(email, purpose, code); err != nil {
			return fmt.Errorf("send OTP email: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit OTP send: %w", err)
	}
	return nil
}

func (s *OTPService) ChangePassword(ctx context.Context, userID, email, purpose, code, passwordHash string) error {
	if s.database == nil || len(s.key) < 32 || !validOTPPurpose(purpose) || len(code) != 6 {
		return ErrInvalidOTP
	}
	email = strings.ToLower(strings.TrimSpace(email))
	tx, err := s.database.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin OTP verification: %w", err)
	}
	defer tx.Rollback()

	var storedVerifier string
	var expiresAt time.Time
	var failedAttempts int
	err = tx.QueryRowContext(ctx, `
		SELECT verifier, expires_at, failed_attempts
		FROM user_otps
		WHERE user_id = $1 AND purpose = $2
		FOR UPDATE
	`, userID, purpose).Scan(&storedVerifier, &expiresAt, &failedAttempts)
	if err == sql.ErrNoRows {
		return ErrInvalidOTP
	}
	if err != nil {
		return fmt.Errorf("load OTP verifier: %w", err)
	}
	if !expiresAt.After(s.now()) || failedAttempts >= 5 {
		if _, err := tx.ExecContext(ctx, `DELETE FROM user_otps WHERE user_id = $1 AND purpose = $2`, userID, purpose); err != nil {
			return fmt.Errorf("expire OTP: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit expired OTP: %w", err)
		}
		return ErrInvalidOTP
	}
	expectedVerifier := otpVerifier(s.key, userID, email, purpose, code)
	if !hmac.Equal([]byte(storedVerifier), []byte(expectedVerifier)) {
		failedAttempts++
		if failedAttempts >= 5 {
			_, err = tx.ExecContext(ctx, `DELETE FROM user_otps WHERE user_id = $1 AND purpose = $2`, userID, purpose)
		} else {
			_, err = tx.ExecContext(ctx, `
				UPDATE user_otps SET failed_attempts = $3
				WHERE user_id = $1 AND purpose = $2
			`, userID, purpose, failedAttempts)
		}
		if err != nil {
			return fmt.Errorf("record failed OTP attempt: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit failed OTP attempt: %w", err)
		}
		return ErrInvalidOTP
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE users
		SET password_hash = $1, must_change_password = FALSE, auth_version = auth_version + 1
		WHERE user_id = $2 AND LOWER(email) = $3 AND status = 'active' AND account_role = 'general_user'
	`, passwordHash, userID, email)
	if err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check password update: %w", err)
	}
	if updated == 0 {
		return ErrInvalidOTP
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM user_api_tokens WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("revoke sessions after password change: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM user_otps WHERE user_id = $1 AND purpose = $2`, userID, purpose); err != nil {
		return fmt.Errorf("consume OTP: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit password update: %w", err)
	}
	return nil
}

func validOTPPurpose(purpose string) bool {
	return purpose == OTPPurposePasswordChange || purpose == OTPPurposeForgotPassword
}

func generateOTP() (string, error) {
	value, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", value.Int64()), nil
}

func otpVerifier(key []byte, userID, email, purpose, code string) string {
	mac := hmac.New(sha256.New, key)
	_, _ = fmt.Fprintf(mac, "%s\x00%s\x00%s\x00%s", userID, strings.ToLower(strings.TrimSpace(email)), purpose, code)
	return hex.EncodeToString(mac.Sum(nil))
}
