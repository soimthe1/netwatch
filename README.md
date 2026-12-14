<p align="center">
  <img src="internal/web/static/logo.svg" width="96" alt="NetWatch logo">
</p>

<h1 align="center">NetWatch</h1>

<p align="center">
  <b>Network and printer monitoring in a single file.<br>Run it, click "Scan my network", and see every device within a minute.</b>
</p>

<p align="center">
  NetWatch finds and watches your switches, routers, firewalls, servers and printers, right down to the toner left in each cartridge and the day it will run out. No agents, no cloud, no database server: one binary that works offline.
</p>

<p align="center">
  <a href="https://github.com/soimthe1/netwatch/actions/workflows/ci.yml"><img src="https://github.com/soimthe1/netwatch/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-B0136E" alt="License: MIT"></a>
  <img src="https://img.shields.io/badge/go-1.23-B0136E" alt="Go 1.23">
  <img src="https://img.shields.io/badge/SNMP-v1%20%7C%20v2c%20%7C%20v3-B0136E" alt="SNMP v1, v2c, v3">
  <img src="https://img.shields.io/badge/install-one%20file-B0136E" alt="One file">
  <img src="https://img.shields.io/badge/works-offline-B0136E" alt="Works offline">
  <img src="https://img.shields.io/badge/platforms-Windows%20%7C%20Linux%20%7C%20macOS-B0136E" alt="Windows, Linux, macOS">
</p>

<p align="center">
  <a href="#why-netwatch">Why</a> ·
  <a href="#what-sets-it-apart">What sets it apart</a> ·
  <a href="#a-tour">Tour</a> ·
  <a href="#quick-start">Quick start</a> ·
  <a href="#features">Features</a> ·
  <a href="docs/UNDER_THE_HOOD.md">Under the hood</a>
</p>

<p align="center">
  <a href="docs/screenshots/overview.png"><img src="docs/screenshots/overview.png" alt="NetWatch overview: health sentence, key figures, a switch-panel strip with one light per device, problems and supplies to order"></a>
</p>

## Why NetWatch

Most offices have two blind spots: the network gear nobody looks at until it fails, and the printers that run out of toner on the morning of a board meeting. The tools that cover both tend to need a Linux server, a database, a web stack and a week of templates, or a subscription priced per device.

NetWatch is the opposite trade-off: **download one file, run it, and it's working.** It's built for the IT team of one, the branch office, and the air-gapped network where cloud tools aren't allowed.

| | NetWatch | Open-source NMS (Zabbix, LibreNMS, …) | Commercial / SaaS |
|---|:-:|:-:|:-:|
| Install | one file | server + database + web stack | installer or cloud agent |
| Works offline / air-gapped | yes | yes | often not |
| Printer toner, trays, page counts | built in | template or plugin | often a separate product |
| Toner "days left" forecast | yes | no | some |
| Topology map (LLDP / CDP) | yes | yes | yes |
| Scale | hundreds of devices | thousands and more | thousands and more |
| Price | free | free | per device or per month |

The big platforms do far more: they scale further, keep longer history and have bigger ecosystems. NetWatch aims to be the one you can have running before your coffee cools.

## What sets it apart

| | |
|---|---|
| **Zero-config first run** | Reads this computer's network adapters, ignores virtual ones, and offers the real subnets. One click scans them. |
| **Picks the SNMP version for you** | Add your v2c communities and v3 users once. Each device is tried with all of them and the one that works is remembered, so printers on v2c and switches on v3 both just work. |
| **Printers as first-class devices** | Toner, ink, drum and waste in their real colours, trays, page counters, front-panel text and error states such as jams, open doors and no paper. |
| **Order before it runs out** | A forecast from your actual usage says how many days each supply has left and alerts you a week ahead. |
| **One file, everywhere** | Windows, Linux and macOS (amd64 and arm64). SQLite is built in. `-install` turns it into a service in one command. |
| **Private by design** | Nothing leaves your network. No telemetry, no accounts, no internet needed. |

## How it works

```mermaid
flowchart LR
  N["Your network<br/>printers · switches · routers · servers"] -->|ping + SNMP v1 / v2c / v3| E("NetWatch<br/>discovery · polling · forecasts")
  E --> D[("one SQLite file")]
  E -->|alerts| A["Email · Teams · Slack · webhook"]
  D --> U["Web UI"]
  D --> X["REST API · CSV · Prometheus"]
```

Discovery finds devices with ping and SNMP and classifies them from their SNMP identity. Polling then collects health, interfaces, sensors, printer supplies and LLDP/CDP neighbours every few minutes. Alerts open and close by themselves. The details are in **[Under the hood](docs/UNDER_THE_HOOD.md)**.

## A tour

<table>
  <tr>
    <td width="50%"><a href="docs/screenshots/printers.png"><img src="docs/screenshots/printers.png" alt="Printers page"></a></td>
    <td width="50%"><a href="docs/screenshots/device.png"><img src="docs/screenshots/device.png" alt="Device detail page"></a></td>
  </tr>
  <tr>
    <td><b>Printers.</b> Every supply in its real colour, with the days left.</td>
    <td><b>Device detail.</b> Availability, latency, CPU and memory history, and live port traffic.</td>
  </tr>
  <tr>
    <td width="50%"><a href="docs/screenshots/devices.png"><img src="docs/screenshots/devices.png" alt="Devices list"></a></td>
    <td width="50%"><a href="docs/screenshots/topology.png"><img src="docs/screenshots/topology.png" alt="Topology map"></a></td>
  </tr>
  <tr>
    <td><b>Devices.</b> Filter by type and status, search by name, IP, MAC or model, and export to CSV.</td>
    <td><b>Topology.</b> Drawn automatically from LLDP and CDP neighbour tables.</td>
  </tr>
</table>

<details>
<summary><b>Dark theme</b></summary>
<br>
<a href="docs/screenshots/overview-dark.png"><img src="docs/screenshots/overview-dark.png" alt="NetWatch overview in the dark theme"></a>
</details>

## Quick start

```bash
go install github.com/soimthe1/netwatch@latest   # or download a binary from Releases
netwatch                                          # then open http://localhost:8080
```

1. Open **http://localhost:8080**. There is no login.
2. The overview lists the networks this computer is on. Tick the ones you want and click **Scan my network**. Devices appear within a minute.
3. Optional: add SNMP communities or v3 users under **Settings → SNMP credentials**. NetWatch tries each one on every device and remembers the one that works.

To let other computers open it, start it with `-addr :8080`. There is no login, so do this only on a network you trust.

### Run as a service

One command makes NetWatch start at boot and restart if it stops:

```bash
netwatch.exe -install -addr :8080       # Windows, from an Administrator prompt
sudo ./netwatch -install -addr :8080    # Linux (systemd)
```

The service keeps the flags you give it (`-addr`, `-data`, `-tls-cert`, `-tls-key`). On Windows the log goes to `<data>/netwatch.log`. `-uninstall` removes the service and keeps your data.

### Docker

```bash
docker build -t netwatch .
docker run -d --name netwatch --network host -v netwatch:/data netwatch
```

Host networking lets NetWatch reach your LAN.

### Options

| Flag | Default | Meaning |
|------|---------|---------|
| `-addr` | `127.0.0.1:8080` | Listen address. Use `:8080` to let other computers open NetWatch. |
| `-data` | `data` | Folder for the database. |
| `-tls-cert`, `-tls-key` | | Serve HTTPS with your certificate. |
| `-install`, `-uninstall` | | Add or remove the boot-time service, then exit. |
| `-version` | | Print the version. |

Everything else is set in the web UI: poll interval, thresholds, history retention, notifications and scan schedule.

## Features

- **Discovery:** CIDR ranges, IP ranges or single IPs, by ping and SNMP v1, v2c and v3 (SHA-2 and AES-256). Devices are classified as printer, switch, router, firewall, access point, phone, UPS, server, storage, camera or host. 40+ vendors are recognised.
- **Monitoring:** reachability, latency, and 24h / 7d / 30d availability; CPU and memory; interface status, speed, traffic, utilisation and errors; Cisco temperature, fan and power-supply sensors.
- **Printers:** status, front-panel text, every supply in its real colour, paper trays, page counters, error states and a days-left forecast for each supply.
- **Topology:** an interactive LLDP / CDP map, including neighbours you don't monitor.
- **Alerts:** device down, high CPU, supply low or empty, supply running out soon, printer errors and sensor faults. They open and close by themselves and can be acknowledged or muted per device.
- **Notifications:** email (SMTP with STARTTLS or TLS) or a webhook to Slack, Microsoft Teams, Mattermost, Google Chat or any HTTP endpoint.
- **Reports and integration:** CSV export of the inventory and of printer meter reads (for billing), a REST API, and a Prometheus `/metrics` endpoint.
- **Look:** light and dark themes, and a `brand` folder for your own name, logo and colours.
- **Safe without a login:** listens on 127.0.0.1 by default, with CSRF and DNS-rebinding protection and a strict Content-Security-Policy. SNMP and SMTP secrets never go back to the browser.

### API

```bash
curl http://localhost:8080/api/devices
curl http://localhost:8080/api/alerts?open=1
curl -o meters.csv http://localhost:8080/api/export/meters.csv
```

Prometheus scrape config:

```yaml
- job_name: netwatch
  static_configs: [{ targets: ['host:8080'] }]
```

### Your own branding

Create a `brand` folder inside the data folder (`data/brand`). Every file is optional:

| File | Effect |
|------|--------|
| `brand.json` | `{"name": "…", "tagline": "…"}` replaces the product name and tagline |
| `logo.svg` | replaces the logo and browser tab icon |
| `theme.css` | overrides any colour, e.g. `:root { --accent: #34465A; }` |

Restart NetWatch after changing it.

## Development

```bash
go test ./...
go run . -data ./data
```

Pushing a tag such as `v0.1.0` makes GitHub Actions build Windows, Linux and macOS binaries with GoReleaser and attach them to a release.

**Roadmap:** per-device alert rules and maintenance windows, IPP for printers without SNMP, and a monthly printer usage report.

## Documents

- [Under the hood](docs/UNDER_THE_HOOD.md): discovery, credential selection, polling, the toner forecast, alerts, storage and security

## License

MIT. Bundles [vis-network](https://github.com/visjs/vis-network) (Apache-2.0 / MIT) for the topology map and the [Fira Sans and Fira Code](https://github.com/mozilla/Fira) typefaces (SIL Open Font License 1.1, see `internal/web/static/fonts/OFL-Fira.txt`).
