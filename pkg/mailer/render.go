package mailer

import (
	"bytes"
	"errors"
	"fmt"
	"html"
	"html/template"
	"net/url"
	"path/filepath"
	"strings"
)

// ErrUnknownTemplate is returned when the producer asks for a template name
// that is not in the registry. The handler maps this to 404.
var ErrUnknownTemplate = errors.New("unknown template")

// ErrInvalidData is returned when the producer's payload fails validation
// (unknown data keys, missing/invalid login_link, no recipients). The handler
// maps this to 400.
var ErrInvalidData = errors.New("invalid email data")

// Engine renders system templates. It parses the container set (shared by all
// system templates) and one body set per registered template at construction,
// so renders never touch the filesystem or the process CWD.
type Engine struct {
	holder *template.Template // container + shared components
	bodies map[string]*template.Template
}

// NewEngine parses all registered templates once. It fails fast on any
// missing/malformed template so misconfiguration surfaces at startup.
func NewEngine(root string) (*Engine, error) {
	containerFiles := []string{
		filepath.Join(root, "email_container.gohtml"),
		filepath.Join(root, "components", "header.gohtml"),
		filepath.Join(root, "components", "email_title.gohtml"),
		filepath.Join(root, "components", "footer-new-block.gohtml"),
	}
	holder, err := template.ParseFiles(containerFiles...)
	if err != nil {
		return nil, fmt.Errorf("parse container templates: %w", err)
	}

	e := &Engine{holder: holder, bodies: map[string]*template.Template{}}
	for name, spec := range templateSpecs {
		// Join every file (leaf + components) against the templates root.
		// Earlier versions splatted spec.Components raw, which produced
		// cwd-relative paths like "components/confirm.gohtml" and failed
		// whenever cwd != the templates root.
		files := []string{filepath.Join(root, spec.BodyTemplate)}
		for _, c := range spec.Components {
			files = append(files, filepath.Join(root, c))
		}
		body, err := template.ParseFiles(files...)
		if err != nil {
			return nil, fmt.Errorf("parse body template %q: %w", name, err)
		}
		e.bodies[name] = body
	}
	return e, nil
}

// RenderSystemTemplate renders one system template with the given payload.
// data is validated against the spec's DataKeys allow-list before rendering;
// the returned envelope is template-owned and must not be overridden by the
// producer.
func (e *Engine) RenderSystemTemplate(name string, data map[string]string) (template.HTML, EmailEnvelope, error) {
	spec, ok := templateSpecs[name]
	if !ok {
		return "", EmailEnvelope{}, fmt.Errorf("%w: %q", ErrUnknownTemplate, name)
	}
	if err := validateData(spec, data); err != nil {
		return "", EmailEnvelope{}, err
	}

	td := SystemTemplateData{
		EmailTitle:     spec.EmailTitle,
		PreviewText:    html.EscapeString(spec.PreviewText),
		ConfirmMessage: spec.ConfirmMessage,
		Login:          data["login_link"],
		IsSystem:       true,
	}

	// Stage 1: body (leaf + its components) -> .Content
	var b1 bytes.Buffer
	if err := e.bodies[name].Execute(&b1, td); err != nil {
		return "", EmailEnvelope{}, fmt.Errorf("render body %q: %w", name, err)
	}
	td.Content = template.HTML(b1.String())

	// Stage 2: container + shared components around .Content
	var b2 bytes.Buffer
	if err := e.holder.Execute(&b2, td); err != nil {
		return "", EmailEnvelope{}, fmt.Errorf("render container for %q: %w", name, err)
	}
	return template.HTML(b2.String()), spec.Envelope, nil
}

// validateData enforces the DataKeys allow-list: reject unknown keys, and
// require a non-empty absolute http(s) URL for data["login_link"] (the only
// link-bearing key today). This is what kills an open-redirect-by-email.
func validateData(spec TemplateSpec, data map[string]string) error {
	for k := range data {
		if !contains(spec.DataKeys, k) {
			return fmt.Errorf("%w: unexpected data key %q (allowed: %v)", ErrInvalidData, k, spec.DataKeys)
		}
	}
	if link := data["login_link"]; strings.TrimSpace(link) == "" {
		return fmt.Errorf("%w: data.login_link is required", ErrInvalidData)
	} else {
		u, err := url.Parse(link)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("%w: data.login_link must be an absolute http(s) URL, got %q", ErrInvalidData, link)
		}
	}
	return nil
}

func contains(haystack []string, needle string) bool {
	for _, s := range haystack {
		if s == needle {
			return true
		}
	}
	return false
}