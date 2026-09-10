package web

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SocialRoots/sr-email/settings"
	"github.com/gin-gonic/gin"
)

// Test fixtures — constants shared across web handler tests.
const (
	testAPIKey         = "test-mailgun-key-abc123"
	testInternalToken  = "test-internal-token-xyz"
	testTimestamp      = "1721234567"
	testToken          = "abcdefghijabcdefghijabcdefghijabcdefghijab"
	testRecipient      = "notekey123@mg.socialroots.org"
	testSender         = "jane@example.com"
	testFrom           = "Jane Smith <jane@example.com>"
	testSubject        = "Re: Your note"
	testStrippedText   = "Here is my reply"
)

// computeSignature generates the HMAC-SHA256 signature MailGun would send.
func computeSignature(key, timestamp, token string) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(timestamp + token))
	return hex.EncodeToString(mac.Sum(nil))
}

// saveSettings saves/restores the settings the INBOUND handlers read.
func saveSettings() func() {
	origKey := settings.MailgunAPIKey
	origURL := settings.ResponsesServiceURL
	origToken := settings.InternalToken
	origStore := settings.EmailStoreDir
	return func() {
		settings.MailgunAPIKey = origKey
		settings.ResponsesServiceURL = origURL
		settings.InternalToken = origToken
		settings.EmailStoreDir = origStore
	}
}

// saveSendSettings saves/restores the settings the SEND handler + mailer
// engine read (a superset of saveSettings: env, SMTP relay, templates root).
func saveSendSettings() func() {
	origEnv := settings.Env
	origAddr := settings.ESPAddress
	origWhitelist := settings.EmailWhitelist
	origToken := settings.InternalToken
	origTemplates := settings.TemplatesDir
	return func() {
		settings.Env = origEnv
		settings.ESPAddress = origAddr
		settings.EmailWhitelist = origWhitelist
		settings.InternalToken = origToken
		settings.TemplatesDir = origTemplates
	}
}

// postSend drives handleSend with a JSON body + internal token, returning the
// recorder so tests can assert on status/body. Wire contract helper for the
// /email/send surface (see send_test.go).
func postSend(t *testing.T, body string, token string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/email/send",
		strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	if token != "" {
		c.Request.Header.Set("X-SR-Internal-Token", token)
	}
	s := &server{env: "test"}
	s.handleSend(c)
	return w
}