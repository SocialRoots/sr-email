# AGENTS.md

Guidance for working in the SR-EMAIL module. Read `../../AGENTS.md` (repo root)
first for cross-cutting conventions (OpenAPI-first, security, issue format).

## What this module is

- **Inbound**: Mailgun webhook `POST /api/email/inbound` → `pkg/email/` parses,
  stores to disk, cron `worker` forwards replies to RS-RESPONSES.
- **Outbound**: internal `POST /email/send` → `pkg/mailer/` renders a
  template-owned email and sends via SMTP. This is the consolidation target:
  RS-NOTES `pkg/mailer` is being migrated here template by template.

Outbound is newer and carries the invariants below. When in doubt, keep parity
with RS-NOTES' mailer and flag the difference.

## Template ownership (the core invariant)

Producers call `/email/send` with **only**:

```json
{ "template": "login", "recipients": ["user@example.com"], "data": { "login_link": "https://..." } }
```

The **envelope (From/ReplyTo/Subject) lives in `pkg/mailer/spec.go`**, in the
template's `TemplateSpec`. Producers can never override branding — this is the
anti-spoofing contract. Do not add envelope fields to the wire request.

## The engine (`pkg/mailer/`)

- `spec.go` — the registry: one `TemplateSpec` row per email type. This is the
  single place that maps template name → body file, components, envelope,
  allowed data keys, in-body title/preview/confirm label.
- `data.go` — `SystemTemplateData`, the lean struct the container renders.
- `render.go` — parses all templates **once at startup** (`NewEngine`). Two
  nested stages: body → `.Content`, then container. Never touches the FS or
  process CWD at render time; template root comes from `settings.TemplatesDir`
  (`TEMPLATES_DIR` env, default `./templates`).
- `send.go` — whitelist gate (dev only) + SMTP via the vendored
  `jordan-wright/email` lib (pinned `+incompatible` — this is normal vendoring,
  never silent-upgrade it).

**Adding a template** = new spec row + `.gohtml` files under `templates/` +
(if it needs a new component) the component file listed in the row. No engine
changes. Field names in `SystemTemplateData` must match the `.gohtml`
references exactly (we renamed `MagicLink` → `Login`).

## Security rules

- `/email/send` is **internal-only**: constant-time `X-SR-Internal-Token`
  check, fails closed (500) when the service-side env is unset.
- `data` is validated against the spec's `DataKeys` allow-list; unknown keys → 400.
- `login_link` must be a non-empty absolute `http(s)` URL — this is what kills
  open-redirect-by-email. Keep the check in `render.go:validateData`.
- Errors map: unknown template → 404, invalid data → 400, engine init failure → 500.

## Testing

Run tests via **`scripts/test.sh`**, never bare `go test` — the script sources
`.env.test` and exports `TEMPLATES_DIR` as an absolute module-root path
(bare `go test` runs from the package dir and template resolution breaks).

- SMTP integration uses **mailpit** (dev compose overlay service name `mailhog`,
  SMTP `localhost:1025`, API `localhost:8025`). Guards: `skipIfNoMailpit`
  skips cleanly, `clearMailpit` runs at test start **and** end.
- File naming follows the surface: `inbound_test.go`, `send_test.go`;
  shared helpers in `helpers_test.go` per package (`pkg/web`, `pkg/mailer`).
- The real delivery test is `pkg/mailer/send_test.go::TestSendSystemEmail_Delivers`
  (renders, sends to mailpit, fetches the message back and asserts envelope +
  body). If it starts failing, suspect the mailpit JSON shape — `To`/`From`
  are objects (`{Name, Address}`), not strings.

## Template file conventions

- `templates/email_container.gohtml` + `templates/components/` are shared
  chrome; `templates/system/<type>.gohtml` is the per-type leaf.
- The `&nbsp;&zwnj;` block is **preheader padding** (mail-client preview
  hack) — keep verbatim, never "tidy" it.
- `login.gohtml` renders `{{template "confirm-button" .}}`; the container
  renders `{{template "email-title" .}}` and `{{template "footer-new-block" .}}`.

## Migration state (don't break the other side)

Only `login` has moved. RS-NOTES still serves `registration`, `group_*`,
`summary_*` via `/note/template/send-system-mail`. Migrate **one at a time**:
copy the leaf + components into SR-EMAIL, add the spec row, switch the producer,
then remove from RS-NOTES. `group_note_reply_mention` in RS-NOTES renders
empty (dead path) — **drop it, don't port it**.

## Known gap (open before prod outbound)

The compose `sr-email` env block does not yet pass the ESP vars
(`MAILGUN_ADDRESS/USERNAME/PASSWORD/HOST`) or `EMAIL_WHITELIST` — outbound
would try to send with an empty relay address. Fix the compose env before
relying on `/email/send` outside docker-compose.dev.yml.