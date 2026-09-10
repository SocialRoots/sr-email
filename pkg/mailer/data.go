package mailer

import "html/template"

// SystemTemplateData is the data the container + system components render.
// Field names must match the .gohtml references (the container executes with
// this struct); the body render produces .Content, which the container embeds.
type SystemTemplateData struct {
	Content        template.HTML // rendered body, embedded via {{- .Content}}
	EmailTitle     string        // in-body <h3> heading (NOT the MIME subject)
	PreviewText    string        // hidden preview line at the top of the container
	ConfirmMessage string        // confirm-button label
	Login          string        // confirm-button + footer fallback href (wire key: login_link)
	IsSystem       bool          // footer picks the magic-link fallback line
}