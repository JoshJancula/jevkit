package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/JoshJancula/jevkit/internal/fsutil"

	"github.com/JoshJancula/jevkit/internal/redact/config"
)

// ValidateAndCommit validates the exact staged bytes before atomically replacing
// the destination. Validation failures leave the previous configuration intact.
func ValidateAndCommit(path string, data []byte, perm os.FileMode, validate func(string) error) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := fsutil.Stage(path, data, perm)
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp) }()
	if err := validate(tmp); err != nil {
		return errors.New(strings.ReplaceAll(err.Error(), tmp, path))
	}
	return fsutil.Commit(tmp, path)
}

// load resolves the layered config, reporting a failure to stderr.
func (a *App) LoadConfig(cmd string) (*config.Config, bool) {
	cfg, err := config.Load(a.LoadOptions())
	if err != nil {
		a.Errf("jevkit %s: %v\n", cmd, UnwrapReason(err))
		return nil, false
	}
	return cfg, true
}

// UnwrapReason prefers the wrapped config error, which names file and key.
func UnwrapReason(err error) error {
	if ce, ok := errors.AsType[*config.Error](err); ok {
		return ce
	}
	return err
}
