package reqctx

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWithSessionRoundTrip(t *testing.T) {
	want := Session{UserID: 42, SessionID: 1001, Platform: 5, DeviceID: "device-1"}
	ctx := WithSession(context.Background(), want)

	got, ok := From(ctx)
	require.True(t, ok)
	require.Equal(t, want, got)
}

func TestFromWithoutSession(t *testing.T) {
	got, ok := From(context.Background())
	require.False(t, ok)
	require.Equal(t, Session{}, got)
}
