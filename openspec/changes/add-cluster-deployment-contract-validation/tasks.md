## 1. Contract Data Model and Aggregation

- [x] 1.1 Extend clustered worker registration/config-version data so control-plane can see topology support signals and config node coverage
- [x] 1.2 Implement control-plane cluster contract aggregation logic and authenticated API response model
- [x] 1.3 Add targeted backend tests for unsupported topology, stale-node handling, config convergence, and policy rollout convergence

## 2. Operator Surfaces

- [x] 2.1 Add a dedicated cluster contract view to the control-plane dashboard with summary cards, warnings, and per-node drill-down
- [x] 2.2 Upgrade `scripts/check_cluster_support.sh` to validate the control-plane cluster contract endpoint and convergence thresholds
- [x] 2.3 Add tests for dashboard rendering and script-facing API behavior

## 3. Documentation and Verification

- [x] 3.1 Update roadmap and cluster deployment docs to mark the deployment-contract milestone as implemented and explain the new validation flow
- [x] 3.2 Run targeted and broader Go test coverage for the milestone
- [x] 3.3 Mark the OpenSpec change tasks complete after implementation verification
