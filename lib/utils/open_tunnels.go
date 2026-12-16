package utils

import (
	"KawaiiSSH/lib/models"
	"regexp"
)

// A line of `ps aux` for a tunnel started by sshCommand: options, then "--" and user@host.
var openTunnelPattern = regexp.MustCompile(`^\S+\s+(\d+) .+ ssh -L (\d+):([^:\s]+):(\d+) -i (.+) -v -o IdentitiesOnly=yes .* -- ([a-zA-Z0-9._-]+)@(\S+) `)

// ParseOpenTunnel reads one line of `ps aux` output.
func ParseOpenTunnel(line string) (models.OpenTunnel, bool) {
	m := openTunnelPattern.FindStringSubmatch(line)
	if m == nil {
		return models.OpenTunnel{}, false
	}
	return models.OpenTunnel{PID: m[1], LocalPort: m[2], RemoteDestination: m[3], RemotePort: m[4],
		Username: m[6], Host: m[7]}, true
}
