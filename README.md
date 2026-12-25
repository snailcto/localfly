# LocalFly

> [简体中文](README.zh-CN.md)

![LocalFly desktop preview](docs/screenshots/localfly-overview.svg)

LocalFly is a fast local-network transfer tool for sending text, images, and files between two devices running LocalFly. Devices are discovered automatically with mDNS. The first connection requires approval by the other device; trusted credentials are stored locally, so the connection can be rediscovered after a restart or a DHCP address change. No account, cloud relay, or manual IP entry is required.

### Features

- Text, images, regular files, multi-file drag and drop, and pasted images
- Persistent conversation history with copy, download, cancel, retry, and disconnect
- Native macOS conversation window, menu bar item, and desktop floating assistant
- Edge snapping with partial hiding; move copied content over the orb to reveal **Send**, click to send, double-click to open the conversation, and drop files to send directly
- Automatically open the conversation for a received resource, with a preference to disable it
- A persistent **Show floating assistant** switch in Preferences
- Simplified Chinese, Traditional Chinese, and English; follows the system language by default
- Data stored in `~/.localfly` by default, with SQLite for history, settings, and pairing records

### Platforms

| Platform | Runtime | Architectures | Native floating assistant |
| --- | --- | --- | --- |
| macOS 12+ | Native AppKit / WebKit application | Universal Apple Silicon (including M1) / Intel | Supported |
| Windows | Standalone program + default browser | amd64 / arm64 | Not implemented yet |
| Linux | Standalone program + default browser | amd64 / arm64 | Not implemented yet |

`amd64` means `x86_64` for 64-bit Intel and AMD processors. `arm64` targets 64-bit ARM processors. Windows and Linux use the browser host, and downloads follow the browser's behavior.

### Quick start

Start LocalFly on both devices and connect them to the same reachable LAN. The device list appears automatically. Click a device to request pairing; after the other device verifies the pairing code and approves, transfers are available. The initial device name is the current OS username and can be changed in Preferences.

The native macOS application requires Xcode Command Line Tools. Portable Windows and Linux packages open the local browser UI. Use `--headless` on a machine without a graphical desktop and stop it with Ctrl+C.

### Run from source

Go 1.25+ is required:

```sh
CGO_ENABLED=0 go run .
CGO_ENABLED=0 go run . --headless
CGO_ENABLED=0 go run . --data-dir ./dev-data --name "Test device"
```

For the native macOS desktop host:

```sh
CGO_ENABLED=1 go run .
```

### Build packages

```sh
# macOS Universal DMG
./scripts/build-macos.sh

# Windows/Linux amd64 and arm64
./scripts/build-portable.sh
```

The build scripts inspect PE, ELF, and Mach-O headers to verify that the binary architecture matches its package name. The default version is `1.0.0`. Packages include the MIT license and third-party dependency notices.

### Data and security

The default data directory is `.localfly` in the current user's home directory; use `--data-dir` to override it. Transfers stay on the local network, and device identity and pairing credentials remain on the local machine. Do not copy the same identity directory to another device. Incomplete receives use `tmp/`, which is cleaned after cancellation or an abnormal exit.

### License

Original code is licensed under the [MIT License](LICENSE). Third-party dependencies retain their own licenses; builds generate `THIRD_PARTY_NOTICES.txt`.

More documentation: [requirements](docs/requirements.md) · [technical specification](docs/spec.md) · [acceptance scope](docs/acceptance.md) · [contributing](CONTRIBUTING.md) · [security](SECURITY.md)

