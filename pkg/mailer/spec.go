// Package mailer renders and sends outbound email. Templates are owned here:
// producers supply {template, to, data} and get back a fully-rendered,
// template-branded message. The envelope (From/ReplyTo/Subject) is part of the
// template spec, so producers can never spoof branding.
package mailer

import (
	"fmt"
)

// EmailEnvelope is the fixed, template-owned SMTP envelope. Producers never
// supply these fields; they are part of the template's identity.
type EmailEnvelope struct {
	FromName    string
	FromAddress string
	ReplyTo     string
	Subject     string
}

// From renders the display-name form expected by the SMTP client.
func (e EmailEnvelope) From() string {
	if e.FromName == "" {
		return e.FromAddress
	}
	return fmt.Sprintf("%s <%s>", e.FromName, e.FromAddress)
}

// TemplateSpec ties a template name (the public wire value) to its render
// file, components, envelope, and the payload keys the producer may send.
type TemplateSpec struct {
	Envelope       EmailEnvelope
	BodyTemplate   string   // path relative to the templates root
	Components     []string // additional components parsed alongside the body (e.g. confirm-button)
	DataKeys       []string // allow-list: payload keys the producer MAY send
	EmailTitle     string   // in-body <h3> heading (NOT the MIME subject)
	PreviewText    string   // hidden preview line at the top of the container
	ConfirmMessage string   // confirm-button label
}

// templateSpecs is the registry. The map key is the public wire value for
// template. Unknown names get a 404 from the handler; each spec owns its
// envelope and copy, so producers only pick a name.
var templateSpecs = map[string]TemplateSpec{
	"login": {
		Envelope: EmailEnvelope{
			FromName:    "Socialroots",
			FromAddress: "notification@groups.socialroots.io",
			ReplyTo:     "noreply@groups.socialroots.io",
			Subject:     "Login to Socialroots",
		},
		BodyTemplate:   "system/login.gohtml",
		Components:     []string{"components/confirm.gohtml"},
		DataKeys:       []string{"login_link"},
		EmailTitle:     "Welcome back to Socialroots!",
		PreviewText:    "Click to login via magic link",
		ConfirmMessage: "Click here to login",
	},
}

// GetSpec returns the spec for a template name.
func GetSpec(name string) (TemplateSpec, bool) {
	spec, ok := templateSpecs[name]
	return spec, ok
}