package crypto

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEncryptor_FullDiskIsAnError(t *testing.T) {
	const alwaysFull = "/dev/full"
	if _, err := os.Stat(alwaysFull); err != nil {
		t.Skip("needs " + alwaysFull)
	}

	// Smaller than a chunk: a buffered write would only fail when flushed
	source := filepath.Join(t.TempDir(), "data.txt")
	require.NoError(t, os.WriteFile(source, []byte("content"), 0600))
	_, err := NewEncryptor(&mockVaultClient{}, nil).EncryptFile(context.Background(), source, alwaysFull, nil)
	require.ErrorIs(t, err, syscall.ENOSPC)
}
