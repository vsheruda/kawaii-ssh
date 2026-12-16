import React, { useState } from 'react';
import './ConnectionCard.css';
import 'react-toggle/style.css';
import {
    ConnectionStatus,
    isConnectionActive,
    PORT_NAME_LOOKUP_MAP,
} from '../../const.js';
import Toggle from 'react-toggle';
import { IoDesktopSharp, IoSettingsSharp } from 'react-icons/io5';
import { useNavigate } from 'react-router';
import { connect, disconnect } from '../../operations.js';
import { getValueOrSubstr } from '../../utils.js';
import Dialog from '../Dialog/Dialog.jsx';
import SetupDialog from '../SetupDialog/SetupDialog.jsx';

function ConnectionCard({ tunnel, onChange }) {
    const navigate = useNavigate();
    const [isLoading, setIsLoading] = useState(false);
    const [errorMessage, setErrorMessage] = useState(null);
    const [setup, setSetup] = useState(null);

    const isEnabled = isConnectionActive(tunnel.connection);

    const onEditClick = () => {
        navigate('/connection-details', { state: { tunnel } });
    };

    const onToggleChange = (e) => {
        setIsLoading(true);
        const newEnabledState = e.target.checked;

        if (newEnabledState) {
            connect(tunnel)
                .then((connectionState) => {
                    onChange(connectionState);
                    if (connectionState.setupCommand) {
                        setSetup(connectionState);
                    }
                })
                .catch(setErrorMessage)
                .finally(() => setIsLoading(false));
        } else {
            disconnect(tunnel)
                .then(onChange)
                .finally(() => setIsLoading(false));
        }
    };

    const getCardName = (tunnel) => {
        return PORT_NAME_LOOKUP_MAP[tunnel.remote_port] || tunnel.local_port;
    };

    return (
        <div className={`connection-card-container ${isLoading && 'loading'}`}>
            <div className={'connection-card'}>
                <div className={'port-container'}>
                    <span className={'port'}>{getCardName(tunnel)}</span>
                    {tunnel.connection?.status ===
                        ConnectionStatus.RECONNECTING && (
                        <span role="status">Reconnecting…</span>
                    )}
                    <Toggle
                        checked={isEnabled || isLoading}
                        disabled={isLoading}
                        icons={false}
                        onChange={onToggleChange}
                    />
                </div>
                <span className={'destination'}>
                    {getValueOrSubstr(tunnel.remote_destination, 32)}
                </span>
                <div className={'host-container'}>
                    <span className={'host'}>
                        <IoDesktopSharp />
                        <span className={'name'}>
                            {tunnel.ssh_configuration?.name || '---'}
                        </span>
                    </span>
                    <span className={'edit'} onClick={onEditClick}>
                        <IoSettingsSharp />
                        {'Edit'}
                    </span>
                </div>
            </div>
            <SetupDialog
                notice={setup?.notice}
                command={setup?.setupCommand}
                onClose={() => setSetup(null)}
            />
            <Dialog
                open={!!errorMessage}
                title="Could not connect"
                message={errorMessage}
                onClose={() => setErrorMessage(null)}
            />
        </div>
    );
}

export default ConnectionCard;
