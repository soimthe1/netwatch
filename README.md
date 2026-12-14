# NetWatch

**Self-hosted network and printer monitoring in a single file.** Download one binary, open the web page, click **Scan my network**, and NetWatch finds and monitors your switches, routers, firewalls, printers, servers and other devices. No agents, no cloud, no database server to install.

Free and open source (MIT).

![NetWatch overview](docs/screenshots/overview.png)

| Printers | Device detail |
|---|---|
| ![Printers](docs/screenshots/printers.png) | ![Device detail](docs/screenshots/device.png) |
| **Devices** | **Topology** |
| ![Devices](docs/screenshots/devices.png) | ![Topology](docs/screenshots/topology.png) |

<details><summary>Dark theme</summary>

![NetWatch overview, dark theme](docs/screenshots/overview-dark.png)
</details>

## Why NetWatch

|                               | NetWatch | Typical open-source NMS | Commercial / SaaS |
|-------------------------------|:-------:|:-----------------------:|:-----------------:|
| Install                       | one file | Linux server + DB + web stack | installer or cloud agent |
| Works offline / air-gapped    | ✅ | ✅ | often ❌ |
| Printer toner, trays, page counts | ✅ built in | plugin / template | separate product |
| Toner "days left" forecast    | ✅ | ❌ | some |
| Topology map (LLDP/CDP)       | ✅ | ✅ | ✅ |
| Price                         | free | free | per device / per month |

## Features

- **Auto-discovery:** scans CIDR ranges, IP ranges or single IPs using ping and SNMP v1, v2c and v3 (SHA-2 and AES-256 supported). Each device is classified automatically as printer, switch, router, firewall, access point, phone, UPS, server, storage, camera or host. 40+ vendors are recognised from sysObjectID.
- **Monitoring:**
  - Reachability, latency and 24h/7d/30d availability.
  - CPU and memory, for HOST-RESOURCES and Cisco devices.
  - Interface status, speed, live in/out traffic, utilisation and errors.
  - Cisco temperature, fan and power-supply sensors.
- **Printers:**
  - Status and front-panel text.
  - Toner, ink, drum and waste levels shown in their real colours.
  - Paper trays and page counters.
  - Printer error states: paper jam, door open, no paper, service requested.
  - Forecast of the days left for each supply, based on your actual usage.
- **Topology:** an interactive map built from LLDP and CDP neighbour tables. Neighbours you don't monitor are shown too.
- **Alerts:** device down, high CPU, supply low or empty, supply running out soon, printer errors and sensor faults. Each alert opens and closes automatically, and can be acknowledged. Alerts can be muted per device.
- **Notifications:** email over SMTP (STARTTLS or TLS), or a webhook to Slack, Microsoft Teams, Mattermost, Google Chat or any HTTP endpoint.
- **Reports and integration:**
  - CSV export of the device inventory.
  - CSV export of printer meter reads, for billing and chargeback.
  - A REST API.
  - A Prometheus `/metrics` endpoint.
- **No login, safe defaults:**
  - Open the page and it works: no usernames or passwords.
  - Listens on this computer only (`127.0.0.1:8080`) unless you choose otherwise with `-addr`.
  - Protection against other web pages driving it (CSRF and DNS-rebinding checks) and a strict Content-Security-Policy.
  - SNMP and SMTP secrets are never sent back to the browser.

## Quick start

1. Download the binary for your OS from **Releases**. Or build it yourself with `go build`.
2. Run it:
   ```bash
   ./netwatch                 # Linux / macOS
   netwatch.exe               # Windows
   ```
3. Open **http://localhost:8080**. There is no login.
4. The overview page lists the networks this computer is on. Tick the ones to scan and click **Scan my network**. Devices appear within a minute.
5. Optional: add an SNMPv3 user under **Settings → SNMP credentials** for switches and routers. NetWatch tries every credential on each device and remembers the one that works.

### Your own branding

Create a `brand` folder inside the data folder (`data/brand` by default). Every file is optional:

| File | Effect |
|------|--------|
| `brand.json` | `{"name": "…", "tagline": "…"}` replaces the product name and tagline |
| `logo.svg` | replaces the logo and browser tab icon |
| `theme.css` | loaded after the built-in styles; override any CSS variable, for example `:root { --accent: #34465A; }` |

Restart NetWatch after changing the folder. The folder is never part of the repository.

### Options

| Flag | Default | Meaning |
|------|---------|---------|
| `-addr` | `127.0.0.1:8080` | Listen address. Use `:8080` to let other computers open NetWatch. **There is no login**, so do this only on a network you trust. |
| `-data` | `data` | Folder for the SQLite database. |
| `-tls-cert`, `-tls-key` | | Serve HTTPS with your certificate. |
| `-version` | | Print the version. |

Everything else is set from the web UI: poll interval, thresholds, retention, notifications and scan schedule.

### Run as a service

One command installs NetWatch so it starts at boot and restarts if it stops. Put the binary where it will stay, then run:

```bash
netwatch.exe -install -addr :8080              # Windows, from an Administrator prompt
sudo ./netwatch -install -addr :8080           # Linux (systemd)
```

The service starts with the flags you give (`-addr`, `-data`, `-tls-cert`, `-tls-key`). The data folder defaults to `data` inside the folder you run the command from. On Windows the log goes to `<data>/netwatch.log`. Remove the service with `-uninstall`; your data folder is kept.

**Docker** (host networking is needed so NetWatch can reach your LAN):
```bash
docker build -t netwatch .
docker run -d --name netwatch --network host -v netwatch:/data netwatch
```

## API

There is no login, so scripts and Prometheus call the API directly.

```bash
curl http://host:8080/api/devices
curl http://host:8080/api/alerts?open=1
curl -o meters.csv http://host:8080/api/export/meters.csv
```

Prometheus:
```yaml
- job_name: netwatch
  static_configs: [{ targets: ['host:8080'] }]
```

## How it works

```
main.go                 flags, HTTP server, graceful shutdown
service*.go             -install / -uninstall: Windows service or systemd unit
internal/snmp           SNMP client (v1/v2c/v3), MIB decoding, collectors, device classification
internal/engine         discovery, polling, alert rules, notifications, forecasting, topology
internal/store          SQLite (pure Go, no CGO): devices, history, alerts, settings
internal/web            REST API, CSRF and DNS-rebinding guards, CSV/Prometheus export, embedded UI (static/)
```

- **Credentials are chosen per device.** Every SNMP credential (v1, v2c, v3) is tried on each new device and the one that answers is remembered. Later polls try that one first and fall back to the others, so a printer that only speaks v2c and a switch that needs v3 both work without per-device setup.
- **Zero-config first run.** NetWatch reads this computer's network adapters, skips virtual ones (Hyper-V, WSL, Docker, VPN), and offers each real subnet for scanning. Networks larger than /24 are narrowed to the computer's own /24.
- **Toner forecast.** Supply levels are sampled on each poll; a linear fit over recent history estimates the days left, which drives the "runs out soon" alert.
- **Storage.** One SQLite file (`data/netwatch.db`, pure Go, no CGO). History is pruned after the configured number of days.
- **Ping** uses the operating system's `ping` command, so no administrator rights are needed. MAC addresses come from the ARP cache and SNMP.
- **The UI** is plain JavaScript and CSS embedded in the binary, with bundled fonts, so it works offline and air-gapped.

## Development

```bash
go test ./...
go run . -addr 127.0.0.1:8080 -data ./data
```
Releases: push a tag such as `v0.1.0`. GitHub Actions then builds Windows, Linux and macOS binaries (amd64 and arm64) with GoReleaser.

## Roadmap

- Per-device alert rules and maintenance windows
- IPP fallback for printers without SNMP

## License

MIT. Bundles [vis-network](https://github.com/visjs/vis-network) (Apache-2.0 / MIT) for the topology map and the [Fira Sans and Fira Code](https://github.com/mozilla/Fira) typefaces (SIL Open Font License 1.1, see `internal/web/static/fonts/OFL-Fira.txt`).
