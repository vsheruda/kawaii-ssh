package utils

import (
	"os"
	"os/exec"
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

func TestRedirectPort(t *testing.T) {
	for address, want := range map[string]string{"127.0.0.2": "44302", "127.0.0.254": "44554"} {
		if got, err := RedirectPort(address); err != nil || got != want {
			t.Errorf("RedirectPort(%q) = %q, %v; want %q", address, got, err, want)
		}
	}
	for _, bad := range []string{"", "127.0.0.1", "127.0.0.255", "127.0.0.02", "127.0.1.2", "10.0.0.2", "127.0.0.2 "} {
		if _, err := RedirectPort(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestHostAddresses(t *testing.T) {
	HostsFile = filepath.Join(t.TempDir(), "hosts")
	t.Cleanup(func() { HostsFile = "/etc/hosts" })
	content := "127.0.0.1 localhost\n# 127.0.0.1 commented.example.com\n" +
		"127.0.0.2\tdev.example.com # kawaii-ssh\n127.0.0.1 prod.example.com\n127.0.0.3 prod.example.com other.example.com\n"
	if err := os.WriteFile(HostsFile, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	for host, want := range map[string]string{
		"dev.example.com": "127.0.0.2", "DEV.example.com": "127.0.0.2", "prod.example.com": "127.0.0.1,127.0.0.3",
		"commented.example.com": "", "missing.example.com": "",
	} {
		if got := strings.Join(HostAddresses(host), ","); got != want {
			t.Errorf("HostAddresses(%q) = %q, want %q", host, got, want)
		}
	}
}

func TestSetupScript(t *testing.T) {
	for _, bad := range []struct{ host, address string }{
		{"x'; rm -rf /; '", "127.0.0.2"}, {"-example.com", "127.0.0.2"}, {"localhost", "127.0.0.2"},
		{"", "127.0.0.2"}, {"app.example.com", "127.0.0.1"}, {"app.example.com", "127.0.0.2'; rm -rf /"},
	} {
		if _, err := SetupScript(bad.host, bad.address); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	script, err := SetupScript("backoffice.example.com", "127.0.0.3")
	if err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("/bin/sh", "-n", "-c", script).CombinedOutput(); err != nil {
		t.Fatalf("script has a syntax error: %v %s", err, out)
	}
	for _, want := range []string{
		"to 127.0.0.3 port 443 -> 127.0.0.1 port 44303",
		`'/[[:space:]]backoffice\.example\.com # kawaii-ssh$/d'`,
		"'127.0.0.3 backoffice.example.com # kawaii-ssh' >> /etc/hosts",
	} {
		if !strings.Contains(script, want) {
			t.Errorf("script lacks %q", want)
		}
	}
	if out, err := exec.Command("/bin/sh", "-n", "-c", setupDaemonScript).CombinedOutput(); err != nil {
		t.Fatalf("daemon script has a syntax error: %v %s", err, out)
	}
	command, err := SetupCommand("backoffice.example.com", "127.0.0.3")
	if err != nil || !strings.HasPrefix(command, "sudo /bin/sh -s <<'KAWAIISSH'\n") || !strings.HasSuffix(command, "\nKAWAIISSH\n") {
		t.Fatalf("unexpected command: %v %q", err, command)
	}
	if plutil, err := exec.LookPath("plutil"); err == nil {
		lint := exec.Command(plutil, "-lint", "-")
		lint.Stdin = strings.NewReader(setupPlist)
		if out, err := lint.CombinedOutput(); err != nil {
			t.Fatalf("launch daemon plist is invalid: %s", out)
		}
	}
}

// The daemon finds the alias addresses in the rules file with sed; check it on a sample.
func TestSetupDaemonFindsAddresses(t *testing.T) {
	rules := filepath.Join(t.TempDir(), "rules")
	content := "rdr pass on lo0 inet proto tcp from any to 127.0.0.2 port 443 -> 127.0.0.1 port 44302\n" +
		"rdr pass on lo0 inet proto tcp from any to 127.0.0.3 port 443 -> 127.0.0.1 port 44303\n"
	if err := os.WriteFile(rules, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	start := strings.Index(setupDaemonScript, "$(") + 2
	end := strings.Index(setupDaemonScript, `"$f")`) + len(`"$f"`)
	cmd := exec.Command("/bin/sh", "-c", "f=\"$1\"; "+setupDaemonScript[start:end], "sh", rules)
	out, err := cmd.Output()
	if err != nil || strings.Fields(string(out))[0] != "127.0.0.2" || strings.Fields(string(out))[1] != "127.0.0.3" {
		t.Fatalf("sed found %q, %v", out, err)
	}
}
