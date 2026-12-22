package config

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
)

const (
	TokenUseIDToken     = "id_token"
	TokenUseAccessToken = "access_token"
)

var defaultRedirectPorts = []int{41731, 41732, 41733, 41734, 41735}

// LogtoConfig configures Logto Cloud OIDC SSO authentication and Management API access.
// When APIResource is empty (Logto Free Plan), desktop clients use ES384 OIDC id_tokens
// validated against AllowedClientIDs; when non-empty (Pro Plan), clients use API resource
// JWT access_tokens validated against APIResource.
type LogtoConfig struct {
	Enabled           bool
	Endpoint          string
	Issuer            string
	JWKSURL           string
	APIResource       string
	DesktopClientID   string
	AllowedClientIDs  []string
	M2MAppID          string
	M2MAppSecret      string
	WebhookSigningKey string
	RedirectPorts     []int
	LegacyAuthEnabled bool
}

// TokenUse returns "access_token" when APIResource is set, otherwise "id_token".
func (l LogtoConfig) TokenUse() string {
	if strings.TrimSpace(l.APIResource) != "" {
		return TokenUseAccessToken
	}
	return TokenUseIDToken
}

// EffectiveAllowedClientIDs returns AllowedClientIDs always containing DesktopClientID.
func (l LogtoConfig) EffectiveAllowedClientIDs() []string {
	seen := make(map[string]struct{}, len(l.AllowedClientIDs)+1)
	out := make([]string, 0, len(l.AllowedClientIDs)+1)
	add := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	add(l.DesktopClientID)
	for _, id := range l.AllowedClientIDs {
		add(id)
	}
	return out
}

// Validate checks Logto settings when Logto SSO is enabled.
func (l LogtoConfig) Validate() error {
	return l.ValidateForEnv("")
}

// ValidateForEnv checks Logto settings and enforces HTTPS endpoints in production.
func (l LogtoConfig) ValidateForEnv(appEnv string) error {
	if !l.Enabled {
		if !l.LegacyAuthEnabled {
			return errors.New("AUTH_LEGACY_ENABLED cannot be false when LOGTO_ENABLED=false")
		}
		return nil
	}
	for name, val := range map[string]string{
		"LOGTO_ENDPOINT":          l.Endpoint,
		"LOGTO_ISSUER":            l.Issuer,
		"LOGTO_JWKS_URL":          l.JWKSURL,
		"LOGTO_DESKTOP_CLIENT_ID": l.DesktopClientID,
	} {
		if strings.TrimSpace(val) == "" {
			return errors.New(name + " is required when LOGTO_ENABLED=true")
		}
	}
	requireHTTPS := strings.EqualFold(strings.TrimSpace(appEnv), "production")
	for name, rawURL := range map[string]string{
		"LOGTO_ENDPOINT": l.Endpoint,
		"LOGTO_ISSUER":   l.Issuer,
		"LOGTO_JWKS_URL": l.JWKSURL,
	} {
		parsed, err := url.Parse(rawURL)
		if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
			return errors.New(name + " must be a valid http/https URL")
		}
		if requireHTTPS && parsed.Scheme != "https" {
			return errors.New(name + " must use https in production")
		}
	}
	if (l.M2MAppID == "") != (l.M2MAppSecret == "") {
		return errors.New("LOGTO_M2M_APP_ID and LOGTO_M2M_APP_SECRET must be set together")
	}
	if len(l.RedirectPorts) == 0 {
		return errors.New("LOGTO_REDIRECT_PORTS must contain at least one valid port")
	}
	for _, p := range l.RedirectPorts {
		if p < 1024 || p > 65535 {
			return errors.New("LOGTO_REDIRECT_PORTS entries must be in 1024..65535")
		}
	}
	return nil
}

func loadLogtoConfig(lookup func(string) (string, bool)) LogtoConfig {
	endpoint := strings.TrimRight(getEnv(lookup, "LOGTO_ENDPOINT", ""), "/")
	issuer := strings.TrimRight(getEnv(lookup, "LOGTO_ISSUER", ""), "/")
	if issuer == "" && endpoint != "" {
		issuer = endpoint + "/oidc"
	}
	jwksURL := getEnv(lookup, "LOGTO_JWKS_URL", "")
	if jwksURL == "" && endpoint != "" {
		jwksURL = endpoint + "/oidc/jwks"
	}
	desktopID := getEnv(lookup, "LOGTO_DESKTOP_CLIENT_ID", "")
	allowed := parseStringList(getEnv(lookup, "LOGTO_ALLOWED_CLIENT_IDS", ""))
	if desktopID != "" {
		allowed = append([]string{desktopID}, allowed...)
	}
	ports := parsePortList(getEnv(lookup, "LOGTO_REDIRECT_PORTS", ""))
	if len(ports) == 0 {
		ports = append([]int(nil), defaultRedirectPorts...)
	}
	cfg := LogtoConfig{
		Enabled:           getBoolEnv(lookup, "LOGTO_ENABLED", false),
		Endpoint:          endpoint,
		Issuer:            issuer,
		JWKSURL:           jwksURL,
		APIResource:       getEnv(lookup, "LOGTO_API_RESOURCE", ""),
		DesktopClientID:   desktopID,
		AllowedClientIDs:  allowed,
		M2MAppID:          getEnv(lookup, "LOGTO_M2M_APP_ID", ""),
		M2MAppSecret:      getEnv(lookup, "LOGTO_M2M_APP_SECRET", ""),
		WebhookSigningKey: getEnv(lookup, "LOGTO_WEBHOOK_SIGNING_KEY", ""),
		RedirectPorts:     ports,
		LegacyAuthEnabled: getBoolEnv(lookup, "AUTH_LEGACY_ENABLED", true),
	}
	cfg.AllowedClientIDs = cfg.EffectiveAllowedClientIDs()
	return cfg
}

func parseStringList(raw string) []string {
	var out []string
	for _, item := range strings.Split(raw, ",") {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func parsePortList(raw string) []int {
	var ports []int
	for _, item := range parseStringList(raw) {
		p, err := strconv.Atoi(item)
		if err != nil {
			continue
		}
		ports = append(ports, p)
	}
	return ports
}
