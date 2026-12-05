package main

import (
	"bytes"
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestParseQuery(t *testing.T) {
	id := uuid.NewString()
	for _, args := range [][]string{{"--limit", "0"}, {"--limit", "101"}, {"--limit", "secret"}, {"--unknown", "secret"}, {"unexpected"}, {"--case-id", "secret"}, {"--case-id", uuid.Nil.String()}, {"--case-id", id, "--after-case-id", id}} {
		_, err := parseQuery(args)
		require.Error(t, err)
		require.NotContains(t, err.Error(), "secret")
	}
	q, err := parseQuery([]string{"--case-id", id, "--limit", "1"})
	require.NoError(t, err)
	require.Equal(t, id, q.CaseID.String())
	require.Equal(t, 1, q.Limit)
	q, err = parseQuery([]string{"--after-case-id", id})
	require.NoError(t, err)
	require.Equal(t, id, q.AfterCaseID.String())
	require.Equal(t, 50, q.Limit)
}

func TestConfigurationErrorsDoNotExposeSecrets(t *testing.T) {
	for _, dsn := range []string{"", "postgres://user:super-secret@%/db"} {
		var out bytes.Buffer
		err := run(context.Background(), nil, dsn, &out)
		require.Error(t, err)
		require.Empty(t, out.String())
		require.NotContains(t, err.Error(), "super-secret")
	}
}
