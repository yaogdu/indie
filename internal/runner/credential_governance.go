package runner

import (
	"fmt"
	"strconv"
	"strings"

	"indie/internal/config"
	"indie/internal/model"
	"indie/internal/runtimeconfig"
)

type presentedIngressCredential struct {
	Kind     string
	Raw      string
	Provider string
	Header   string
}

func extractPresentedIngressCredential(header map[string][]string, providerHint string) presentedIngressCredential {
	providerHint = strings.ToLower(strings.TrimSpace(providerHint))
	lookup := func(key string) string {
		for k, values := range header {
			if !strings.EqualFold(strings.TrimSpace(k), key) || len(values) == 0 {
				continue
			}
			return strings.TrimSpace(values[0])
		}
		return ""
	}
	for _, key := range []string{"X-API-Key", "Api-Key", "OpenAI-Api-Key", "Anthropic-Api-Key", "X-Anthropic-Api-Key"} {
		if raw := lookup(key); raw != "" {
			return presentedIngressCredential{Kind: runtimeconfig.CredentialKindAPIKey, Raw: raw, Provider: providerHint, Header: key}
		}
	}
	for _, key := range []string{"Authorization", "Proxy-Authorization"} {
		if raw := lookup(key); raw != "" {
			lower := strings.ToLower(raw)
			if strings.HasPrefix(lower, "bearer ") {
				return presentedIngressCredential{Kind: runtimeconfig.CredentialKindBearerToken, Raw: strings.TrimSpace(raw[len("Bearer "):]), Provider: providerHint, Header: key}
			}
			return presentedIngressCredential{Kind: runtimeconfig.CredentialKindSession, Raw: raw, Provider: providerHint, Header: key}
		}
	}
	return presentedIngressCredential{}
}

func ensureCallIdentity(call *model.ToolCall) map[string]string {
	if call == nil {
		return nil
	}
	if call.Identity == nil {
		call.Identity = make(map[string]string, 8)
	}
	return call.Identity
}

func applyIngressCredentialMetadata(call *model.ToolCall, presented presentedIngressCredential, credential runtimeconfig.ConsoleCredential, matched bool) {
	identity := ensureCallIdentity(call)
	if identity == nil {
		return
	}
	if strings.TrimSpace(presented.Kind) != "" {
		identity["credential_kind"] = strings.TrimSpace(presented.Kind)
	}
	if raw := strings.TrimSpace(presented.Raw); raw != "" {
		hash := runtimeconfig.HashConsoleSecret(raw)
		if hash != "" {
			identity["credential_hash"] = hash
		}
	}
	if matched {
		identity["credential_registration"] = "registered"
		identity["credential_id"] = strconv.FormatInt(credential.ID, 10)
		identity["credential_owner_user_id"] = strconv.FormatInt(credential.OwnerUserID, 10)
		identity["credential_profile_id"] = strings.TrimSpace(credential.ProfileID)
		identity["credential_label"] = strings.TrimSpace(credential.Label)
		if strings.TrimSpace(credential.Provider) != "" {
			identity["provider"] = strings.TrimSpace(credential.Provider)
		}
		return
	}
	if strings.TrimSpace(presented.Raw) != "" {
		identity["credential_registration"] = "unknown"
	} else {
		identity["credential_registration"] = "missing"
	}
}

func enforceIngressCredentialAdmission(state *runtimeState, call *model.ToolCall, header map[string][]string, providerHint string) (runtimeconfig.ConsoleCredential, error) {
	presented := extractPresentedIngressCredential(header, providerHint)
	applyIngressCredentialMetadata(call, presented, runtimeconfig.ConsoleCredential{}, false)
	service := state.ConsoleAuth()
	if service == nil {
		return runtimeconfig.ConsoleCredential{}, nil
	}
	if raw := strings.TrimSpace(presented.Raw); raw != "" {
		credential, ok, err := service.FindCredentialByPresentedSecret(nil, raw)
		if err != nil {
			return runtimeconfig.ConsoleCredential{}, err
		}
		if ok {
			applyIngressCredentialMetadata(call, presented, credential, true)
			if strings.TrimSpace(call.Provider) == "" && strings.TrimSpace(credential.Provider) != "" {
				call.Provider = strings.TrimSpace(credential.Provider)
			}
			return credential, nil
		}
	}
	governance := state.IngressGovernanceSnapshot()
	if governance.AdmissionMode == "allow_all" {
		return runtimeconfig.ConsoleCredential{}, nil
	}
	if governance.DeploymentIntent == "workstation" && governance.UnknownCredentialPolicy == "observe" {
		return runtimeconfig.ConsoleCredential{}, nil
	}
	if strings.TrimSpace(presented.Raw) == "" {
		return runtimeconfig.ConsoleCredential{}, fmt.Errorf("missing ingress credential")
	}
	return runtimeconfig.ConsoleCredential{}, fmt.Errorf("unregistered ingress credential")
}

func resolveCredentialBoundUpstream(cfg config.Config, credential runtimeconfig.ConsoleCredential) (upstreamRouteSelection, bool, error) {
	profileID := strings.TrimSpace(credential.ProfileID)
	if profileID == "" {
		return upstreamRouteSelection{}, false, nil
	}
	gov := normalizeUpstreamGovernanceSnapshot(cfg.Routing.UpstreamGovernance)
	if !gov.Enabled {
		return upstreamRouteSelection{}, false, errUpstreamGovernanceDisabled
	}
	for _, profile := range gov.Profiles {
		if !profile.Enabled || strings.TrimSpace(profile.ID) != profileID {
			continue
		}
		parsed, err := parseGovernedUpstreamBaseURL(profile.BaseURL)
		if err != nil {
			return upstreamRouteSelection{}, false, err
		}
		return upstreamRouteSelection{
			BaseURL:   parsed,
			ProfileID: profileID,
			Provider:  strings.TrimSpace(profile.Provider),
			Source:    "credential_profile_bound",
			RouteID:   fmt.Sprintf("credential_%d", credential.ID),
		}, true, nil
	}
	return upstreamRouteSelection{}, false, fmt.Errorf("credential profile %q is not enabled", profileID)
}

func applyUpstreamRouteSelection(call *model.ToolCall, selection upstreamRouteSelection) {
	identity := ensureCallIdentity(call)
	if identity == nil {
		return
	}
	identity["upstream_profile_id"] = strings.TrimSpace(selection.ProfileID)
	identity["route_source"] = strings.TrimSpace(selection.Source)
	identity["route_id"] = strings.TrimSpace(selection.RouteID)
	if strings.TrimSpace(selection.Provider) != "" {
		call.Provider = strings.TrimSpace(selection.Provider)
		identity["provider"] = call.Provider
	}
}
