package stash

import (
	"bytes"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"strings"
	"testing"
)

func TestAuthenticationEmails(t *testing.T) {
	const link = "https://stash.example/auth/verify?token=fixture"
	for _, copy := range []emailCopy{signInEmail, inviteEmail} {
		t.Run(copy.Label, func(t *testing.T) {
			rendered, err := copy.render(link)
			if err != nil {
				t.Fatal(err)
			}
			wire, err := rendered.smtp("stash@example.org", "owner@example.org")
			if err != nil {
				t.Fatal(err)
			}
			message, err := mail.ReadMessage(bytes.NewReader(wire))
			if err != nil {
				t.Fatal(err)
			}
			if message.Header.Get("Subject") != copy.Subject {
				t.Fatal("wrong subject")
			}
			mediaType, params, err := mime.ParseMediaType(message.Header.Get("Content-Type"))
			if err != nil || mediaType != "multipart/alternative" {
				t.Fatal("expected an SMTP alternative for text and HTML")
			}
			reader := multipart.NewReader(message.Body, params["boundary"])
			for _, want := range []string{"text/plain", "text/html"} {
				part, err := reader.NextPart()
				if err != nil {
					t.Fatal(err)
				}
				content, err := io.ReadAll(part)
				if err != nil {
					t.Fatal(err)
				}
				body := string(content)
				if !strings.HasPrefix(part.Header.Get("Content-Type"), want) ||
					!strings.Contains(body, link) || !strings.Contains(body, copy.Button) ||
					!strings.Contains(body, "15 minutes") ||
					(want == "text/html" && !strings.Contains(body, `href="`+link+`"`)) {
					t.Fatalf("incomplete %s message", want)
				}
			}
			if _, err := reader.NextPart(); err != io.EOF {
				t.Fatal("expected two email parts")
			}
		})
	}
}
