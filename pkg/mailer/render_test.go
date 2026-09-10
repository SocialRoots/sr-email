package mailer

import (
	"strings"
	"testing"
)

func TestRender_UnknownTemplate(t *testing.T) {
	eng := newTestEngine(t)
	_, _, err := eng.RenderSystemTemplate("no_such_template", map[string]string{})
	expectErrIs(t, err, ErrUnknownTemplate)
}

func TestRender_RejectsUnknownDataKey(t *testing.T) {
	eng := newTestEngine(t)
	_, _, err := eng.RenderSystemTemplate("login", map[string]string{
		"login_link":  "https://app.example.com/login/abc123",
		"evil_field":  "x",
	})
	expectErrIs(t, err, ErrInvalidData)
}

func TestRender_RequiresLoginLink(t *testing.T) {
	eng := newTestEngine(t)
	_, _, err := eng.RenderSystemTemplate("login", map[string]string{})
	expectErrIs(t, err, ErrInvalidData)
}

func TestRender_RejectsNonHTTPSURL(t *testing.T) {
	eng := newTestEngine(t)
	_, _, err := eng.RenderSystemTemplate("login", map[string]string{
		"login_link": "javascript://alert(1)",
	})
	expectErrIs(t, err, ErrInvalidData)
}

func TestRender_Good(t *testing.T) {
	eng := newTestEngine(t)
	link := "https://app.example.com/login/abc123"
	htmlBody, env, err := eng.RenderSystemTemplate("login", map[string]string{
		"login_link": link,
	})
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	// Envelope is template-owned and correct.
	if env.FromName != "Socialroots" || env.FromAddress != "notification@groups.socialroots.io" {
		t.Errorf("bad From: %q <%s>", env.FromName, env.FromAddress)
	}
	if env.ReplyTo != "noreply@groups.socialroots.io" {
		t.Errorf("bad ReplyTo: %s", env.ReplyTo)
	}
	if env.Subject != "Login to Socialroots" {
		t.Errorf("bad subject: %s", env.Subject)
	}

	// The login URL appears 3 times: the confirm-button href, and the footer
	// "Link not working?" fallback renders it twice (anchor href + visible
	// text). All three derive from .Login.
	body := string(htmlBody)
	if !strings.Contains(body, `href="` + link + `"`) {
		t.Errorf("confirm button href missing %s", link)
	}
	if cnt := countOccurrences(body, link); cnt != 3 {
		t.Errorf("login link appears %d times, want 3 (button + footer href + footer text)", cnt)
	}

	// Container + title + preheader wired through.
	if !strings.Contains(body, "Welcome back to Socialroots!") {
		t.Errorf("EmailTitle missing from body")
	}
	if !strings.Contains(body, "Click to login via magic link") {
		t.Errorf("PreviewText missing from body")
	}
}

func countOccurrences(haystack, needle string) int {
	if len(needle) == 0 {
		return 0
	}
	replaced := strings.Replace(haystack, needle, "", -1)
	return (len(haystack) - len(replaced)) / len(needle)
}