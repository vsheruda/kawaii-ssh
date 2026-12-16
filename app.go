package main

import (
	"KawaiiSSH/lib/models"
	"KawaiiSSH/lib/utils"
	"context"
	"errors"
	"fmt"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// App struct
type App struct {
	ctx           context.Context
	sshPipes      map[string]*utils.SSHPipeResult
	sshPipesMutex sync.Mutex
}

// NewApp creates a new App application struct
func NewApp() *App {
	return &App{}
}

// startup is called when the app starts. The context is saved
// so we can call the runtime methods
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.sshPipes = make(map[string]*utils.SSHPipeResult)

	go ConnectionLoop(a)
}

func ConnectionLoop(a *App) {
	for {
		a.sshPipesMutex.Lock()

		for k, sshPipe := range a.sshPipes {
			if !sshPipe.PipeResult.IsRunning() {
				utils.SshReconnect(a.ctx, a.sshPipes[k])
			}
		}

		a.sshPipesMutex.Unlock()

		time.Sleep(2 * time.Second)
	}
}

func (a *App) Disconnect(hash string) models.ConnectResponse {
	runtime.LogInfof(a.ctx, "Disconnecting hash=%s", hash)
	response := a.disconnect(hash)
	runtime.LogInfof(a.ctx, "Disconnected hash=%s response_code=%d", hash, response.ResponseCode)
	return response
}

func (a *App) disconnect(hash string) models.ConnectResponse {
	a.sshPipesMutex.Lock()
	defer a.sshPipesMutex.Unlock()

	if _, ok := a.sshPipes[hash]; !ok {
		return models.ConnectResponse{
			ID:              hash,
			Messages:        []string{},
			ResponseMessage: "Already disconnected",
			ResponseCode:    200,
		}
	}

	sshPipe := a.sshPipes[hash]

	if !sshPipe.PipeResult.Stop() {
		return models.ConnectResponse{
			ID:              hash,
			Messages:        sshPipe.PipeResult.GetMessages(),
			ResponseMessage: sshPipe.PipeResult.ResponseMessage(),
			ResponseCode:    500,
		}
	}
	delete(a.sshPipes, hash)

	return models.ConnectResponse{
		ID:              sshPipe.PipeResult.Hash(),
		Messages:        sshPipe.PipeResult.GetMessages(),
		ResponseMessage: "Disconnected",
		ResponseCode:    200,
	}
}

func (a *App) Connect(payload models.ConnectPayload) models.ConnectResponse {
	spec := utils.TunnelSpec{
		Username:          payload.Username,
		Host:              payload.Host,
		KeyPath:           payload.KeyPath,
		LocalPort:         payload.LocalPort,
		RemoteDestination: payload.RemoteDestination,
		RemotePort:        payload.RemotePort,
	}
	hostname := strings.TrimSpace(payload.Hostname)
	address := strings.TrimSpace(payload.LocalAddress)
	portLabel := ""
	var err error
	if payload.Use443 {
		// The frontend shows 443; the tunnel listens on this address's redirect target.
		spec.LocalPort, err = utils.RedirectPort(address)
		portLabel = "Port 443 on " + address
		if err == nil && !utils.IsWebHostname(hostname) {
			err = errors.New("Enter the hostname the browser uses, such as app.example.com.")
		}
	}
	if err == nil {
		err = spec.Validate()
	}
	if err != nil {
		return models.ConnectResponse{Messages: []string{}, ResponseMessage: err.Error(), ResponseCode: 400}
	}

	sshPipe := utils.Ssh(
		a.ctx,
		spec.Username,
		spec.Host,
		spec.LocalPort,
		spec.RemoteDestination,
		spec.RemotePort,
		spec.KeyPath,
	)
	sshPipe.PortLabel = portLabel
	response := a.connect(sshPipe)
	if payload.Use443 && response.IsConnected {
		addSetupNotice(&response, hostname, address)
	}
	runtime.LogInfof(
		a.ctx,
		"Returning connection response info=%s response_message=%s",
		response.Messages,
		response.ResponseMessage,
	)
	return response
}

// redirectWorks reports whether address:443 reaches a listener. A variable so tests can replace it.
var redirectWorks = func(address string) bool {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(address, "443"), time.Second)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

// addSetupNotice adds the one-time setup command when address:443 doesn't reach the
// tunnel yet, or when the hosts file doesn't send hostname to address.
func addSetupNotice(response *models.ConnectResponse, hostname, address string) {
	var problems []string
	if !redirectWorks(address) {
		problems = append(problems, fmt.Sprintf("Port 443 on %s is not redirected to this tunnel yet.", address))
	}
	if addresses := utils.HostAddresses(hostname); len(addresses) == 0 {
		problems = append(problems, fmt.Sprintf("%s is not in /etc/hosts yet.", hostname))
	} else if len(addresses) > 1 || addresses[0] != address {
		problems = append(problems, fmt.Sprintf("/etc/hosts maps %s to %s; it must be only %s. "+
			"Remove other lines for it, such as one you added by hand.", hostname, strings.Join(addresses, ", "), address))
	}
	if len(problems) == 0 {
		return
	}
	command, err := utils.SetupCommand(hostname, address)
	if err != nil {
		return
	}
	response.Notice = strings.Join(problems, " ") +
		" The tunnel is up. Run this command once in Terminal; it asks for your Mac password."
	response.SetupCommand = command
}

func (a *App) connect(sshPipe *utils.SSHPipeResult) models.ConnectResponse {
	a.sshPipesMutex.Lock()
	defer a.sshPipesMutex.Unlock()

	hash := sshPipe.PipeResult.Hash()

	if _, ok := a.sshPipes[hash]; !ok {
		if holder := a.portHolder(sshPipe.LocalPort); holder != nil {
			return models.ConnectResponse{
				ID:              hash,
				Messages:        []string{},
				ResponseMessage: fmt.Sprintf("%s is already used by your tunnel to %s via %s. Disconnect it first.", sshPipe.Label(), holder.Destination, holder.Host),
				ResponseCode:    409,
			}
		}
		a.sshPipes[hash] = sshPipe

		sshPipe.PipeResult.Run()
		if err := sshPipe.WaitForConnection(a.ctx); err != nil {
			sshPipe.PipeResult.Stop()
			reason := utils.ExplainSSHFailure(sshPipe.PipeResult.GetMessages(), sshPipe.Username, sshPipe.Host, sshPipe.Label())
			if reason == "" {
				reason = err.Error()
			}
			sshPipe.PipeResult.Fail(err, reason)
			delete(a.sshPipes, hash)
		}
	} else {
		sshPipe = a.sshPipes[hash]
	}

	return models.ConnectResponse{
		ID:              hash,
		IsConnected:     sshPipe.IsConnected(),
		Messages:        sshPipe.PipeResult.GetMessages(),
		ResponseMessage: sshPipe.PipeResult.ResponseMessage(),
		ResponseCode:    sshPipe.PipeResult.ResponseCode(),
	}
}

// portHolder returns the tracked tunnel that uses port, if any. The caller holds the lock.
func (a *App) portHolder(port string) *utils.SSHPipeResult {
	if port == "" {
		return nil
	}
	for _, pipe := range a.sshPipes {
		if pipe.LocalPort == port {
			return pipe
		}
	}
	return nil
}

func (a *App) TestHost(configuration models.SSHConfiguration) models.TestHostResponse {
	if err := utils.TestSSHConnection(a.ctx, configuration.Username, configuration.Host, configuration.KeyPath); err != nil {
		return models.TestHostResponse{
			ResponseCode:    500,
			ResponseMessage: fmt.Sprintf("The SSH connection failed.\n\n%s", err),
		}
	}
	return models.TestHostResponse{
		ResponseCode:    200,
		ResponseMessage: fmt.Sprintf("SSH connection to %s@%s succeeded.", configuration.Username, configuration.Host),
	}
}

func (a *App) GetProfile() models.ProfileResponse {
	profile, err := models.LoadProfile()

	if err != nil {
		runtime.LogErrorf(a.ctx, "Failed to load profile error=%s", err)

		return models.ProfileResponse{
			ResponseCode: 500,
		}
	}

	return models.ProfileResponse{
		Profile:      *profile,
		Version:      Version,
		ResponseCode: 200,
	}
}

func (a *App) GetSystemHealth() models.SystemHealthResponse {
	lines, err := utils.CmdExecute(a.ctx, "ps aux | grep ssh")

	if err != nil {
		runtime.LogErrorf(a.ctx, "Failed to execute command error=%s", err)

		return models.SystemHealthResponse{ResponseCode: 500}
	}

	openTunnels := make([]models.OpenTunnel, 0)
	for _, it := range lines {
		if tunnel, ok := parseOpenTunnel(it); ok {
			openTunnels = append(openTunnels, tunnel)
		}
	}

	return models.SystemHealthResponse{
		ResponseCode: 200,
		OpenTunnels:  openTunnels,
	}
}

var (
	// The current launcher: options first, then "--" and user@host.
	tunnelPattern = regexp.MustCompile(`^\S+\s+(\d+) .+ ssh -L (\d+):([^:\s]+):(\d+) -i (.+) -v -o IdentitiesOnly=yes .* -- ([a-zA-Z0-9._-]+)@(\S+) `)
	// Tunnels started by versions before 0.10, which may still be running.
	legacyTunnelPattern = regexp.MustCompile(`[^\s]+\s+(\d+) .+ ssh ([a-zA-Z0-9._-]+)@(.+) -L (\d+):([^:]+):(\d+) -i (.+) -v -o IdentitiesOnly=yes`)
)

// parseOpenTunnel reads one line of `ps aux` output.
func parseOpenTunnel(line string) (models.OpenTunnel, bool) {
	if m := tunnelPattern.FindStringSubmatch(line); m != nil {
		return models.OpenTunnel{PID: m[1], LocalPort: m[2], RemoteDestination: m[3], RemotePort: m[4],
			Username: m[6], Host: m[7]}, true
	}
	if m := legacyTunnelPattern.FindStringSubmatch(line); m != nil {
		return models.OpenTunnel{PID: m[1], Username: m[2], Host: m[3], LocalPort: m[4],
			RemoteDestination: m[5], RemotePort: m[6]}, true
	}
	return models.OpenTunnel{}, false
}

func (a *App) TerminateProcesses(pids []string) error {
	runtime.LogInfof(a.ctx, "Terminating all tunnels")
	err := a.terminateProcesses(pids)
	if err != nil {
		runtime.LogErrorf(a.ctx, "Tunnel termination failed: %s", err)
	}
	return err
}

func (a *App) terminateProcesses(pids []string) error {
	a.sshPipesMutex.Lock()
	defer a.sshPipesMutex.Unlock()

	// Cancel every retry before stopping any process, including attempts without a PID.
	pipes := a.sshPipes
	a.sshPipes = make(map[string]*utils.SSHPipeResult)
	var failures []error
	for hash, pipe := range pipes {
		if !pipe.PipeResult.Stop() {
			failures = append(failures, fmt.Errorf("could not stop tunnel %s: %s", hash, pipe.PipeResult.ResponseMessage()))
		}
	}

	// The system list can also contain tunnels left by earlier app sessions.
	for _, value := range pids {
		pid, err := strconv.Atoi(value)
		if err != nil || pid <= 0 {
			failures = append(failures, fmt.Errorf("invalid process ID %q", value))
			continue
		}
		process, err := os.FindProcess(pid)
		if err == nil {
			err = process.Kill()
			process.Release()
		}
		if err != nil && !errors.Is(err, os.ErrProcessDone) {
			failures = append(failures, fmt.Errorf("could not stop process %d: %w", pid, err))
		}
	}
	return errors.Join(failures...)
}

func (a *App) SaveProfile(profile models.Profile) {
	runtime.LogInfof(a.ctx, "Saving profile %v", profile)

	err := models.SyncProfile(&profile)

	if err != nil {
		runtime.LogErrorf(a.ctx, "Failed to save profile error=%s", err)
	}
}

func (a *App) GetConnections() []models.ConnectionStateResponse {
	connections := make([]models.ConnectionStateResponse, 0)

	a.sshPipesMutex.Lock()
	defer a.sshPipesMutex.Unlock()

	for k, sshPipe := range a.sshPipes {
		connections = append(connections, models.ConnectionStateResponse{
			ID:          k,
			Messages:    sshPipe.PipeResult.GetMessages(),
			IsConnected: sshPipe.IsConnected(),
		})
	}

	return connections
}
