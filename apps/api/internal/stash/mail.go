package stash

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"os"
	"strconv"
	"strings"
	"time"
)

type mailer func(ctx context.Context, to, link string, copy emailCopy) error

func validEmail(email string) bool {
	parsed, err := mail.ParseAddress(email)
	return err == nil && len(email) <= 254 && parsed.Address == email && !strings.ContainsAny(email, "\r\n")
}

func loopback(host string) bool {
	return strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback()
}

func ConfigureMailer(dev bool) (mailer, error) {
	from := strings.TrimSpace(os.Getenv("EMAIL_FROM"))
	if from == "" {
		from = strings.TrimSpace(os.Getenv("MAIL_FROM"))
	}
	apiKey := strings.TrimSpace(os.Getenv("RESEND_API_KEY"))
	host := strings.TrimSpace(os.Getenv("SMTP_HOST"))
	local := strings.TrimSpace(os.Getenv("SMTP_ADDR"))
	if apiKey == "" && host == "" && local == "" {
		if !dev {
			return nil, errors.New("production requires RESEND_API_KEY or authenticated SMTP_HOST")
		}
		return func(_ context.Context, to, link string, copy emailCopy) error {
			fmt.Printf("Stash sign-in for %s: %s\n", to, link)
			return nil
		}, nil
	}
	if !validEmail(from) {
		return nil, errors.New("EMAIL_FROM must be a valid sender email address")
	}
	if apiKey != "" {
		client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}}
		return func(ctx context.Context, to, link string, copy emailCopy) error {
			message, err := copy.render(link)
			if err != nil {
				return err
			}
			body, err := json.Marshal(map[string]any{"from": (&mail.Address{Name: "Stash", Address: from}).String(), "to": []string{to},
				"subject": message.subject, "text": message.text, "html": message.html})
			if err != nil {
				return err
			}
			req, err := http.NewRequestWithContext(ctx, "POST", "https://api.resend.com/emails", bytes.NewReader(body))
			if err != nil {
				return err
			}
			req.Header.Set("Authorization", "Bearer "+apiKey)
			req.Header.Set("Content-Type", "application/json")
			resp, err := client.Do(req)
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			if resp.StatusCode >= 300 {
				return fmt.Errorf("Resend returned HTTP %d", resp.StatusCode)
			}
			return nil
		}, nil
	}
	user, password := os.Getenv("SMTP_USERNAME"), os.Getenv("SMTP_PASSWORD")
	address := local
	if host != "" {
		if user == "" || password == "" {
			return nil, errors.New("SMTP_HOST requires SMTP_USERNAME and SMTP_PASSWORD")
		}
		port := strings.TrimSpace(os.Getenv("SMTP_PORT"))
		if port == "" {
			port = "587"
		}
		number, err := strconv.Atoi(port)
		if err != nil || number < 1 || number > 65535 {
			return nil, errors.New("SMTP_PORT must be a valid STARTTLS port")
		}
		address = net.JoinHostPort(host, port)
	} else {
		parsed, _, err := net.SplitHostPort(local)
		if err != nil || !dev || !loopback(parsed) {
			return nil, errors.New("SMTP_ADDR requires a loopback development SMTP server")
		}
		host = parsed
		user, password = "", ""
	}
	return func(ctx context.Context, to, link string, copy emailCopy) error {
		message, err := copy.render(link)
		if err != nil {
			return err
		}
		wire, err := message.smtp(from, to)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		conn, err := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "tcp", address)
		if err != nil {
			return err
		}
		defer conn.Close()
		stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
		defer stop()
		deadline, _ := ctx.Deadline()
		if err := conn.SetDeadline(deadline); err != nil {
			return err
		}
		if user == "" && !conn.RemoteAddr().(*net.TCPAddr).IP.IsLoopback() {
			return errors.New("development SMTP must connect to loopback")
		}
		client, err := smtp.NewClient(conn, host)
		if err != nil {
			return err
		}
		defer client.Close()
		if user != "" {
			if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
				return err
			}
			if err := client.Auth(smtp.PlainAuth("", user, password, host)); err != nil {
				return err
			}
		}
		if err := client.Mail(from); err != nil {
			return err
		}
		if err := client.Rcpt(to); err != nil {
			return err
		}
		data, err := client.Data()
		if err != nil {
			return err
		}

		if _, err := data.Write(wire); err != nil {
			return err
		}
		if err := data.Close(); err != nil {
			return err
		}
		_ = client.Quit()
		return nil
	}, nil
}

// Providers may include message content in error responses. Keep it out of logs.
func mailFailure(err error) { log.Printf("sign-in email delivery failed (%T)", err) }
