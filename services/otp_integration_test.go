package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
	"testing"
	"time"

	_ "github.com/lib/pq"

	"real-time-video-surveillance-system/db"
)

type otpTestMailer struct {
	mu    sync.Mutex
	codes []string
}

func (m *otpTestMailer) SendOTP(_, _, code string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.codes = append(m.codes, code)
	return nil
}

func (m *otpTestMailer) latest() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.codes) == 0 {
		return ""
	}
	return m.codes[len(m.codes)-1]
}

func openOTPIntegrationDatabase(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("MIGRATION_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("MIGRATION_TEST_DATABASE_URL is not set")
	}
	database, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open isolated PostgreSQL test database: %v", err)
	}
	if err := database.Ping(); err != nil {
		_ = database.Close()
		t.Fatalf("connect to isolated PostgreSQL test database: %v", err)
	}
	if err := db.Migrate(context.Background(), database); err != nil {
		_ = database.Close()
		t.Fatalf("migrate isolated PostgreSQL test database: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return database
}

func addOTPTestUser(t *testing.T, database *sql.DB, suffix string) (string, string) {
	t.Helper()
	userID := fmt.Sprintf("otp-%s-%d", suffix, time.Now().UnixNano())
	email := userID + "@example.com"
	_, err := database.Exec(`
		INSERT INTO users (user_id, email, display_name, status, password_hash, account_role)
		VALUES ($1, $2, 'OTP Test', 'active', 'old-hash', 'general_user')
	`, userID, email)
	if err != nil {
		t.Fatalf("create OTP test user: %v", err)
	}
	return userID, email
}

func TestOTPServicePostgresLimitsHashesAndConsumesCodes(t *testing.T) {
	database := openOTPIntegrationDatabase(t)
	ctx := context.Background()
	key := "integration-test-otp-signing-key-32-bytes-minimum"
	mailer := &otpTestMailer{}
	service := NewOTPService(database, mailer, key)
	firstUser, firstEmail := addOTPTestUser(t, database, "rate")
	firstIP := net.ParseIP("192.0.2.51")

	if err := service.Issue(ctx, firstUser, firstEmail, OTPPurposePasswordChange, firstIP); err != nil {
		t.Fatalf("issue first OTP: %v", err)
	}
	firstCode := mailer.latest()
	if len(firstCode) != 6 {
		t.Fatalf("sent OTP = %q, want six digits", firstCode)
	}
	var storedVerifier string
	var expiresAt time.Time
	if err := database.QueryRow(`SELECT verifier, expires_at FROM user_otps WHERE user_id = $1 AND purpose = $2`, firstUser, OTPPurposePasswordChange).Scan(&storedVerifier, &expiresAt); err != nil {
		t.Fatalf("load stored OTP: %v", err)
	}
	if storedVerifier == firstCode || storedVerifier != otpVerifier([]byte(key), firstUser, firstEmail, OTPPurposePasswordChange, firstCode) {
		t.Error("stored OTP verifier was not a purpose-bound HMAC")
	}
	if expiresAt.Before(time.Now().Add(4*time.Minute)) || expiresAt.After(time.Now().Add(6*time.Minute)) {
		t.Errorf("OTP expiry = %v, want approximately five minutes", expiresAt)
	}
	if err := service.Issue(ctx, firstUser, firstEmail, OTPPurposePasswordChange, net.ParseIP("192.0.2.52")); !errors.Is(err, ErrOTPRateLimited) {
		t.Errorf("same-email resend = %v, want 60-second cooldown rejection", err)
	}
	if _, err := database.Exec(`UPDATE otp_send_events SET sent_at = NOW() - INTERVAL '2 minutes' WHERE email_normalized = $1`, firstEmail); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		if _, err := database.Exec(`INSERT INTO otp_send_events (email_normalized, client_ip, sent_at) VALUES ($1, '192.0.2.60', NOW() - INTERVAL '2 minutes')`, firstEmail); err != nil {
			t.Fatal(err)
		}
	}
	if err := service.Issue(ctx, firstUser, firstEmail, OTPPurposePasswordChange, net.ParseIP("192.0.2.53")); !errors.Is(err, ErrOTPRateLimited) {
		t.Errorf("fifth-per-hour email limit = %v, want rejection after five prior sends", err)
	}

	secondUser, secondEmail := addOTPTestUser(t, database, "ip-rate")
	for i := 0; i < 5; i++ {
		if _, err := database.Exec(`INSERT INTO otp_send_events (email_normalized, client_ip, sent_at) VALUES ($1, '198.51.100.61', NOW() - INTERVAL '2 minutes')`, fmt.Sprintf("ip-%d@example.com", i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := service.Issue(ctx, secondUser, secondEmail, OTPPurposeForgotPassword, net.ParseIP("198.51.100.61")); !errors.Is(err, ErrOTPRateLimited) {
		t.Errorf("cross-email IP limit = %v, want rejection after five sends", err)
	}

	thirdUser, thirdEmail := addOTPTestUser(t, database, "consume")
	if err := service.Issue(ctx, thirdUser, thirdEmail, OTPPurposePasswordChange, net.ParseIP("203.0.113.72")); err != nil {
		t.Fatalf("issue consumable OTP: %v", err)
	}
	correctCode := mailer.latest()
	_, err := database.Exec(`INSERT INTO user_api_tokens (token_hash, user_id, label) VALUES ($1, $2, 'test')`, db.APITokenHash("otp-integration-"+thirdUser), thirdUser)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ChangePassword(ctx, thirdUser, thirdEmail, OTPPurposePasswordChange, correctCode, "new-password-hash"); err != nil {
		t.Fatalf("consume OTP and update password: %v", err)
	}
	var passwordHash string
	if err := database.QueryRow(`SELECT password_hash FROM users WHERE user_id = $1`, thirdUser).Scan(&passwordHash); err != nil || passwordHash != "new-password-hash" {
		t.Errorf("password update = (%q, %v), want new password hash", passwordHash, err)
	}
	var tokenCount, otpCount int
	if err := database.QueryRow(`SELECT COUNT(*) FROM user_api_tokens WHERE user_id = $1`, thirdUser).Scan(&tokenCount); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow(`SELECT COUNT(*) FROM user_otps WHERE user_id = $1`, thirdUser).Scan(&otpCount); err != nil {
		t.Fatal(err)
	}
	if tokenCount != 0 || otpCount != 0 {
		t.Errorf("post-password-change tokens=%d OTPs=%d, want both cleared", tokenCount, otpCount)
	}
	if err := service.ChangePassword(ctx, thirdUser, thirdEmail, OTPPurposePasswordChange, correctCode, "another-password-hash"); !errors.Is(err, ErrInvalidOTP) {
		t.Errorf("replayed OTP = %v, want invalid OTP", err)
	}

	fourthUser, fourthEmail := addOTPTestUser(t, database, "failed-attempts")
	if err := service.Issue(ctx, fourthUser, fourthEmail, OTPPurposePasswordChange, net.ParseIP("203.0.113.73")); err != nil {
		t.Fatalf("issue OTP for failed-attempt test: %v", err)
	}
	validCode := mailer.latest()
	wrongCode := "000000"
	if wrongCode == validCode {
		wrongCode = "000001"
	}
	for attempt := 0; attempt < 5; attempt++ {
		if err := service.ChangePassword(ctx, fourthUser, fourthEmail, OTPPurposePasswordChange, wrongCode, "should-not-change"); !errors.Is(err, ErrInvalidOTP) {
			t.Errorf("wrong OTP attempt %d = %v, want invalid OTP", attempt+1, err)
		}
	}
	if err := service.ChangePassword(ctx, fourthUser, fourthEmail, OTPPurposePasswordChange, validCode, "should-not-change"); !errors.Is(err, ErrInvalidOTP) {
		t.Errorf("OTP after five wrong attempts = %v, want invalid OTP", err)
	}
	if err := database.QueryRow(`SELECT COUNT(*) FROM user_otps WHERE user_id = $1`, fourthUser).Scan(&otpCount); err != nil || otpCount != 0 {
		t.Errorf("OTP rows after fifth wrong attempt = (%d, %v), want zero rows", otpCount, err)
	}

	fifthUser, fifthEmail := addOTPTestUser(t, database, "expired")
	if err := service.Issue(ctx, fifthUser, fifthEmail, OTPPurposeForgotPassword, net.ParseIP("203.0.113.74")); err != nil {
		t.Fatalf("issue OTP for expiry test: %v", err)
	}
	expiredCode := mailer.latest()
	if _, err := database.Exec(`UPDATE user_otps SET expires_at = NOW() - INTERVAL '1 second' WHERE user_id = $1 AND purpose = $2`, fifthUser, OTPPurposeForgotPassword); err != nil {
		t.Fatal(err)
	}
	if err := service.ChangePassword(ctx, fifthUser, fifthEmail, OTPPurposeForgotPassword, expiredCode, "should-not-change"); !errors.Is(err, ErrInvalidOTP) {
		t.Errorf("expired OTP = %v, want invalid OTP", err)
	}
}

func TestSuperUserSQLStatusGatesLoginAndDoesNotRestoreOldToken(t *testing.T) {
	database := openOTPIntegrationDatabase(t)
	userID, email := addOTPTestUser(t, database, "promote")
	if _, err := database.Exec(`UPDATE users SET account_role = 'super_user' WHERE user_id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	token := "super-user-old-token-" + userID
	if err := db.CreateAPIToken(database, userID, token, "integration", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, found, err := db.UserByEmail(database, email); err != nil || !found {
		t.Fatalf("active Super User login lookup = (found %v, error %v), want found", found, err)
	}
	if _, found, err := db.UserByAPIToken(database, token, time.Now()); err != nil || !found {
		t.Fatalf("active Super User token lookup = (found %v, error %v), want found", found, err)
	}
	disable := func() {
		t.Helper()
		tx, err := database.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(`
			UPDATE users
			SET status = 'disabled', auth_version = auth_version + CASE WHEN status = 'active' THEN 1 ELSE 0 END
			WHERE user_id = $1 AND account_role = 'super_user'
		`, userID); err != nil {
			_ = tx.Rollback()
			t.Fatal(err)
		}
		if _, err := tx.Exec(`DELETE FROM user_api_tokens WHERE user_id = $1`, userID); err != nil {
			_ = tx.Rollback()
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	disable()
	if _, found, err := db.UserByEmail(database, email); err != nil || found {
		t.Errorf("disabled Super User login lookup = (found %v, error %v), want no account", found, err)
	}
	if _, found, err := db.UserByAPIToken(database, token, time.Now()); err != nil || found {
		t.Errorf("disabled Super User token lookup = (found %v, error %v), want rejected", found, err)
	}
	var disabledVersion int64
	if err := database.QueryRow(`SELECT auth_version FROM users WHERE user_id = $1`, userID).Scan(&disabledVersion); err != nil {
		t.Fatal(err)
	}
	disable()
	if err := database.QueryRow(`SELECT auth_version FROM users WHERE user_id = $1`, userID).Scan(&disabledVersion); err != nil {
		t.Fatal(err)
	}
	if disabledVersion != 2 {
		t.Errorf("repeated SQL disable auth_version = %d, want 2", disabledVersion)
	}
	if _, err := database.Exec(`UPDATE users SET status = 'active' WHERE user_id = $1 AND account_role = 'super_user'`, userID); err != nil {
		t.Fatal(err)
	}
	if _, found, err := db.UserByEmail(database, email); err != nil || !found {
		t.Errorf("reenabled Super User login lookup = (found %v, error %v), want found", found, err)
	}
	if _, found, err := db.UserByAPIToken(database, token, time.Now()); err != nil || found {
		t.Errorf("reenabled Super User old token lookup = (found %v, error %v), want rejected", found, err)
	}
}
