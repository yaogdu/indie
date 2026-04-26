# Contributing

## Ground Rules

- Keep public docs aligned with the current stable product surface.
- Do not commit local runtime artifacts, local databases, generated tokens, or private certificates.
- Prefer relative paths in tracked configuration and release assets.
- Treat `base_url` and `explicit_proxy` as the public stable ingress paths for `0.1.x`.

## Development Flow

1. Create a focused branch.
2. Make the smallest coherent change that solves one problem.
3. Update docs when behavior, defaults, or operator workflows change.
4. Run validation before asking for review.

## Validation

Recommended minimum:

```bash
make test
make check-docs
```

For release-oriented changes:

```bash
make check-release
```

If your change touches dashboard/runtime/config governance paths, also run the most relevant walkthrough or scenario scripts.

## Repository Hygiene

Before opening a PR:

- check `git status --short`
- confirm no `.indie*`, `audit.db*`, private certs, or local tokens are tracked
- confirm no local absolute paths remain in tracked docs, configs, or scripts
- confirm examples use placeholders, not live credentials

## Documentation Expectations

Update the relevant public docs when you change:

- operator entry paths
- dashboard behavior
- config ownership between YAML and DB-backed runtime docs
- release or deployment guidance

Primary docs:

- [README.md](README.md)
- [USAGE.md](USAGE.md)
- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)
- [docs/OPERATIONS.md](docs/OPERATIONS.md)

## Security Expectations

- Never paste real secrets into tests, docs, seed scripts, or screenshots.
- Use obviously fake placeholders for API keys and tokens.
- Prefer private vulnerability reporting for security issues. See [SECURITY.md](SECURITY.md).

## Code of Conduct

By participating in this project, you agree to follow [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md).
