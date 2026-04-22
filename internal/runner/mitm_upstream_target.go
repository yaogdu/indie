package runner

import (
	"fmt"
	"net"
	"net/url"
	"strings"

	"indie/internal/config"
	"indie/internal/runtimeconfig"
)

type mitmUpstreamTarget struct {
	Addr       string
	ServerName string
	URL        *url.URL
	ProfileID  string
	Provider   string
	Source     string
	RouteID    string
}

func resolveMITMUpstreamTarget(cfg config.Config, originalHost, originalPort, apiKey, model, reqPath, reqQuery string) (mitmUpstreamTarget, error) {
	return resolveMITMUpstreamTargetWithCredential(cfg, runtimeconfig.ConsoleCredential{}, originalHost, originalPort, apiKey, model, reqPath, reqQuery)
}

func resolveMITMUpstreamTargetWithCredential(cfg config.Config, credential runtimeconfig.ConsoleCredential, originalHost, originalPort, apiKey, model, reqPath, reqQuery string) (mitmUpstreamTarget, error) {
	selection, err := resolveGovernedSingleEntryUpstream(cfg, apiKey, model)
	if boundSelection, ok, boundErr := resolveCredentialBoundUpstream(cfg, credential); boundErr != nil {
		return mitmUpstreamTarget{}, boundErr
	} else if ok {
		selection = boundSelection
		err = nil
	}
	if err == nil {
		if selection.BaseURL == nil {
			return mitmUpstreamTarget{}, fmt.Errorf("governed upstream base url is missing")
		}
		if !strings.EqualFold(strings.TrimSpace(selection.BaseURL.Scheme), "https") {
			return mitmUpstreamTarget{}, fmt.Errorf("governed MITM upstream must use https")
		}
		upstreamURL := resolveSingleEntryRequestURL(selection.BaseURL, reqPath, reqQuery)
		return mitmUpstreamTarget{
			Addr:       dialAddressForURL(upstreamURL),
			ServerName: strings.TrimSpace(upstreamURL.Hostname()),
			URL:        upstreamURL,
			ProfileID:  strings.TrimSpace(selection.ProfileID),
			Provider:   strings.TrimSpace(selection.Provider),
			Source:     strings.TrimSpace(selection.Source),
			RouteID:    strings.TrimSpace(selection.RouteID),
		}, nil
	}
	if err != errUpstreamGovernanceDisabled {
		return mitmUpstreamTarget{}, err
	}
	if strings.TrimSpace(originalPort) == "" {
		originalPort = "443"
	}
	return mitmUpstreamTarget{
		Addr:       net.JoinHostPort(strings.TrimSpace(originalHost), strings.TrimSpace(originalPort)),
		ServerName: strings.TrimSpace(originalHost),
		URL: &url.URL{
			Scheme:   "https",
			Host:     net.JoinHostPort(strings.TrimSpace(originalHost), strings.TrimSpace(originalPort)),
			Path:     reqPath,
			RawPath:  reqPath,
			RawQuery: reqQuery,
		},
		Source: "connect_target",
	}, nil
}

func dialAddressForURL(u *url.URL) string {
	if u == nil {
		return ""
	}
	host := strings.TrimSpace(u.Hostname())
	port := strings.TrimSpace(u.Port())
	if port == "" {
		switch strings.ToLower(strings.TrimSpace(u.Scheme)) {
		case "http":
			port = "80"
		default:
			port = "443"
		}
	}
	return net.JoinHostPort(host, port)
}
