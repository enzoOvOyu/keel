package iam

import (
	"context"

	"github.com/google/uuid"
)

// WithPrincipal carries the initiating actor through trusted internal workers.
// It supplies identity only: every domain operation still checks current grants.
// Never populate it from HTTP body fields or an unauthenticated request.
func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

// WithEngineeringAudit attaches project evidence for a trusted internal operation.
func WithEngineeringAudit(ctx context.Context, project, deployment *uuid.UUID) context.Context {
	return context.WithValue(ctx, auditKey{}, &AuditChange{Project: project, Deployment: deployment})
}
