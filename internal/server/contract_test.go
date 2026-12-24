package server

import (
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/thragg-project/access-manager/internal/server/gen"
	"github.com/thragg-project/access-manager/internal/server/gen/internalapi"
)

func TestOpenAPIContracts(t *testing.T) {
	const grants = "/organizations/{organizationId}/members/{principalId}/grants"
	for _, tc := range []struct {
		base, grantsOperation string
		load                  func() (*openapi3.T, error)
	}{
		{"/api/v1", "ListGrants", gen.GetSwagger},
		{"/internal/v1", "ListActiveGrants", internalapi.GetSwagger},
	} {
		t.Run(strings.TrimPrefix(tc.base, "/"), func(t *testing.T) {
			spec, err := tc.load()
			if err != nil {
				t.Fatal(err)
			}
			if err = spec.Validate(t.Context()); err != nil {
				t.Fatal(err)
			}
			if len(spec.Servers) != 1 || spec.Servers[0].URL != tc.base {
				t.Fatalf("expected sole server %s", tc.base)
			}
			for path := range spec.Paths.Map() {
				if strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/internal/") {
					t.Errorf("unexpected API prefix in %s", path)
				}
			}
			// The same relative path represents different operations in the two APIs.
			op := spec.Paths.Value(grants)
			if op == nil || op.Get == nil || op.Get.OperationID != tc.grantsOperation {
				t.Errorf("expected GET %s to map to %s", grants, tc.grantsOperation)
			}
		})
	}
}
