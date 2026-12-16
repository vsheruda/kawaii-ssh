import React, { useEffect, useRef, useState } from 'react';
import './ConnectionDetails.css';
import TerminalStdout from '../../components/TerminalStdout/TerminalStdout.jsx';
import { ConnectionStatus, isConnectionActive } from '../../const.js';
import { useLocation, useNavigate } from 'react-router';
import { useProfile } from '../../context/ProfileContext.jsx';
import {
    handleConnectionStateChange,
    handleTunnelStateChange,
    isSameTunnel,
    nextLocalAddress,
} from '../../utils.js';
import { connect, disconnect } from '../../operations.js';
import DeleteButton from '../../components/DeleteButton/DeleteButton.jsx';
import Dialog from '../../components/Dialog/Dialog.jsx';
import SetupDialog from '../../components/SetupDialog/SetupDialog.jsx';
import Toggle from 'react-toggle';
import 'react-toggle/style.css';

function ConnectionDetails() {
    const location = useLocation();
    const { setProfile, profile, setConnections } = useProfile();
    const navigate = useNavigate();

    const onTunnelStateChange = handleTunnelStateChange(profile, setProfile);

    const tunnel =
        profile.tunnels.find(isSameTunnel(location.state.tunnel)) ||
        location.state.tunnel;

    const onConnectionStateChange = handleConnectionStateChange(
        tunnel,
        setConnections
    );

    const [hasChanged, setHasChanged] = useState(false);
    const [host, setHost] = useState(tunnel.ssh_configuration_name);
    const [localPort, setLocalPort] = useState(tunnel.local_port);
    const [remotePort, setRemotePort] = useState(tunnel.remote_port);
    const [remoteDestination, setRemoteDestination] = useState(
        tunnel.remote_destination
    );
    const [use443, setUse443] = useState(!!tunnel.use_443);
    const [hostname, setHostname] = useState(tunnel.hostname || '');
    const [isLoading, setIsLoading] = useState(false);
    const [errorMessage, setErrorMessage] = useState(null);
    const [errorTitle, setErrorTitle] = useState('Connection cleanup failed');
    const [setup, setSetup] = useState(null);
    const isActive = isConnectionActive(tunnel.connection);
    const terminalContainerRef = useRef(null);

    useEffect(() => {
        const hasDifferentValue =
            location.state.tunnel.ssh_configuration_name !== host ||
            location.state.tunnel.local_port !== localPort ||
            location.state.tunnel.remote_port !== remotePort ||
            location.state.tunnel.remote_destination !== remoteDestination ||
            !!location.state.tunnel.use_443 !== use443 ||
            (location.state.tunnel.hostname || '') !== hostname;

        setHasChanged(hasDifferentValue);
    }, [host, localPort, remotePort, remoteDestination, use443, hostname]);

    const onSaveClick = () => {
        if (isActive || isLoading) return;
        onTunnelStateChange(tunnel, {
            isNew: location.state.isNew,
            newState: {
                id: tunnel.id,
                local_port: use443 ? '443' : localPort,
                remote_destination: remoteDestination,
                remote_port: remotePort,
                ssh_configuration_name: host,
                use_443: use443,
                hostname: use443 ? hostname.trim() : '',
                local_address: use443
                    ? nextLocalAddress(profile.tunnels, tunnel)
                    : tunnel.local_address || '',
            },
        });

        // Overwrite navigation state to fix hasChanged behavior.
        location.state.tunnel = profile.tunnels.find(
            isSameTunnel(location.state.tunnel)
        );
        // Reset is new to enable connection
        location.state.isNew = false;
        setHasChanged(false);
    };

    const onDeleteClick = async () => {
        if (isActive || isLoading) return;
        setIsLoading(true);
        try {
            // Confirm cleanup even when the last status poll reported disconnected.
            onConnectionStateChange(await disconnect(tunnel));
            setProfile((prevState) => ({
                ...prevState,
                tunnels: prevState.tunnels.filter(
                    (it) => !isSameTunnel(tunnel)(it)
                ),
            }));
            navigate('/connection-list');
        } catch {
            setErrorTitle('Connection cleanup failed');
            setErrorMessage(
                'The connection could not be stopped. Try again before deleting it.'
            );
        } finally {
            setIsLoading(false);
        }
    };

    const onConnectClick = () => {
        setIsLoading(true);

        connect(tunnel)
            .then((connectionState) => {
                onConnectionStateChange(connectionState);
                if (connectionState.setupCommand) {
                    setSetup(connectionState);
                }
            })
            .catch((message) => {
                setErrorTitle('Could not connect');
                setErrorMessage(message);
            })
            .finally(() => setIsLoading(false));
    };

    const onDisconnectClick = () => {
        setIsLoading(true);

        disconnect(tunnel)
            .then((connectionState) => onConnectionStateChange(connectionState))
            .catch(() => {
                setErrorTitle('Connection cleanup failed');
                setErrorMessage(
                    'The connection could not be stopped. Please try again.'
                );
            })
            .finally(() => setIsLoading(false));
    };

    const getActionButton = () => {
        if (isLoading) {
            return <button className="btn">Loading...</button>;
        }

        if (isActive) {
            return (
                <button className="btn" onClick={onDisconnectClick}>
                    Disconnect
                </button>
            );
        }

        return (
            <button
                disabled={hasChanged || location.state.isNew}
                className="btn"
                onClick={onConnectClick}
            >
                Connect
            </button>
        );
    };

    const httpsHint = () => {
        if (!use443) {
            return 'Open the tunnel in the browser on its real hostname, on port 443.';
        }
        const url = `https://${hostname.trim() || 'hostname'}`;
        if (!tunnel.local_address) {
            return `Opens as ${url}. Save to assign a local address.`;
        }
        return `Opens as ${url} via ${tunnel.local_address}:443. The first connect shows a sudo command to run once.`;
    };

    useEffect(() => {
        terminalContainerRef.current.scrollTop =
            terminalContainerRef.current.scrollHeight;
    }, [tunnel.connection, isLoading]);

    return (
        <div className={'connection-details-container'}>
            <div className={'connection-details'}>
                <div className={'connection-settings'}>
                    <div className={'input-row'}>
                        <label htmlFor={'host'}>Host Config</label>
                        <select
                            id={'host'}
                            value={host}
                            disabled={isActive || isLoading}
                            onChange={({ target: { value } }) => setHost(value)}
                        >
                            <option key={'-'} value="---" name="---">
                                ---
                            </option>
                            {profile?.ssh_configurations?.map((it) => (
                                <option key={it.name} value={it.name}>
                                    {it.name}
                                </option>
                            ))}
                        </select>
                    </div>
                    <div className={'input-row'}>
                        <label htmlFor={'local-port'}>Tunnel</label>
                        <input
                            id={'local-port'}
                            disabled={isActive || isLoading || use443}
                            onChange={({ target: { value } }) =>
                                setLocalPort(value)
                            }
                            autoComplete="off"
                            name="local-port"
                            type="text"
                            placeholder={'Local Port'}
                            value={use443 ? '443' : localPort}
                            max={5}
                        />
                        <input
                            id={'remote-destination'}
                            disabled={isActive || isLoading}
                            onChange={({ target: { value } }) =>
                                setRemoteDestination(value)
                            }
                            autoComplete="off"
                            name="remote-destination"
                            type="text"
                            placeholder={'Remote Destination'}
                            value={remoteDestination}
                        />
                        <input
                            id={'remote-port'}
                            disabled={isActive || isLoading}
                            onChange={({ target: { value } }) =>
                                setRemotePort(value)
                            }
                            autoComplete="off"
                            name="remote-port"
                            type="text"
                            placeholder={'Remote Port'}
                            value={remotePort}
                            max={5}
                        />
                    </div>
                    <div className={'input-row'}>
                        <label htmlFor={'use-https'}>Use HTTPS</label>
                        <div className={'https-settings'}>
                            <div className={'https-controls'}>
                                <Toggle
                                    id={'use-https'}
                                    icons={false}
                                    checked={use443}
                                    disabled={isActive || isLoading}
                                    onChange={({ target: { checked } }) =>
                                        setUse443(checked)
                                    }
                                />
                                {use443 && (
                                    <input
                                        id={'hostname'}
                                        disabled={isActive || isLoading}
                                        onChange={({ target: { value } }) =>
                                            setHostname(value)
                                        }
                                        autoComplete="off"
                                        name="hostname"
                                        type="text"
                                        aria-label="Hostname"
                                        placeholder={'app.example.com'}
                                        value={hostname}
                                    />
                                )}
                            </div>
                            <p className={'field-hint'}>{httpsHint()}</p>
                        </div>
                    </div>
                    <div className={'control-panel'}>
                        <button
                            disabled={!hasChanged || isActive || isLoading}
                            onClick={onSaveClick}
                            className="btn"
                        >
                            Save
                        </button>
                        <DeleteButton
                            itemType="connection"
                            itemName={`${tunnel.local_port} → ${tunnel.remote_destination}:${tunnel.remote_port}`}
                            disabled={isActive || isLoading}
                            onConfirm={onDeleteClick}
                        />
                        {getActionButton()}
                        <div
                            className={`status-circle ${tunnel.connection?.status}`}
                        ></div>
                        {tunnel.connection?.status ===
                            ConnectionStatus.RECONNECTING && (
                            <span role="status">Reconnecting…</span>
                        )}
                    </div>
                </div>
                <TerminalStdout
                    messages={tunnel.connection?.stdout}
                    isLoading={isLoading}
                    connectionState={tunnel.connection?.status}
                    scrollRef={terminalContainerRef}
                />
            </div>
            <SetupDialog
                notice={setup?.notice}
                command={setup?.setupCommand}
                onClose={() => setSetup(null)}
            />
            <Dialog
                open={!!errorMessage}
                title={errorTitle}
                message={errorMessage}
                onClose={() => setErrorMessage(null)}
            />
        </div>
    );
}

export default ConnectionDetails;
