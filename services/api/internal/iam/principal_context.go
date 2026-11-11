package iam

import "context"

// WithPrincipal carries the initiating actor through trusted internal workers.
// It supplies identity only: every domain operation still checks current grants.
// Never populate it from HTTP body fields or an unauthenticated request.
func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}
