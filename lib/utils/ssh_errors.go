package utils

import (
	"fmt"
	"strings"
)

// FailureReason explains why the tunnel failed to start, from ssh's output when it can.
func (p *SSHPipeResult) FailureReason(err error) string {
	if reason := ExplainSSHFailure(p.PipeResult.GetMessages(), p.Username, p.Host, p.Label()); reason != "" {
		return reason
	}
	return err.Error()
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
		return "Local ports below 1024 need root. Turn on \"Use HTTPS\" for this tunnel, or use a port above 1023."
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
