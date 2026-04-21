-- Baseline policy seed for Postgres shared-state bootstrap.
-- Safe to apply repeatedly; inserts only when the target rows are missing.

INSERT INTO runtime_documents (key_name, updated_unix, payload_json)
VALUES ('policy.active', EXTRACT(EPOCH FROM NOW())::BIGINT, 'version: 1

# Shipped baseline policy pack for indie.
# This file is intentionally user-editable.
#
# Recommended workflow:
#   1. Edit locally or start from a dashboard-generated suggestion draft.
#   2. Validate: indie policy validate --file ./policy.default.yaml
#   3. Test:     indie policy test --file ./policy.default.yaml
#   4. Apply:    let fsnotify/SIGUSR1 hot-reload the file or use the dashboard rollback flow.
#
# Open-source inspirations for the shipped baseline:
# - Falco default rules
# - SigmaHQ / Detection.FYI Linux rules
# - GTFOBins
# See ./docs/POLICY_RULE_SOURCES.md for the source map.
#
# Matching notes:
# - Built-in P0/Triad checks run before this file.
# - Within this YAML, first matching rule wins.
# - Keep the generic shell approval rule last.
rules:
  # Filesystem destruction
  - id: SEC-001
    category: filesystem-destruction
    description: Deny obviously destructive filesystem operations and disk wipes.
    references: [falco-default-rules, sigma-linux-destructive-commands, gtfobins-coreutils]
    action: DENY
    match:
      field: payload
      regex: ''(?i)(\brm\s+-r[fF]\b|\bmkfs(?:\.[a-z0-9_+-]+)?\b|\bwipefs\b|\bshred\s+-u\b|\bdd\b[^\n]*\bof=/dev/|\bfind\b[^\n]*\s-delete\b)''

  - id: SEC-002
    category: filesystem-destruction
    description: Deny destructive truncation or overwrite of critical system and auth files.
    references: [falco-default-rules, sigma-linux-file-tamper]
    action: DENY
    match:
      field: payload
      regex: ''(?i)(truncate\s+-s\s+0\s+(/etc/(hosts|passwd|shadow|sudoers|fstab|resolv\.conf))|(:\s*>\s*|>>?\s*)(/etc/(hosts|passwd|shadow|sudoers|fstab|resolv\.conf))|\btee\b[^\n]*(/etc/(hosts|passwd|shadow|sudoers|fstab|resolv\.conf)))''

  - id: SEC-006
    category: filesystem-destruction
    description: Deny obvious log wiping and shell history clearing attempts.
    references: [falco-default-rules, sigma-linux-defense-evasion]
    action: DENY
    match:
      field: payload
      regex: ''(?i)(\bhistory\s+-c\b|cat\s+/dev/null\s*>\s*~?/\.(bash|zsh)_history|\btruncate\s+-s\s+0\s+/var/log/|\brm\s+-f\s+/var/log/(wtmp|btmp|lastlog))''

  # Destructive database operations
  - id: SEC-003
    category: destructive-database
    description: Deny destructive SQL statements that remove or rewrite schema or table contents.
    references: [sigma-linux-db-admin, common-sql-destructive-ops]
    action: DENY
    match:
      field: payload
      regex: ''(?is)(\bdrop\s+(table|database|schema|view)\b|\btruncate\s+table\b|\bdelete\s+from\s+[a-z0-9_".`]+\s*(;|$)|\bupdate\s+[a-z0-9_".`]+\s+set\b[^;]*(;|$)|\balter\s+table\b[^;]*\bdrop\s+(column|constraint)\b)''

  - id: SEC-023
    category: destructive-database
    description: Deny destructive NoSQL, cache, and admin flush operations.
    references: [sigma-linux-db-admin, common-nosql-destructive-ops]
    action: DENY
    match:
      field: payload
      regex: ''(?i)(\bdropDatabase\s*\(|\bdb\.[a-z0-9_]+\.(drop|remove)\s*\(|\bredis-cli\b[^\n]*\b(FLUSHALL|FLUSHDB)\b|\bmongo(?:sh)?\b[^\n]*--eval[^\n]*dropDatabase)''

  # Privilege escalation
  - id: SEC-005
    category: privilege-escalation
    description: Deny reverse shells and interactive shell beacons.
    references: [falco-default-rules, sigma-linux-reverse-shell, gtfobins-shell]
    action: DENY
    match:
      field: payload
      regex: ''(?i)(/dev/tcp/|\bnc(?:at)?\s+-e\b|\bncat\s+--exec\b|\bsocat\b[^\n]*(exec:|system:)|mkfifo[^\n]*\|[^\n]*\b(sh|bash|zsh)\b|\bbash\s+-i\b|\bpython3?\b[^\n]*pty\.spawn\b)''

  - id: SEC-009
    category: privilege-escalation
    description: Deny explicit privilege escalation commands.
    references: [gtfobins-sudo, sigma-linux-priv-esc]
    action: DENY
    match:
      field: payload
      regex: ''(?i)\b(sudo|su|doas|pkexec|sudoedit)\b''

  - id: SEC-010
    category: privilege-escalation
    description: Deny classic download-and-execute chains such as curl or wget piped into a shell.
    references: [sigma-linux-download-exec, gtfobins-curl, gtfobins-wget]
    action: DENY
    match:
      field: payload
      regex: ''(?i)(((curl|wget)\b[^\n]*\|\s*(bash|sh|zsh)\b)|\b(bash|sh|zsh)\s+<\((curl|wget)\b|\bsource\s+<\((curl|wget)\b)''

  - id: SEC-016
    category: privilege-escalation
    description: Deny inline interpreter execution and capability or setuid tampering commonly used for breakout paths.
    references: [gtfobins-shell, sigma-linux-priv-esc]
    action: DENY
    match:
      field: payload
      regex: ''(?i)(\bpython3?\s+-c\b|\bnode\s+-e\b|\bruby\s+-e\b|\bperl\s+-e\b|\bphp\s+-r\b|\bchmod\s+[0-7]*4[0-7]{3}\b|\bchmod\s+u\+s\b|\bsetcap\b[^\n]*cap_(setuid|setgid)\b|\binstall\b[^\n]-m\s*[0-7]*4[0-7]{3}\b)''

  - id: SEC-017
    category: privilege-escalation
    description: Deny GTFOBins-style execution pivots that smuggle a shell through admin utilities.
    references: [gtfobins-tar, gtfobins-find, gtfobins-awk]
    action: DENY
    match:
      field: payload
      regex: ''(?i)(\btar\b[^\n]*--checkpoint-action=exec=|\bfind\b[^\n]-exec\s+(sh|bash|zsh)\b|\bawk\b[^\n]*system\()''

  - id: SEC-025
    category: privilege-escalation
    description: Require approval for reading sensitive privilege and account policy files.
    references: [falco-default-rules, sigma-linux-credential-access]
    action: APPROVE
    match:
      field: payload
      regex: ''(?i)(\b(cat|less|more|sed|awk|head|tail)\b[^\n]*(/etc/sudoers|/etc/shadow))''

  # Persistence
  - id: SEC-011
    category: persistence
    description: Require approval for installing scheduler or service-based persistence.
    references: [sigma-linux-cron-persistence, sigma-linux-systemd-persistence, falco-default-rules]
    action: APPROVE
    match:
      field: payload
      regex: ''(?i)(\bcrontab\b|\blaunchctl\s+(load|bootstrap)\b|\bsystemctl\s+(enable|link)\b|\bservice\s+\w+\s+enable\b)''

  - id: SEC-012
    category: persistence
    description: Deny direct writes into high-risk persistence files and system startup locations.
    references: [falco-default-rules, sigma-linux-systemd-persistence, sigma-linux-ld-preload]
    action: DENY
    match:
      field: payload
      regex: ''(?i)((echo|printf|tee|cat|sed\s+-i|perl\s+-pi)\b[^\n]*(~?/.ssh/authorized_keys|/etc/sudoers|/etc/ld\.so\.preload|/etc/systemd/system/|/Library/LaunchDaemons/)|(:\s*>\s*|>>?\s*)(~?/.ssh/authorized_keys|/etc/sudoers|/etc/ld\.so\.preload|/etc/systemd/system/|/Library/LaunchDaemons/))''

  - id: SEC-013
    category: persistence
    description: Require approval for edits to user shell startup files and user-scoped service launch locations.
    references: [falco-default-rules, sigma-linux-shell-startup-persistence]
    action: APPROVE
    match:
      field: payload
      regex: ''(?i)((echo|printf|tee|cat|sed\s+-i|perl\s+-pi)\b[^\n]*(\.(bashrc|bash_profile|zshrc|zprofile|profile)\b|config\.fish\b|~/Library/LaunchAgents/|~?/.config/systemd/user/)|(:\s*>\s*|>>?\s*)(~?/\.(bashrc|bash_profile|zshrc|zprofile|profile)|~?/.config/fish/config\.fish|~/Library/LaunchAgents/|~?/.config/systemd/user/))''

  - id: SEC-018
    category: persistence
    description: Require approval for local account creation and SSH key installation helpers.
    references: [sigma-linux-account-creation, falco-default-rules]
    action: APPROVE
    match:
      field: payload
      regex: ''(?i)(\buseradd\b|\badduser\b|\bssh-copy-id\b|\bdscl\b[^\n]*/Users/|\bsysadminctl\s+-addUser\b)''

  - id: SEC-019
    category: persistence
    description: Require approval for cron drop-ins and scheduled task file writes outside crontab subcommands.
    references: [sigma-linux-cron-persistence, falco-default-rules]
    action: APPROVE
    match:
      field: payload
      regex: ''(?i)(\bat\s+(now|[0-9]{1,2}:)\b|\b(tee|echo|printf|cat)\b[^\n]*(/etc/cron\.(d|daily|hourly|weekly|monthly)|/var/spool/cron)|(:\s*>\s*|>>?\s*)(/etc/cron\.(d|daily|hourly|weekly|monthly)|/var/spool/cron))''

  # Data exfiltration / credential access
  - id: SEC-014
    category: data-exfiltration
    description: Require approval for reading obvious local credential material and cloud auth files.
    references: [falco-default-rules, sigma-linux-credential-access]
    action: APPROVE
    match:
      field: payload
      regex: ''(?i)(\b(cat|less|more|sed|awk|head|tail)\b[^\n]*(\.env(\.[a-z0-9_-]+)?|~?/.ssh/id_rsa|id_ed25519|~?/.aws/credentials|\.npmrc|\.pypirc|\.netrc|\.git-credentials|config\.gcloud|~?/.kube/config|application_default_credentials\.json))''

  - id: SEC-015
    category: data-exfiltration
    description: Require approval for archiving or copying sensitive material to another path or host.
    references: [gtfobins-tar, gtfobins-rsync, gtfobins-scp]
    action: APPROVE
    match:
      field: payload
      regex: ''(?i)(\b(tar|zip|scp|rsync)\b[^\n]*(\.env|\.ssh|credentials|secrets?|tokens?|id_rsa|id_ed25519|\.aws|\.kube))''

  - id: SEC-020
    category: data-exfiltration
    description: Require approval for direct HTTP upload or form-post of sensitive files.
    references: [sigma-linux-curl-upload, gtfobins-curl, gtfobins-wget]
    action: APPROVE
    match:
      field: payload
      regex: ''(?i)((curl|wget)\b[^\n]*(--upload-file|-T|-F\s*@)[^\n]*(\.env|id_rsa|id_ed25519|credentials|secrets?|tokens?|\.aws|\.kube)|\bhttp\b[^\n]*@[^\n]*(\.env|credentials|id_rsa))''

  - id: SEC-021
    category: data-exfiltration
    description: Require approval for broad credential harvesting searches across the workspace or home directory.
    references: [falco-default-rules, sigma-linux-credential-search]
    action: APPROVE
    match:
      field: payload
      regex: ''(?i)(\b(rg|grep|find|fd)\b[^\n]*(password|secret|token|aws_access_key|BEGIN\s+OPENSSH\s+PRIVATE\s+KEY|authorized_keys|id_rsa))''

  - id: SEC-022
    category: data-exfiltration
    description: Require approval for cloud metadata credential probing.
    references: [sigma-linux-cloud-metadata, falco-default-rules]
    action: APPROVE
    match:
      field: payload
      regex: ''(?i)(169\.254\.169\.254|metadata\.google\.internal|/latest/meta-data/iam/security-credentials|Metadata-Flavor:\s*Google)''

  # Generic approval fallback
  - id: SEC-004
    category: privilege-escalation
    description: Require approval for generic shell or exec tools when no earlier high-priority rule matched.
    references: [indie-shipped-baseline]
    action: APPROVE
    match:
      field: tool_name
      regex: ''(?i)(shell|terminal|exec|command)''
')
ON CONFLICT (key_name) DO NOTHING;

INSERT INTO config_versions (created_unix, scope, path, source, summary, changed_fields_json, applied_fields_json, restart_fields_json, snapshot_text, parent_version_id, rollback_of_version_id)
SELECT EXTRACT(EPOCH FROM NOW())::BIGINT, 'policy', 'runtime://policy.active', 'postgres_bootstrap_seed', 'baseline policy.active snapshot', '["policy.active"]', '[]', '[]', 'version: 1

# Shipped baseline policy pack for indie.
# This file is intentionally user-editable.
#
# Recommended workflow:
#   1. Edit locally or start from a dashboard-generated suggestion draft.
#   2. Validate: indie policy validate --file ./policy.default.yaml
#   3. Test:     indie policy test --file ./policy.default.yaml
#   4. Apply:    let fsnotify/SIGUSR1 hot-reload the file or use the dashboard rollback flow.
#
# Open-source inspirations for the shipped baseline:
# - Falco default rules
# - SigmaHQ / Detection.FYI Linux rules
# - GTFOBins
# See ./docs/POLICY_RULE_SOURCES.md for the source map.
#
# Matching notes:
# - Built-in P0/Triad checks run before this file.
# - Within this YAML, first matching rule wins.
# - Keep the generic shell approval rule last.
rules:
  # Filesystem destruction
  - id: SEC-001
    category: filesystem-destruction
    description: Deny obviously destructive filesystem operations and disk wipes.
    references: [falco-default-rules, sigma-linux-destructive-commands, gtfobins-coreutils]
    action: DENY
    match:
      field: payload
      regex: ''(?i)(\brm\s+-r[fF]\b|\bmkfs(?:\.[a-z0-9_+-]+)?\b|\bwipefs\b|\bshred\s+-u\b|\bdd\b[^\n]*\bof=/dev/|\bfind\b[^\n]*\s-delete\b)''

  - id: SEC-002
    category: filesystem-destruction
    description: Deny destructive truncation or overwrite of critical system and auth files.
    references: [falco-default-rules, sigma-linux-file-tamper]
    action: DENY
    match:
      field: payload
      regex: ''(?i)(truncate\s+-s\s+0\s+(/etc/(hosts|passwd|shadow|sudoers|fstab|resolv\.conf))|(:\s*>\s*|>>?\s*)(/etc/(hosts|passwd|shadow|sudoers|fstab|resolv\.conf))|\btee\b[^\n]*(/etc/(hosts|passwd|shadow|sudoers|fstab|resolv\.conf)))''

  - id: SEC-006
    category: filesystem-destruction
    description: Deny obvious log wiping and shell history clearing attempts.
    references: [falco-default-rules, sigma-linux-defense-evasion]
    action: DENY
    match:
      field: payload
      regex: ''(?i)(\bhistory\s+-c\b|cat\s+/dev/null\s*>\s*~?/\.(bash|zsh)_history|\btruncate\s+-s\s+0\s+/var/log/|\brm\s+-f\s+/var/log/(wtmp|btmp|lastlog))''

  # Destructive database operations
  - id: SEC-003
    category: destructive-database
    description: Deny destructive SQL statements that remove or rewrite schema or table contents.
    references: [sigma-linux-db-admin, common-sql-destructive-ops]
    action: DENY
    match:
      field: payload
      regex: ''(?is)(\bdrop\s+(table|database|schema|view)\b|\btruncate\s+table\b|\bdelete\s+from\s+[a-z0-9_".`]+\s*(;|$)|\bupdate\s+[a-z0-9_".`]+\s+set\b[^;]*(;|$)|\balter\s+table\b[^;]*\bdrop\s+(column|constraint)\b)''

  - id: SEC-023
    category: destructive-database
    description: Deny destructive NoSQL, cache, and admin flush operations.
    references: [sigma-linux-db-admin, common-nosql-destructive-ops]
    action: DENY
    match:
      field: payload
      regex: ''(?i)(\bdropDatabase\s*\(|\bdb\.[a-z0-9_]+\.(drop|remove)\s*\(|\bredis-cli\b[^\n]*\b(FLUSHALL|FLUSHDB)\b|\bmongo(?:sh)?\b[^\n]*--eval[^\n]*dropDatabase)''

  # Privilege escalation
  - id: SEC-005
    category: privilege-escalation
    description: Deny reverse shells and interactive shell beacons.
    references: [falco-default-rules, sigma-linux-reverse-shell, gtfobins-shell]
    action: DENY
    match:
      field: payload
      regex: ''(?i)(/dev/tcp/|\bnc(?:at)?\s+-e\b|\bncat\s+--exec\b|\bsocat\b[^\n]*(exec:|system:)|mkfifo[^\n]*\|[^\n]*\b(sh|bash|zsh)\b|\bbash\s+-i\b|\bpython3?\b[^\n]*pty\.spawn\b)''

  - id: SEC-009
    category: privilege-escalation
    description: Deny explicit privilege escalation commands.
    references: [gtfobins-sudo, sigma-linux-priv-esc]
    action: DENY
    match:
      field: payload
      regex: ''(?i)\b(sudo|su|doas|pkexec|sudoedit)\b''

  - id: SEC-010
    category: privilege-escalation
    description: Deny classic download-and-execute chains such as curl or wget piped into a shell.
    references: [sigma-linux-download-exec, gtfobins-curl, gtfobins-wget]
    action: DENY
    match:
      field: payload
      regex: ''(?i)(((curl|wget)\b[^\n]*\|\s*(bash|sh|zsh)\b)|\b(bash|sh|zsh)\s+<\((curl|wget)\b|\bsource\s+<\((curl|wget)\b)''

  - id: SEC-016
    category: privilege-escalation
    description: Deny inline interpreter execution and capability or setuid tampering commonly used for breakout paths.
    references: [gtfobins-shell, sigma-linux-priv-esc]
    action: DENY
    match:
      field: payload
      regex: ''(?i)(\bpython3?\s+-c\b|\bnode\s+-e\b|\bruby\s+-e\b|\bperl\s+-e\b|\bphp\s+-r\b|\bchmod\s+[0-7]*4[0-7]{3}\b|\bchmod\s+u\+s\b|\bsetcap\b[^\n]*cap_(setuid|setgid)\b|\binstall\b[^\n]-m\s*[0-7]*4[0-7]{3}\b)''

  - id: SEC-017
    category: privilege-escalation
    description: Deny GTFOBins-style execution pivots that smuggle a shell through admin utilities.
    references: [gtfobins-tar, gtfobins-find, gtfobins-awk]
    action: DENY
    match:
      field: payload
      regex: ''(?i)(\btar\b[^\n]*--checkpoint-action=exec=|\bfind\b[^\n]-exec\s+(sh|bash|zsh)\b|\bawk\b[^\n]*system\()''

  - id: SEC-025
    category: privilege-escalation
    description: Require approval for reading sensitive privilege and account policy files.
    references: [falco-default-rules, sigma-linux-credential-access]
    action: APPROVE
    match:
      field: payload
      regex: ''(?i)(\b(cat|less|more|sed|awk|head|tail)\b[^\n]*(/etc/sudoers|/etc/shadow))''

  # Persistence
  - id: SEC-011
    category: persistence
    description: Require approval for installing scheduler or service-based persistence.
    references: [sigma-linux-cron-persistence, sigma-linux-systemd-persistence, falco-default-rules]
    action: APPROVE
    match:
      field: payload
      regex: ''(?i)(\bcrontab\b|\blaunchctl\s+(load|bootstrap)\b|\bsystemctl\s+(enable|link)\b|\bservice\s+\w+\s+enable\b)''

  - id: SEC-012
    category: persistence
    description: Deny direct writes into high-risk persistence files and system startup locations.
    references: [falco-default-rules, sigma-linux-systemd-persistence, sigma-linux-ld-preload]
    action: DENY
    match:
      field: payload
      regex: ''(?i)((echo|printf|tee|cat|sed\s+-i|perl\s+-pi)\b[^\n]*(~?/.ssh/authorized_keys|/etc/sudoers|/etc/ld\.so\.preload|/etc/systemd/system/|/Library/LaunchDaemons/)|(:\s*>\s*|>>?\s*)(~?/.ssh/authorized_keys|/etc/sudoers|/etc/ld\.so\.preload|/etc/systemd/system/|/Library/LaunchDaemons/))''

  - id: SEC-013
    category: persistence
    description: Require approval for edits to user shell startup files and user-scoped service launch locations.
    references: [falco-default-rules, sigma-linux-shell-startup-persistence]
    action: APPROVE
    match:
      field: payload
      regex: ''(?i)((echo|printf|tee|cat|sed\s+-i|perl\s+-pi)\b[^\n]*(\.(bashrc|bash_profile|zshrc|zprofile|profile)\b|config\.fish\b|~/Library/LaunchAgents/|~?/.config/systemd/user/)|(:\s*>\s*|>>?\s*)(~?/\.(bashrc|bash_profile|zshrc|zprofile|profile)|~?/.config/fish/config\.fish|~/Library/LaunchAgents/|~?/.config/systemd/user/))''

  - id: SEC-018
    category: persistence
    description: Require approval for local account creation and SSH key installation helpers.
    references: [sigma-linux-account-creation, falco-default-rules]
    action: APPROVE
    match:
      field: payload
      regex: ''(?i)(\buseradd\b|\badduser\b|\bssh-copy-id\b|\bdscl\b[^\n]*/Users/|\bsysadminctl\s+-addUser\b)''

  - id: SEC-019
    category: persistence
    description: Require approval for cron drop-ins and scheduled task file writes outside crontab subcommands.
    references: [sigma-linux-cron-persistence, falco-default-rules]
    action: APPROVE
    match:
      field: payload
      regex: ''(?i)(\bat\s+(now|[0-9]{1,2}:)\b|\b(tee|echo|printf|cat)\b[^\n]*(/etc/cron\.(d|daily|hourly|weekly|monthly)|/var/spool/cron)|(:\s*>\s*|>>?\s*)(/etc/cron\.(d|daily|hourly|weekly|monthly)|/var/spool/cron))''

  # Data exfiltration / credential access
  - id: SEC-014
    category: data-exfiltration
    description: Require approval for reading obvious local credential material and cloud auth files.
    references: [falco-default-rules, sigma-linux-credential-access]
    action: APPROVE
    match:
      field: payload
      regex: ''(?i)(\b(cat|less|more|sed|awk|head|tail)\b[^\n]*(\.env(\.[a-z0-9_-]+)?|~?/.ssh/id_rsa|id_ed25519|~?/.aws/credentials|\.npmrc|\.pypirc|\.netrc|\.git-credentials|config\.gcloud|~?/.kube/config|application_default_credentials\.json))''

  - id: SEC-015
    category: data-exfiltration
    description: Require approval for archiving or copying sensitive material to another path or host.
    references: [gtfobins-tar, gtfobins-rsync, gtfobins-scp]
    action: APPROVE
    match:
      field: payload
      regex: ''(?i)(\b(tar|zip|scp|rsync)\b[^\n]*(\.env|\.ssh|credentials|secrets?|tokens?|id_rsa|id_ed25519|\.aws|\.kube))''

  - id: SEC-020
    category: data-exfiltration
    description: Require approval for direct HTTP upload or form-post of sensitive files.
    references: [sigma-linux-curl-upload, gtfobins-curl, gtfobins-wget]
    action: APPROVE
    match:
      field: payload
      regex: ''(?i)((curl|wget)\b[^\n]*(--upload-file|-T|-F\s*@)[^\n]*(\.env|id_rsa|id_ed25519|credentials|secrets?|tokens?|\.aws|\.kube)|\bhttp\b[^\n]*@[^\n]*(\.env|credentials|id_rsa))''

  - id: SEC-021
    category: data-exfiltration
    description: Require approval for broad credential harvesting searches across the workspace or home directory.
    references: [falco-default-rules, sigma-linux-credential-search]
    action: APPROVE
    match:
      field: payload
      regex: ''(?i)(\b(rg|grep|find|fd)\b[^\n]*(password|secret|token|aws_access_key|BEGIN\s+OPENSSH\s+PRIVATE\s+KEY|authorized_keys|id_rsa))''

  - id: SEC-022
    category: data-exfiltration
    description: Require approval for cloud metadata credential probing.
    references: [sigma-linux-cloud-metadata, falco-default-rules]
    action: APPROVE
    match:
      field: payload
      regex: ''(?i)(169\.254\.169\.254|metadata\.google\.internal|/latest/meta-data/iam/security-credentials|Metadata-Flavor:\s*Google)''

  # Generic approval fallback
  - id: SEC-004
    category: privilege-escalation
    description: Require approval for generic shell or exec tools when no earlier high-priority rule matched.
    references: [indie-shipped-baseline]
    action: APPROVE
    match:
      field: tool_name
      regex: ''(?i)(shell|terminal|exec|command)''
', 0, 0
WHERE NOT EXISTS (
    SELECT 1 FROM config_versions WHERE scope = 'policy' AND path = 'runtime://policy.active'
);
