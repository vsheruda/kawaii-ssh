package utils

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// A "port 443" tunnel has its own loopback address, 127.0.0.N (N from 2 to 254), so
// several can run at once. A one-time pf rule sends 127.0.0.N:443 to the unprivileged
// port RedirectBasePort+N on 127.0.0.1, where ssh listens as the user.
const RedirectBasePort = 44300

var loopbackPattern = regexp.MustCompile(`^127\.0\.0\.([0-9]{1,3})$`)

// RedirectPort returns the tunnel port for a 443 address such as 127.0.0.2.
func RedirectPort(address string) (string, error) {
	match := loopbackPattern.FindStringSubmatch(address)
	if match != nil {
		if n, _ := strconv.Atoi(match[1]); n >= 2 && n <= 254 && strconv.Itoa(n) == match[1] {
			return strconv.Itoa(RedirectBasePort + n), nil
		}
	}
	return "", fmt.Errorf("%q is not a local address from 127.0.0.2 to 127.0.0.254. Save the tunnel again to assign one.", address)
}

// HostsFile is a variable so tests can use their own file.
var HostsFile = "/etc/hosts"

var (
	// Host names, IP addresses and ssh config aliases. A leading "-" could be read as an option.
	hostPattern     = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,252}$`)
	usernamePattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,63}$`)
	portPattern     = regexp.MustCompile(`^[0-9]{1,5}$`)
	// A fully qualified name such as backoffice.example.com.
	webHostPattern = regexp.MustCompile(`^([A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?\.)+[A-Za-z]{2,63}$`)
)

type TunnelSpec struct {
	Username          string
	Host              string
	KeyPath           string
	LocalPort         string
	RemoteDestination string
	RemotePort        string
}

// Validate trims and checks every field, and expands a leading "~/" in the key path.
func (s *TunnelSpec) Validate() error {
	s.Username = strings.TrimSpace(s.Username)
	s.Host = strings.TrimSpace(s.Host)
	s.KeyPath = strings.TrimSpace(s.KeyPath)
	s.LocalPort = strings.TrimSpace(s.LocalPort)
	s.RemoteDestination = strings.TrimSpace(s.RemoteDestination)
	s.RemotePort = strings.TrimSpace(s.RemotePort)

	if !usernamePattern.MatchString(s.Username) {
		return errors.New("The username may only use letters, digits, dots, dashes and underscores.")
	}
	if !hostPattern.MatchString(s.Host) {
		return fmt.Errorf("%q is not a valid SSH host.", s.Host)
	}
	if !hostPattern.MatchString(s.RemoteDestination) {
		return fmt.Errorf("%q is not a valid remote destination.", s.RemoteDestination)
	}
	for _, port := range []struct{ name, value string }{
		{"local port", s.LocalPort}, {"remote port", s.RemotePort},
	} {
		if !IsValidPort(port.value) {
			return fmt.Errorf("The %s must be a number from 1 to 65535.", port.name)
		}
	}

	if s.KeyPath == "" {
		return errors.New("Enter a key path in the host settings.")
	}
	if strings.HasPrefix(s.KeyPath, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return fmt.Errorf("The home directory could not be found: %w", err)
		}
		s.KeyPath = filepath.Join(home, s.KeyPath[2:])
	}
	if strings.HasPrefix(s.KeyPath, "-") {
		return errors.New("The key path must not start with \"-\".")
	}
	key, err := os.Stat(s.KeyPath)
	if err != nil {
		return fmt.Errorf("The key file could not be opened: %w", err)
	}
	if !key.Mode().IsRegular() {
		return errors.New("The key path must point to a file.")
	}
	return nil
}

func IsValidPort(value string) bool {
	if !portPattern.MatchString(value) {
		return false
	}
	port, _ := strconv.Atoi(value)
	return port >= 1 && port <= 65535
}

func IsWebHostname(value string) bool {
	return len(value) <= 253 && webHostPattern.MatchString(value)
}

// HostAddresses returns every address the hosts file gives hostname.
func HostAddresses(hostname string) []string {
	file, err := os.Open(HostsFile)
	if err != nil {
		return nil
	}
	defer file.Close()

	var addresses []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line, _, _ := strings.Cut(scanner.Text(), "#")
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		for _, name := range fields[1:] {
			if strings.EqualFold(name, hostname) {
				addresses = append(addresses, fields[0])
				break
			}
		}
	}
	return addresses
}

// The launch daemon adds a loopback alias for every address in the rules file, then
// loads the rules. It runs at boot and when the setup command installs it.
const setupDaemonScript = `f=/etc/pf.anchors/com.kawaiissh; ` +
	`for ip in $(sed -n 's/.* to \(127\.0\.0\.[0-9]*\) port 443 .*/\1/p' "$f"); do /sbin/ifconfig lo0 alias "$ip" up; done; ` +
	`exec /sbin/pfctl -E -a com.apple/kawaiissh -f "$f"`

const setupPlist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key><string>com.kawaiissh.pf</string>
    <key>ProgramArguments</key>
    <array>
        <string>/bin/sh</string><string>-c</string>
        <string>` + setupDaemonScript + `</string>
    </array>
    <key>RunAtLoad</key><true/>
</dict>
</plist>
`

// SetupScript returns the one-time root script for one port 443 tunnel. The user runs it
// themselves. It adds the tunnel's pf rule (address:443 -> 127.0.0.1:port), the launch
// daemon that loads all rules at boot, and the hosts line for hostname. Rerunning it is safe.
func SetupScript(hostname, address string) (string, error) {
	if !IsWebHostname(hostname) {
		return "", fmt.Errorf("%q is not a valid hostname.", hostname)
	}
	port, err := RedirectPort(address)
	if err != nil {
		return "", err
	}
	rule := fmt.Sprintf("rdr pass on lo0 inet proto tcp from any to %s port 443 -> 127.0.0.1 port %s", address, port)
	hostsLine := address + " " + hostname + " # kawaii-ssh"
	escapedHost := strings.ReplaceAll(hostname, ".", `\.`)

	var b strings.Builder
	b.WriteString("set -eu\n")
	b.WriteString("touch /etc/pf.anchors/com.kawaiissh\n")
	fmt.Fprintf(&b, "grep -qxF '%s' /etc/pf.anchors/com.kawaiissh || printf '%%s\\n' '%s' >> /etc/pf.anchors/com.kawaiissh\n", rule, rule)
	b.WriteString("cat > /Library/LaunchDaemons/com.kawaiissh.pf.plist <<'PLIST'\n")
	b.WriteString(setupPlist)
	b.WriteString("PLIST\n")
	b.WriteString("chmod 644 /etc/pf.anchors/com.kawaiissh /Library/LaunchDaemons/com.kawaiissh.pf.plist\n")
	b.WriteString("launchctl bootout system/com.kawaiissh.pf 2>/dev/null || true\n")
	b.WriteString("launchctl bootstrap system /Library/LaunchDaemons/com.kawaiissh.pf.plist\n")
	// Replace an older kawaii-ssh line for this hostname, then add the current one.
	fmt.Fprintf(&b, "sed -i '' '/[[:space:]]%s # kawaii-ssh$/d' /etc/hosts\n", escapedHost)
	fmt.Fprintf(&b, "printf '%%s\\n' '%s' >> /etc/hosts\n", hostsLine)
	b.WriteString("dscacheutil -flushcache\nkillall -HUP mDNSResponder\n")
	return b.String(), nil
}

// SetupCommand wraps SetupScript in one command to paste into Terminal.
func SetupCommand(hostname, address string) (string, error) {
	script, err := SetupScript(hostname, address)
	if err != nil {
		return "", err
	}
	return "sudo /bin/sh -s <<'KAWAIISSH'\n" + script + "KAWAIISSH\n", nil
}

// ExplainSSHFailure turns ssh's output into a message a person can act on.
// It returns "" when it doesn't recognize the failure.
// portLabel names the local port in messages, such as "Port 443 on 127.0.0.2".
func ExplainSSHFailure(messages []string, username, host, portLabel string) string {
	output := strings.Join(messages, "\n")
	has := func(parts ...string) bool {
		for _, part := range parts {
			if strings.Contains(output, part) {
				return true
			}
		}
		return false
	}
	switch {
	case has("REMOTE HOST IDENTIFICATION HAS CHANGED", "Host key verification failed"):
		return fmt.Sprintf("The host key of %s changed or could not be checked. If the server was rebuilt, "+
			"remove its old entry with: ssh-keygen -R %s", host, host)
	case has("bind [") && has(": Permission denied"):
		return "Local ports below 1024 need root. Turn on \"Port 443\" for this tunnel, or use a port above 1023."
	case has("Permission denied (", "Too many authentication failures"):
		return fmt.Sprintf("%s refused the login for user %q. Check the username and that this key "+
			"is registered for that user and loaded in your SSH agent.", host, username)
	case has("Address already in use", "cannot listen to port", "Could not request local forwarding"):
		return portLabel + " is already in use by another program. Close it, or stop the other tunnel, and try again."
	case has("Could not resolve hostname"):
		return fmt.Sprintf("The host %s could not be found. Check the host name and your network.", host)
	case has("Connection timed out", "Operation timed out"):
		return fmt.Sprintf("%s did not answer. Check your network or VPN.", host)
	case has("Connection refused"):
		return fmt.Sprintf("%s refused the SSH connection.", host)
	// Not plain "No such file or directory": ssh -v prints that for missing known_hosts files.
	case has("no such identity", "not accessible: No such file"):
		return "The key file could not be read. Check the key path in the host settings."
	}
	return ""
}
