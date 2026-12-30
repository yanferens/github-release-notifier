// Package notifier renders emails and sends them over SMTP.
package notifier

import (
	"bytes"
	"crypto/tls"
	"fmt"
	"log"
	"net"
	"net/mail"
	"net/smtp"
	"time"
)

// SendTimeout limits one delivery, so a silent mail server cannot block the queue.
const SendTimeout = 30 * time.Second

type Notifier interface {
	SendConfirmation(to, repoName, token string) error
	SendRelease(to, repoName, tag, token string) error
}

type Config struct {
	Host string
	Port string
	User string
	Pass string
	// From is the sender, for example "Release Notifier <bot@example.com>". Defaults to User.
	From string
	// BaseURL is the public address of the service, used for links in emails.
	BaseURL string
}

type emailNotifier struct {
	cfg  Config
	from *mail.Address
}

func NewEmailNotifier(cfg Config) (Notifier, error) {
	n := &emailNotifier{cfg: cfg, from: &mail.Address{Name: "Release Notifier", Address: "notifier@localhost"}}

	from := cfg.From
	if from == "" {
		from = cfg.User
	}
	if from != "" {
		addr, err := mail.ParseAddress(from)
		if err != nil {
			return nil, fmt.Errorf("invalid sender address %q: %w", from, err)
		}
		if addr.Name == "" {
			addr.Name = n.from.Name
		}
		n.from = addr
	}
	return n, nil
}

func (n *emailNotifier) SendConfirmation(to, repoName, token string) error {
	return n.send(to, message{
		Subject: "Confirm your subscription to " + repoName,
		Title:   "Confirm your subscription",
		Text:    fmt.Sprintf("You asked to be notified about new releases of %s. Confirm it to start receiving emails.", repoName),
		Button:  "Confirm subscription",
		Link:    n.cfg.BaseURL + "/api/confirm/" + token,
		Footer:  "If this was not you, ignore this email: nothing will be sent without confirmation.",
	})
}

func (n *emailNotifier) SendRelease(to, repoName, tag, token string) error {
	return n.send(to, message{
		Subject:     fmt.Sprintf("%s %s is out", repoName, tag),
		Title:       fmt.Sprintf("%s %s", repoName, tag),
		Text:        fmt.Sprintf("%s has published a new release: %s.", repoName, tag),
		Button:      "View the release",
		Link:        releaseURL(repoName, tag),
		Footer:      "You get this email because you follow this repository.",
		Unsubscribe: n.cfg.BaseURL + "/api/unsubscribe/" + token,
	})
}

func (n *emailNotifier) send(to string, msg message) error {
	if n.cfg.Host == "" || n.cfg.Port == "" {
		log.Printf("\n========== EMAIL (SMTP is not configured) ==========\nTo: %s\nSubject: %s\n\n%s====================================================\n", to, msg.Subject, msg.plainText())
		return nil
	}

	body, err := msg.build(n.from, to, time.Now())
	if err != nil {
		return fmt.Errorf("build email: %w", err)
	}
	return n.deliver(to, body)
}

func (n *emailNotifier) deliver(to string, body []byte) error {
	conn, err := n.dial()
	if err != nil {
		return fmt.Errorf("connect to the mail server: %w", err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(SendTimeout)); err != nil {
		return err
	}

	client, err := smtp.NewClient(conn, n.cfg.Host)
	if err != nil {
		return err
	}
	if ok, _ := client.Extension("STARTTLS"); ok {
		if err := client.StartTLS(&tls.Config{ServerName: n.cfg.Host}); err != nil {
			return err
		}
	}
	if n.cfg.User != "" {
		// PlainAuth refuses to send the password over an unencrypted connection.
		if err := client.Auth(smtp.PlainAuth("", n.cfg.User, n.cfg.Pass, n.cfg.Host)); err != nil {
			return err
		}
	}
	if err := client.Mail(n.from.Address); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := bytes.NewReader(body).WriteTo(w); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	// The server has accepted the email, so an error on goodbye is not a failed delivery.
	_ = client.Quit()
	return nil
}

func (n *emailNotifier) dial() (net.Conn, error) {
	addr := net.JoinHostPort(n.cfg.Host, n.cfg.Port)
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	if n.cfg.Port == "465" {
		return tls.DialWithDialer(dialer, "tcp", addr, &tls.Config{ServerName: n.cfg.Host})
	}
	return dialer.Dial("tcp", addr)
}
