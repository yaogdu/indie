## ADDED Requirements

### Requirement: Performance baseline command
The repository MUST provide `make perf-baseline` as the canonical entry point for sidecar hardening benchmark collection.

#### Scenario: Run the baseline command
- **WHEN** an operator runs `make perf-baseline`
- **THEN** the repository SHALL execute the documented benchmark flow and emit a baseline report artifact

### Requirement: Baseline report covers required sidecar metrics
The baseline report MUST include measured values for P0 intercept latency, Triad scoring latency, memory footprint, concurrent session support, and audit write latency.

#### Scenario: Inspect generated baseline report
- **WHEN** a baseline report is generated
- **THEN** it SHALL include each required metric, the current measured value, and the target threshold

### Requirement: Baseline results are documented for regression review
The repository MUST preserve performance baseline expectations in checked-in documentation.

#### Scenario: Review the performance baseline document
- **WHEN** an engineer opens the baseline documentation
- **THEN** the document SHALL explain the command, environment expectations, target thresholds, and report format
