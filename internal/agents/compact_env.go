package agents

import "github.com/JoshJancula/jevkit/internal/textutil"

func compactEnvEnabled(getenv func(string) string, key string) bool {
	return textutil.Truthy(getenv(key))
}
