# Security Policy

## Supported Versions

The current public line is `0.1.x`.

Security fixes are expected to land on the latest public `0.1.x` release line first.

## Reporting a Vulnerability

Do not post unredacted exploit details, private keys, live credentials, or sensitive logs in a public issue.

Preferred path:

1. Use the hosting platform's private vulnerability reporting or security advisory feature if it is available.
2. If that feature is not available, open a minimal public issue asking for a private contact channel.
3. In that public issue, do not include proof-of-concept payloads, secrets, customer data, or step-by-step exploit instructions.

Please include:

- affected version or commit
- deployment shape: single-node or cluster
- ingress mode involved: `base_url` or `explicit_proxy`
- reproduction conditions
- expected impact
- any mitigation you already tested

## Response Expectations

- Initial triage target: within 5 business days
- If confirmed, remediation priority is based on impact, exploitability, and whether secrets or tenant boundaries are involved

## Scope Notes

Particularly sensitive areas in this project include:

- ingress admission and credential ownership
- policy evaluation and approval bypass
- upstream routing and tenant isolation
- audit and cost attribution integrity
- dashboard authentication and bootstrap flows
- CA material, token files, and runtime exports

## Operational Hygiene

Before publishing logs, configs, or screenshots from a local environment:

- remove local absolute paths
- remove runtime token files and fingerprints
- remove real upstream hostnames that are not part of the public docs
- rotate any credential that may have been exposed
