package domain_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

func TestAppErrorPreservesWrappedCause(t *testing.T) {
	cause := errors.New("boom")
	wrapped := domain.WrapError(domain.CodeParseFailed, "parse config", cause)
	require.ErrorIs(t, wrapped, cause)
}

func TestIsCode(t *testing.T) {
	require.True(t, domain.IsCode(domain.NewError(domain.CodeRenderFailed, "render"), domain.CodeRenderFailed))
	require.False(t, domain.IsCode(domain.NewError(domain.CodeRenderFailed, "render"), domain.CodeParseFailed))
	require.False(t, domain.IsCode(errors.New("plain"), domain.CodeRenderFailed))

	wrapped := errors.Join(errors.New("other"), domain.WrapError(domain.CodeFileMergeFailed, "merge", errors.New("cause")))
	require.True(t, domain.IsCode(wrapped, domain.CodeFileMergeFailed))
}
