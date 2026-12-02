package paths

import (
	"fmt"
	"os"
	"path/filepath"
)

// ProjectRoot searches upward for the repository markers. Production services
// should set their working directory to the release root.
func ProjectRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("get working directory: %w", err)
	}
	for {
		if fileExists(filepath.Join(dir, "go.mod")) && fileExists(filepath.Join(dir, "web", "templates", "login.html")) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", fmt.Errorf("project root not found from working directory")
}

func fileExists(path string) bool { info, err := os.Stat(path); return err == nil && !info.IsDir() }
