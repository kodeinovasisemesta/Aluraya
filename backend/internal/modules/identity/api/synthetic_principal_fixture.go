//go:build aluraya_testfixture

package api

import (
	"aluraya/backend/internal/modules/identity"
	"context"
)

// SyntheticPrincipalContext is available only to explicitly tagged tests.
func SyntheticPrincipalContext(ctx context.Context, p Principal) context.Context {
	return identity.SyntheticPrincipalContext(ctx, p)
}
