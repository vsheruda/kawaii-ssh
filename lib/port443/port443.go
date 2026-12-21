// Package port443 serves a tunnel on port 443 of its own loopback address without root.
//
// A tunnel on 127.0.0.N listens as the user on 127.0.0.1:44300+N. A pf rule, which the
// startup job restores at boot, sends 127.0.0.N:443 there, and /etc/hosts maps the browser's
// hostname to 127.0.0.N. Each tunnel has its own address, so DEV and PROD run together.
package port443

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const basePort = 44300

var (
	addressPattern  = regexp.MustCompile(`^127\.0\.0\.([1-9][0-9]{0,2})$`)
	hostnamePattern = regexp.MustCompile(`^([A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?\.)+[A-Za-z]{2,63}$`)
)

// Variables so tests can replace them.
var (
	hostsFile = "/etc/hosts"
	reachable = func(address string) bool {
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(address, "443"), time.Second)
		if err == nil {
			conn.Close()
		}
		return err == nil
	}
)

// Port checks hostname and address and returns the port ssh listens on for address.
func Port(hostname, address string) (string, error) {
	n, err := lastOctet(address)
	if err != nil {
		return "", err
	}
	if !hostnamePattern.MatchString(hostname) {
		return "", errors.New("Enter the hostname the browser uses, such as app.example.com.")
	}
	return strconv.Itoa(basePort + n), nil
}

// Check returns what is missing for https://hostname to reach the tunnel, and the
// command that fixes it. Both are empty when nothing is missing.
func Check(hostname, address string) (notice, command string) {
	port, err := Port(hostname, address)
	if err != nil {
		return err.Error(), ""
	}
	n, _ := lastOctet(address)

	var problems, lines []string
	if !reachable(address) {
		problems = append(problems, fmt.Sprintf("Port 443 on %s is not redirected to this tunnel yet.", address))
		lines = append(lines, redirectCommand(address, port, n))
	}
	switch addresses := hostAddresses(hostname); {
	case len(addresses) == 0:
		problems = append(problems, hostname+" is not in /etc/hosts yet.")
		lines = append(lines, fmt.Sprintf("echo '%s %s' | sudo tee -a /etc/hosts", address, hostname))
	case len(addresses) > 1 || addresses[0] != address:
		problems = append(problems, fmt.Sprintf("/etc/hosts maps %s to %s; it must be only %s. Edit the other lines.",
			hostname, strings.Join(addresses, ", "), address))
	}

	notice = strings.Join(problems, " ")
	if len(lines) > 0 {
		notice += " Run this in Terminal; it asks for your Mac password."
		// One command, so sudo's password prompt can't swallow the pasted lines after it.
		command = strings.Join(lines, " && \\\n")
	}
	return notice, command
}

func redirectCommand(address, port string, n int) string {
	label := fmt.Sprintf("com.kawaiissh.port443.%d", n)
	return fmt.Sprintf(redirectCommandTemplate, label, address, port, n)
}

func lastOctet(address string) (int, error) {
	if m := addressPattern.FindStringSubmatch(address); m != nil {
		if n, _ := strconv.Atoi(m[1]); n >= 2 && n <= 254 {
			return n, nil
		}
	}
	return 0, fmt.Errorf("%q is not a local address from 127.0.0.2 to 127.0.0.254. Save the tunnel again to assign one.", address)
}

// hostAddresses returns every address /etc/hosts gives hostname.
func hostAddresses(hostname string) []string {
	file, err := os.Open(hostsFile)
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

const redirectCommandTemplate = `echo '<plist version="1.0">
<dict>
  <key>Label</key><string>%[1]s</string>
  <key>RunAtLoad</key><true/>
  <key>ProgramArguments</key>
  <array>
    <string>/bin/sh</string>
    <string>-ec</string>
    <string>/sbin/ifconfig lo0 alias %[2]s
echo "rdr pass on lo0 inet proto tcp from any to %[2]s port 443 -> 127.0.0.1 port %[3]s" | /sbin/pfctl -a com.apple/kawaiissh-%[4]d -f -
/sbin/pfctl -E</string>
  </array>
</dict>
</plist>' | sudo tee /Library/LaunchDaemons/%[1]s.plist >/dev/null && \
(sudo launchctl bootout system/%[1]s 2>/dev/null || true) && \
sudo launchctl bootstrap system /Library/LaunchDaemons/%[1]s.plist`
