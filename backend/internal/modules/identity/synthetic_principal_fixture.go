//go:build aluraya_testfixture

package identity

import "context"

// SyntheticPrincipalContext is compiled only into explicitly tagged tests.
// It must never be included in a production binary.
func SyntheticPrincipalContext(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}
