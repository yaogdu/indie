# sse-code-admission-control Specification

## Purpose
TBD - created by archiving change expand-indie-to-v1-v3-gateway. Update Purpose after archive.
## Requirements
### Requirement: Incremental SSE Parsing
The system SHALL parse `text/event-stream` incrementally and MUST correctly handle payload fragmentation across network chunks.

#### Scenario: Fragmented event payload
- **WHEN** one logical SSE `data` payload is split across multiple TCP chunks
- **THEN** the parser MUST reconstruct the full payload before emitting analysis input

#### Scenario: Non-data SSE event
- **WHEN** the parser receives keepalive or comment SSE lines
- **THEN** those lines MUST NOT trigger analyzer execution

### Requirement: Buffered Analysis Trigger
The system MUST maintain a bounded ring buffer for captured stream content and SHALL trigger analysis on buffer threshold or stream stop signal.

#### Scenario: Buffer threshold reached
- **WHEN** captured stream text reaches configured threshold
- **THEN** the analyzer MUST be triggered asynchronously with current buffered content

#### Scenario: Stop signal received
- **WHEN** the stream emits a stop/completion signal before threshold
- **THEN** the analyzer MUST run once on the remaining buffered content

### Requirement: Rule-Driven Admission Decision
The analyzer MUST evaluate configured rules for generated code and SHALL return `ALLOW`, `ALERT`, or `DENY` actions.

#### Scenario: Hard deny rule matched
- **WHEN** generated content matches a deny-level rule
- **THEN** the system MUST block subsequent sensitive actions in the same session

#### Scenario: Alert-only rule matched
- **WHEN** generated content matches an alert-level rule
- **THEN** the system SHALL keep request flow alive and emit a semantic alert record

### Requirement: Non-Blocking Runtime Path
SSE analysis MUST NOT block the core forwarding loop beyond configured latency budget.

#### Scenario: Analyzer timeout
- **WHEN** analysis exceeds configured timeout
- **THEN** the system MUST fallback according to fail strategy and emit timeout audit metadata

### Requirement: Triad Signal Emission
SSE analyzer outputs MUST emit normalized risk signals that can be consumed by session-level triad evaluation.

#### Scenario: Exploit primitive detected in generated content
- **WHEN** SSE analyzer detects high-confidence exploit primitive patterns in generated output
- **THEN** the analyzer MUST emit a session-scoped `A-dimension` risk signal with timestamp for triad association

