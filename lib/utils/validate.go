package utils

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type TunnelSpec struct {
	Username          string
	Host              string
	KeyPath           string
	LocalPort         string
	RemoteDestination string
	RemotePort        string
}

// Validate trims every field, checks it, and expands a leading "~/" in the key path.
func (s *TunnelSpec) Validate() error {
	for _, field := range []*string{&s.Username, &s.Host, &s.KeyPath, &s.LocalPort, &s.RemoteDestination, &s.RemotePort} {
		*field = strings.TrimSpace(*field)
	}
	for _, field := range []struct{ name, value string }{
		{"username", s.Username}, {"host", s.Host}, {"remote destination", s.RemoteDestination},
	} {
		// ssh would read a leading "-" as an option.
		if field.value == "" || strings.HasPrefix(field.value, "-") || strings.ContainsAny(field.value, " \t\r\n:") {
			return fmt.Errorf("%q is not a valid %s.", field.value, field.name)
		}
	}
	for _, field := range []struct{ name, value string }{{"local port", s.LocalPort}, {"remote port", s.RemotePort}} {
		if port, err := strconv.Atoi(field.value); err != nil || port < 1 || port > 65535 || strconv.Itoa(port) != field.value {
			return fmt.Errorf("The %s must be a number from 1 to 65535.", field.name)
		}
	}

	if strings.HasPrefix(s.KeyPath, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return fmt.Errorf("The home directory could not be found: %w", err)
		}
		s.KeyPath = filepath.Join(home, s.KeyPath[2:])
	}
	if key, err := os.Stat(s.KeyPath); err != nil || !key.Mode().IsRegular() {
		return errors.New("The key file could not be found. Check the key path in the host settings.")
	}
	return nil
}
