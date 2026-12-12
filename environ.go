package main

import (
	"os"
	"strings"
)

// environNames returns the names (not the values) of all env vars.
func environNames() []string {
	env := os.Environ()
	names := make([]string, 0, len(env))
	for _, kv := range env {
		if i := strings.IndexByte(kv, '='); i > 0 {
			names = append(names, kv[:i])
		}
	}
	return names
}
