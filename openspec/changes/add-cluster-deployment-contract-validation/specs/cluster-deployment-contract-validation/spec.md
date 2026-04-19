## ADDED Requirements

### Requirement: Control-plane SHALL expose a cluster deployment contract
The control-plane MUST expose an authenticated cluster deployment contract endpoint that summarizes whether a clustered indie deployment is supported and operationally healthy.

#### Scenario: Operator requests the cluster contract
- **WHEN** an authenticated operator queries the cluster deployment contract for a cluster
- **THEN** the control-plane SHALL return cluster-scoped contract status including node counts, stale/draining counts, supported-topology status, shared-state backend summary, coordination backend summary, config convergence, policy rollout convergence, and warnings

### Requirement: Cluster contract SHALL surface unsupported topology and node drift
The cluster deployment contract MUST preserve node-local topology support signals and MUST identify unsupported or mixed node topology as a blocking warning.

#### Scenario: One worker reports unsupported cluster topology
- **WHEN** at least one clustered worker reports a non-supported shared-state or coordination topology
- **THEN** the control-plane SHALL mark the cluster contract as not fully supported and SHALL identify the offending node or nodes in the contract details

### Requirement: Cluster contract SHALL validate rollout convergence
The cluster deployment contract MUST evaluate convergence of configuration rollout and policy rollout across the active worker set.

#### Scenario: Cluster has mixed config or policy state
- **WHEN** workers in the same cluster have mixed config coverage or mixed policy publish status/version
- **THEN** the contract SHALL report non-converged rollout state and SHALL expose the mismatched versions or statuses for operator review

### Requirement: Operators SHALL have dashboard and CLI access to the same contract
The control-plane dashboard and operator validation tooling MUST consume the same cluster deployment contract so UI and automation share one validation source of truth.

#### Scenario: Operator validates the cluster from dashboard or script
- **WHEN** an operator opens the control-plane cluster contract view or runs the cluster validation script against the control-plane
- **THEN** both workflows SHALL reflect the same contract status, warnings, and convergence signals
