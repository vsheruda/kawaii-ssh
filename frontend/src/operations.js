import {
    Connect,
    Disconnect,
    GetSystemHealth,
    TerminateProcesses,
} from '../wailsjs/go/main/App.js';
import { ConnectionStatus } from './const.js';

function connect(tunnel) {
    console.log('Connecting to ', tunnel.remote_destination);

    const payload = {
        Username: tunnel.ssh_configuration.username,
        Host: tunnel.ssh_configuration.host,
        KeyPath: tunnel.ssh_configuration.key_path,
        LocalPort: tunnel.local_port,
        RemoteDestination: tunnel.remote_destination,
        RemotePort: tunnel.remote_port,
        Use443: !!tunnel.use_443,
        Hostname: tunnel.hostname || '',
        LocalAddress: tunnel.local_address || '',
    };

    return Connect(payload)
        .then((response) => {
            if (response.responseCode >= 400) {
                return Promise.reject(response);
            }

            return {
                hash: response.id,
                status: response.is_connected
                    ? ConnectionStatus.CONNECTED
                    : ConnectionStatus.RECONNECTING,
                stdout: response.messages,
                notice: response.notice || '',
                setupCommand: response.setup_command || '',
            };
        })
        .catch((response) => {
            console.error(response);

            // Reject with a message the UI can show.
            return Promise.reject(
                response?.responseMessage ||
                    response?.message ||
                    'The connection failed.'
            );
        });
}

function disconnect(tunnel) {
    console.log('Disconnecting from ', tunnel.remote_destination);

    if (!tunnel.connection?.hash) {
        return Promise.resolve({
            status: ConnectionStatus.DISCONNECTED,
            stdout: [],
        });
    }

    return Disconnect(tunnel.connection.hash)
        .then((response) => {
            if (response.responseCode >= 400) {
                return Promise.reject(response);
            }

            return {
                hash: response.id,
                status: ConnectionStatus.DISCONNECTED,
                stdout: response.messages,
            };
        })
        .catch((response) => {
            console.error(response);

            return Promise.reject();
        });
}

function getSystemHealth() {
    return GetSystemHealth()
        .then((response) => {
            if (response.responseCode >= 400) {
                return Promise.reject(response);
            }

            return response.openTunnels;
        })
        .catch((response) => {
            console.error(response);

            return Promise.reject(response);
        });
}

function terminateProcesses(pids) {
    return TerminateProcesses(pids);
}

export { connect, disconnect, getSystemHealth, terminateProcesses };
