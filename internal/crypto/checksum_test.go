package crypto

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCalculateChecksum(t *testing.T) {
	// Create temp file
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.txt")
	testContent := []byte("test content for checksum calculation")

	err := os.WriteFile(testFile, testContent, 0644)
	require.NoError(t, err)

	// Calculate checksum
	checksum, err := CalculateChecksum(testFile)
	require.NoError(t, err)
	assert.NotEmpty(t, checksum)

	// SHA256 produces 64 hex characters (32 bytes * 2 chars/byte)
	assert.Len(t, checksum, 64)
}

func TestVerifyChecksum(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.txt")
	testContent := []byte("test content for checksum verification")

	err := os.WriteFile(testFile, testContent, 0644)
	require.NoError(t, err)

	// Calculate correct checksum
	correctChecksum, err := CalculateChecksum(testFile)
	require.NoError(t, err)

	// Verify with correct checksum
	valid, err := VerifyChecksum(testFile, correctChecksum)
	require.NoError(t, err)
	assert.True(t, valid)

	// Verify with incorrect checksum
	valid, err = VerifyChecksum(testFile, "0000000000000000000000000000000000000000000000000000000000000000")
	require.NoError(t, err)
	assert.False(t, valid)
}

func TestSaveAndLoadChecksum(t *testing.T) {
	tmpDir := t.TempDir()
	checksumFile := filepath.Join(tmpDir, "test.sha256")
	expectedChecksum := "abc123def456"

	// Save checksum
	err := SaveChecksum(expectedChecksum, checksumFile)
	require.NoError(t, err)

	// Verify file was created
	_, err = os.Stat(checksumFile)
	require.NoError(t, err)

	// Load checksum
	loadedChecksum, err := LoadChecksum(checksumFile)
	require.NoError(t, err)
	assert.Equal(t, expectedChecksum, loadedChecksum)
}

func TestSaveChecksumError(t *testing.T) {
	// Try to save to an invalid path
	err := SaveChecksum("test", "/nonexistent/path/test.sha256")
	require.Error(t, err)
}

func TestLoadChecksumError(t *testing.T) {
	// Try to load from non-existent file
	_, err := LoadChecksum("/nonexistent/file.sha256")
	require.Error(t, err)
}

func TestVerifyChecksumFile(t *testing.T) {
	dir := t.TempDir()
	data := filepath.Join(dir, "data.txt")
	require.NoError(t, os.WriteFile(data, []byte("content"), 0600))
	digest, err := CalculateChecksum(data)
	require.NoError(t, err)

	sumFile := filepath.Join(dir, "data.sha256")
	write := func(content string) {
		require.NoError(t, os.WriteFile(sumFile, []byte(content), 0600))
	}

	found, err := VerifyChecksumFile(data, sumFile)
	require.NoError(t, err, "a missing checksum file is not an error")
	assert.False(t, found)

	write(digest + "\n")
	found, err = VerifyChecksumFile(data, sumFile)
	require.NoError(t, err)
	assert.True(t, found)

	failures := map[string]struct {
		content   string
		wantError string
	}{
		"mismatch":  {strings.Repeat("0", 64), "checksum verification failed"},
		"empty":     {"", "is empty"},
		"malformed": {digest + "  data.txt\n", "invalid hex checksum"},
	}
	for name, tt := range failures {
		t.Run(name, func(t *testing.T) {
			write(tt.content)
			found, err := VerifyChecksumFile(data, sumFile)
			assert.True(t, found)
			assert.ErrorContains(t, err, tt.wantError)
		})
	}

	t.Run("unreadable", func(t *testing.T) {
		// A directory exists, but can't be read as a checksum file
		unreadable := filepath.Join(dir, "unreadable.sha256")
		require.NoError(t, os.Mkdir(unreadable, 0700))
		found, err := VerifyChecksumFile(data, unreadable)
		assert.True(t, found)
		assert.ErrorContains(t, err, "failed to load checksum")
	})

	t.Run("cannot be checked", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("a file name below a file does not fail the same way")
		}
		// Not "does not exist": a file is not a directory
		found, err := VerifyChecksumFile(data, filepath.Join(data, "data.sha256"))
		assert.False(t, found)
		assert.ErrorContains(t, err, "failed to check checksum file")
	})
}
