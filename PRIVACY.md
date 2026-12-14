# Privacy and limitations

Site Switch has no analytics, account service or hosted backend. Your VPN provider and the websites involved still receive network traffic. The route applies to new matching web requests and does not provide anonymity or a system-wide kill switch.

## What stays on the Mac

- **WireGuard configuration.** The settings page sends the selected file to the local helper using Chrome native messaging. The helper stores the profile in the signed-in macOS user’s Keychain. The downloaded original remains on disk. Different Chrome profiles under that macOS user can share the same Keychain entry.
- **Domain list.** Chrome local extension storage and the generated proxy rules contain saved domain names. They can be visible to someone with access to the local browser profile. Site Switch does not sync this list. It does not store complete browsing URLs, queries or page content in the list.
- **Local listener.** The SOCKS5 listener binds to an ephemeral port on IPv4 loopback. It accepts hostname connections for allowed domains on ports 80 and 443. Other local processes that discover the port can also request those destinations while the listener is running.

## Chrome permissions

| Permission | Use |
| --- | --- |
| `proxy` | Apply and release the regular profile’s proxy rules |
| `tabs` | Read tab URLs to match hostnames, update badges and reload the tab you switched |
| `storage` | Remember domains and keep temporary setup messages |
| `nativeMessaging` | Speak to the local helper that handles the profile and tunnel |
| `contextMenus` | Show **Manage VPN sites** on the toolbar menu |

The extension has no content scripts, no site host permissions and no incognito mode. The native host registration allows only the selected extension ID. Keep the installation directory private and review code before updating it.

## Where connections go

The helper resolves the VPN endpoint using macOS. For forwarded hostname connections the WireGuard network stack uses the profile’s DNS servers. The VPN provider can observe traffic associated with its exit. Site Switch does not inspect encrypted page contents.

A matching proxy rule contains no direct fallback. Browser startup, an extension being disabled, policy changes, another proxy, or a helper failure can still affect routing. A configured badge is not proof of a successful connection. Check the actual exit before relying on it.

The supported use case is ordinary web traffic on TCP ports 80 and 443. DNS prefetching, WebRTC, existing sockets, other protocols, unrelated third-party domains, other applications and private browsing are outside this scope. A matching host on a nonstandard port can fail to load. Avoid using Site Switch alongside managed proxies or other VPN extensions.
