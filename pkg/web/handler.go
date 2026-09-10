package web

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"log"

	"github.com/SocialRoots/sr-email/pkg/email"
	"github.com/SocialRoots/sr-email/pkg/mailer"
	"github.com/SocialRoots/sr-email/settings"
	"github.com/gin-gonic/gin"
)

// ginPayload mirrors MailGun form fields with Gin binding tags.
// Used by ShouldBind which handles both url-encoded and multipart.
// Worker code uses email.ParseRawPayload instead.
type ginPayload struct {
	Timestamp      string   `form:"timestamp"`
	Token          string   `form:"token"`
	Signature      string   `form:"signature"`
	Recipient      string   `form:"recipient"`
	Sender         string   `form:"sender"`
	From           string   `form:"from"`
	Subject        string   `form:"subject"`
	StrippedText   string   `form:"stripped-text"`
	StrippedHTML   string   `form:"stripped-html"`
	BodyHTML       []string `form:"body-html"`
	BodyPlain      string   `form:"body-plain"`
	MessageHeaders string   `form:"message-headers"`
}

func (s *server) handleInbound(c *gin.Context) {
	raw, err := io.ReadAll(c.Request.Body)
	if err != nil {
		log.Printf("[sr-email] failed to read body: %v", err)
		c.JSON(500, gin.H{"error": "failed to read request body"})
		return
	}
	c.Request.Body = io.NopCloser(bytes.NewReader(raw))

	var p ginPayload
	if err := c.ShouldBind(&p); err != nil {
		log.Printf("[sr-email] failed to parse form: %v", err)
		c.JSON(400, gin.H{"error": "invalid form data"})
		return
	}

	if !verifyMailgunSignature(p.Timestamp, p.Token, p.Signature) {
		log.Printf("[sr-email] HMAC verification failed (timestamp=%s)", p.Timestamp)
		c.JSON(401, gin.H{"error": "invalid signature"})
		return
	}

	if _, err := email.SaveToInbox(raw, p.Timestamp, p.Recipient); err != nil {
		log.Printf("[sr-email] failed to save to inbox: %v", err)
		c.JSON(500, gin.H{"error": "failed to store email"})
		return
	}

	log.Printf("[sr-email] queued for %s", email.ExtractNoteLink(p.Recipient))
	c.JSON(200, gin.H{"status": "queued"})
}

func verifyMailgunSignature(timestamp, token, signature string) bool {
	if settings.MailgunAPIKey == "" {
		log.Println("[sr-email] MAILGUN_API_KEY not set — skipping HMAC verification")
		return true
	}
	mac := hmac.New(sha256.New, []byte(settings.MailgunAPIKey))
	mac.Write([]byte(timestamp + token))
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signature))
}

// sendRequest is the wire contract for POST /email/send. Producers send the
// template name, recipients, and the data the template needs (see RS-USERS
// sendLoginEmail). The envelope is template-owned — nothing here can
// override From/ReplyTo/Subject.
type sendRequest struct {
	Template   string
	Recipients []string
	Data       map[string]string
}

// handleSend implements POST /email/send (internal-only, X-SR-Internal-Token).
// Renders the template and sends synchronously via the configured ESP
// (parity with RS-NOTES' mailer), then acknowledges. The whitelist gate and
// the data validation live in the mailer package; this handler only maps
// outcomes to status codes.
func (s *server) handleSend(c *gin.Context) {
	// Internal-only: constant-time token check. Fails closed when the
	// service is misconfigured — anonymous internal calls must never pass.
	if settings.InternalToken == "" {
		c.JSON(500, gin.H{"error": "SR_INTERNAL_TOKEN not configured"})
		return
	}
	got := c.GetHeader("X-SR-Internal-Token")
	if subtle.ConstantTimeCompare([]byte(got), []byte(settings.InternalToken)) != 1 {
		c.JSON(401, gin.H{"error": "invalid internal token"})
		return
	}

	var req sendRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": "invalid request body: " + err.Error()})
		return
	}

	// Build the engine lazily on first send so settings mutations in tests
	// are picked up per server instance.
	if s.mailEngine == nil {
		eng, eerr := mailer.NewEngine(settings.TemplatesDir)
		if eerr != nil {
			log.Printf("[sr-email] engine init failed: %v", eerr)
			c.JSON(500, gin.H{"error": "template engine unavailable"})
			return
		}
		s.mailEngine = eng
	}

	_, err := s.mailEngine.SendSystemEmail(req.Template, req.Recipients, req.Data)
	if err != nil {
		if errors.Is(err, mailer.ErrInvalidData) {
			c.JSON(400, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, mailer.ErrUnknownTemplate) {
			c.JSON(404, gin.H{"error": err.Error()})
			return
		}
		log.Printf("[sr-email] send failed: %v", err)
		c.JSON(500, gin.H{"error": "email delivery failed"})
		return
	}

	c.JSON(200, gin.H{"message": "email queued", "error": ""})
}