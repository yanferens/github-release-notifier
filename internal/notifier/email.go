package notifier

import (
	"fmt"
	"log"
	"net/smtp"
	"os"
)

type Notifier interface {
	SendConfirmationEmail(toEmail, token string) error
	SendReleaseNotification(toEmail, repoName, tagName string) error
}

type emailNotifier struct {
	host string
	port string
	user string
	pass string
}

func NewEmailNotifier() Notifier {
	return &emailNotifier{
		host: os.Getenv("SMTP_HOST"),
		port: os.Getenv("SMTP_PORT"),
		user: os.Getenv("SMTP_USER"),
		pass: os.Getenv("SMTP_PASS"),
	}
}

func (n *emailNotifier) SendConfirmationEmail(toEmail, token string) error {
	subject := "Confirm your GitHub Release Subscription"

	body := fmt.Sprintf("Please confirm your subscription by clicking the link:\nhttp://localhost:%s/api/confirm/%s", os.Getenv("PORT"), token)
	return n.send(toEmail, subject, body)
}

func (n *emailNotifier) SendReleaseNotification(toEmail, repoName, tagName string) error {
	subject := fmt.Sprintf("New Release for %s: %s", repoName, tagName)
	body := fmt.Sprintf("Great news! Repository %s just released version %s.\nCheck it out on GitHub!", repoName, tagName)
	return n.send(toEmail, subject, body)
}

func (n *emailNotifier) send(to, subject, body string) error {

	if n.host == "" || n.port == "" {
		log.Printf("\n========== EMAIL MOCK ==========\nTo: %s\nSubject: %s\nBody: %s\n================================\n", to, subject, body)
		return nil
	}

	msg := []byte("From: " + n.user + "\r\n" +
		"To: " + to + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"Content-Type: text/plain; charset=\"utf-8\"\r\n" +
		"\r\n" +
		body + "\r\n")

	auth := smtp.PlainAuth("", n.user, n.pass, n.host)
	addr := fmt.Sprintf("%s:%s", n.host, n.port)

	return smtp.SendMail(addr, auth, n.user, []string{to}, msg)
}
