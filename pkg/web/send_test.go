package web

import (
	"net/http"
	"strings"
	"testing"

	"github.com/SocialRoots/sr-email/settings"
)

// Tests for POST /email/send (internal-only outbound gateway). The wire
// contract is exercised via postSend (helpers_test.go); engine behavior is
// covered by pkg/mailer. A dev whitelist block returns 200 without touching
// SMTP, so the handler surface tests need no real relay or mailpit.

func TestHandleSend_MissingToken(t *testing.T) {
	restore := saveSendSettings()
	defer restore()
	settings.InternalToken = testInternalToken

	w := postSend(t, `{"template":"login"}`, "")
	if w.Code != http.StatusUnauthorized {
		t.Errorf("missing token: status = %d, want 401", w.Code)
	}
}

func TestHandleSend_WrongToken(t *testing.T) {
	restore := saveSendSettings()
	defer restore()
	settings.InternalToken = testInternalToken

	w := postSend(t, `{"template":"login"}`, "wrong-token")
	if w.Code != http.StatusUnauthorized {
		t.Errorf("wrong token: status = %d, want 401", w.Code)
	}
}

func TestHandleSend_UnknownTemplate(t *testing.T) {
	restore := saveSendSettings()
	defer restore()
	settings.InternalToken = testInternalToken

	w := postSend(t, `{"template":"nope","recipients":["a@b.c"],"data":{"login_link":"https://x.test/l/d"}}`, testInternalToken)
	if w.Code != http.StatusNotFound {
		t.Errorf("unknown template: status = %d, want 404; body = %s", w.Code, w.Body.String())
	}
}

func TestHandleSend_InvalidData(t *testing.T) {
	restore := saveSendSettings()
	defer restore()
	settings.InternalToken = testInternalToken

	w := postSend(t, `{"template":"login","recipients":["a@b.c"],"data":{}}`, testInternalToken)
	if w.Code != http.StatusBadRequest {
		t.Errorf("invalid data: status = %d, want 400; body = %s", w.Code, w.Body.String())
	}
}

func TestHandleSend_BlocksInDevNoSMTP(t *testing.T) {
	// Dev + empty whitelist returns 200 (blocked silently, no SMTP) without a
	// real relay — a pure handler-contract test.
	restore := saveSendSettings()
	defer restore()
	settings.InternalToken = testInternalToken
	settings.Env = "development"
	settings.EmailWhitelist = ""
	settings.ESPAddress = "localhost:1025"

	body := `{"template":"login","recipients":["test@example.com"],"data":{"login_link":"https://app.example.com/login/abc123"}}`
	w := postSend(t, body, testInternalToken)
	if w.Code != http.StatusOK {
		t.Errorf("dev block: status = %d, want 200; body = %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "email queued") {
		t.Errorf("expected queued ack, got: %s", w.Body.String())
	}
}