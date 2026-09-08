package label

import "fmt"

// tokenEnvVar names the environment variable each backend's CI injects its
// auth token under.
var tokenEnvVar = map[string]string{
	"github":  "GITHUB_TOKEN",
	"gitlab":  "GITLAB_TOKEN",
	"forgejo": "FORGEJO_TOKEN",
	"gitea":   "GITEA_TOKEN",
}

// resolveToken returns flagToken if set, else the backend-specific token
// environment variable.
func resolveToken(backendName string, getenv func(string) string, flagToken string) (string, error) {
	if flagToken != "" {
		return flagToken, nil
	}

	envVar, ok := tokenEnvVar[backendName]
	if !ok {
		return "", fmt.Errorf("unsupported backend %q", backendName)
	}

	token := getenv(envVar)
	if token == "" {
		return "", fmt.Errorf("missing auth token: set %s or pass --token", envVar)
	}
	return token, nil
}
