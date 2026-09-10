package mailer

import (
	"fmt"
	"log"
	"net/smtp"
	"strings"

	"github.com/SocialRoots/sr-email/settings"
	"github.com/jordan-wright/email"
)

// SendSystemEmail renders the system template for name and sends it via the
// configured ESP. Returns the composed message so callers can observe what
// was sent. A whitelist-blocked recipient in development is skipped silently
// (returns nil error), matching RS-NOTES' mailer behavior.
func (e *Engine) SendSystemEmail(name string, to []string, data map[string]string) (*email.Email, error) {
	htmlBody, env, err := e.RenderSystemTemplate(name, data)
	if err != nil {
		return nil, err
	}
	if len(to) == 0 {
		return nil, fmt.Errorf("%w: at least one recipient is required", ErrInvalidData)
	}

	msg := &email.Email{
		From:    env.From(),
		To:      to,
		ReplyTo: []string{env.ReplyTo},
		Subject: env.Subject,
		HTML:    []byte(htmlBody),
	}

	// Whitelist gate BEFORE touching SMTP: a blocked dev send is a no-op.
	for _, recipient := range to {
		if !isEmailWhitelisted(recipient) {
			log.Printf("[sr-email] skipping email to %s (not whitelisted in development)\n", recipient)
			return msg, nil
		}
	}

	// Auth for Mailgun/SendGrid-style relays; nil for local (mailpit) relays.
	var auth smtp.Auth
	if settings.ESPUsername != "" && settings.ESPPassword != "" {
		auth = smtp.PlainAuth("", settings.ESPUsername, settings.ESPPassword, settings.ESPHost)
	}

	if err := msg.Send(settings.ESPAddress, auth); err != nil {
		return msg, fmt.Errorf("smtp send: %w", err)
	}
	return msg, nil
}

// isEmailWhitelisted returns true when recipient may receive email. In
// production everything is allowed; in development the whitelist gates sends
// (comma-separated exact addresses or "*@domain" patterns). An empty
// whitelist blocks all development sends.
func isEmailWhitelisted(recipientEmail string) bool {
	if settings.Env != "development" {
		return true
	}
	whitelist := settings.EmailWhitelist
	if strings.TrimSpace(whitelist) == "" {
		log.Printf("[sr-email] email blocked (dev, no whitelist) to %s\n", recipientEmail)
		return false
	}
	for _, pattern := range strings.Split(whitelist, ",") {
		pattern = strings.TrimSpace(pattern)
		if pattern == strings.TrimSpace(recipientEmail) {
			return true
		}
		if strings.HasPrefix(pattern, "*@") {
			domain := strings.TrimPrefix(pattern, "*@")
			if strings.HasSuffix(recipientEmail, "@"+domain) {
				return true
			}
		}
	}
	log.Printf("[sr-email] email blocked (dev whitelist) to %s\n", recipientEmail)
	return false
}