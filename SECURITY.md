# Security Policy

## Supported versions
Security fixes are provided for the latest released minor version.

## Reporting a vulnerability
**Please do not open a public issue for security problems.**

Use GitHub's private reporting: **Security → Report a vulnerability** on this
repository, or email **security@mrmhthegreat.example** (replace with your address).

Include the affected version, a description, reproduction steps and the impact.
You can expect an acknowledgement within 3 working days and a status update
within 10 working days. We credit reporters in the release notes unless you
prefer to stay anonymous.

## Scope
This policy covers the generator (`cmd/generator`), the web server
(`cmd/server`) and the templates in `templates/`. Generated projects are your
code, but if a template produces insecure output (for example weak defaults),
that is in scope — please report it.

## Our practices
`govulncheck`, CodeQL and dependency review run on every pull request and on a
weekly schedule; Dependabot keeps Go modules and GitHub Actions up to date.
