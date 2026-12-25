package mail

import (
	"bytes"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDisabledMailDoesNotLogAddressOrLink(t *testing.T) {
	var out bytes.Buffer
	original := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&out, nil)))
	t.Cleanup(func() { slog.SetDefault(original) })
	sender := Disabled{}
	const to = "buyer@example.test"
	require.NoError(t, sender.SendPasswordReset(t.Context(), to, "https://example.test/reset-password#token=private-reset"))
	require.NoError(t, sender.SendEmailVerification(t.Context(), to, "https://example.test/verify-email#token=private-verify"))
	require.Empty(t, out.String())
}
