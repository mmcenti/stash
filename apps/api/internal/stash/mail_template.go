package stash

import (
	"bytes"
	_ "embed"
	"fmt"
	"html/template"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"strings"
)

type emailCopy struct {
	Subject string
	Label   string
	Title   string
	Intro   string
	Button  string
	Footer  string
}

var signInEmail = emailCopy{
	Subject: "Your Stash sign-in link",
	Label:   "SIGN IN",
	Title:   "Sign in to Stash",
	Intro:   "Use the link below to open your wishlists.",
	Button:  "Sign in to Stash",
	Footer:  "If you didn't request this email, you can ignore it.",
}

var inviteEmail = emailCopy{
	Subject: "You're invited to Stash",
	Label:   "INVITATION",
	Title:   "You're invited to Stash",
	Intro:   "Join Stash to make your own wishlists and share them with your favorite people.",
	Button:  "Join Stash",
	Footer:  "If you weren't expecting this invitation, you can ignore it.",
}

const emailExpiry = "This link expires in 15 minutes. On the next page, select Complete Sign-In."

//go:embed mail.html
var emailHTML string

var emailTemplate = template.Must(template.New("email").Parse(emailHTML))

type renderedEmail struct {
	subject string
	text    string
	html    string
}

func (copy emailCopy) render(link string) (renderedEmail, error) {
	var html bytes.Buffer
	data := struct {
		emailCopy
		Link, Expiry string
	}{copy, link, emailExpiry}
	if err := emailTemplate.Execute(&html, data); err != nil {
		return renderedEmail{}, err
	}
	text := strings.Join([]string{copy.Title, copy.Intro, copy.Button + ": " + link, emailExpiry, copy.Footer}, "\n\n") + "\n"
	return renderedEmail{subject: copy.Subject, text: text, html: html.String()}, nil
}

func (message renderedEmail) smtp(from, to string) ([]byte, error) {
	var wire bytes.Buffer
	parts := multipart.NewWriter(&wire)
	fmt.Fprintf(&wire, "From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: multipart/alternative; boundary=%q\r\n\r\n",
		(&mail.Address{Name: "Stash", Address: from}).String(), (&mail.Address{Address: to}).String(), message.subject, parts.Boundary())
	for _, body := range []struct{ format, content string }{{"plain", message.text}, {"html", message.html}} {
		part, err := parts.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {"text/" + body.format + "; charset=UTF-8"},
			"Content-Transfer-Encoding": {"quoted-printable"},
		})
		if err != nil {
			return nil, err
		}
		encoded := quotedprintable.NewWriter(part)
		if _, err := encoded.Write([]byte(body.content)); err != nil {
			return nil, err
		}
		if err := encoded.Close(); err != nil {
			return nil, err
		}
	}
	if err := parts.Close(); err != nil {
		return nil, err
	}
	return wire.Bytes(), nil
}
