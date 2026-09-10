package mailer

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/SocialRoots/sr-email/settings"
)

// --- engine construction (shared) ---------------------------------------

// newTestEngine builds an Engine against the module templates root. The root
// comes from the env config settings.TemplatesDir (TEMPLATES_DIR) — the same
// single source the runtime handler uses. scripts/test.sh exports it as an
// absolute module-root path so tests work regardless of the package cwd.
func newTestEngine(t *testing.T) *Engine {
	t.Helper()
	root := settings.TemplatesDir
	if strings.TrimSpace(root) == "" {
		t.Fatal("TEMPLATES_DIR is not set; run tests via scripts/test.sh (it exports it) or set TEMPLATES_DIR")
	}
	eng, err := NewEngine(root)
	if err != nil {
		t.Fatalf("NewEngine: %v", err)
	}
	return eng
}

// expectErrIs asserts the error wraps sentinel.
func expectErrIs(t *testing.T, err error, sentinel error) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error wrapping %v, got nil", sentinel)
	}
	if !strings.Contains(err.Error(), sentinel.Error()) {
		t.Fatalf("expected error wrapping %v, got %v", sentinel, err)
	}
}

// --- mailpit integration helpers -----------------------------------------

// Mailpit (axllent/mailpit) is the dev mail server: SMTP on 1025, JSON API
// on 8025 (the maintained MailHog drop-in from docker-compose.dev.yml).
// Integration tests skip gracefully when it is unreachable, so the unit
// paths run without external services.

func mailpitAPI() string {
	if v := os.Getenv("MAILPIT_API"); v != "" {
		return v
	}
	return "http://localhost:8025"
}

func smtpAddr() string {
	if v := os.Getenv("MAILGUN_ADDRESS"); v != "" {
		return v
	}
	return "localhost:1025"
}

// skipIfNoMailpit dials the SMTP port and skips the test when mailpit is not
// running. It clears the shared inbox at START (so stale messages from a
// prior run can't false-fail this test) and registers an end-cleanup that
// clears again, leaving the container clean for whatever runs next.
func skipIfNoMailpit(t *testing.T) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", smtpAddr(), 500*time.Millisecond)
	if err != nil {
		t.Skipf("mailpit not reachable at %s, skipping SMTP integration test", smtpAddr())
	}
	conn.Close()
	clearMailpit(t) // start-of-test baseline
	t.Cleanup(func() { clearMailpit(t) })
}

func clearMailpit(t *testing.T) {
	t.Helper()
	req, err := http.NewRequest(http.MethodDelete, mailpitAPI()+"/api/v1/messages", nil)
	if err != nil {
		t.Fatalf("clearMailpit: %v", err)
	}
	if resp, err := http.DefaultClient.Do(req); err != nil {
		t.Fatalf("clearMailpit: %v", err)
	} else {
		resp.Body.Close()
	}
}

// mailpitAddress mirrors Mailpit's API shape: from/to are objects with
// Name/Address fields, NOT plain strings (this bit me — decoding To as
// []string failed every message, so waitForMessage never matched).
type mailpitAddress struct {
	Name    string `json:"Name"`
	Address string `json:"Address"`
}

// mailpitMessage is the subset of Mailpit's API message shape we assert on.
type mailpitMessage struct {
	ID      string            `json:"ID"`
	To      []mailpitAddress  `json:"To"`
	From    mailpitAddress    `json:"From"`
	Subject string            `json:"Subject"`
}

// waitForMessage polls Mailpit's API until a message to `to` with subject
// `subject` arrives (or the timeout elapses). Returns the raw message so
// tests can assert on envelope + content.
func waitForMessage(t *testing.T, to, subject string, timeout time.Duration) *mailpitMessage {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		resp, err := http.Get(mailpitAPI() + "/api/v1/messages?limit=50")
		if err != nil {
			time.Sleep(100 * time.Millisecond)
			continue
		}
		var body struct {
			Messages []mailpitMessage `json:"messages"`
		}
		if derr := json.NewDecoder(resp.Body).Decode(&body); derr == nil {
			for i := range body.Messages {
				m := &body.Messages[i]
				if m.Subject == subject && containsAddress(m.To, to) {
					resp.Body.Close()
					return m
				}
			}
		}
		resp.Body.Close()
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("mailpit: no message to %s with subject %q within %s", to, subject, timeout)
	return nil
}

func containsAddress(addrs []mailpitAddress, want string) bool {
	for _, a := range addrs {
		if strings.EqualFold(strings.TrimSpace(a.Address), want) {
			return true
		}
	}
	return false
}

// fetchMessageHTML fetches a message by ID and returns its decoded HTML
// body. The API returns JSON whose "HTML" field is a string (with quotes
// escaped), so we decode the JSON before asserting — matching on the raw
// response would miss `href="..."` because the quote is escaped.
func fetchMessageHTML(t *testing.T, id string) string {
	t.Helper()
	resp, err := http.Get(fmt.Sprintf("%s/api/v1/message/%s", mailpitAPI(), id))
	if err != nil {
		t.Fatalf("fetchMessageHTML: %v", err)
	}
	defer resp.Body.Close()
	var m struct {
		HTML string `json:"HTML"`
	}
	if derr := json.NewDecoder(resp.Body).Decode(&m); derr != nil {
		t.Fatalf("fetchMessageHTML decode: %v", derr)
	}
	return m.HTML
}