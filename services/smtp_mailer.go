package services

import (
	"crypto/tls"
	"fmt"
	"io"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"strconv"
	"strings"
	"time"
)

type SMTPMailer struct {
	Host      string
	Port      int
	Username  string
	Password  string
	FromEmail string
	FromName  string
}

func NewSMTPMailerFromEnv() (*SMTPMailer, error) {
	host := strings.TrimSpace(os.Getenv("SMTP_HOST"))
	username := os.Getenv("SMTP_USERNAME")
	password := os.Getenv("SMTP_PASSWORD")
	fromEmail := strings.TrimSpace(os.Getenv("SMTP_FROM_EMAIL"))
	if host == "" || username == "" || password == "" || fromEmail == "" {
		return nil, fmt.Errorf("SMTP_HOST, SMTP_USERNAME, SMTP_PASSWORD and SMTP_FROM_EMAIL must be configured")
	}
	port := 587
	if rawPort := strings.TrimSpace(os.Getenv("SMTP_PORT")); rawPort != "" {
		parsedPort, err := strconv.Atoi(rawPort)
		if err != nil || parsedPort < 1 || parsedPort > 65535 {
			return nil, fmt.Errorf("SMTP_PORT must be a valid TCP port")
		}
		port = parsedPort
	}
	address, err := mail.ParseAddress(fromEmail)
	if err != nil || address.Address == "" || !strings.EqualFold(strings.SplitN(address.Address, "@", 2)[0], "noreply") {
		return nil, fmt.Errorf("SMTP_FROM_EMAIL must be an authorized noreply address")
	}
	return &SMTPMailer{
		Host: host, Port: port, Username: username, Password: password,
		FromEmail: address.Address, FromName: strings.TrimSpace(os.Getenv("SMTP_FROM_NAME")),
	}, nil
}

func (m *SMTPMailer) SendOTP(recipient, purpose, code string) error {
	to, err := mail.ParseAddress(recipient)
	from, fromErr := mail.ParseAddress(m.FromEmail)
	if err != nil || to.Address == "" || fromErr != nil || from.Address == "" || from.Address != m.FromEmail || strings.ContainsAny(m.FromName, "\r\n") {
		return fmt.Errorf("invalid SMTP mail address")
	}
	if m.Host == "" || m.Port < 1 || m.Port > 65535 || m.FromEmail == "" {
		return fmt.Errorf("SMTP mailer is not configured")
	}
	address := net.JoinHostPort(m.Host, strconv.Itoa(m.Port))
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	var connection net.Conn
	if m.Port == 465 {
		connection, err = tls.DialWithDialer(dialer, "tcp", address, &tls.Config{ServerName: m.Host, MinVersion: tls.VersionTLS12})
	} else {
		connection, err = dialer.Dial("tcp", address)
	}
	if err != nil {
		return fmt.Errorf("connect to SMTP server: %w", err)
	}
	defer connection.Close()
	if err := connection.SetDeadline(time.Now().Add(15 * time.Second)); err != nil {
		return fmt.Errorf("set SMTP timeout: %w", err)
	}
	client, err := smtp.NewClient(connection, m.Host)
	if err != nil {
		return fmt.Errorf("open SMTP session: %w", err)
	}
	defer client.Close()
	if m.Port != 465 {
		if supported, _ := client.Extension("STARTTLS"); supported {
			if err := client.StartTLS(&tls.Config{ServerName: m.Host, MinVersion: tls.VersionTLS12}); err != nil {
				return fmt.Errorf("start SMTP TLS: %w", err)
			}
		}
	}
	if m.Username != "" || m.Password != "" {
		if err := client.Auth(smtp.PlainAuth("", m.Username, m.Password, m.Host)); err != nil {
			return fmt.Errorf("authenticate SMTP session: %w", err)
		}
	}
	if err := client.Mail(from.Address); err != nil {
		return fmt.Errorf("set SMTP sender: %w", err)
	}
	if err := client.Rcpt(to.Address); err != nil {
		return fmt.Errorf("set SMTP recipient: %w", err)
	}
	data, err := client.Data()
	if err != nil {
		return fmt.Errorf("open SMTP message: %w", err)
	}
	if _, err := io.WriteString(data, m.message(to.Address, purpose, code)); err != nil {
		_ = data.Close()
		return fmt.Errorf("write SMTP message: %w", err)
	}
	if err := data.Close(); err != nil {
		return fmt.Errorf("send SMTP message: %w", err)
	}
	return client.Quit()
}

func (m *SMTPMailer) message(recipient, purpose, code string) string {
	from := m.FromEmail
	if m.FromName != "" {
		from = mime.QEncoding.Encode("UTF-8", m.FromName) + " <" + m.FromEmail + ">"
	}
	subject := "Your verification code"
	if purpose == OTPPurposePasswordChange {
		subject = "Password change verification code"
	} else if purpose == OTPPurposeForgotPassword {
		subject = "Password setup or reset verification code"
	}
	return "From: " + from + "\r\n" +
		"To: " + recipient + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"Content-Transfer-Encoding: 8bit\r\n\r\n" +
		"Your one-time verification code is " + code + ". It expires in 5 minutes.\r\n" +
		"To set or reset your password, open the sign-in page, select Forgot password / Set password, then select I have a verification code.\r\n"
}
