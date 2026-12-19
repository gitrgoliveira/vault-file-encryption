package watcher

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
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
	require.NoError(t, NewDecryptStrategy(crypto.NewDecryptor(client, cfg), log, false).Process(ctx, decrypt))
	require.NoError(t, log.Sync())

	want := []string{"20%", "40%", "60%", "80%", "100%"}
	assert.Equal(t, want, loggedProgress(t, logPath, "Encryption progress"))
	assert.Equal(t, want, loggedProgress(t, logPath, "Decryption progress"))
}
