package recovery

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"kit.getarcane.app/acfs"
	acfstypes "kit.getarcane.app/acfs/types"

	"getarcane.dev/arcane/v3/pkg/projects"
)

var (
	// ownReach are the variables that tell how people reach this server, and how it reaches Docker. A backup made on
	// another one knows nothing of it.
	ownReach = []string{
		"ARCANE_APP_URL", "ARCANE_PORT", "ARCANE_LISTEN", "ARCANE_TRUSTED_PROXIES", "ARCANE_HSTS_ENABLED",
		"ARCANE_TLS_ENABLED", "ARCANE_TLS_CERT_FILE", "ARCANE_TLS_KEY_FILE",
		"DOCKER_HOST",
	}

	plainEnvValue = regexp.MustCompile(`^[A-Za-z0-9:_+/=.,@%-]+$`)

	errKeyNotInEnvFile = errors.New("the .env file does not hold the encryption key this server was installed with")
)

// environmentValue reads a variable of a container, by its current name or the one it had before.
func environmentValue(environment []string, name string) string {
	for _, known := range []string{name, strings.TrimPrefix(name, "ARCANE_")} {
		for _, entry := range environment {
			if value, found := strings.CutPrefix(entry, known+"="); found {
				return value
			}
		}
	}
	return ""
}

// saveInstallKey writes the recovered encryption key over the one that directory/.env gave this server, so that Nestor
// still opens its data once its container is made again from there. Everything else in the file stays as it is.
func saveInstallKey(ctx context.Context, directory, installed, recovered string) error {
	file := filepath.Join(directory, projects.EffectiveEnvFileName)
	entry, err := acfs.Host{}.Stat(ctx, file, acfstypes.StatOptions{})
	if err != nil {
		return fmt.Errorf("find the .env file: %w", err)
	}
	if entry.IsSymlink {
		return errKeyNotInEnvFile
	}
	content, err := acfs.Host{}.ReadFile(ctx, file)
	if err != nil {
		return fmt.Errorf("read the .env file: %w", err)
	}
	updated, err := replaceEnvValue(string(content), installed, recovered)
	if err != nil {
		return err
	}
	mode := os.FileMode(entry.UnixMode).Perm()
	if err = (acfs.Host{}).Write(ctx, file, []byte(updated), acfs.WriteOptions{Mode: mode}); err != nil {
		return fmt.Errorf("write the .env file: %w", err)
	}
	if entry.UID == 0 && entry.GID == 0 {
		return nil
	}
	if err = (acfs.Root{Path: directory}).Chown(ctx, "/"+projects.EffectiveEnvFileName, entry.UID, entry.GID); err != nil {
		return fmt.Errorf("give the .env file back to its owner: %w", err)
	}
	return nil
}

func replaceEnvValue(content, former, value string) (string, error) {
	if former == "" || value == "" {
		return "", errKeyNotInEnvFile
	}
	if !plainEnvValue.MatchString(value) {
		if strings.ContainsAny(value, "'\\\r\n") {
			return "", errors.New("the recovered encryption key cannot be written in a .env file")
		}
		value = "'" + value + "'"
	}
	lines := strings.SplitAfter(content, "\n")
	found := false
	for index, line := range lines {
		text := strings.TrimRight(line, "\r\n")
		name, current, ok := strings.Cut(text, "=")
		if !ok || strings.HasPrefix(strings.TrimSpace(name), "#") || unquoted(current) != former {
			continue
		}
		lines[index] = name + "=" + value + strings.TrimPrefix(line, text)
		found = true
	}
	if !found {
		return "", errKeyNotInEnvFile
	}
	return strings.Join(lines, ""), nil
}

func unquoted(value string) string {
	value = strings.TrimSpace(value)
	for _, quote := range []string{`"`, `'`} {
		if inner, found := strings.CutPrefix(value, quote); found {
			if inner, found = strings.CutSuffix(inner, quote); found {
				return inner
			}
		}
	}
	return value
}
