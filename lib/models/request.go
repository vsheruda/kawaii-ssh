package models

type ConnectPayload struct {
	Host              string
	Username          string
	KeyPath           string
	LocalPort         string
	RemotePort        string
	RemoteDestination string
	// Use443 serves the tunnel on local port 443 through the one-time pf redirect.
	Use443 bool
	// Hostname is the name the browser uses, checked against /etc/hosts.
	Hostname string
	// LocalAddress is the tunnel's own loopback address for port 443, such as 127.0.0.2.
	LocalAddress string
}

type ConnectResponse struct {
	ID              string   `json:"id"`
	IsConnected     bool     `json:"is_connected"`
	Messages        []string `json:"messages"`
	ResponseMessage string   `json:"responseMessage"`
	ResponseCode    int16    `json:"responseCode"`
	// Notice and SetupCommand are set when port 443 needs its one-time setup.
	Notice       string `json:"notice,omitempty"`
	SetupCommand string `json:"setup_command,omitempty"`
}

type TestHostResponse struct {
	ResponseMessage string `json:"responseMessage"`
	ResponseCode    int16  `json:"responseCode"`
}

type ProfileResponse struct {
	ResponseCode int16   `json:"responseCode" required:"true"`
	Profile      Profile `json:"profile"`
	Version      string  `json:"version"`
}

type OpenTunnel struct {
	PID               string `json:"pid"`
	Username          string `json:"username"`
	Host              string `json:"host"`
	KeyPath           string `json:"keyPath"`
	LocalPort         string `json:"localPort"`
	RemotePort        string `json:"remotePort"`
	RemoteDestination string `json:"remoteDestination"`
}

type SystemHealthResponse struct {
	ResponseCode int16        `json:"responseCode" required:"true"`
	OpenTunnels  []OpenTunnel `json:"openTunnels"`
}

type ConnectionStateResponse struct {
	ID          string   `json:"id"`
	Messages    []string `json:"messages"`
	IsConnected bool     `json:"is_connected"`
}
