# Kawaii SSH

A subjectively nice GUI for ssh cmd. Created to easily manage multiple SSH tunnels and stop bothering with dozens of terminal windows.

## Demo

![Demo 0.9.0](etc/demo-0.9.0.gif)


## Tunnels on port 443 (macOS)

Some web apps must be opened on their real hostname with no port, for example
`https://app.example.com`, so the TLS certificate and login callbacks match.
That needs local port 443, and on macOS only root may listen on it.

KawaiiSSH avoids running ssh as root:

- Turn on **Use HTTPS** for the tunnel, enter the **hostname** the browser uses, and save.
- The tunnel gets its own local address, such as `127.0.0.2`, so several port 443
  tunnels (for example DEV and PROD) can run at the same time.
- ssh runs as you on `127.0.0.1:44302` (44300 plus the last number of the address).
- A pf rule sends `127.0.0.2:443` to that port, and `/etc/hosts` maps the hostname to `127.0.0.2`.

When you connect and the redirect or the hosts line is missing, KawaiiSSH shows the
command to copy, for example:

```shell
sudo ifconfig lo0 alias 127.0.0.2 && \
echo 'rdr pass on lo0 inet proto tcp from any to 127.0.0.2 port 443 -> 127.0.0.1 port 44302' | sudo pfctl -a com.apple/kawaiissh-2 -f - && \
sudo pfctl -E && \
echo '127.0.0.2 app.example.com' | sudo tee -a /etc/hosts
```

Paste it into Terminal; it asks for your Mac password. The hosts line stays, but the
address and the rule are lost on restart, so after a reboot KawaiiSSH shows the first
three lines again. If you added a line for the hostname by hand, such as
`127.0.0.1 app.example.com`, remove it: KawaiiSSH warns while it is there.

Your SSH key and agent work as for any other tunnel, because ssh never runs with sudo.

To undo it without a reboot, run `sudo pfctl -a com.apple/kawaiissh-2 -F all` and
`sudo ifconfig lo0 -alias 127.0.0.2`, and remove the line from `/etc/hosts`.

## Live Development

To run in live development mode, run `wails dev` in the project directory. This will run a Vite development
server that will provide very fast hot reload of your frontend changes. If you want to develop in a browser
and have access to your Go methods, there is also a dev server that runs on http://localhost:34115. Connect
to this in your browser, and you can call your Go code from devtools.

## Building

To build a redistributable, production mode package, use `wails build`.

```shell
wails build -platform darwin/universal
```

```shell
wails build -platform linux/amd64
```

```shell
wails build -platform windows/amd64
```

### To change icon
- Change the default appicon.png
- Delete: /build/bin and /frontend/dist then run `wails dev`

## Debug

```shell
wails build -platform darwin/amd64
```

```shell
$ dlv debug --headless --listen=:2345 --api-version=2 --accept-multiclient --build-flags='-tags=dev'
```

## Issues

- [ ] Log file is not saved;
- [ ] Add autocomplete for key paths;
- [ ] Add auto-reconnect toggle;
- [ ] Add header on the connection list tab;
- [ ] Group by tags;
- [ ] Add names to the connections;
- [ ] Add test functionality for host settings;
