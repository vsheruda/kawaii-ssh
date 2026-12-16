import assert from 'node:assert/strict';
import test from 'node:test';
import { connect, disconnect, terminateProcesses } from './operations.js';
import { ConnectionStatus } from './const.js';

test('connect keeps a retained attempt reconnecting until it is ready', async () => {
    globalThis.window = {
        go: {
            main: {
                App: {
                    Connect: async () => ({
                        id: 'ssh-1',
                        is_connected: false,
                        responseCode: 200,
                        messages: [],
                    }),
                },
            },
        },
    };
    const connection = await connect({
        ssh_configuration: {},
        remote_destination: 'test',
    });
    assert.equal(connection.status, ConnectionStatus.RECONNECTING);
    assert.equal(connection.hash, 'ssh-1');
});

test('connect sends the port 443 settings and returns the setup command', async () => {
    let sentPayload;
    globalThis.window = {
        go: {
            main: {
                App: {
                    Connect: async (payload) => {
                        sentPayload = payload;
                        return {
                            id: 'ssh-2',
                            is_connected: true,
                            responseCode: 200,
                            messages: [],
                            notice: 'Port 443 is not redirected to this tunnel yet.',
                            setup_command: 'sudo /bin/sh -s',
                        };
                    },
                },
            },
        },
    };
    const connection = await connect({
        ssh_configuration: {},
        remote_destination: 'alb',
        use_443: true,
        hostname: 'app.example.com',
        local_address: '127.0.0.2',
    });
    assert.equal(sentPayload.Use443, true);
    assert.equal(sentPayload.Hostname, 'app.example.com');
    assert.equal(sentPayload.LocalAddress, '127.0.0.2');
    assert.equal(connection.status, ConnectionStatus.CONNECTED);
    assert.equal(connection.setupCommand, 'sudo /bin/sh -s');
});

test('connect rejects with the backend message', async () => {
    globalThis.window = {
        go: {
            main: {
                App: {
                    Connect: async () => ({
                        responseCode: 409,
                        responseMessage:
                            'Port 443 is already used by your tunnel to dev-alb via 10.0.0.5. Disconnect it first.',
                        messages: [],
                    }),
                },
            },
        },
    };
    await assert.rejects(
        connect({ ssh_configuration: {}, remote_destination: 'alb' }),
        (message) => message.startsWith('Port 443 is already used')
    );
});

test('terminate all accepts the void result and allows an empty process snapshot', async () => {
    let requestedPids;
    globalThis.window = {
        go: {
            main: {
                App: {
                    TerminateProcesses: async (pids) => {
                        requestedPids = pids;
                    },
                },
            },
        },
    };
    await terminateProcesses([]);
    assert.deepEqual(requestedPids, []);
});

test('terminate all preserves backend cleanup errors', async () => {
    const failure = new Error('Could not stop a tunnel');
    globalThis.window = {
        go: {
            main: {
                App: {
                    TerminateProcesses: async () => {
                        throw failure;
                    },
                },
            },
        },
    };
    await assert.rejects(
        terminateProcesses(['123']),
        (error) => error === failure
    );
});

test('disconnect waits for backend cancellation before releasing the UI', async () => {
    let finish;
    let requestedHash;
    globalThis.window = {
        go: {
            main: {
                App: {
                    Disconnect: (hash) => {
                        requestedHash = hash;
                        return new Promise((resolve) => {
                            finish = resolve;
                        });
                    },
                },
            },
        },
    };
    let settled = false;
    const pending = disconnect({ connection: { hash: 'ssh-1' } }).then(
        (result) => {
            settled = true;
            return result;
        }
    );
    await Promise.resolve();
    assert.equal(settled, false);
    assert.equal(requestedHash, 'ssh-1');
    finish({ id: 'ssh-1', responseCode: 200, messages: [] });
    assert.equal((await pending).status, ConnectionStatus.DISCONNECTED);
});

test('disconnect rejects failed cleanup and handles tunnels that never started', async (t) => {
    t.mock.method(console, 'error', () => {});
    globalThis.window = {
        go: {
            main: {
                App: {
                    Disconnect: async () => ({ responseCode: 500 }),
                },
            },
        },
    };
    await assert.rejects(disconnect({ connection: { hash: 'ssh-1' } }));
    const result = await disconnect({});
    assert.equal(result.status, ConnectionStatus.DISCONNECTED);
});
