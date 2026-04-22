## 1. Config Governance Backend

- [x] 1.1 Add control-plane settings schema, snapshot, patch, and classification helpers for the allowlisted config fields
- [x] 1.2 Wire config path and runtime config version storage into the control-plane server/bootstrap and implement hot-apply plus rollback helpers
- [x] 1.3 Expose authenticated control-plane APIs for settings read/update, config version listing, and rollback

## 2. Dashboard Workflow

- [x] 2.1 Add a Settings view to the control-plane dashboard with editable fields and hot/restart guidance
- [x] 2.2 Add config version history and rollback actions to the control-plane dashboard
- [x] 2.3 Extend control-plane dashboard tests for the new Settings workflow

## 3. Validation and Documentation

- [x] 3.1 Add automated tests for settings update, config version history, and rollback behavior
- [x] 3.2 Update roadmap/control-plane docs to reflect the new governance capability and current milestone state
- [x] 3.3 Run targeted and broader Go test coverage for the milestone
