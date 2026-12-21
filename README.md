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

### Desktop connection proxy

Open **Proxy** on the launcher, or **Settings → Desktop add-ons → Connection proxy**. Enable it and enter a URL such as `https://proxy.lan:8443` or `socks5://proxy.lan:1080`. HTTP and HTTPS use Basic proxy authentication. SOCKS5 supports a username and password. SOCKS4 and SOCKS4a accept a user ID. SOCKS4 resolves IPv4 names locally. SOCKS4a, SOCKS5 and SOCKS5h pass hostnames to the proxy.

Enter the static password and optional Base32 TOTP seed in their separate fields. The desktop app stores the profile in the operating system credential vault and appends a fresh six-digit TOTP to the password at authentication time (30-second period, SHA-1). **Forget proxy** deletes the stored profile. Changes take effect when starting a new connection.

- **Direct WebRTC** sends device HTTP and signaling through the proxy. Video, audio and HID use direct WebRTC.
- **Whole session** also routes WebRTC through the proxy using a user-supplied TCP TURN relay, for example `turn:relay.lan:3478?transport=tcp` or `turns:relay.lan:5349?transport=tcp`. The relay must be reachable by the proxy and able to exchange packets with the device. A failed relay ends the attempt.
- **Auto** tries a configured relay first, then direct WebRTC. With no relay configured it tries direct WebRTC immediately. Once the remote HID channel is ready, a prompt offers to save the working mode or keep Auto. LAN discovery pauses while the connection proxy is enabled.

### JavaScript automation

Open **Settings → Automation** in a connected session. Choose **New**, **Open**, **Mouse example**, or **Typing example**. Edit the program in the desktop app. **Save as** writes a UTF-8 `.js` file you can open again. **Stop**, **Esc**, or **Ctrl+Shift+F12** in the focused viewer interrupts the program, including a loop or a sleep. A disconnect ends the run.

After saving a script, choose **Pin to Quick Macros** to put it in the toolbar picker, or **Bind shortcut** to assign a viewer key combination. You can use both. **Settings > Macros > Quick Macro scripts** manages pins, and **Keyboard and mouse > Keyboard > Add binding > Choose script** can bind any saved script directly. Pressing the same script shortcut again stops its current run. Each launch reads the saved file from its original path. Unpinning keeps the file and its shortcuts.

The embedded Goja interpreter executes synchronous JavaScript locally. Use variables, functions, arrays, loops, conditionals, and `Math.random()` as usual. Calls go to the same JetKVM session as manual input. Set keyboard focus on the intended target window before starting a typing program.

| Call | Behavior |
| --- | --- |
| `screen.width`, `screen.height` | Target video dimensions in pixels when Run was clicked. |
| `mouse.move(x, y)` | Move to a target pixel. The upper-left corner is (0, 0). Absolute positioning requires an available video frame and the USB absolute mouse. |
| `mouse.click(x, y, button)` | Click at a pixel. The optional button is `"left"`, `"right"`, or `"middle"`. |
| `mouse.drag(x, y, endX, endY)` | Press the left button at the start pixel, move to the end pixel, and release. |
| `mouse.scroll(vertical, horizontal)` | Send signed scroll steps from −127 through 127 per axis. Positive vertical scrolls up. |
| `keyboard.type(text)` | Type US-layout printable ASCII, tabs, and newlines using HID keystrokes. An unsupported character raises an error. |
| `keyboard.press(chord)` | Tap a key or combination, such as `"Enter"` or `"Ctrl+Alt+Delete"`, then release it. |
| `sleep(ms)` | Wait for a number of milliseconds. Use this between repeated actions or while the target opens a window. |
| `log(text)` | Display the latest message in the Automation page. |

For a finite example, this types three lines into the focused field:

```javascript
for (let i = 1; i <= 3; i++) {
  keyboard.type("hello world " + i);
  keyboard.press("Enter");
  sleep(500);
}
```

## JetKVM

This is a separate desktop client for the JetKVM ecosystem. For the upstream JetKVM repositories, see `github.com/jetkvm`.

## Downloads

Prebuilt releases are published on GitHub Releases:

`https://github.com/lkarlslund/jetkvm-desktop/releases`
