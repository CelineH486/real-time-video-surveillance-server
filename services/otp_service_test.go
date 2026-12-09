package services

import (
	"bufio"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestOTPVerifierIsBoundToPurpose(t *testing.T) {
	key := []byte("test-key-long-enough-for-hmac")
	changeVerifier := otpVerifier(key, "user-1", "driver@example.com", OTPPurposePasswordChange, "123456")
	forgotVerifier := otpVerifier(key, "user-1", "driver@example.com", OTPPurposeForgotPassword, "123456")
	if changeVerifier == "" || changeVerifier == forgotVerifier {
		t.Fatal("OTP verifier must differ by purpose")
	}
}

func TestGenerateOTPProducesSixDigits(t *testing.T) {
	code, err := generateOTP()
	if err != nil {
		t.Fatalf("generateOTP: %v", err)
	}
	if !regexp.MustCompile(`^[0-9]{6}$`).MatchString(code) {
		t.Errorf("OTP = %q, want six digits", code)
	}
}

func TestSMTPMailerSendsOTPUsingConfiguredNoreplyAddress(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen for SMTP test: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	port := listener.Addr().(*net.TCPAddr).Port
	message := make(chan string, 1)
	var once sync.Once
	go func() {
		connection, acceptErr := listener.Accept()
		if acceptErr != nil {
			return
		}
		defer connection.Close()
		reader := bufio.NewReader(connection)
		writer := bufio.NewWriter(connection)
		write := func(response string) {
			_, _ = fmt.Fprint(writer, response+"\r\n")
			_ = writer.Flush()
		}
		write("220 local-smtp ESMTP")
		var body strings.Builder
		for {
			line, readErr := reader.ReadString('\n')
			if readErr != nil {
				return
			}
			command := strings.TrimSpace(line)
			switch {
			case strings.HasPrefix(strings.ToUpper(command), "EHLO "):
				write("250 local-smtp")
			case strings.HasPrefix(strings.ToUpper(command), "MAIL FROM:") || strings.HasPrefix(strings.ToUpper(command), "RCPT TO:"):
				write("250 accepted")
			case strings.EqualFold(command, "DATA"):
				write("354 send message")
				for {
					dataLine, dataErr := reader.ReadString('\n')
					if dataErr != nil {
						return
					}
					if strings.TrimRight(dataLine, "\r\n") == "." {
						break
					}
					body.WriteString(dataLine)
				}
				once.Do(func() { message <- body.String() })
				write("250 queued")
			case strings.EqualFold(command, "QUIT"):
				write("221 bye")
				return
			default:
				write("250 ok")
			}
		}
	}()

	mailer := &SMTPMailer{Host: "localhost", Port: port, FromEmail: "noreply@example.com", FromName: "Surveillance"}
	if err := mailer.SendOTP("driver@example.com", OTPPurposePasswordChange, "012345"); err != nil {
		t.Fatalf("SendOTP: %v", err)
	}
	select {
	case sent := <-message:
		for _, expected := range []string{"noreply@example.com", "driver@example.com", "012345", "expires in 5 minutes"} {
			if !strings.Contains(sent, expected) {
				t.Errorf("SMTP message does not contain %q: %s", expected, sent)
			}
		}
	case <-time.After(time.Second):
		t.Fatal("SMTP test server did not receive a message")
	}
}

func TestNewSMTPMailerFromEnvRequiresCredentialsAndNoreplyAddress(t *testing.T) {
	t.Setenv("SMTP_HOST", "smtp.example.com")
	t.Setenv("SMTP_PORT", strconv.Itoa(587))
	t.Setenv("SMTP_USERNAME", "")
	t.Setenv("SMTP_PASSWORD", "")
	t.Setenv("SMTP_FROM_EMAIL", "")
	t.Setenv("SMTP_FROM_NAME", "System")
	if _, err := NewSMTPMailerFromEnv(); err == nil {
		t.Fatal("NewSMTPMailerFromEnv accepted missing SMTP credentials")
	}
}
