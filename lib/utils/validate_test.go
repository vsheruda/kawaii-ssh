package utils

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func validSpec(keyPath string) TunnelSpec {
	return TunnelSpec{
		Username: "jane.doe", Host: "10.0.0.5", KeyPath: keyPath,
		LocalPort: "44302", RemoteDestination: "internal-alb.eu-west-1.elb.amazonaws.com", RemotePort: "443",
	}
}

func TestTunnelSpecRejectsUnsafeValues(t *testing.T) {
	keyPath, _ := fakeSSH(t)
	spec := validSpec(keyPath)
	if err := spec.Validate(); err != nil {
		t.Fatalf("valid spec rejected: %v", err)
	}
	for name, change := range map[string]func(*TunnelSpec){
		"shell in host":         func(s *TunnelSpec) { s.Host = "x; touch /tmp/owned" },
		"option as host":        func(s *TunnelSpec) { s.Host = "-oProxyCommand=touch" },
		"space in username":     func(s *TunnelSpec) { s.Username = "jane doe" },
		"option as username":    func(s *TunnelSpec) { s.Username = "-l" },
		"colon in destination":  func(s *TunnelSpec) { s.RemoteDestination = "a:1:b" },
		"text port":             func(s *TunnelSpec) { s.LocalPort = "44a" },
		"signed port":           func(s *TunnelSpec) { s.RemotePort = "+443" },
		"port too large":        func(s *TunnelSpec) { s.RemotePort = "70000" },
		"port zero":             func(s *TunnelSpec) { s.LocalPort = "0" },
		"missing key":           func(s *TunnelSpec) { s.KeyPath = "" },
		"option as key":         func(s *TunnelSpec) { s.KeyPath = "-oProxyCommand=x" },
		"key is a directory":    func(s *TunnelSpec) { s.KeyPath = filepath.Dir(keyPath) },
		"key file is missing":   func(s *TunnelSpec) { s.KeyPath = keyPath + ".missing" },
		"newline in username":   func(s *TunnelSpec) { s.Username = "jane\nx" },
		"empty remote hostname": func(s *TunnelSpec) { s.RemoteDestination = "" },
	} {
		t.Run(name, func(t *testing.T) {
			spec := validSpec(keyPath)
			change(&spec)
			if err := spec.Validate(); err == nil {
				t.Fatalf("accepted %+v", spec)
			}
		})
	}
}

func TestTunnelSpecExpandsHomeInKeyPath(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	keyPath, _ := fakeSSH(t)
	relative, err := filepath.Rel(home, keyPath)
	if err != nil || strings.HasPrefix(relative, "..") {
		t.Skip("the temporary directory is outside the home directory")
	}
	spec := validSpec("~/" + relative)
	if err := spec.Validate(); err != nil {
		t.Fatal(err)
	}
	if spec.KeyPath != keyPath {
		t.Fatalf("key path = %q, want %q", spec.KeyPath, keyPath)
	}
}

func TestSshPassesValuesWithoutShellParsing(t *testing.T) {
	keyPath, directory := fakeSSH(t)
	marker := filepath.Join(directory, "unexpected")
	host := "example.invalid; touch " + marker
	pipe := Pipe(*sshCommand("tester", host, "44302", "alb.internal", "443", keyPath))
	t.Cleanup(func() { pipe.Stop() })
	pipe.Run()
	waitForPipe(t, pipe)

	data, err := os.ReadFile(filepath.Join(directory, "args"))
	if err != nil {
		t.Fatal(err)
	}
	args := strings.Split(strings.TrimSpace(string(data)), "\n")
	if args[0] != "-L" || args[1] != "44302:alb.internal:443" || args[2] != "-i" || args[3] != keyPath {
		t.Fatalf("unexpected leading arguments: %q", args)
	}
	end := args[len(args)-3:]
	if end[0] != "--" || end[1] != "tester@"+host || !strings.HasPrefix(end[2], "echo kawaiissh-ready-") {
		t.Fatalf("unexpected destination arguments: %q", end)
	}
	for _, option := range []string{"StrictHostKeyChecking=accept-new", "BatchMode=yes", "ExitOnForwardFailure=yes"} {
		if !slices.Contains(args, option) {
			t.Errorf("missing %s", option)
		}
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("the host value was run as a shell command")
	}
}
