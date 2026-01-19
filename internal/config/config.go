package config

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	ListenAddr string           `yaml:"listen_addr"`
	Upstream   string           `yaml:"upstream"`
	OIDC       OIDCConfig       `yaml:"oidc"`
	Session    SessionConfig    `yaml:"session"`
	Adapter    AdapterSelection `yaml:"adapter"`
	AuthZ      Authorization    `yaml:"authorization"`
}

type OIDCConfig struct {
	IssuerURL    string   `yaml:"issuer_url"`
	ClientID     string   `yaml:"client_id"`
	ClientSecret string   `yaml:"client_secret"`
	RedirectURL  string   `yaml:"redirect_url"`
	Scopes       []string `yaml:"scopes"`
}

type SessionConfig struct {
	CookieName string `yaml:"cookie_name"`
	Secret     string `yaml:"secret"`
	TTLSeconds int    `yaml:"ttl_seconds"`
}

type AdapterSelection struct {
	ID string `yaml:"id"`
}

type Authorization struct {
	Assignments []Assignment `yaml:"assignments"`
}

type Assignment struct {
	User      string            `yaml:"user"`
	Locations map[string]string `yaml:"locations"`
}

func Load(path string) (*Config, error) {
	payload, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	data, err := parseYAML(payload)
	if err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}

	cfg := &Config{}
	if err := decodeConfig(data, cfg); err != nil {
		return nil, fmt.Errorf("decode config: %w", err)
	}

	if cfg.ListenAddr == "" {
		cfg.ListenAddr = ":8080"
	}

	if cfg.Session.CookieName == "" {
		cfg.Session.CookieName = "dagster_proxy_session"
	}

	return cfg, nil
}

func decodeConfig(data map[string]any, cfg *Config) error {
	if value, ok := data["listen_addr"].(string); ok {
		cfg.ListenAddr = value
	}
	if value, ok := data["upstream"].(string); ok {
		cfg.Upstream = value
	}
	if oidc, ok := data["oidc"].(map[string]any); ok {
		cfg.OIDC = OIDCConfig{
			IssuerURL:    stringValue(oidc["issuer_url"]),
			ClientID:     stringValue(oidc["client_id"]),
			ClientSecret: stringValue(oidc["client_secret"]),
			RedirectURL:  stringValue(oidc["redirect_url"]),
			Scopes:       stringSliceValue(oidc["scopes"]),
		}
	}
	if session, ok := data["session"].(map[string]any); ok {
		cfg.Session = SessionConfig{
			CookieName: stringValue(session["cookie_name"]),
			Secret:     stringValue(session["secret"]),
			TTLSeconds: intValue(session["ttl_seconds"]),
		}
	}
	if adapter, ok := data["adapter"].(map[string]any); ok {
		cfg.Adapter = AdapterSelection{ID: stringValue(adapter["id"])}
	}
	if authz, ok := data["authorization"].(map[string]any); ok {
		cfg.AuthZ = Authorization{Assignments: parseAssignments(authz["assignments"])}
	}
	return nil
}

func parseAssignments(value any) []Assignment {
	list, ok := value.([]any)
	if !ok {
		return nil
	}
	assignments := make([]Assignment, 0, len(list))
	for _, item := range list {
		entry, ok := item.(map[string]any)
		if !ok {
			continue
		}
		locations := map[string]string{}
		if locs, ok := entry["locations"].(map[string]any); ok {
			for key, val := range locs {
				locations[key] = stringValue(val)
			}
		}
		assignments = append(assignments, Assignment{
			User:      stringValue(entry["user"]),
			Locations: locations,
		})
	}
	return assignments
}

func parseYAML(payload []byte) (map[string]any, error) {
	scanner := bufio.NewScanner(strings.NewReader(string(payload)))
	lines := make([]string, 0)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	root := map[string]any{}
	stack := []stackFrame{{indent: -1, node: root}}

	for i := 0; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], "\r\n")
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		indent := countIndent(line)
		content := strings.TrimSpace(line)

		for len(stack) > 1 && indent <= stack[len(stack)-1].indent {
			stack = stack[:len(stack)-1]
		}

		parent := stack[len(stack)-1].node
		nextIndent, nextIsList := peekNext(lines, i)

		if strings.HasPrefix(content, "- ") {
			list, ok := parent.([]any)
			if !ok {
				return nil, fmt.Errorf("unexpected list item at line %d", i+1)
			}
			itemContent := strings.TrimSpace(content[2:])
			if strings.Contains(itemContent, ":") {
				key, raw, hasValue := splitKeyValue(itemContent)
				entry := map[string]any{}
				if hasValue {
					entry[key] = parseScalar(raw)
				} else {
					entry[key] = containerFor(nextIndent, indent, nextIsList)
				}
				list = append(list, entry)
				stack[len(stack)-1].node = list
				if nextIndent > indent {
					stack = append(stack, stackFrame{indent: indent, node: entry})
				}
				continue
			}

			list = append(list, parseScalar(itemContent))
			stack[len(stack)-1].node = list
			continue
		}

		key, raw, hasValue := splitKeyValue(content)
		if !hasValue {
			value := containerFor(nextIndent, indent, nextIsList)
			setMapValue(parent, key, value)
			stack = append(stack, stackFrame{indent: indent, node: value})
			continue
		}

		setMapValue(parent, key, parseScalar(raw))
	}

	return root, nil
}

type stackFrame struct {
	indent int
	node   any
}

func countIndent(line string) int {
	return len(line) - len(strings.TrimLeft(line, " "))
}

func splitKeyValue(line string) (string, string, bool) {
	parts := strings.SplitN(line, ":", 2)
	key := strings.TrimSpace(parts[0])
	if len(parts) == 1 {
		return key, "", false
	}
	value := strings.TrimSpace(parts[1])
	if value == "" {
		return key, "", false
	}
	return key, value, true
}

func containerFor(nextIndent, currentIndent int, nextIsList bool) any {
	if nextIndent > currentIndent && nextIsList {
		return []any{}
	}
	return map[string]any{}
}

func peekNext(lines []string, index int) (int, bool) {
	for i := index + 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		return countIndent(lines[i]), strings.HasPrefix(line, "- ")
	}
	return -1, false
}

func setMapValue(parent any, key string, value any) {
	if obj, ok := parent.(map[string]any); ok {
		obj[key] = value
	}
}

func parseScalar(value string) any {
	trimmed := strings.TrimSpace(value)
	trimmed = strings.Trim(trimmed, "\"")
	trimmed = strings.Trim(trimmed, "'")
	if trimmed == "true" {
		return true
	}
	if trimmed == "false" {
		return false
	}
	if number, err := strconv.Atoi(trimmed); err == nil {
		return number
	}
	return trimmed
}

func stringValue(value any) string {
	if value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return fmt.Sprintf("%v", value)
}

func intValue(value any) int {
	if number, ok := value.(int); ok {
		return number
	}
	if text, ok := value.(string); ok {
		if parsed, err := strconv.Atoi(text); err == nil {
			return parsed
		}
	}
	return 0
}

func stringSliceValue(value any) []string {
	list, ok := value.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		out = append(out, stringValue(item))
	}
	return out
}
