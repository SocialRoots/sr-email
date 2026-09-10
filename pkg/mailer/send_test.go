package mailer

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/SocialRoots/sr-email/settings"
)

// Save and restore the settings the send path reads, so tests are isolated.
type settingsBackup struct {
	env        string
	address    string
	username   string
	password   string
	host       string
	whitelist  string
}

func saveSettings() settingsBackup {
	return settingsBackup{
		env:       settings.Env,
		address:   settings.ESPAddress,
		username:  settings.ESPUsername,
		password:  settings.ESPPassword,
		host:      settings.ESPHost,
		whitelist: settings.EmailWhitelist,
	}
}

func (b settingsBackup) restore() {
	settings.Env = b.env
	settings.ESPAddress = b.address
	settings.ESPUsername = b.username
	settings.ESPPassword = b.password
	settings.ESPHost = b.host
	settings.EmailWhitelist = b.whitelist
}

// TestSendSystemEmail_Delivers exercises the full send path against the dev
// mailpit (SMTP localhost:1025). It asserts the template-owned envelope and
// the rendered body landed in the real inbox.
func TestSendSystemEmail_Delivers(t *testing.T) {
	skipIfNoMailpit(t)

	b := saveSettings()
	defer b.restore()
	settings.Env = "test"
	settings.ESPAddress = smtpAddr()
	settings.ESPUsername = ""
	settings.ESPPassword = ""

	eng := newTestEngine(t)
	to := "test@example.com"
	link := "https://app.example.com/login/abc123"
	msg, err := eng.SendSystemEmail("login", []string{to}, map[string]string{
		"login_link": link,
	})
	if err != nil {
		t.Fatalf("SendSystemEmail: %v", err)
	}
	if msg == nil {
		t.Fatal("SendSystemEmail returned nil message")
	}

	// The sent mail arrives in mailpit with the template-owned envelope.
	// envelope (subject/to) already asserted by waitForMessage's match.
	found := waitForMessage(t, to, "Login to Socialroots", 5 * time.Second)

	// And the body carries the confirm link (fetched full HTML by ID).
	html := fetchMessageHTML(t, found.ID)
	if !strings.Contains(html, `href="` + link + `"`) {
		t.Errorf("rendered body missing confirm href %s", link)
	}
	if !strings.Contains(html, "Welcome back to Socialroots!") {
		t.Errorf("rendered body missing EmailTitle")
	}

	t.Log(fmt.Sprintf("delivered: subject=%q to=%s (mailpit id=%s)", found.Subject, found.To, found.ID))
}

// TestSendSystemEmail_DevWhitelistBlocks pins the development whitelist gate:
// a non-whitelisted recipient is skipped (no SMTP attempt, nil error).
func TestSendSystemEmail_DevWhitelistBlocks(t *testing.T) {
	b := saveSettings()
	defer b.restore()
	settings.Env = "development"
	settings.EmailWhitelist = "allowed@example.com"
	settings.ESPAddress = smtpAddr()

	eng := newTestEngine(t)
	_, err := eng.SendSystemEmail("login", []string{"someone-else@example.com"}, map[string]string{
		"login_link": "https://app.example.com/login/abc123",
	})
	if err != nil {
		t.Fatalf("expected blocked send to return nil error, got %v", err)
	}
}

// TestIsEmailWhitelisted pins the exact/dev whitelist matching rules.
func TestIsEmailWhitelisted(t *testing.T) {
	b := saveSettings()
	defer b.restore()

	t.Run("production allows everything", func(t *testing.T) {
		settings.Env = "production"
		if !isEmailWhitelisted("anyone@anywhere.com") {
			t.Errorf("production must allow all")
		}
	})

	t.Run("dev with empty whitelist blocks all", func(t *testing.T) {
		settings.Env = "development"
		settings.EmailWhitelist = ""
		if isEmailWhitelisted("a@b.com") {
			t.Errorf("empty whitelist must block")
		}
	})

	t.Run("dev exact match allowed", func(t *testing.T) {
		settings.Env = "development"
		settings.EmailWhitelist = "test@example.com"
		if !isEmailWhitelisted("test@example.com") {
			t.Errorf("exact match must be allowed")
		}
	})

	t.Run("dev wildcard domain allowed", func(t *testing.T) {
		settings.Env = "development"
		settings.EmailWhitelist = "*@example.com"
		if !isEmailWhitelisted("a@example.com") || isEmailWhitelisted("a@other.com") {
			t.Errorf("wildcard domain matching broken")
		}
	})
}

// TestSendSystemEmail_NoRecipients pins the recipient guard.
func TestSendSystemEmail_NoRecipients(t *testing.T) {
	eng := newTestEngine(t)
	_, err := eng.SendSystemEmail("login", []string{}, map[string]string{
		"login_link": "https://app.example.com/login/abc123",
	})
	expectErrIs(t, err, ErrInvalidData)
}
