package audit

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const healthLogFileName = "health.log"

// recordLocalHealth stores operational state only. Callers must pass a generic
// message: prompt text, hook payloads and credentials never belong here.
func recordLocalHealth(repoRoot, message string) {
	message = strings.TrimSpace(strings.NewReplacer("\r", " ", "\n", " ").Replace(message))
	if message == "" {
		return
	}
	if len(message) > 512 {
		message = message[:512]
	}
	dir := localStoreDir(repoRoot)
	if err := validateDirectoryTree(repoRoot, dir); err != nil {
		return
	}
	if err := ensureDirectoryDurableUnder(repoRoot, dir, 0o700); err != nil {
		return
	}
	if err := protectPrivateDirectory(repoRoot, dir); err != nil {
		return
	}
	lock := filepath.Join(dir, ".health.lock")
	_ = withFileLock(lock, 500*time.Millisecond, func() error {
		path := filepath.Join(dir, healthLogFileName)
		_, err := regularFileInfo(path)
		newFile := errors.Is(err, os.ErrNotExist)
		if err != nil && !newFile {
			return err
		}
		if newFile {
			created, createErr := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
			if createErr != nil {
				return createErr
			}
			if closeErr := created.Close(); closeErr != nil {
				return closeErr
			}
			if err := syncDirectory(dir); err != nil {
				return err
			}
		}
		file, err := openProtectedRegularFile(repoRoot, path, os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		_, writeErr := fmt.Fprintf(file, "%s %s\n", time.Now().UTC().Format(time.RFC3339Nano), message)
		if writeErr == nil {
			writeErr = file.Sync()
		}
		closeErr := file.Close()
		if writeErr != nil {
			return writeErr
		}
		if closeErr != nil {
			return closeErr
		}
		return nil
	})
}
