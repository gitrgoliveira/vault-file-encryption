# CLI Mode - One-Off Encryption/Decryption (Windows)

This document describes the CLI mode for one-off file encryption and decryption operations on **Windows** platforms.

> For Unix/Linux/macOS instructions, see [CLI_MODE.md](CLI_MODE.md)

## Overview

In addition to the service mode (continuous file watching), the application supports CLI mode for encrypting or decrypting individual files on demand. This is useful for:

- Ad-hoc encryption of sensitive files
- Batch processing via PowerShell scripts
- Testing and validation
- Integration with other tools and workflows

## Commands

### Watch Command (Service Mode)

Runs the continuous file watching service.

```powershell
.\file-encryptor.exe watch -c config.hcl
```

**Options:**
- `-c, --config`: Configuration file path (default: config.hcl)
- `-l, --log-level`: Log level (debug, info, error)
- `-o, --log-output`: Log output (stdout, stderr, or file path)

### Encrypt Command (One-Off)

Encrypts a single file using Vault Transit Engine.

```powershell
.\file-encryptor.exe encrypt -i input.txt -o output.txt.enc
```

**Options:**
- `-i, --input`: Input file to encrypt (required)
- `-o, --output`: Output encrypted file (required)
- `-k, --key`: Output key file (default: `<input>.key`)
- `--checksum`: Calculate and save SHA256 checksum
- `-c, --config`: Configuration file for Vault settings (default: config.hcl)
- `-l, --log-level`: Log level
- `-o, --log-output`: Log output

**Examples:**

```powershell
# Basic encryption
.\file-encryptor.exe encrypt -i sensitive-data.pdf -o sensitive-data.pdf.enc

# Specify custom key file location
.\file-encryptor.exe encrypt -i data.txt -o encrypted\data.txt.enc -k keys\data.txt.key

# Encrypt with checksum
.\file-encryptor.exe encrypt -i document.docx -o document.docx.enc --checksum

# Encrypt with debug logging
.\file-encryptor.exe encrypt -i file.bin -o file.bin.enc -l debug
```

**Output Files:**
- `<output>`: Encrypted file
- `<input>.key`: Encrypted data encryption key (named after input file)
- `<input>.sha256`: Checksum file of original input (if `--checksum` specified)

### Decrypt Command (One-Off)

Decrypts a single file that was encrypted with Vault Transit Engine.

```powershell
.\file-encryptor.exe decrypt -i input.txt.enc -k input.txt.key -o output.txt
```

**Options:**
- `-i, --input`: Encrypted file to decrypt (required)
- `-k, --key`: Key file (required)
- `-o, --output`: Output decrypted file (required)
- `--verify-checksum`: Verify SHA256 checksum if available
- `--delete-on-failure`: Delete the output file if decryption or checksum verification fails (default: keep it)
- `-c, --config`: Configuration file for Vault settings (default: config.hcl)
- `-l, --log-level`: Log level
- `-o, --log-output`: Log output

**Examples:**

```powershell
# Basic decryption
.\file-encryptor.exe decrypt -i sensitive-data.pdf.enc -k sensitive-data.pdf.key -o sensitive-data.pdf

# Decrypt with checksum verification
.\file-encryptor.exe decrypt -i document.docx.enc -k document.docx.key -o document.docx --verify-checksum

# Delete the output file if decryption or verification fails
.\file-encryptor.exe decrypt -i document.docx.enc -k document.docx.key -o document.docx --verify-checksum --delete-on-failure

# Decrypt with debug logging
.\file-encryptor.exe decrypt -i file.bin.enc -k file.bin.key -o file.bin -l debug
```

`--verify-checksum` reads the checksum from the input path without `.enc`, plus `.sha256`: for `document.docx.enc` it is `document.docx.sha256`, in the same directory as the encrypted file. `encrypt --checksum` writes `<input>.sha256` next to the original file, so when the encrypted file goes to another directory or has another name, move the `.sha256` file to match. If there is no file at that path, `decrypt` logs "Checksum file not found, skipping verification", checks nothing and exits with status 0.

## Configuration Requirements

CLI mode requires minimal configuration - only Vault connection settings are needed.

### Minimal Configuration for CLI Mode

```hcl
# config.hcl - Minimal configuration for CLI mode

vault {
  agent_address = "http://127.0.0.1:8200"
  transit_mount = "transit"
  key_name = "file-encryption-key"
}

# Logging configuration (optional)
logging {
  level = "info"
  format = "text"
}
```

The following configuration sections are **NOT required** for CLI mode:
- `encryption` (source/dest directories)
- `decryption` (source/dest directories)
- `queue` (state path, retries)

## Windows-Specific Considerations

### Path Separators

Windows uses backslashes (`\`) for paths, but the application accepts both:

```powershell
# Both work
.\file-encryptor.exe encrypt -i C:\data\file.txt -o C:\encrypted\file.enc
.\file-encryptor.exe encrypt -i C:/data/file.txt -o C:/encrypted/file.enc
```

### File Permissions

On Windows, use `icacls` to set restrictive permissions:

```powershell
# Make key file readable only by current user
icacls data.key /inheritance:r /grant:r "%USERNAME%:R"
```

### PowerShell Execution Policy

If running scripts, you may need to adjust the execution policy:

```powershell
# Check current policy
Get-ExecutionPolicy

# Set to allow local scripts (run as Administrator)
Set-ExecutionPolicy -ExecutionPolicy RemoteSigned -Scope CurrentUser
```

### Environment Variables

Set environment variables in PowerShell:

```powershell
$env:VAULT_ADDR = "https://vault.example.com:8200"
$env:VAULT_TOKEN = "your-token-here"
```

Or use System Properties → Environment Variables for persistent settings.

## PowerShell Script Integration

### Batch Encryption Example

```powershell
# encrypt-batch.ps1
# Encrypt all files in a directory

param(
    [string]$SourceDir = "C:\data\source",
    [string]$DestDir = "C:\data\encrypted"
)

$files = Get-ChildItem -Path $SourceDir -File

foreach ($file in $files) {
    $filename = $file.Name
    Write-Host "Encrypting $filename..."
    
    & .\file-encryptor.exe encrypt `
        -i $file.FullName `
        -o "$DestDir\$filename.enc" `
        -k "$DestDir\$filename.key" `
        --checksum
    
    if ($LASTEXITCODE -eq 0) {
        # decrypt looks for the checksum file next to the .enc file.
        # -Force replaces the checksum left by an earlier run; without it
        # Move-Item fails and the old checksum stays beside the new .enc file.
        Move-Item -Force "$($file.FullName).sha256" "$DestDir\$filename.sha256"
        Write-Host "[OK] $filename encrypted successfully" -ForegroundColor Green
    } else {
        Write-Host "[FAILED] Failed to encrypt $filename" -ForegroundColor Red
    }
}
```

**Usage:**
```powershell
.\encrypt-batch.ps1 -SourceDir "C:\data\source" -DestDir "C:\data\encrypted"
```

### Batch Decryption Example

```powershell
# decrypt-batch.ps1
# Decrypt all .enc files in a directory

param(
    [string]$SourceDir = "C:\data\encrypted",
    [string]$DestDir = "C:\data\decrypted"
)

$encFiles = Get-ChildItem -Path $SourceDir -Filter "*.enc"

foreach ($encFile in $encFiles) {
    $filename = $encFile.BaseName  # Remove .enc extension
    $keyFile = "$($encFile.FullName.Replace('.enc', '.key'))"
    
    if (-not (Test-Path $keyFile)) {
        Write-Host "[ERROR] Key file not found for $filename" -ForegroundColor Red
        continue
    }
    
    Write-Host "Decrypting $filename..."
    
    & .\file-encryptor.exe decrypt `
        -i $encFile.FullName `
        -k $keyFile `
        -o "$DestDir\$filename" `
        --verify-checksum
    
    if ($LASTEXITCODE -eq 0) {
        Write-Host "[OK] $filename decrypted successfully" -ForegroundColor Green
    } else {
        Write-Host "[FAILED] Failed to decrypt $filename" -ForegroundColor Red
    }
}
```

**Usage:**
```powershell
.\decrypt-batch.ps1 -SourceDir "C:\data\encrypted" -DestDir "C:\data\decrypted"
```

## Progress Reporting

For large files, progress is logged every 20%:

```
time=2025-11-05T10:30:45.120Z level=INFO msg="Encrypting file" input=largefile.bin output=largefile.bin.enc
time=2025-11-05T10:30:46.310Z level=INFO msg="Encryption progress" file=largefile.bin progress=20%
time=2025-11-05T10:30:47.455Z level=INFO msg="Encryption progress" file=largefile.bin progress=40%
time=2025-11-05T10:30:48.602Z level=INFO msg="Encryption progress" file=largefile.bin progress=60%
time=2025-11-05T10:30:49.748Z level=INFO msg="Encryption progress" file=largefile.bin progress=80%
time=2025-11-05T10:30:50.890Z level=INFO msg="Encryption progress" file=largefile.bin progress=100%
time=2025-11-05T10:30:50.920Z level=INFO msg="Encrypted data key saved" key_file=largefile.bin.key
time=2025-11-05T10:30:50.935Z level=INFO msg="File encrypted successfully" input=largefile.bin output=largefile.bin.enc key_file=largefile.bin.key
```

## Error Handling

### Failed Decryption

`decrypt` writes each chunk to the output path as soon as it is authenticated, and exits with status 1 if anything fails. By default, a failed decrypt leaves its output file in place. After a tampered or damaged input, that file holds the part that was decrypted before the failure. After a checksum mismatch, or when the `.sha256` file is unreadable, empty or does not hold only the hex digest, it holds the whole decrypted file. Check the exit status before you use the output, or add `--delete-on-failure` to have it deleted:

```powershell
.\file-encryptor.exe decrypt -i document.docx.enc -k document.docx.key -o document.docx --verify-checksum --delete-on-failure
```

- A file that was already at the output path is overwritten as soon as decryption starts, with or without the flag. If the command fails before that, for example because Vault can't be reached, the existing file isn't touched or deleted.
- If the process is killed or interrupted, a partial file can remain even with the flag.
- Output that isn't a regular file, such as a pipe, is never deleted.
- If the output path is a symbolic link, the file it points to is deleted and the link stays behind, dangling. The data is also emptied from any other hard link to that file.
- If the output file can't be deleted, `decrypt` still exits with status 1 and adds `failed to delete output file` to its error. The file can be left in place, or emptied but still there if only the removal failed, so check the path before you use it.
- `--delete-on-failure` applies to the `decrypt` command only. `watch` mode keeps the output of a failed decryption.

### Decrypt Output Paths

- `decrypt` refuses to use the encrypted input file or the key file as its output, so neither is ever emptied or deleted. With `--verify-checksum` and a `.sha256` file it refuses that file too.
- When there is a `.sha256` file, `--verify-checksum` needs an output file it can read back. It fails before anything is decrypted for output that isn't a regular file. Without a `.sha256` file there is nothing to check and decryption goes ahead.

### Checksums in Watch Mode

With `verify_checksum = true` in the `decryption` block, `watch` mode accepts a file that has no `.sha256` file. It fails a file whose `.sha256` file is empty or does not hold only the hex digest, the same as a mismatch.

If the `.sha256` file exists but can't be read, `watch` mode logs an error and accepts the file unverified. Set `fail_on_unreadable_checksum = true` in the `decryption` block to fail the file instead, as `decrypt --verify-checksum` does.

What this does to the files depends on the outcome. A file that `watch` mode accepts counts as decrypted: the `.enc` file, its key file and its `.sha256` file are archived or deleted according to `source_file_behavior` in the `decryption` block. With `source_file_behavior = "keep"` they stay in `source_dir`. A file that `watch` mode fails is logged as an error, and its `.enc` file is moved to the `failed` folder inside the `decryption` `source_dir`. Its key file and `.sha256` file stay where they are, and the decrypted file stays in `dest_dir`.

Because the file is moved to `failed` while `max_retries` still allows attempts, `watch` mode queues the file for retry. Each retry looks for the file at its old path, doesn't find it, and logs a further error. These errors are noise: they don't mean the file is lost. After you fix the cause, move the `.enc` file from `failed` back to `source_dir`. With `max_retries = 1` there is no retry, so the file goes to the `dlq` folder in `source_dir` instead of `failed`.

### Common Errors and Solutions

**Error**: `input file not found`
```
Solution: Verify the input file path is correct. Use absolute paths or ensure current directory is correct.
Example: .\file-encryptor.exe encrypt -i C:\full\path\to\file.txt -o C:\output\file.enc
```

**Error**: `failed to load configuration`
```
Solution: Ensure config file exists and contains valid Vault settings
Example: .\file-encryptor.exe encrypt -i file.txt -o file.enc -c C:\path\to\config.hcl
```

**Error**: `vault health check failed`
```
Solution: Ensure Vault Agent is running and accessible at the configured address
Check: netstat -an | findstr "8200" to verify port is listening
```

**Error**: `failed to generate data key`
```
Solution: Check Vault connectivity and ensure the transit key exists and you have permission
```

**Error**: `checksum verification failed`
```
Solution: The decrypted file does not match the saved .sha256 file. Check that both belong to the same original file.
The decrypted file stays at the output path unless you use --delete-on-failure.
```

**Error**: `--verify-checksum needs an output file that can be read back`
```
Solution: The output path is a pipe or another file that is not a regular file, or a file that can't be opened for reading. Write to a regular file, or decrypt without --verify-checksum.
```

**Error**: `output file ... is the encrypted file`, `output file ... is the key file` or `output file ... is the checksum file`
```
Solution: The output path is the encrypted input file, its key file or its .sha256 file (the .sha256 file is checked only with --verify-checksum), or a link to one of them. Decrypting there would overwrite it. Choose another output path.
```

**Error**: `checksum file ... is empty`, `checksum file can't be read` or `failed to verify checksum: invalid hex checksum`
```
Solution: The .sha256 file next to the input is empty, cannot be read, or holds more than the hex digest (a file in the `sha256sum` format, with a file name after the digest, is not accepted), so the decrypted file cannot be checked. Restore the .sha256 file, or decrypt without --verify-checksum.
The decrypted file stays at the output path unless you use --delete-on-failure, which deletes it.
```

**Error**: `failed to delete output file`
```
Solution: --delete-on-failure could not delete the output of a failed decryption, for example because you can't write to the file or its folder. The command also reports why decryption failed. Delete the file yourself and fix the permissions.
```

## Testing CLI Mode

### PowerShell Integration Test

```powershell
# test-cli.ps1
# Integration test for CLI mode

$ErrorActionPreference = "Stop"

Write-Host "Testing CLI mode..."

# Test encryption
"secret data" | Out-File -FilePath test.txt -Encoding ASCII -NoNewline
.\file-encryptor.exe encrypt -i test.txt -o test.txt.enc --checksum

if ($LASTEXITCODE -ne 0) {
    Write-Host "[ERROR] Encryption failed" -ForegroundColor Red
    exit 1
}
Write-Host "[OK] Encryption successful" -ForegroundColor Green

# Verify files exist
if (-not (Test-Path test.txt.enc)) {
    Write-Host "[ERROR] Encrypted file not created" -ForegroundColor Red
    exit 1
}
Write-Host "[OK] Encrypted file created" -ForegroundColor Green

if (-not (Test-Path test.txt.key)) {
    Write-Host "[ERROR] Key file not created" -ForegroundColor Red
    exit 1
}
Write-Host "[OK] Key file created" -ForegroundColor Green

if (-not (Test-Path test.txt.sha256)) {
    Write-Host "[ERROR] Checksum file not created" -ForegroundColor Red
    exit 1
}
Write-Host "[OK] Checksum file created" -ForegroundColor Green

# Test decryption
.\file-encryptor.exe decrypt -i test.txt.enc -k test.txt.key -o test-decrypted.txt --verify-checksum

if ($LASTEXITCODE -ne 0) {
    Write-Host "[ERROR] Decryption failed" -ForegroundColor Red
    exit 1
}
Write-Host "[OK] Decryption successful" -ForegroundColor Green

# Verify content
$original = Get-Content test.txt -Raw
$decrypted = Get-Content test-decrypted.txt -Raw

if ($original -eq $decrypted) {
    Write-Host "[OK] Decrypted content matches original" -ForegroundColor Green
} else {
    Write-Host "[ERROR] Decrypted content does not match" -ForegroundColor Red
    exit 1
}

# Cleanup
Remove-Item test.txt, test.txt.enc, test.txt.key, test.txt.sha256, test-decrypted.txt

Write-Host "[OK] All CLI tests passed" -ForegroundColor Green
```

**Usage:**
```powershell
.\test-cli.ps1
```

## Performance Considerations

- **Streaming**: Files are processed in 1MB chunks, memory usage is constant regardless of file size
- **Progress**: Updates logged every 20% to track long-running operations
- **No Queue**: CLI mode bypasses the queue system for immediate processing
- **Single Operation**: Each command processes exactly one file then exits

## Security Considerations

1. **Key File Security**: The `.key` files contain encrypted DEKs and should be stored securely
2. **Permissions**: Use `icacls` to set restrictive permissions on encrypted files and keys
3. **Cleanup**: Ensure the original file is handled securely after encryption (delete or move to secure location)
4. **Logging**: Be careful not to log sensitive file paths or content
5. **Memory**: Plaintext DEKs are zeroed from memory after use

## Windows Service Mode

For running as a Windows Service, hot-reload is not supported. To change configuration:

1. Stop the service
2. Update configuration file
3. Restart the service

**Stopping service (PowerShell as Administrator):**
```powershell
Stop-Process -Name "file-encryptor" -Force
```

Or press `Ctrl+C` if running in foreground.

## Comparison: CLI Mode vs Service Mode

| Feature | CLI Mode | Service Mode |
|---------|----------|--------------|
| Use Case | One-off operations | Continuous monitoring |
| Queue | No | Yes (FIFO with persistence) |
| Retry Logic | No | Yes (exponential backoff) |
| File Watching | No | Yes (fsnotify) |
| Configuration | Minimal (Vault only) | Full (directories, queue, etc.) |
| Graceful Shutdown | N/A (exits immediately) | Yes (saves queue state) |
| Hot Reload | No | No (Windows limitation) |
| Batch Processing | Via PowerShell scripts | Automatic |
| Progress Reporting | Logged to console | Logged to file/stdout |

## Exit Codes

- `0`: Success
- `1`: Any error: a file that is not found, a configuration error, a Vault connection error, or a failed encryption or decryption

`encrypt` and `decrypt` never exit with any other non-zero status, so test for `0` or for non-zero.

Use in PowerShell:
```powershell
.\file-encryptor.exe encrypt -i file.txt -o file.enc
if ($LASTEXITCODE -eq 0) {
    Write-Host "Success"
} else {
    Write-Host "Failed with exit code $LASTEXITCODE"
}
```

## Additional Resources

- [Windows Installation Guide](../index.md#windows)
- [Configuration Guide](../ARCHITECTURE.md#configuration-management)
- [Vault Setup for Windows](VAULT_SETUP_GUIDE_WINDOWS.md)
- [Main CLI Mode Guide](CLI_MODE.md) (Unix/Linux/macOS)

---

For questions specific to Windows deployment, please open an issue on GitHub with the `windows` label.
