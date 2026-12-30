package notifier

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"html/template"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"net/url"
	"strings"
	"time"
)

type message struct {
	Subject     string
	Title       string
	Text        string
	Button      string
	Link        string
	Footer      string
	Unsubscribe string
}

var htmlTemplate = template.Must(template.New("email").Parse(`<!DOCTYPE html>
<html lang="en">
<body style="margin:0;padding:32px 16px;background:#f6f8fa;font-family:-apple-system,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;color:#24292f">
<table role="presentation" align="center" width="100%" style="max-width:520px;background:#ffffff;border:1px solid #d0d7de;border-radius:8px">
<tr><td style="padding:32px">
<h1 style="margin:0 0 16px;font-size:22px">{{.Title}}</h1>
<p style="margin:0 0 24px;font-size:16px;line-height:1.5">{{.Text}}</p>
<a href="{{.Link}}" style="display:inline-block;padding:12px 24px;background:#1f883d;color:#ffffff;font-size:16px;font-weight:600;text-decoration:none;border-radius:6px">{{.Button}}</a>
<p style="margin:32px 0 0;font-size:13px;line-height:1.5;color:#57606a">{{.Footer}}{{if .Unsubscribe}} <a href="{{.Unsubscribe}}" style="color:#57606a">Unsubscribe</a>{{end}}</p>
</td></tr>
</table>
</body>
</html>
`))

func (m message) plainText() string {
	text := fmt.Sprintf("%s\n\n%s:\n%s\n\n%s\n", m.Text, m.Button, m.Link, m.Footer)
	if m.Unsubscribe != "" {
		text += "Unsubscribe: " + m.Unsubscribe + "\n"
	}
	return text
}

// build returns the email with a plain text and an HTML version.
func (m message) build(from *mail.Address, to string, now time.Time) ([]byte, error) {
	var html bytes.Buffer
	if err := htmlTemplate.Execute(&html, m); err != nil {
		return nil, err
	}

	var body bytes.Buffer
	parts := multipart.NewWriter(&body)
	if err := writePart(parts, "text/plain", m.plainText()); err != nil {
		return nil, err
	}
	if err := writePart(parts, "text/html", html.String()); err != nil {
		return nil, err
	}
	if err := parts.Close(); err != nil {
		return nil, err
	}

	domain := from.Address[strings.LastIndex(from.Address, "@")+1:]
	headers := [][2]string{
		{"From", from.String()},
		{"To", (&mail.Address{Address: to}).String()},
		{"Subject", mime.QEncoding.Encode("utf-8", m.Subject)},
		{"Date", now.Format(time.RFC1123Z)},
		{"Message-ID", fmt.Sprintf("<%s@%s>", rand.Text(), domain)},
		{"MIME-Version", "1.0"},
		{"Content-Type", "multipart/alternative; boundary=" + parts.Boundary()},
	}
	if m.Unsubscribe != "" {
		// Mail clients show their own "Unsubscribe" button for these headers (RFC 8058).
		headers = append(headers,
			[2]string{"List-Unsubscribe", "<" + m.Unsubscribe + ">"},
			[2]string{"List-Unsubscribe-Post", "List-Unsubscribe=One-Click"},
		)
	}

	var out bytes.Buffer
	for _, h := range headers {
		fmt.Fprintf(&out, "%s: %s\r\n", h[0], h[1])
	}
	out.WriteString("\r\n")
	out.Write(body.Bytes())
	return out.Bytes(), nil
}

func writePart(parts *multipart.Writer, contentType, content string) error {
	w, err := parts.CreatePart(textproto.MIMEHeader{
		"Content-Type":              {contentType + "; charset=utf-8"},
		"Content-Transfer-Encoding": {"quoted-printable"},
	})
	if err != nil {
		return err
	}
	qp := quotedprintable.NewWriter(w)
	if _, err := qp.Write([]byte(content)); err != nil {
		return err
	}
	return qp.Close()
}

// releaseURL keeps slashes: tags such as "api/v1.2.0" are valid on GitHub.
func releaseURL(repoName, tag string) string {
	escaped := strings.ReplaceAll(url.PathEscape(tag), "%2F", "/")
	return fmt.Sprintf("https://github.com/%s/releases/tag/%s", repoName, escaped)
}
