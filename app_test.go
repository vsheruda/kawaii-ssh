package main

import (
	"KawaiiSSH/lib/models"
	"KawaiiSSH/lib/utils"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestInitialConnectionFailureIsNotRetried(t *testing.T) {
	for _, test := range []struct{ name, command string }{
		{"authentication failure", "echo 'Permission denied (publickey).' >&2; exit 255"},
		{"clean exit without forwarding", "exit 0"},
		{"handshake timeout", "exec /bin/sleep 30"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
			defer cancel()
			a := &App{ctx: ctx, sshPipes: make(map[string]*utils.SSHPipeResult)}
			pipe := utils.Pipe(*exec.Command("/bin/sh", "-c", test.command))
			t.Cleanup(func() { pipe.Stop() })
			response := a.connect(&utils.SSHPipeResult{PipeResult: pipe})
			if response.ResponseCode != 500 || len(a.sshPipes) != 0 || pipe.IsRunning() {
				t.Fatalf("failed attempt remains owned: response=%+v, pipes=%d, running=%v",
					response, len(a.sshPipes), pipe.IsRunning())
			}
		})
	}
}

func TestTerminateAllCancelsTrackedTunnelsWithoutProcessList(t *testing.T) {
	a := &App{ctx: context.Background(), sshPipes: make(map[string]*utils.SSHPipeResult)}
	running := utils.Pipe(*exec.Command("/bin/sh", "-c", "echo \"$KAWAII_SSH_READY\"; exec /bin/sleep 30"))
	t.Cleanup(func() { running.Stop() })
	if response := a.connect(&utils.SSHPipeResult{PipeResult: running}); response.ResponseCode != 200 {
		t.Fatalf("could not start fixture: %+v", response)
	}
	failed := utils.Pipe(*exec.Command("/nonexistent/kawaiissh-test"))
	failed.Run()
	a.sshPipes[failed.Hash()] = &utils.SSHPipeResult{PipeResult: failed}

	if err := a.terminateProcesses(nil); err != nil {
		t.Fatal(err)
	}
	if running.IsRunning() || len(a.GetConnections()) != 0 {
		t.Fatal("termination left processes or retry entries behind")
	}
	if err := a.terminateProcesses(nil); err != nil {
		t.Fatalf("repeated termination failed: %v", err)
	}
	// A later explicit connection must still work after cancellation.
	replacement := utils.Pipe(*exec.Command("/bin/sh", "-c", "echo \"$KAWAII_SSH_READY\"; exec /bin/sleep 30"))
	t.Cleanup(func() { replacement.Stop() })
	if response := a.connect(&utils.SSHPipeResult{PipeResult: replacement}); response.ResponseCode != 200 || !response.IsConnected {
		t.Fatalf("explicit connection after termination failed: %+v", response)
	}
}

func TestTerminateAllHandlesAnExitedProcessSnapshot(t *testing.T) {
	a := &App{ctx: context.Background(), sshPipes: make(map[string]*utils.SSHPipeResult)}
	pipe := utils.Pipe(*exec.Command("/bin/sh", "-c", "echo $$; echo \"$KAWAII_SSH_READY\"; exec /bin/sleep 30"))
	t.Cleanup(func() { pipe.Stop() })
	if response := a.connect(&utils.SSHPipeResult{PipeResult: pipe}); response.ResponseCode != 200 {
		t.Fatalf("could not start fixture: %+v", response)
	}
	pid := pipe.GetMessages()[0]
	if err := a.terminateProcesses([]string{pid}); err != nil {
		t.Fatalf("the process snapshot must tolerate tracked processes already stopped: %v", err)
	}
	if pipe.IsRunning() || len(a.GetConnections()) != 0 {
		t.Fatal("termination left a tracked tunnel behind")
	}
}

func TestTerminateAllStopsUntrackedProcesses(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/bin/sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	a := &App{sshPipes: make(map[string]*utils.SSHPipeResult)}
	if err := a.terminateProcesses([]string{strconv.Itoa(cmd.Process.Pid)}); err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		t.Fatal(err)
	}
	cmd.Wait()
	if ctx.Err() != nil {
		t.Fatal("termination left the untracked process running")
	}
}

func TestConnectionStateReflectsProcessExit(t *testing.T) {
	a := &App{ctx: context.Background(), sshPipes: make(map[string]*utils.SSHPipeResult)}
	pipe := utils.Pipe(*exec.Command("/bin/sh", "-c",
		"echo \"$KAWAII_SSH_READY\"; exec /bin/sleep 30"))
	t.Cleanup(func() { pipe.Stop() })
	response := a.connect(&utils.SSHPipeResult{PipeResult: pipe})
	if response.ResponseCode != 200 || len(a.sshPipes) != 1 {
		t.Fatalf("ready connection was not retained: %+v", response)
	}
	if connections := a.GetConnections(); len(connections) != 1 || !connections[0].IsConnected {
		t.Fatalf("ready tunnel was not connected: %+v", connections)
	}
	pipe.Stop()
	if connections := a.GetConnections(); len(connections) != 1 || connections[0].IsConnected {
		t.Fatalf("exited tunnel was still connected: %+v", connections)
	}
}

func TestDisconnectRemovesFailedRetry(t *testing.T) {
	a := &App{ctx: context.Background(), sshPipes: make(map[string]*utils.SSHPipeResult)}
	pipe := utils.Pipe(*exec.Command("/bin/sh", "-c", "exit 255"))
	t.Cleanup(func() { pipe.Stop() })
	pipe.Run()
	deadline := time.Now().Add(time.Second)
	for pipe.IsRunning() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if pipe.ResponseCode() != 500 {
		t.Fatal("the retry did not fail")
	}
	hash := pipe.Hash()
	a.sshPipes[hash] = &utils.SSHPipeResult{PipeResult: pipe}
	response := a.disconnect(hash)
	if response.ResponseCode != 200 || len(a.GetConnections()) != 0 {
		t.Fatalf("cancellation kept the failed retry: %+v", response)
	}
	if response := a.disconnect(hash); response.ResponseCode != 200 {
		t.Fatalf("repeated cleanup before deletion failed: %+v", response)
	}
}

func TestOnlyOneTunnelHoldsAPort(t *testing.T) {
	a := &App{ctx: context.Background(), sshPipes: make(map[string]*utils.SSHPipeResult)}
	first := utils.Pipe(*exec.Command("/bin/sh", "-c", "echo \"$KAWAII_SSH_READY\"; exec /bin/sleep 30"))
	t.Cleanup(func() { first.Stop() })
	dev := &utils.SSHPipeResult{PipeResult: first, LocalPort: "44302", PortLabel: "Port 443 on 127.0.0.2", Host: "10.0.0.5", Destination: "dev-alb"}
	if response := a.connect(dev); response.ResponseCode != 200 {
		t.Fatalf("could not start fixture: %+v", response)
	}
	second := utils.Pipe(*exec.Command("/bin/sh", "-c", "echo \"$KAWAII_SSH_READY\"; exec /bin/sleep 31"))
	t.Cleanup(func() { second.Stop() })
	prod := &utils.SSHPipeResult{PipeResult: second, LocalPort: "44302", PortLabel: "Port 443 on 127.0.0.2", Host: "10.0.0.6", Destination: "prod-alb"}
	response := a.connect(prod)
	if response.ResponseCode != 409 || !strings.Contains(response.ResponseMessage, "Port 443 on 127.0.0.2 is already used by your tunnel to dev-alb") {
		t.Fatalf("second tunnel on port 443 was not refused: %+v", response)
	}
	if second.IsRunning() || len(a.sshPipes) != 1 {
		t.Fatal("the refused tunnel was started or tracked")
	}
}

func TestDevAndProdRunTogether(t *testing.T) {
	a := &App{ctx: context.Background(), sshPipes: make(map[string]*utils.SSHPipeResult)}
	for i, port := range []string{"44302", "44303"} {
		pipe := utils.Pipe(*exec.Command("/bin/sh", "-c", "echo \"$KAWAII_SSH_READY\"; exec /bin/sleep 3"+strconv.Itoa(i)))
		t.Cleanup(func() { pipe.Stop() })
		if response := a.connect(&utils.SSHPipeResult{PipeResult: pipe, LocalPort: port}); response.ResponseCode != 200 {
			t.Fatalf("tunnel on %s was refused: %+v", port, response)
		}
	}
	if len(a.GetConnections()) != 2 {
		t.Fatal("both tunnels must stay connected")
	}
}

func TestSetupNoticeWhenRedirectOrHostsAreMissing(t *testing.T) {
	works := true
	original := redirectWorks
	redirectWorks = func(string) bool { return works }
	t.Cleanup(func() { redirectWorks = original })
	utils.HostsFile = filepath.Join(t.TempDir(), "hosts")
	t.Cleanup(func() { utils.HostsFile = "/etc/hosts" })
	hosts := "127.0.0.2 dev.example.com # kawaii-ssh\n127.0.0.1 prod.example.com\n"
	if err := os.WriteFile(utils.HostsFile, []byte(hosts), 0600); err != nil {
		t.Fatal(err)
	}

	var response models.ConnectResponse
	addSetupNotice(&response, "dev.example.com", "127.0.0.2")
	if response.SetupCommand != "" {
		t.Fatalf("working setup produced a notice: %+v", response)
	}
	addSetupNotice(&response, "prod.example.com", "127.0.0.3")
	if !strings.Contains(response.Notice, "maps prod.example.com to 127.0.0.1; it must be only 127.0.0.3") ||
		!strings.Contains(response.SetupCommand, "to 127.0.0.3 port 443") {
		t.Fatalf("hand-made hosts line was not reported: %+v", response)
	}
	response = models.ConnectResponse{}
	addSetupNotice(&response, "new.example.com", "127.0.0.4")
	if !strings.Contains(response.Notice, "new.example.com is not in /etc/hosts") {
		t.Fatalf("missing hosts line was not reported: %+v", response)
	}

	works = false
	response = models.ConnectResponse{}
	addSetupNotice(&response, "dev.example.com", "127.0.0.2")
	if !strings.Contains(response.Notice, "Port 443 on 127.0.0.2 is not redirected") || !strings.HasPrefix(response.SetupCommand, "sudo ") {
		t.Fatalf("missing redirect was not reported: %+v", response)
	}
}

func TestParseOpenTunnel(t *testing.T) {
	current := "jane 4242 0.0 0.1 1 2 ?? S 10:00 0:00.01 ssh -L 44300:alb.internal:443 -i /Users/jane/.ssh/my key -v " +
		"-o IdentitiesOnly=yes -o StrictHostKeyChecking=accept-new -o BatchMode=yes -- jane.doe@10.0.0.5 echo kawaiissh-ready-1; sleep 1800"
	legacy := "jane 4243 0.0 0.1 1 2 ?? S 10:00 0:00.01 ssh jane.doe@10.0.0.6 -L 5432:db.internal:5432 -i /k -v -o IdentitiesOnly=yes"
	for line, want := range map[string]models.OpenTunnel{
		current: {PID: "4242", Username: "jane.doe", Host: "10.0.0.5", LocalPort: "44300", RemoteDestination: "alb.internal", RemotePort: "443"},
		legacy:  {PID: "4243", Username: "jane.doe", Host: "10.0.0.6", LocalPort: "5432", RemoteDestination: "db.internal", RemotePort: "5432"},
	} {
		got, ok := parseOpenTunnel(line)
		if !ok || got != want {
			t.Errorf("parseOpenTunnel(%q) = %+v, %v; want %+v", line, got, ok, want)
		}
	}
	if _, ok := parseOpenTunnel("jane 1 0.0 0.0 1 2 ?? S 10:00 0:00 grep ssh"); ok {
		t.Error("an unrelated process was parsed as a tunnel")
	}
}
