<img src="extension/icon128.png" width="62" alt="Site Switch icon">

# Site Switch

**Click a site once to route it through WireGuard. Click again to forget it.**

Site Switch is a Chrome extension and a small macOS helper. It remembers domains in your local Chrome profile. You bring your own WireGuard configuration for a Netherlands server.

| When you… | Site Switch… |
| --- | --- |
| Click the two-arrow icon on a website | Checks the WireGuard handshake, saves the domain and reloads that tab |
| Open a saved domain in another regular tab | Uses the same route, including subdomains |
| Restart Chrome | Restores your list and starts WireGuard when a matching request arrives |
| Click again | Forgets that domain and reloads the tab |
| Right-click → **Manage VPN sites** | Shows saved domains and profile controls |

**This works by destination, across regular tabs in the same profile.** Saving `shop.example.com` also covers `example.com` and `news.example.com`. A video hosted on an unrelated domain still uses its own route. Save form edits before toggling because the tab reloads.

## Install on macOS

You need Google Chrome, Xcode Command Line Tools, Go 1.27 or newer and Node.js 22 or newer. There are no npm dependencies. Use a standard single-peer WireGuard configuration with an IPv4 address, DNS and an IPv4 default route. Choose a Netherlands endpoint to match the fixed **NL** badge.

1. Clone this repository into a permanent location. Review and run the installer as your normal user.

   ```sh
   git clone https://github.com/panduka56/site-switch.git
   cd site-switch
   ./install.sh
   ```

2. Open `chrome://extensions` in Chrome. Turn on **Developer mode**, choose **Load unpacked** and select the **`extension`** folder inside the checkout.
3. Check that the ID on the extension card matches the ID printed by the installer. Pin **Site Switch** in Chrome’s Extensions menu.
4. Right-click the icon, choose **Manage VPN sites** and import your provider’s `.conf` file. Keep that file outside the repository.
5. Open an ordinary website and click the icon or press **Option + Shift + V**. If the shortcut is missing, assign it at `chrome://extensions/shortcuts`.

The installer builds the helper locally, runs Go tests, checks the executable signature and registers the native host for one unpacked extension ID. It needs no administrator privileges. Read [Privacy and limitations](PRIVACY.md) before using the extension for sensitive traffic.

## Verify your setup

Pick two independent IP-check sites. Note the original address on each. Enable Site Switch for just one site and reload both. The selected site should report the VPN exit and the other should keep its original address. Restart Chrome and repeat. Click again on the selected site to restore its normal route.

| Signal | Meaning |
| --- | --- |
| **NL** | A rule is enabled. The imported profile determines the actual exit location. |
| **!** | The helper or proxy control was interrupted. Check your profile and other proxy extensions. |
| No badge | The current domain has no matching rule, or the page is unsupported. |

If a saved site stops loading, inspect **Manage VPN sites** and check the profile first. Forgetting a domain sends future traffic directly. Opening the panel does not verify the exit location.

## How it works

```text
Chrome proxy rule
  ├─ Other domains ──────────────────────────── direct
  └─ Saved domains → loopback SOCKS5 listener → WireGuard → destination
```

The extension generates a Chrome proxy auto-configuration script. Its local helper independently checks the domain and destination port. The helper uses [wireguard-go](https://git.zx2c4.com/wireguard-go/) with a userspace network stack. It leaves the Mac routing table alone.

One listener stays available while Chrome is running with saved domains. This keeps the extension worker alive. The tunnel closes 30 seconds after the last forwarded socket closes. Chrome can keep sockets open for reuse. Forgetting the last domain releases the proxy setting and the listener.

## Updates, moving and removal

- **Update in place.** Review changes, run `./install.sh` again and reload the extension card.
- **Moving the checkout.** Chrome can assign a different ID when the path changes. Record your domains first. Disable the old extension and move the two files below to a private backup location before installing at the new path. The installer accepts an explicit Chrome extension ID as its sole argument if required. Do not run two copies against the same profile.
- **Uninstall.** Forget saved domains. To remove the profile from macOS Keychain as well, use **Remove** in settings before removing the Chrome extension. Remove only the following files installed for your account. Your downloaded configuration remains wherever you saved it.

```text
~/Library/Application Support/Site Switch/site-switch
~/Library/Application Support/Google/Chrome/NativeMessagingHosts/local.siteswitch.native.json
```

## Development

```sh
npm run check
npm test
bash -n install.sh
cd native
go mod verify
go test -race ./...
go vet ./...
```

Tests use synthetic inputs. They cover domain boundaries, proxy rules, profile parsing, reconnection, restricted destinations and removal of active or pending connections. Testing an actual VPN exit requires a working profile.

Never post a WireGuard configuration, private key, browser profile, proxy script or real site list in an issue. Use fictitious domains such as `example.com` when reporting a problem.
