## 1. Coordinator HA Presence

- [x] 1.1 Extend `internal/clusterstate/coordination.go` with control-plane instance/session presence operations and memory/Redis implementations plus tests
- [x] 1.2 Wire control-plane bootstrap/config to open a coordinator, derive an instance identifier, and pass HA options into `internal/cp.Server`
- [x] 1.3 Add leader-lease management and presence heartbeats to the control-plane server lifecycle

## 2. Cross-Instance Publish and Write Gating

- [x] 2.1 Register/unregister control-link session ownership through the coordinator and keep local session state in sync
- [x] 2.2 Gate mutating control-plane APIs on leader status with explicit non-leader responses
- [x] 2.3 Extend policy publish to queue remote deliveries through coordinator fanout and update persisted delivery state from the owning instance
- [x] 2.4 Add backend tests for leader gating, remote publish handoff, and shared session ownership behavior

## 3. Operator Surface and Docs

- [x] 3.1 Add authenticated control-plane HA API response models plus a dashboard view for instance inventory, leader status, session totals, and warnings
- [x] 3.2 Update control-plane and roadmap documentation to describe the HA deployment contract and prerequisites
- [x] 3.3 Run targeted and full verification, then mark the OpenSpec tasks complete
