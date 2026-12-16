# jetkvm-desktop

A native desktop client for JetKVM with local discovery, direct connect, remote control, and core settings in one window.

![jetkvm-desktop launcher](docs/launcher.png)

## What It Does

- Finds JetKVM devices on your local network
- Connects directly by hostname, mDNS name, or IP
- Shows the remote video feed in a native desktop window
- Sends keyboard and mouse input to the target machine
- Supports mouse back/forward side buttons in the native client, unlike the browser UI
- Prompts for a password when the device requires it
- Exposes the main settings and connection stats without opening the browser UI

## Getting Started

Open the launcher:

```bash
jetkvm-desktop
```

Connect straight to a known device:

```bash
jetkvm-desktop jetkvm.local
jetkvm-desktop 192.168.1.50
jetkvm-desktop http://192.168.1.50
```

If the device requires a password, the app will ask for it.

The experimental USB-network settings UI is disabled by default because current KVM targets do not support it yet. To expose it at runtime, set `JETKVM_DESKTOP_ENABLE_EXPERIMENTAL_USB_NETWORK=1`.

## Inside the App

![jetkvm-desktop settings](docs/settings.png)

Once connected, the app keeps video, input, stats, and the core device settings in the same window, so the common JetKVM workflow stays fast and desktop-native.

Use **Virtual keyboard** on the toolbar to click remote keys. Click Ctrl, Shift, Alt, or Win to hold it, then click again to release. **Quick macros** runs a sequence saved on the device under **Settings > Macros**. Escape closes either panel.

### Keyboard shortcuts

Press **Ctrl+Alt+Enter** in the focused client to enter or leave fullscreen.

On Windows, hold Alt and tap Tab to cycle through windows on the connected PC.
Hold Shift as well to cycle backward. Release Alt to select the window.
Capture is active while the remote view has focus. To use the local Windows
switcher there, turn off **Send Alt+Tab to remote PC** in **Settings > Keyboard**.

Ctrl+T sends Ctrl+Alt+Delete to the remote PC by default. Open **Settings > Keyboard > Key bindings** to add, edit, or remove a mapping. Saved changes take effect immediately. To edit the file directly,
close the client and edit `%APPDATA%\jetkvm-desktop\preferences.json` on Windows.
Create the folder and file if needed. The following is a complete minimal file.
For an existing file, edit its `key_bindings` field and preserve your other settings.

```json
{
  "key_bindings": [
    { "trigger": "Ctrl+T", "send": "Ctrl+Alt+Delete" },
    { "trigger": "F8", "send": "Win+E" }
  ]
}
```

Restart the client to load changes. Bindings match physical keys, accept either
side of Ctrl, Alt, Shift, and Win, and are case-insensitive. The first exact
match sends one press and release. Release the trigger keys before typing again.
Set `key_bindings` to `[]` to disable all custom bindings.

## JetKVM

This is a separate desktop client for the JetKVM ecosystem. For the upstream JetKVM repositories, see `github.com/jetkvm`.

## Downloads

Prebuilt releases are published on GitHub Releases:

`https://github.com/lkarlslund/jetkvm-desktop/releases`
