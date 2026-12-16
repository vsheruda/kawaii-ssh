import React, { useState } from 'react';
import Dialog from '../Dialog/Dialog.jsx';
import { ClipboardSetText } from '../../../wailsjs/runtime/runtime.js';

// Shows the one-time port 443 setup command for the user to run in Terminal.
// The app never runs it: it needs sudo.
function SetupDialog({ notice, command, onClose }) {
    const [copied, setCopied] = useState(false);

    const onCopyClick = () => {
        ClipboardSetText(command).then((ok) => setCopied(ok));
    };

    const onCloseClick = () => {
        setCopied(false);
        onClose();
    };

    return (
        <Dialog
            open={!!command}
            title="One-time setup for port 443"
            message={notice}
            details={command}
            className="dialog-wide"
            onClose={onCloseClick}
        >
            <button type="button" onClick={onCopyClick}>
                {copied ? 'Copied' : 'Copy command'}
            </button>
            <button type="button" onClick={onCloseClick}>
                Close
            </button>
        </Dialog>
    );
}

export default SetupDialog;
