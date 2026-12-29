package domain

import "context"

type requestIDKey struct{}

// WithRequestID carries the inbound request identifier into persistence so
// audit events can record the request that produced them.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

// RequestID returns the request identifier carried by ctx, or an empty string
// when the work was not triggered by an inbound request (workers, jobs).
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}
