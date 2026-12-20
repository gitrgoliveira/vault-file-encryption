package crypto

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"

	fileencrypt "github.com/gitrgoliveira/go-fileencrypt"
	"github.com/gitrgoliveira/vault-file-encryption/internal/vault"
)

// VaultClient interface defines the methods needed from vault client
type VaultClient interface {
	GenerateDataKey() (*vault.DataKey, error)
	DecryptDataKey(ciphertext string) (*vault.DataKey, error)
}

// DefaultChunkSize for file operations: 1MB
const DefaultChunkSize = 1024 * 1024

// EncryptorConfig holds configuration for the Encryptor
type EncryptorConfig struct {
	ChunkSize int // Chunk size in bytes
}

// Encryptor handles file encryption using envelope encryption
type Encryptor struct {
	vaultClient VaultClient
	config      *EncryptorConfig
}

// NewEncryptor creates a new Encryptor with the given configuration
func NewEncryptor(vaultClient VaultClient, cfg *EncryptorConfig) *Encryptor {
	if cfg == nil || cfg.ChunkSize == 0 {
		cfg = &EncryptorConfig{ChunkSize: DefaultChunkSize}
	}

	return &Encryptor{
		vaultClient: vaultClient,
		config:      cfg,
	}
}

// EncryptFile encrypts a file using envelope encryption and returns the encrypted data key.
// progressCallback, if not nil, receives a fraction from 0 to 1: see NewProgressReporter.
func (e *Encryptor) EncryptFile(ctx context.Context, sourcePath, destPath string, progressCallback func(float64)) (string, error) {
	// Generate a new data encryption key from Vault
	dataKey, err := e.vaultClient.GenerateDataKey()
	if err != nil {
		return "", fmt.Errorf("failed to generate data key: %w", err)
	}
	// Ensure the plaintext key is wiped from memory when we're done
	defer dataKey.Destroy()

	// Encrypt the file using the plaintext key
	var opts []fileencrypt.Option
	if e.config.ChunkSize != 0 {
		opt, err := fileencrypt.WithChunkSize(e.config.ChunkSize)
		if err != nil {
			return "", fmt.Errorf("invalid chunk size: %w", err)
		}
		opts = append(opts, opt)
	}
	if progressCallback != nil {
		opts = append(opts, fileencrypt.WithProgress(progressCallback))
	}

	if err := fileencrypt.EncryptFile(ctx, sourcePath, destPath, dataKey.Plaintext, opts...); err != nil {
		return "", fmt.Errorf("failed to encrypt file: %w", err)
	}

	// Return the encrypted data key
	return dataKey.Ciphertext, nil
}

// Decryptor handles file decryption using envelope encryption
type Decryptor struct {
	vaultClient VaultClient
	config      *EncryptorConfig // Reuse EncryptorConfig
}

// NewDecryptor creates a new Decryptor with the given configuration
func NewDecryptor(vaultClient VaultClient, cfg *EncryptorConfig) *Decryptor {
	config := EncryptorConfig{}
	if cfg != nil {
		config = *cfg
	}
	if config.ChunkSize == 0 {
		config.ChunkSize = DefaultChunkSize
	}

	return &Decryptor{
		vaultClient: vaultClient,
		config:      &config,
	}
}

// DecryptFile decrypts a file using envelope encryption.
// progressCallback, if not nil, receives a fraction from 0 to 1: see NewProgressReporter.
func (d *Decryptor) DecryptFile(ctx context.Context, encryptedPath, keyPath, destPath string, progressCallback func(float64)) error {
	// Read encrypted data key from file
	encryptedKeyData, err := os.ReadFile(keyPath) // #nosec G304 - intentional file encryption tool
	if err != nil {
		return fmt.Errorf("failed to read key file: %w", err)
	}

	// Decrypt the data key using Vault
	dataKey, err := d.vaultClient.DecryptDataKey(string(encryptedKeyData))
	if err != nil {
		return fmt.Errorf("failed to decrypt data key: %w", err)
	}
	// Ensure the plaintext key is wiped from memory when we're done
	defer dataKey.Destroy()

	// Check it here, before the output file is opened: the library would only
	// reject it afterwards, with an existing output file already emptied.
	if len(dataKey.Plaintext) != fileencrypt.DefaultKeySize {
		return fmt.Errorf("invalid data key: got %d bytes, need %d", len(dataKey.Plaintext), fileencrypt.DefaultKeySize)
	}

	// Decrypt the file using the plaintext key
	var opts []fileencrypt.Option
	if d.config.ChunkSize != 0 {
		opt, err := fileencrypt.WithChunkSize(d.config.ChunkSize)
		if err != nil {
			return fmt.Errorf("invalid chunk size: %w", err)
		}
		opts = append(opts, opt)
	}
	if progressCallback != nil {
		opts = append(opts, fileencrypt.WithProgress(progressCallback))
	}

	src, err := os.Open(encryptedPath) // #nosec G304 - intentional file encryption tool
	if err != nil {
		return fmt.Errorf("failed to open encrypted file: %w", err)
	}
	defer func() { _ = src.Close() }()

	// Opening the output below empties it, which would destroy the encrypted file
	// or the key file, and with it the only way to decrypt the data.
	srcInfo, err := src.Stat()
	if err != nil {
		return fmt.Errorf("failed to read encrypted file: %w", err)
	}
	keyInfo, err := os.Stat(keyPath)
	if err != nil {
		return fmt.Errorf("failed to read key file: %w", err)
	}
	if destInfo, err := os.Stat(destPath); err == nil {
		if os.SameFile(srcInfo, destInfo) {
			return fmt.Errorf("output file %s is the encrypted file; choose another output path", destPath)
		}
		if os.SameFile(keyInfo, destInfo) {
			return fmt.Errorf("output file %s is the key file; choose another output path", destPath)
		}
	}

	// Write-only, so that -o /dev/stdout works when the shell opened stdout write-only
	dest, err := os.OpenFile(destPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0666) // #nosec G302 G304 - same mode as os.Create; intentional file encryption tool
	if err != nil {
		return fmt.Errorf("failed to create output file: %w", err)
	}

	err = fileencrypt.DecryptStream(ctx, bufio.NewReaderSize(src, d.config.ChunkSize), dest, dataKey.Plaintext, opts...)
	if closeErr := dest.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return &OutputOpenedError{Err: fmt.Errorf("failed to decrypt file: %w", err)}
	}

	return nil
}

// OutputOpenedError is the error DecryptFile returns when it fails after it has
// opened the output file. That file holds the chunks decrypted before the failure,
// and the caller may delete it: see DeleteOutput. An error that comes earlier
// leaves the output file as it was, and is not this type.
type OutputOpenedError struct {
	Err error
}

func (e *OutputOpenedError) Error() string { return e.Err.Error() }

func (e *OutputOpenedError) Unwrap() error { return e.Err }

// DeleteOutput deletes the output file of a failed decryption. It follows
// symbolic links, so the data is deleted and not only the link to it. It empties
// the file before removing it, so the data is gone from any other hard link too.
// It leaves anything that is not a regular file alone, such as a pipe or /dev/null.
//
// On macOS, /dev/stdout redirected to a file resolves to /dev/fd/1, which can't
// be removed. There the file is only emptied, through the open descriptor.
func DeleteOutput(path string) error {
	// Check the kind first: on Linux a pipe such as /dev/stdout is a link to
	// "pipe:[N]", which EvalSymlinks cannot resolve.
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("failed to delete output file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil
	}
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return fmt.Errorf("failed to delete output file: %w", err)
	}
	if err := truncateOutput(target); err != nil {
		return err
	}
	if filepath.Dir(target) == "/dev/fd" {
		return nil
	}
	if err := os.Remove(target); err != nil {
		return fmt.Errorf("failed to delete output file: %w", err)
	}
	return nil
}

// truncateOutput empties the file at path, so its data is gone from every hard
// link and from a /dev/fd path that can't be removed.
func truncateOutput(path string) error {
	f, err := os.OpenFile(path, os.O_WRONLY, 0) // #nosec G304 - the output path chosen by the user
	if err != nil {
		return fmt.Errorf("failed to delete output file: %w", err)
	}
	err = f.Truncate(0)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("failed to delete output file: %w", err)
	}
	return nil
}
