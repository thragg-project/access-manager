package core

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var permissionCode = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}(\.[a-z][a-z0-9_-]*)+$`)

func NewCatalog() ResourceTypes {
	return ResourceTypes{Org: slices.Clone(orgCodes)}
}

// Load merges a deployment-approved declaration. No public endpoint can add
// permissions, and services own the vocabulary of their operations.
func (types ResourceTypes) Load(data []byte) error {
	var codes []string
	if err := json.Unmarshal(data, &codes); err != nil {
		return err
	}
	if len(codes) == 0 {
		return fmt.Errorf("empty permission declaration")
	}
	// Validate the entire file before exposing any of its permissions.
	seen := make(map[string]bool, len(codes))
	for _, code := range codes {
		kind, _, _ := strings.Cut(code, ".")
		if len(code) > 128 || !permissionCode.MatchString(code) || types.Known(kind, code) ||
			seen[code] {
			return fmt.Errorf("invalid or duplicate permission %q", code)
		}
		seen[code] = true
	}
	for _, code := range codes {
		kind, _, _ := strings.Cut(code, ".")
		types[kind] = append(types[kind], code)
	}
	return nil
}
