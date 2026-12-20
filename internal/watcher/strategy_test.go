package watcher

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/gitrgoliveira/vault-file-encryption/internal/crypto"
	"github.com/gitrgoliveira/vault-file-encryption/internal/logger"
	"github.com/gitrgoliveira/vault-file-encryption/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// loggedProgress returns the progress values in a log file, in order.
func loggedProgress(t *testing.T, logPath, message string) []string {
	t.Helper()
	data, err := os.ReadFile(logPath)
	require.NoError(t, err)

	var got []string
	for _, line := range bytes.Split(data, []byte("\n")) {
		if bytes.Contains(line, []byte(message)) {
			got = append(got, string(regexp.MustCompile(`\d+%`).Find(line)))
		}
	}
	return got
}

func TestStrategies_LogProgressEvery20Percent(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "test.log")
	log, err := logger.New("info", logPath)
	require.NoError(t, err)

	// 50 chunks, so logging every chunk would be obvious
	cfg := &crypto.EncryptorConfig{ChunkSize: 64 * 1024}
	source := filepath.Join(dir, "data.bin")
	require.NoError(t, os.WriteFile(source, make([]byte, 50*cfg.ChunkSize), 0600))

	encrypt := model.NewItem(model.OperationEncrypt, source, source+".enc")
	encrypt.KeyPath = source + ".key"
	decrypt := model.NewItem(model.OperationDecrypt, source+".enc", filepath.Join(dir, "out.bin"))
	decrypt.KeyPath = encrypt.KeyPath

	client := &mockVaultClient{}
	ctx := context.Background()
	require.NoError(t, NewEncryptStrategy(crypto.NewEncryptor(client, cfg), log, false).Process(ctx, encrypt))
	require.NoError(t, NewDecryptStrategy(crypto.NewDecryptor(client, cfg), log, false, false).Process(ctx, decrypt))
	require.NoError(t, log.Sync())

	want := []string{"20%", "40%", "60%", "80%", "100%"}
	assert.Equal(t, want, loggedProgress(t, logPath, "Encryption progress"))
	assert.Equal(t, want, loggedProgress(t, logPath, "Decryption progress"))
}

func TestDecryptStrategy_VerifyChecksumProblems(t *testing.T) {
	// A directory exists, but can't be read as a checksum file
	makeUnreadable := func(t *testing.T, checksumPath string) {
		require.NoError(t, os.Mkdir(checksumPath, 0700))
	}
	failures := map[string]struct {
		prepare    func(t *testing.T, checksumPath string)
		failOnRead bool
		wantError  string // empty when the file is accepted
	}{
		"empty": {
			prepare: func(t *testing.T, checksumPath string) {
				require.NoError(t, os.WriteFile(checksumPath, nil, 0600))
			},
			wantError: "is empty",
		},
		"malformed": {
			prepare: func(t *testing.T, checksumPath string) {
				require.NoError(t, os.WriteFile(checksumPath, []byte(strings.Repeat("0", 64)+"  data.bin\n"), 0600))
			},
			wantError: "invalid hex checksum",
		},
		"unreadable, accepted by default": {
			prepare: makeUnreadable,
		},
		"unreadable, set to fail": {
			prepare:    makeUnreadable,
			failOnRead: true,
			wantError:  "checksum file can't be read",
		},
	}

	for name, tt := range failures {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			log, err := logger.New("error", os.DevNull) // no file to keep open, which Windows could not remove
			require.NoError(t, err)

			source := filepath.Join(dir, "data.bin")
			require.NoError(t, os.WriteFile(source, []byte("content"), 0600))
			cfg := &crypto.EncryptorConfig{}
			client := &mockVaultClient{}
			encrypt := model.NewItem(model.OperationEncrypt, source, source+".enc")
			encrypt.KeyPath = source + ".key"
			ctx := context.Background()
			require.NoError(t, NewEncryptStrategy(crypto.NewEncryptor(client, cfg), log, false).Process(ctx, encrypt))

			tt.prepare(t, source+".sha256")
			decrypt := model.NewItem(model.OperationDecrypt, source+".enc", filepath.Join(dir, "out.bin"))
			decrypt.KeyPath = encrypt.KeyPath
			err = NewDecryptStrategy(crypto.NewDecryptor(client, cfg), log, true, tt.failOnRead).Process(ctx, decrypt)
			if tt.wantError == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, tt.wantError)
		})
	}
}
