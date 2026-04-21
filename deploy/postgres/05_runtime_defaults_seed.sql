-- Baseline runtime document seed for Postgres shared-state bootstrap.
-- Safe to apply repeatedly; inserts only when the target rows are missing.

INSERT INTO runtime_documents (key_name, updated_unix, payload_json)
VALUES ('dashboard.runtime_settings', EXTRACT(EPOCH FROM NOW())::BIGINT, '{"approval.timeout_seconds":60,"approval.webhook_timeout_seconds":3,"approval.webhook_url":"","channels.l_http.enabled":false,"channels.l_http.fail_strategy":"fail_closed","channels.l_ipc.enabled":true,"channels.l_ipc.fail_strategy":"fail_closed","cost.default_input_per_1k_usd":0.0015,"cost.default_output_per_1k_usd":0.006,"cost.enabled":true,"cost.task_budget_usd":1,"cost.terminate_on_exceed":false,"fail_strategy":"fail_closed","host_guard.enabled":false,"host_guard.fail_strategy":"fail_closed","host_guard.mode":"enforce","host_guard.tier":"auto","mode":"strict","semantic.enabled":true,"semantic.llm_api_key":"","semantic.llm_enabled":false,"semantic.llm_endpoint":"http://127.0.0.1:11434/v1/chat/completions","semantic.llm_min_heuristic_score":2,"semantic.llm_model":"qwen2.5:3b-instruct","semantic.llm_score_weight":1,"semantic.llm_timeout_ms":800,"semantic.queue_size":2048,"semantic.risk_threshold":10,"semantic.risky_burst":4,"semantic.window_seconds":300,"semantic.workers":2,"sse.analyzer_timeout_ms":500,"sse.enabled":false,"sse.fail_strategy":"fail_open","sse.max_buffer_bytes":65536,"sse.queue_size":256,"sse.threshold_bytes":4096,"sse.workers":1}')
ON CONFLICT (key_name) DO NOTHING;

INSERT INTO config_versions (created_unix, scope, path, source, summary, changed_fields_json, applied_fields_json, restart_fields_json, snapshot_text, parent_version_id, rollback_of_version_id)
SELECT EXTRACT(EPOCH FROM NOW())::BIGINT, 'config', 'runtime://dashboard.runtime_settings', 'postgres_bootstrap_seed', 'baseline dashboard.runtime_settings snapshot', '["approval.timeout_seconds","approval.webhook_timeout_seconds","approval.webhook_url","channels.l_http.enabled","channels.l_http.fail_strategy","channels.l_ipc.enabled","channels.l_ipc.fail_strategy","cost.default_input_per_1k_usd","cost.default_output_per_1k_usd","cost.enabled","cost.task_budget_usd","cost.terminate_on_exceed","fail_strategy","host_guard.enabled","host_guard.fail_strategy","host_guard.mode","host_guard.tier","mode","semantic.enabled","semantic.llm_api_key","semantic.llm_enabled","semantic.llm_endpoint","semantic.llm_min_heuristic_score","semantic.llm_model","semantic.llm_score_weight","semantic.llm_timeout_ms","semantic.queue_size","semantic.risk_threshold","semantic.risky_burst","semantic.window_seconds","semantic.workers","sse.analyzer_timeout_ms","sse.enabled","sse.fail_strategy","sse.max_buffer_bytes","sse.queue_size","sse.threshold_bytes","sse.workers"]', '[]', '[]', '{"approval.timeout_seconds":60,"approval.webhook_timeout_seconds":3,"approval.webhook_url":"","channels.l_http.enabled":false,"channels.l_http.fail_strategy":"fail_closed","channels.l_ipc.enabled":true,"channels.l_ipc.fail_strategy":"fail_closed","cost.default_input_per_1k_usd":0.0015,"cost.default_output_per_1k_usd":0.006,"cost.enabled":true,"cost.task_budget_usd":1,"cost.terminate_on_exceed":false,"fail_strategy":"fail_closed","host_guard.enabled":false,"host_guard.fail_strategy":"fail_closed","host_guard.mode":"enforce","host_guard.tier":"auto","mode":"strict","semantic.enabled":true,"semantic.llm_api_key":"","semantic.llm_enabled":false,"semantic.llm_endpoint":"http://127.0.0.1:11434/v1/chat/completions","semantic.llm_min_heuristic_score":2,"semantic.llm_model":"qwen2.5:3b-instruct","semantic.llm_score_weight":1,"semantic.llm_timeout_ms":800,"semantic.queue_size":2048,"semantic.risk_threshold":10,"semantic.risky_burst":4,"semantic.window_seconds":300,"semantic.workers":2,"sse.analyzer_timeout_ms":500,"sse.enabled":false,"sse.fail_strategy":"fail_open","sse.max_buffer_bytes":65536,"sse.queue_size":256,"sse.threshold_bytes":4096,"sse.workers":1}', 0, 0
WHERE NOT EXISTS (
    SELECT 1 FROM config_versions WHERE scope = 'config' AND path = 'runtime://dashboard.runtime_settings'
);

INSERT INTO runtime_documents (key_name, updated_unix, payload_json)
VALUES ('channels.single_entry', EXTRACT(EPOCH FROM NOW())::BIGINT, '{"enabled":false,"max_body_bytes":8388608,"protocol_routes":{"claude_code":"","default":"","openai_compatible":""}}')
ON CONFLICT (key_name) DO NOTHING;

INSERT INTO config_versions (created_unix, scope, path, source, summary, changed_fields_json, applied_fields_json, restart_fields_json, snapshot_text, parent_version_id, rollback_of_version_id)
SELECT EXTRACT(EPOCH FROM NOW())::BIGINT, 'config', 'runtime://channels.single_entry', 'postgres_bootstrap_seed', 'baseline channels.single_entry snapshot', '["channels.single_entry.enabled","channels.single_entry.max_body_bytes","channels.single_entry.model_aliases","channels.single_entry.protocol_routes.claude_code","channels.single_entry.protocol_routes.default","channels.single_entry.protocol_routes.openai_compatible","channels.single_entry.provider_aliases"]', '[]', '[]', '{"enabled":false,"max_body_bytes":8388608,"protocol_routes":{"claude_code":"","default":"","openai_compatible":""}}', 0, 0
WHERE NOT EXISTS (
    SELECT 1 FROM config_versions WHERE scope = 'config' AND path = 'runtime://channels.single_entry'
);

INSERT INTO runtime_documents (key_name, updated_unix, payload_json)
VALUES ('routing.upstream_governance', EXTRACT(EPOCH FROM NOW())::BIGINT, '{"enabled":false}')
ON CONFLICT (key_name) DO NOTHING;

INSERT INTO config_versions (created_unix, scope, path, source, summary, changed_fields_json, applied_fields_json, restart_fields_json, snapshot_text, parent_version_id, rollback_of_version_id)
SELECT EXTRACT(EPOCH FROM NOW())::BIGINT, 'config', 'runtime://routing.upstream_governance', 'postgres_bootstrap_seed', 'baseline routing.upstream_governance snapshot', '["routing.upstream_governance.default_profile","routing.upstream_governance.enabled","routing.upstream_governance.profiles","routing.upstream_governance.routes"]', '[]', '[]', '{"enabled":false}', 0, 0
WHERE NOT EXISTS (
    SELECT 1 FROM config_versions WHERE scope = 'config' AND path = 'runtime://routing.upstream_governance'
);

INSERT INTO runtime_documents (key_name, updated_unix, payload_json)
VALUES ('onboarding.transparent_interception', EXTRACT(EPOCH FROM NOW())::BIGINT, '{"enabled":false,"platform_mode":"auto","fail_open_policy":"bypass","target_hosts":["api.openai.com","auth.openai.com","api.anthropic.com"]}')
ON CONFLICT (key_name) DO NOTHING;

INSERT INTO config_versions (created_unix, scope, path, source, summary, changed_fields_json, applied_fields_json, restart_fields_json, snapshot_text, parent_version_id, rollback_of_version_id)
SELECT EXTRACT(EPOCH FROM NOW())::BIGINT, 'config', 'runtime://onboarding.transparent_interception', 'postgres_bootstrap_seed', 'baseline onboarding.transparent_interception snapshot', '["onboarding.transparent_interception.enabled","onboarding.transparent_interception.fail_open_policy","onboarding.transparent_interception.listener","onboarding.transparent_interception.platform_mode","onboarding.transparent_interception.status_hint","onboarding.transparent_interception.target_hosts"]', '[]', '[]', '{"enabled":false,"platform_mode":"auto","fail_open_policy":"bypass","target_hosts":["api.openai.com","auth.openai.com","api.anthropic.com"]}', 0, 0
WHERE NOT EXISTS (
    SELECT 1 FROM config_versions WHERE scope = 'config' AND path = 'runtime://onboarding.transparent_interception'
);
