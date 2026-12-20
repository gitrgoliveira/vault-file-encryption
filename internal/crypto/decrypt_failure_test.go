package crypto

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/gitrgoliveira/vault-file-encryption/internal/vault"
)

// encryptForTest encrypts content and returns the encrypted file and key paths.
func encryptForTest(t *testing.T, content []byte) (encrypted, key string) {
	t.Helper()
	dir := t.TempDir()
	source := filepath.Join(dir, "data.bin")
	require.NoError(t, os.WriteFile(source, content, 0600))

	encryptedKey, err := NewEncryptor(&mockVaultClient{}, nil).EncryptFile(context.Background(), source, source+".enc", nil)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(source+".key", []byte(encryptedKey), 0600))
	return source + ".enc", source + ".key"
}

// tamper changes the second chunk, so that the first one still decrypts.
func tamper(t *testing.T, encrypted string) {
	t.Helper()
	f, err := os.OpenFile(encrypted, os.O_WRONLY, 0)
	require.NoError(t, err)
	_, err = f.WriteAt([]byte("tampered"), DefaultChunkSize+1000)
	require.NoError(t, err)
	require.NoError(t, f.Close())
}

func TestDecryptor_FailedDecryptOutput(t *testing.T) {
	encrypted, key := encryptForTest(t, make([]byte, 3*DefaultChunkSize))
	tamper(t, encrypted)

	t.Run("kept by default", func(t *testing.T) {
		output := filepath.Join(t.TempDir(), "out.bin")
		err := NewDecryptor(&mockVaultClient{}, nil).DecryptFile(context.Background(), encrypted, key, output, nil)
		require.ErrorContains(t, err, "authentication failed")

		info, err := os.Stat(output)
		require.NoError(t, err)
		assert.Equal(t, int64(DefaultChunkSize), info.Size())
	})

	t.Run("deleted on request", func(t *testing.T) {
		output := filepath.Join(t.TempDir(), "out.bin")
		decryptor := NewDecryptor(&mockVaultClient{}, &EncryptorConfig{DeleteOnFailure: true})
		err := decryptor.DecryptFile(context.Background(), encrypted, key, output, nil)
		require.ErrorContains(t, err, "authentication failed")
		assert.NoFileExists(t, output)
	})
}

func TestDecryptor_DeleteOnFailure_KeepsUntouchedFile(t *testing.T) {
	_, key := encryptForTest(t, []byte("content"))
	output := filepath.Join(t.TempDir(), "out.bin")
	require.NoError(t, os.WriteFile(output, []byte("earlier file"), 0600))

	// These fail before the output file is opened
	decryptor := NewDecryptor(&mockVaultClient{}, &EncryptorConfig{DeleteOnFailure: true})
	missing := filepath.Join(t.TempDir(), "missing")
	require.Error(t, decryptor.DecryptFile(context.Background(), missing, key, output, nil))
	require.Error(t, decryptor.DecryptFile(context.Background(), missing, missing, output, nil))

	content, err := os.ReadFile(output)
	require.NoError(t, err)
	assert.Equal(t, "earlier file", string(content))
}

func TestDecryptor_WrongKeyLengthKeepsExistingOutput(t *testing.T) {
	_, key := encryptForTest(t, []byte("content"))
	encrypted := key[:len(key)-len(".key")] + ".enc"
	output := filepath.Join(t.TempDir(), "out.bin")
	require.NoError(t, os.WriteFile(output, []byte("earlier file"), 0600))

	shortKey := &mockVaultClient{decryptKeyFunc: func(ciphertext string) (*vault.DataKey, error) {
		return &vault.DataKey{Plaintext: make([]byte, 16), Ciphertext: ciphertext}, nil
	}}
	decryptor := NewDecryptor(shortKey, &EncryptorConfig{DeleteOnFailure: true})
	require.ErrorContains(t, decryptor.DecryptFile(context.Background(), encrypted, key, output, nil), "invalid data key")

	content, err := os.ReadFile(output)
	require.NoError(t, err)
	assert.Equal(t, "earlier file", string(content))
}

func TestDecryptor_OutputIsInputKeepsEncryptedFile(t *testing.T) {
	encrypted, key := encryptForTest(t, []byte("content"))
	before, err := os.ReadFile(encrypted)
	require.NoError(t, err)

	outputs := map[string]func(t *testing.T) string{
		"same path": func(*testing.T) string { return encrypted },
		"symbolic link to it": func(t *testing.T) string {
			if runtime.GOOS == "windows" {
				t.Skip("symbolic links need extra rights on Windows")
			}
			link := filepath.Join(t.TempDir(), "link")
			require.NoError(t, os.Symlink(encrypted, link))
			return link
		},
	}
	for name, output := range outputs {
		t.Run(name, func(t *testing.T) {
			decryptor := NewDecryptor(&mockVaultClient{}, &EncryptorConfig{DeleteOnFailure: true})
			err := decryptor.DecryptFile(context.Background(), encrypted, key, output(t), nil)
			require.ErrorContains(t, err, "is the encrypted file")

			after, err := os.ReadFile(encrypted)
			require.NoError(t, err, "--delete-on-failure must not delete it")
			assert.Equal(t, before, after)
		})
	}
}

func TestDecryptor_OutputIsKeyKeepsKeyFile(t *testing.T) {
	encrypted, key := encryptForTest(t, []byte("content"))
	before, err := os.ReadFile(key)
	require.NoError(t, err)

	decryptor := NewDecryptor(&mockVaultClient{}, &EncryptorConfig{DeleteOnFailure: true})
	err = decryptor.DecryptFile(context.Background(), encrypted, key, key, nil)
	require.ErrorContains(t, err, "is the key file")

	after, err := os.ReadFile(key)
	require.NoError(t, err, "--delete-on-failure must not delete it")
	assert.Equal(t, before, after)
}

func TestDeleteOutput_SymlinkAndDevice(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links and /dev/null are Unix features here")
	}

	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	link := filepath.Join(dir, "link")
	require.NoError(t, os.WriteFile(target, []byte("data"), 0600))
	require.NoError(t, os.Symlink(target, link))
	require.NoError(t, DeleteOutput(link))
	assert.NoFileExists(t, target)

	require.NoError(t, DeleteOutput(os.DevNull))
	_, err := os.Stat(os.DevNull)
	assert.NoError(t, err)
}

func TestDeleteOutput_EmptiesOtherHardLinks(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	other := filepath.Join(dir, "other")
	require.NoError(t, os.WriteFile(target, []byte("plaintext"), 0600))
	if err := os.Link(target, other); err != nil {
		t.Skipf("hard links are not supported here: %v", err)
	}

	require.NoError(t, DeleteOutput(target))

	assert.NoFileExists(t, target)
	content, err := os.ReadFile(other)
	require.NoError(t, err)
	assert.Empty(t, content, "the plaintext must not stay readable through another link")
}

func TestDeleteOutput_LeavesPipeAlone(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("needs /proc/self/fd, where a pipe is a link to pipe:[N]")
	}

	r, w, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() { _ = r.Close(); _ = w.Close() })

	require.NoError(t, DeleteOutput(fmt.Sprintf("/proc/self/fd/%d", w.Fd())))
}

func TestDeleteOutput_EmptiesFileBehindDevFd(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs /dev/fd")
	}

	// This is what -o /dev/stdout becomes when stdout is redirected to a file.
	// macOS can't remove such a path, Linux resolves it to the real file.
	path := filepath.Join(t.TempDir(), "out.bin")
	f, err := os.Create(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = f.Close() })
	_, err = f.WriteString("partial plaintext")
	require.NoError(t, err)

	require.NoError(t, DeleteOutput(fmt.Sprintf("/dev/fd/%d", f.Fd())))

	content, err := os.ReadFile(path)
	if err == nil {
		assert.Empty(t, content)
	} else {
		assert.ErrorIs(t, err, os.ErrNotExist)
	}
}

func TestDecryptor_WritesToWriteOnlyDescriptor(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs /dev/fd")
	}

	// -o /dev/stdout with stdout redirected by the shell: opened write-only.
	// macOS refuses to reopen such a descriptor for reading and writing.
	encrypted, key := encryptForTest(t, []byte("content"))
	path := filepath.Join(t.TempDir(), "out.bin")
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE, 0600)
	require.NoError(t, err)
	t.Cleanup(func() { _ = f.Close() })

	err = NewDecryptor(&mockVaultClient{}, nil).DecryptFile(context.Background(), encrypted, key, fmt.Sprintf("/dev/fd/%d", f.Fd()), nil)
	require.NoError(t, err)

	content, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "content", string(content))
}

func TestDecryptor_FullDiskIsAnError(t *testing.T) {
	const alwaysFull = "/dev/full"
	if _, err := os.Stat(alwaysFull); err != nil {
		t.Skip("needs " + alwaysFull)
	}

	// Smaller than a chunk: a buffered write would only fail when flushed
	encrypted, key := encryptForTest(t, []byte("content"))
	err := NewDecryptor(&mockVaultClient{}, nil).DecryptFile(context.Background(), encrypted, key, alwaysFull, nil)
	require.Error(t, err)
}
