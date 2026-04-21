package runner

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"indie/internal/config"
)

var errUpstreamGovernanceDisabled = errors.New("upstream governance disabled")

type upstreamRouteSelection struct {
	BaseURL   *url.URL
	ProfileID string
	Provider  string
	Source    string
	RouteID   string
}

func resolveGovernedSingleEntryUpstream(cfg config.Config, apiKey, model string) (upstreamRouteSelection, error) {
	gov := normalizeUpstreamGovernanceSnapshot(cfg.Routing.UpstreamGovernance)
	if !gov.Enabled {
		return upstreamRouteSelection{}, errUpstreamGovernanceDisabled
	}
	profiles := make(map[string]config.UpstreamProfileConfig, len(gov.Profiles))
	for _, profile := range gov.Profiles {
		if !profile.Enabled {
			continue
		}
		profiles[strings.TrimSpace(profile.ID)] = profile
	}
	trimmedAPIKey := strings.TrimSpace(apiKey)
	trimmedModel := strings.ToLower(strings.TrimSpace(model))
	if trimmedAPIKey != "" && trimmedModel != "" {
		if selected, ok, err := governedRouteSelection(profiles, gov.Routes, trimmedAPIKey, trimmedModel, "api_key_model_exact"); err != nil {
			return upstreamRouteSelection{}, err
		} else if ok {
			return selected, nil
		}
	}
	if trimmedAPIKey != "" {
		if selected, ok, err := governedRouteSelection(profiles, gov.Routes, trimmedAPIKey, "", "api_key_default"); err != nil {
			return upstreamRouteSelection{}, err
		} else if ok {
			return selected, nil
		}
		return upstreamRouteSelection{}, fmt.Errorf("no upstream route matched api_key=%q", trimmedAPIKey)
	}
	defaultID := strings.TrimSpace(gov.DefaultProfile)
	if defaultID == "" {
		return upstreamRouteSelection{}, errors.New("upstream governance has no default profile")
	}
	profile, ok := profiles[defaultID]
	if !ok {
		return upstreamRouteSelection{}, fmt.Errorf("default upstream profile %q is not enabled", defaultID)
	}
	parsed, err := parseGovernedUpstreamBaseURL(profile.BaseURL)
	if err != nil {
		return upstreamRouteSelection{}, err
	}
	return upstreamRouteSelection{
		BaseURL:   parsed,
		ProfileID: defaultID,
		Provider:  strings.TrimSpace(profile.Provider),
		Source:    "global_default_profile",
	}, nil
}

func governedRouteSelection(profiles map[string]config.UpstreamProfileConfig, routes []config.UpstreamRouteConfig, apiKey, model, source string) (upstreamRouteSelection, bool, error) {
	for idx, route := range routes {
		if strings.TrimSpace(route.APIKey) != apiKey {
			continue
		}
		if strings.ToLower(strings.TrimSpace(route.Model)) != model {
			continue
		}
		profileID := strings.TrimSpace(route.ProfileID)
		profile, ok := profiles[profileID]
		if !ok {
			return upstreamRouteSelection{}, false, fmt.Errorf("route %d references disabled or missing profile %q", idx, profileID)
		}
		parsed, err := parseGovernedUpstreamBaseURL(profile.BaseURL)
		if err != nil {
			return upstreamRouteSelection{}, false, err
		}
		routeID := strings.TrimSpace(route.ID)
		if routeID == "" {
			routeID = fmt.Sprintf("route_%d", idx)
		}
		return upstreamRouteSelection{
			BaseURL:   parsed,
			ProfileID: profileID,
			Provider:  strings.TrimSpace(profile.Provider),
			Source:    source,
			RouteID:   routeID,
		}, true, nil
	}
	return upstreamRouteSelection{}, false, nil
}

func parseGovernedUpstreamBaseURL(raw string) (*url.URL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, errors.New("governed upstream base_url is empty")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed == nil || strings.TrimSpace(parsed.Scheme) == "" || strings.TrimSpace(parsed.Host) == "" {
		return nil, errors.New("governed upstream base_url is invalid")
	}
	return parsed, nil
}
