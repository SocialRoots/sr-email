#!/bin/bash
set -e

script_path=$(realpath $0)
scripts_dir=$(dirname ${script_path})
module_dir=$(dirname ${scripts_dir})

# Load env vars from .env.test
set -a && source "$module_dir/.env.test" && set +a

# Template root for the mailer engine. Tests must not depend on the process
# cwd (go test runs from each package dir), so hand the engine an absolute
# path via the same TEMPLATES_DIR the runtime uses (settings.TemplatesDir).
export TEMPLATES_DIR="$module_dir/templates"

# --- Dev mailpit ---
# Tests that exercise real SMTP delivery require the mailpit container from
# sr-server docker-compose.dev.yml (SMTP localhost:1025, API localhost:8025).
# Tests skip gracefully when it is not reachable (see pkg/mailer/mailpit_test.go).

# --- Run tests ---
# -count=1 disables Go's test result caching to force a fresh run every time.
# -p 1 serializes package test binaries; they share the module env + any
# external test services, and parallel binaries would race on that state.
# (Convention established in RS-USERS/scripts/test.sh.)
cd "$module_dir"
go test -count=1 -p 1 ./... -v $1