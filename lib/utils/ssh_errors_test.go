package utils

import (
	"strings"
	"testing"
)

func TestExplainSSHFailure(t *testing.T) {
	for _, test := range []struct{ output, port, want string }{
		{"jane@10.0.0.5: Permission denied (publickey).", "8080", `refused the login for user "jane"`},
		{"Host key verification failed.", "8080", "ssh-keygen -R 10.0.0.5"},
		{"bind [127.0.0.1]:44302: Address already in use", "Port 443 on 127.0.0.2", "Port 443 on 127.0.0.2 is already in use"},
		{"bind [127.0.0.1]:8080: Address already in use", "Local port 8080", "Local port 8080 is already in use"},
		{"bind [127.0.0.1]:443: Permission denied", "443", "need root"},
		{"ssh: connect to host 10.0.0.5 port 22: Operation timed out", "8080", "did not answer"},
		{"ssh: Could not resolve hostname bastion: nodename nor servname provided", "8080", "could not be found"},
		{"debug1: load_hosts: fopen /Users/x/.ssh/known_hosts2: No such file or directory", "8080", ""},
	} {
		got := ExplainSSHFailure([]string{"debug1: OpenSSH", test.output}, "jane", "10.0.0.5", test.port)
		if test.want == "" && got != "" || !strings.Contains(got, test.want) {
			t.Errorf("for %q got %q, want it to contain %q", test.output, got, test.want)
		}
	}
}
