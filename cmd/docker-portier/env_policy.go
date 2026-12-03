package main

import "strings"

func makeEnvPolicy(opts exportOptions) envPolicy {
	policy := envPolicy{Public: make(map[string]bool), Sensitive: make(map[string]bool), Strict: opts.StrictEnv}
	for _, key := range opts.PublicEnv {
		policy.Public[strings.ToUpper(strings.TrimSpace(key))] = true
	}
	for _, key := range opts.SensitiveEnv {
		policy.Sensitive[strings.ToUpper(strings.TrimSpace(key))] = true
	}
	return policy
}

func envValueIsSensitive(key, value string, policy envPolicy) bool {
	normalized := strings.ToUpper(strings.TrimSpace(key))
	if policy.Sensitive[normalized] {
		return true
	}
	if policy.Public[normalized] {
		return false
	}
	if policy.Strict {
		return true
	}
	if safeEnvKey(normalized) {
		return envValueLooksSensitive(value)
	}
	return envKeyLooksSensitive(key) || envValueLooksSensitive(value)
}

func safeEnvKey(key string) bool {
	key = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(key), "-", "_"))
	switch key {
	case "PORT", "HOST", "LOG_LEVEL", "TZ", "NODE_ENV", "PUBLIC_URL",
		"APP_ENV", "ENVIRONMENT", "DEBUG", "WORKERS", "REPLICAS", "TIMEZONE":
		return true
	default:
		return false
	}
}

func parseEnvAssignment(line string) (key, value string, ok bool) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "export ") {
		line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
	}
	if line == "" || strings.HasPrefix(line, "#") {
		return "", "", false
	}
	index := strings.IndexByte(line, '=')
	if index <= 0 {
		return "", "", false
	}
	key = strings.TrimSpace(line[:index])
	if key == "" {
		return "", "", false
	}
	return key, strings.TrimSpace(line[index+1:]), true
}

func envKeyLooksSensitive(key string) bool {
	key = strings.ToUpper(strings.ReplaceAll(key, "-", "_"))
	for _, marker := range []string{"PASSWORD", "PASS", "TOKEN", "SECRET", "API_KEY", "ACCESS_KEY", "PRIVATE_KEY", "CREDENTIAL", "AUTH", "COOKIE", "SIGNING_KEY", "ENCRYPTION_KEY"} {
		if strings.Contains(key, marker) {
			return true
		}
	}
	return false
}

func envValueLooksSensitive(value string) bool {
	if strings.Contains(value, "-----BEGIN ") {
		return true
	}
	return strings.Contains(value, "://") && strings.Contains(value, "@")
}
