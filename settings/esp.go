package settings

import "os"

// Outbound SMTP (ESP) configuration. Var names mirror RS-NOTES' mailer so the
// shared docker-compose env block can feed both modules while the mailer
// migrates template by template. Once RS-NOTES is retired these can be
// renamed to SMTP_* without touching producers.
var ESPAddress = os.Getenv("MAILGUN_ADDRESS")
var ESPUsername = os.Getenv("MAILGUN_USERNAME")
var ESPPassword = os.Getenv("MAILGUN_PASSWORD")
var ESPHost = os.Getenv("MAILGUN_HOST")

// EmailWhitelist gates outbound in development only (comma-separated emails
// or *@domain patterns). Empty whitelist blocks all sends in development.
var EmailWhitelist = os.Getenv("EMAIL_WHITELIST")

// TemplatesDir is the root of the email template tree. It is resolved
// explicitly (env or default), never from process CWD at render time.
var TemplatesDir = func() string {
	if d := os.Getenv("TEMPLATES_DIR"); d != "" {
		return d
	}
	return "./templates"
}()