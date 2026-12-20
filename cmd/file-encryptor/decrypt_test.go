package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupCLI points the commands at a fake Vault and encrypts a three-chunk file.
// It returns the path of the original file.
func setupCLI(t *testing.T) string {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{
			"plaintext":  base64.StdEncoding.EncodeToString(make([]byte, 32)),
			"ciphertext": "vault:v1:test",
		}})
	}))
	t.Cleanup(server.Close)

	dir := t.TempDir()
	oldConfig, oldOutput := configFile, logOutput
	t.Cleanup(func() { configFile, logOutput = oldConfig, oldOutput })
	configFile = filepath.Join(dir, "config.hcl")
	logOutput = filepath.Join(dir, "test.log")

	require.NoError(t, os.WriteFile(configFile, fmt.Appendf(nil, `
vault {
  agent_address = %q
  transit_mount = "transit"
  key_name      = "test"
}
encryption {
  source_dir           = "unused"
  dest_dir             = "unused"
  source_file_behavior = "keep"
}
queue {
  state_path = "unused"
}
logging {
  level = "info"
}
`, server.URL), 0600))

	source := filepath.Join(dir, "data.bin")
	require.NoError(t, os.WriteFile(source, make([]byte, 3<<20), 0600))
	require.NoError(t, runEncrypt(source, source+".enc", source+".key", true, "1MB"))
	return source
}

func TestRunDecrypt_FailureOutput(t *testing.T) {
	failures := map[string]struct {
		breakInput func(t *testing.T, source string)
		wantError  string
		wantKept   int64
	}{
		"tampered file": {
			breakInput: func(t *testing.T, source string) {
				f, err := os.OpenFile(source+".enc", os.O_WRONLY, 0)
				require.NoError(t, err)
				_, err = f.WriteAt([]byte("tampered"), 1<<20+1000)
				require.NoError(t, err)
				require.NoError(t, f.Close())
			},
			wantError: "authentication failed",
			wantKept:  1_000_000, // the first chunk: "1MB" is decimal
		},
		"checksum mismatch": {
			breakInput: func(t *testing.T, source string) {
				require.NoError(t, os.WriteFile(source+".sha256", []byte(strings.Repeat("0", 64)), 0600))
			},
			wantError: "checksum verification failed",
			wantKept:  3 << 20,
		},
		"empty checksum file": {
			breakInput: func(t *testing.T, source string) {
				require.NoError(t, os.WriteFile(source+".sha256", nil, 0600))
			},
			wantError: "is empty",
			wantKept:  3 << 20,
		},
		"malformed checksum file": {
			breakInput: func(t *testing.T, source string) {
				// The sha256sum format: the digest, then the file name
				require.NoError(t, os.WriteFile(source+".sha256", []byte(strings.Repeat("0", 64)+"  data.bin\n"), 0600))
			},
			wantError: "invalid hex checksum",
			wantKept:  3 << 20,
		},
	}

	for name, tt := range failures {
		t.Run(name, func(t *testing.T) {
			source := setupCLI(t)
			tt.breakInput(t, source)
			output := source + ".out"

			err := runDecrypt(source+".enc", source+".key", output, true, true)
			require.ErrorContains(t, err, tt.wantError)
			assert.NoFileExists(t, output, "--delete-on-failure deletes the output")

			err = runDecrypt(source+".enc", source+".key", output, true, false)
			require.ErrorContains(t, err, tt.wantError)
			info, err := os.Stat(output)
			require.NoError(t, err, "without the flag the output stays")
			assert.Equal(t, tt.wantKept, info.Size())
		})
	}
}

func TestRunDecrypt_DeleteOnFailureKeepsFilesDecryptNeverWrote(t *testing.T) {
	source := setupCLI(t)
	encrypted, err := os.ReadFile(source + ".enc")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(source+".out", []byte("earlier file"), 0600))

	// A missing key file fails before the output is opened
	err = runDecrypt(source+".enc", source+".nokey", source+".out", false, true)
	require.Error(t, err)
	content, err := os.ReadFile(source + ".out")
	require.NoError(t, err, "the earlier output is not decrypt's to delete")
	assert.Equal(t, "earlier file", string(content))

	// So does an output that is the encrypted file
	err = runDecrypt(source+".enc", source+".key", source+".enc", false, true)
	require.ErrorContains(t, err, "is the encrypted file")
	after, err := os.ReadFile(source + ".enc")
	require.NoError(t, err)
	assert.Equal(t, encrypted, after)
}

func TestRunDecrypt_VerifyChecksumNeedsReadableOutput(t *testing.T) {
	outputs := map[string]struct {
		prepare   func(t *testing.T, output string)
		wantError string
	}{
		"not a regular file": {
			prepare: func(t *testing.T, output string) {
				require.NoError(t, os.Mkdir(output, 0700))
			},
			wantError: "is not a regular file",
		},
		"write-only file": {
			prepare: func(t *testing.T, output string) {
				if runtime.GOOS == "windows" || os.Geteuid() == 0 {
					t.Skip("needs permissions that are enforced")
				}
				require.NoError(t, os.WriteFile(output, []byte("earlier file"), 0200))
			},
			wantError: "read back",
		},
	}

	for name, tt := range outputs {
		t.Run(name, func(t *testing.T) {
			source := setupCLI(t)
			output := source + ".out"
			tt.prepare(t, output)

			err := runDecrypt(source+".enc", source+".key", output, true, true)
			require.ErrorContains(t, err, tt.wantError)

			_, err = os.Stat(output)
			require.NoError(t, err, "nothing was decrypted, so nothing is deleted")
			if info, _ := os.Stat(output); info.Mode().IsRegular() {
				require.NoError(t, os.Chmod(output, 0600))
				content, err := os.ReadFile(output)
				require.NoError(t, err)
				assert.Equal(t, "earlier file", string(content))
			}
		})
	}

	t.Run("no checksum file", func(t *testing.T) {
		source := setupCLI(t)
		require.NoError(t, os.Remove(source+".sha256"))
		require.NoError(t, runDecrypt(source+".enc", source+".key", os.DevNull, true, true))
	})

	t.Run("output is the checksum file", func(t *testing.T) {
		source := setupCLI(t)
		before, err := os.ReadFile(source + ".sha256")
		require.NoError(t, err)

		err = runDecrypt(source+".enc", source+".key", source+".sha256", true, true)
		require.ErrorContains(t, err, "is the checksum file")

		after, err := os.ReadFile(source + ".sha256")
		require.NoError(t, err, "nothing was decrypted, so nothing is deleted")
		assert.Equal(t, before, after)
	})

	t.Run("output is where a missing checksum file would be", func(t *testing.T) {
		source := setupCLI(t)
		require.NoError(t, os.Remove(source+".sha256"))

		// There is nothing to verify against: the output must not become the checksum file
		require.NoError(t, runDecrypt(source+".enc", source+".key", source+".sha256", true, true))

		want, err := os.ReadFile(source)
		require.NoError(t, err)
		got, err := os.ReadFile(source + ".sha256")
		require.NoError(t, err, "the decrypted output stays")
		assert.Equal(t, want, got)
	})

	t.Run("checksum file that cannot be checked", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("symbolic links need extra rights on Windows")
		}
		source := setupCLI(t)
		// A link to itself: os.Stat fails, but not with "does not exist"
		require.NoError(t, os.Remove(source+".sha256"))
		require.NoError(t, os.Symlink(source+".sha256", source+".sha256"))

		err := runDecrypt(source+".enc", source+".key", source+".out", true, true)
		require.ErrorContains(t, err, "failed to check checksum file")
		assert.NoFileExists(t, source+".out", "it fails before decrypting")
	})

	t.Run("not requested", func(t *testing.T) {
		source := setupCLI(t)
		require.NoError(t, runDecrypt(source+".enc", source+".key", os.DevNull, false, false))
	})
}

func TestRunDecrypt_SuccessKeepsOutput(t *testing.T) {
	source := setupCLI(t)
	require.NoError(t, runDecrypt(source+".enc", source+".key", source+".out", true, true))

	want, err := os.ReadFile(source)
	require.NoError(t, err)
	got, err := os.ReadFile(source + ".out")
	require.NoError(t, err)
	assert.Equal(t, want, got)

	log, err := os.ReadFile(logOutput)
	require.NoError(t, err)
	assert.Equal(t, 2, strings.Count(string(log), "100%"), "encrypt and decrypt each log completion once")
}
