package auth

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func DeriveWebToken(password, salt string) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("voffice-web-v1:%s:%s", strings.TrimSpace(salt), strings.TrimSpace(password))))
	return hex.EncodeToString(sum[:])
}

func ConstantTimeEq(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func FormatEnvValue(value string) string {
	sanitized := strings.NewReplacer("\r", "", "\n", "").Replace(value)
	escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(sanitized)
	return `"` + escaped + `"`
}

func UpsertEnvContent(existing, key, value string) string {
	formatted := key + "=" + FormatEnvValue(value)
	lines := strings.Split(strings.ReplaceAll(existing, "\r\n", "\n"), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	out := make([]string, 0, len(lines)+2)
	replaced := false

	for _, rawLine := range lines {
		trimmed := strings.TrimLeft(rawLine, " \t")
		if after, ok := strings.CutPrefix(trimmed, key); ok {
			if strings.HasPrefix(strings.TrimLeft(after, " \t"), "=") {
				if !replaced {
					out = append(out, formatted)
					replaced = true
				}
				continue
			}
		}
		out = append(out, rawLine)
	}

	if !replaced {
		if len(out) > 0 && out[len(out)-1] != "" {
			out = append(out, "")
		}
		out = append(out, formatted)
	}

	return strings.Join(out, "\n") + "\n"
}

func PersistEnvVar(path, key, value string) error {
	existingBytes, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("gagal membaca %s: %w", path, err)
	}
	updated := UpsertEnvContent(string(existingBytes), key, value)

	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		_ = os.MkdirAll(dir, 0o755)
	}

	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, []byte(updated), 0o600); err == nil {
		if err := os.Rename(tmpPath, path); err == nil {
			return nil
		}
		_ = os.Remove(tmpPath)
	}

	if err := os.WriteFile(path, []byte(updated), 0o600); err != nil {
		return fmt.Errorf("gagal menyimpan %s ke %s: %w", key, path, err)
	}
	return nil
}
