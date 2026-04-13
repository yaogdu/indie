package enterprise

import (
	"net/url"
	"path"
	"strings"
)

func DeriveHTTPSURLFromWS(endpoint string, suffix string) string {
	u, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || u.Host == "" {
		return ""
	}
	switch strings.ToLower(u.Scheme) {
	case "ws":
		u.Scheme = "http"
	case "wss":
		u.Scheme = "https"
	default:
		return ""
	}
	suffix = strings.TrimSpace(suffix)
	if suffix != "" {
		u.Path = path.Join(path.Dir(u.Path), suffix)
	}
	return u.String()
}
