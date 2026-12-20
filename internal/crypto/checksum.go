package crypto

import (
	"errors"
	"fmt"
	"os"
	"strings"

	fileencrypt "github.com/gitrgoliveira/go-fileencrypt"
)

// CalculateChecksum calculates SHA256 checksum of a file
func CalculateChecksum(filePath string) (string, error) {
	checksum, err := fileencrypt.CalculateChecksumHex(filePath)
	if err != nil {
		return "", fmt.Errorf("failed to calculate checksum: %w", err)
	}
	return checksum, nil
}

// VerifyChecksum verifies that a file's checksum matches the expected value
func VerifyChecksum(filePath, expectedChecksum string) (bool, error) {
	return fileencrypt.VerifyChecksumHex(filePath, expectedChecksum)
}

// SaveChecksum saves a checksum to a file
func SaveChecksum(checksum, checksumPath string) error {
	if err := os.WriteFile(checksumPath, []byte(checksum), 0600); err != nil { // #nosec G306 - checksum file
		return fmt.Errorf("failed to save checksum: %w", err)
	}
	return nil
}

// LoadChecksum loads a checksum from a file
func LoadChecksum(checksumPath string) (string, error) {
	data, err := os.ReadFile(checksumPath) // #nosec G304 - intentional file encryption tool
	if err != nil {
		return "", fmt.Errorf("failed to load checksum: %w", err)
	}
	return strings.TrimSpace(string(data)), nil
}

// ErrChecksumUnreadable means that a checksum file exists but can't be read, so
// nothing was verified.
var ErrChecksumUnreadable = errors.New("checksum file can't be read")

// VerifyChecksumFile checks a file against the checksum file saved when it was
// encrypted. found is false when there is no checksum file: nothing was checked,
// and that is not an error. A checksum file that can't be read is
// ErrChecksumUnreadable. One that is empty or does not hold a hex digest is an
// error too, as is a file that does not match it.
func VerifyChecksumFile(filePath, checksumPath string) (found bool, err error) {
	if _, err := os.Stat(checksumPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("%w: %w", ErrChecksumUnreadable, err)
	}

	expectedChecksum, err := LoadChecksum(checksumPath)
	if err != nil {
		return true, fmt.Errorf("%w: %w", ErrChecksumUnreadable, err)
	}
	if expectedChecksum == "" {
		return true, fmt.Errorf("checksum file %s is empty", checksumPath)
	}

	valid, err := VerifyChecksum(filePath, expectedChecksum)
	if err != nil {
		return true, fmt.Errorf("failed to verify checksum: %w", err)
	}
	if !valid {
		return true, fmt.Errorf("checksum verification failed")
	}
	return true, nil
}
