package notifier

import (
	"bufio"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// startSMTP runs a minimal mail server that returns the received email through the channel.
func startSMTP(t *testing.T, rcptReply string) (port string, received <-chan string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { listener.Close() })

	out := make(chan string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		in := bufio.NewReader(conn)
		reply := func(line string) { _, _ = io.WriteString(conn, line+"\r\n") }

		reply("220 test")
		for {
			line, err := in.ReadString('\n')
			if err != nil {
				return
			}
			switch cmd := strings.ToUpper(line); {
			case strings.HasPrefix(cmd, "RCPT"):
				reply(rcptReply)
			case strings.HasPrefix(cmd, "DATA"):
				reply("354 go ahead")
				var data strings.Builder
				for {
					line, err := in.ReadString('\n')
					if err != nil || line == ".\r\n" {
						break
					}
					data.WriteString(line)
				}
				out <- data.String()
				reply("250 ok")
			case strings.HasPrefix(cmd, "QUIT"):
				reply("221 bye")
				return
			default:
				reply("250 ok")
			}
		}
	}()

	_, port, err = net.SplitHostPort(listener.Addr().String())
	require.NoError(t, err)
	return port, out
}

func newTestNotifier(t *testing.T, port string) Notifier {
	t.Helper()
	n, err := NewEmailNotifier(Config{Host: "127.0.0.1", Port: port, From: "bot@example.com", BaseURL: "https://notify.example.com"})
	require.NoError(t, err)
	return n
}

func readParts(t *testing.T, msg *mail.Message) (text, html string) {
	t.Helper()
	_, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	require.NoError(t, err)
	parts := multipart.NewReader(msg.Body, params["boundary"])
	var bodies []string
	for range 2 {
		part, err := parts.NextRawPart()
		require.NoError(t, err)
		body, err := io.ReadAll(quotedprintable.NewReader(part))
		require.NoError(t, err)
		bodies = append(bodies, string(body))
	}
	return bodies[0], bodies[1]
}

func TestReleaseEmailHasLinksAndUnsubscribeHeaders(t *testing.T) {
	port, received := startSMTP(t, "250 ok")

	require.NoError(t, newTestNotifier(t, port).SendRelease("user@example.com", "acme/tool", "api/v1.2.0", "abc123"))

	msg, err := mail.ReadMessage(strings.NewReader(<-received))
	require.NoError(t, err)
	assert.Equal(t, "acme/tool api/v1.2.0 is out", msg.Header.Get("Subject"))
	assert.Equal(t, `"Release Notifier" <bot@example.com>`, msg.Header.Get("From"))
	assert.Equal(t, "<user@example.com>", msg.Header.Get("To"))
	assert.Equal(t, "<https://notify.example.com/api/unsubscribe/abc123>", msg.Header.Get("List-Unsubscribe"))
	assert.Equal(t, "List-Unsubscribe=One-Click", msg.Header.Get("List-Unsubscribe-Post"))
	assert.NotEmpty(t, msg.Header.Get("Message-ID"))

	text, html := readParts(t, msg)
	for _, body := range []string{text, html} {
		assert.Contains(t, body, "https://github.com/acme/tool/releases/tag/api/v1.2.0")
		assert.Contains(t, body, "https://notify.example.com/api/unsubscribe/abc123")
	}
}

func TestConfirmationEmailUsesThePublicAddress(t *testing.T) {
	port, received := startSMTP(t, "250 ok")

	require.NoError(t, newTestNotifier(t, port).SendConfirmation("user@example.com", "acme/tool", "abc123"))

	msg, err := mail.ReadMessage(strings.NewReader(<-received))
	require.NoError(t, err)
	assert.Empty(t, msg.Header.Get("List-Unsubscribe"))
	text, html := readParts(t, msg)
	assert.Contains(t, text, "https://notify.example.com/api/confirm/abc123")
	assert.Contains(t, html, "https://notify.example.com/api/confirm/abc123")
}

func TestSendReturnsServerErrors(t *testing.T) {
	port, _ := startSMTP(t, "550 mailbox unavailable")
	err := newTestNotifier(t, port).SendRelease("user@example.com", "acme/tool", "v1", "abc123")
	assert.ErrorContains(t, err, "mailbox unavailable")
}

func TestReleaseTagIsEscaped(t *testing.T) {
	assert.Equal(t, "https://github.com/acme/tool/releases/tag/v1%3Fx%20y", releaseURL("acme/tool", "v1?x y"))
}

func TestSenderAddress(t *testing.T) {
	_, err := NewEmailNotifier(Config{From: "not an address"})
	assert.Error(t, err)

	n, err := NewEmailNotifier(Config{User: "me@example.com"})
	require.NoError(t, err)
	assert.Equal(t, "me@example.com", n.(*emailNotifier).from.Address)
	assert.NoError(t, n.SendRelease("user@example.com", "acme/tool", "v1", "abc123"), "without SMTP the email goes to the log")
}
