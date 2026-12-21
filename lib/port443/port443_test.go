package port443

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPort(t *testing.T) {
	for address, want := range map[string]string{"127.0.0.2": "44302", "127.0.0.254": "44554"} {
		if got, err := Port("app.example.com", address); err != nil || got != want {
			t.Errorf("Port(%q) = %q, %v; want %q", address, got, err, want)
		}
	}
	for _, bad := range []struct{ hostname, address string }{
		{"app.example.com", ""}, {"app.example.com", "127.0.0.1"}, {"app.example.com", "127.0.0.255"},
		{"app.example.com", "127.0.0.02"}, {"app.example.com", "10.0.0.2"}, {"app.example.com", "127.0.0.2'; rm -rf /"},
		{"", "127.0.0.2"}, {"localhost", "127.0.0.2"}, {"-x.example.com", "127.0.0.2"}, {"x'; rm -rf /; '.com", "127.0.0.2"},
	} {
		if _, err := Port(bad.hostname, bad.address); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestCheck(t *testing.T) {
	works := true
	reachable = func(string) bool { return works }
	hostsFile = filepath.Join(t.TempDir(), "hosts")
	hosts := "127.0.0.1 localhost\n# 127.0.0.3 commented.example.com\n127.0.0.2\tDEV.example.com\n127.0.0.1 prod.example.com\n"
	if err := os.WriteFile(hostsFile, []byte(hosts), 0600); err != nil {
		t.Fatal(err)
	}

	if notice, command := Check("dev.example.com", "127.0.0.2"); notice != "" || command != "" {
		t.Errorf("working setup reported %q %q", notice, command)
	}
	if notice, command := Check("prod.example.com", "127.0.0.3"); !strings.Contains(notice, "maps prod.example.com to 127.0.0.1") || command != "" {
		t.Errorf("hand-made hosts line: %q %q", notice, command)
	}
	notice, command := Check("commented.example.com", "127.0.0.3")
	if !strings.Contains(notice, "not in /etc/hosts") || command != "echo '127.0.0.3 commented.example.com' | sudo tee -a /etc/hosts" {
		t.Errorf("missing hosts line: %q %q", notice, command)
	}

	works = false
	notice, command = Check("dev.example.com", "127.0.0.2")
	if !strings.Contains(notice, "not redirected") ||
		!strings.Contains(command, "to 127.0.0.2 port 443 -> 127.0.0.1 port 44302\" | /sbin/pfctl -a com.apple/kawaiissh-2 -f -") ||
		!strings.Contains(command, "<key>RunAtLoad</key><true/>") ||
		!strings.Contains(command, "launchctl bootstrap system /Library/LaunchDaemons/com.kawaiissh.port443.2.plist") ||
		strings.Contains(command, "/etc/hosts") {
		t.Errorf("missing redirect: %q %q", notice, command)
	}
	_, command = Check("new.example.com", "127.0.0.4")
	if out, err := exec.Command("/bin/sh", "-n", "-c", command).CombinedOutput(); err != nil {
		t.Fatalf("command has a syntax error: %v %s\n%s", err, out, command)
	}
}
