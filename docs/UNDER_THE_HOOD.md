# Under the hood

How NetWatch finds devices, decides what to ask them, and turns the answers into alerts. For installing and using it, see the [README](../README.md).

## Code map

```
main.go                 flags, HTTP server, graceful shutdown
service*.go             -install / -uninstall: Windows service or systemd unit
internal/snmp           SNMP client (v1/v2c/v3), MIB decoding, collectors, device classification
internal/engine         discovery, polling, alert rules, notifications, forecasting, topology
internal/store          SQLite (pure Go, no CGO): devices, history, alerts, settings
internal/web            REST API, CSRF and DNS-rebinding guards, CSV/Prometheus export, embedded UI (static/)
```

One process does everything: a scheduler runs discovery and polling in the background, and the same binary serves the web UI and the API.

## Discovery

```mermaid
flowchart LR
  A[Ranges to scan] --> B{Ping}
  A --> C{SNMP, every credential}
  B -->|answers| D[Host]
  C -->|answers| E[Classify by sysObjectID,<br/>sysDescr and printer MIB]
  E --> F[Printer · switch · router ·<br/>firewall · UPS · server …]
  D --> G[(Device list)]
  F --> G
```

- **First run with no setup.** NetWatch reads this computer's network adapters and skips virtual ones (Hyper-V, WSL, Docker, VirtualBox, VMware, VPN links). It offers each real subnet on the overview page. A network larger than /24 is narrowed to the computer's own /24, so a first scan finishes in about a minute.
- **Ping and SNMP run side by side.** A device that blocks ping but answers SNMP is still found, and a device with SNMP turned off is still listed as a host.
- **Classification.** The vendor comes from the sysObjectID enterprise number (40+ vendors). The type comes from that, from sysDescr, and from whether the device answers the Printer MIB.

## Choosing the SNMP credential per device

Most networks mix versions: printers often only speak v2c with a read community, while switches and firewalls need v3 with SHA-2 and AES. NetWatch never asks you which device uses which.

1. Each new device is tried with every saved credential (v1, v2c and v3) until one answers.
2. The credential that answered is stored with the device.
3. Each poll tries the stored credential first. If it stops working, for example after a community change or a firmware reset, the others are tried and the new winner is stored.
4. **Discovery → Test a device** shows this live for one IP: the ping result, then every credential with its result, then what was detected. Use it to see why a device is ping-only.

## Polling

Every poll interval (default 5 minutes) each device gets:

- **Reachability and latency** from ping, rolled up into 24-hour, 7-day and 30-day availability.
- **System data:** uptime, name, location, and CPU and memory from HOST-RESOURCES or the Cisco process and memory MIBs.
- **Interfaces:** status, speed, in/out traffic computed from the counter deltas between polls, utilisation and errors.
- **Sensors:** Cisco temperature, fan and power-supply states.
- **Printers:** status, the front-panel text, every supply (toner, ink, drum, waste) in its real colour, paper trays, the page counter and active error states (jam, door open, no paper, service requested).
- **Neighbours:** LLDP and CDP tables, which draw the topology map. Neighbours you don't monitor appear as grey nodes.

A device is marked down only after the configured number of failed polls in a row (default 2), so one dropped packet doesn't raise an alert.

## Toner forecast

Each poll stores the level of every supply. NetWatch fits a straight line (least squares) through the recent readings to get the use per day, then divides the current level by it to get the days left. A flat or rising level, for example right after a cartridge change, means "not being used up" and produces no forecast. The "runs out soon" alert fires when the days left drop below your threshold (default 7 days), so you can order before the supply is empty.

## Alerts and notifications

The rules are device down, CPU above the threshold, supply low or empty, supply running out soon, printer error states and sensor faults. Each alert:

- opens when its condition starts and closes by itself when it ends;
- can be acknowledged, or muted per device;
- is sent once when it opens and once when it closes, by email (SMTP with STARTTLS or TLS) or by webhook (Slack, Microsoft Teams, Mattermost, Google Chat or any HTTP endpoint).

## Storage

There is one SQLite file, `data/netwatch.db`, written by a pure-Go driver, so no C compiler is needed and cross-compiling just works. It holds devices, samples, supply history, alerts, events and settings. History older than the retention setting (default 90 days) is pruned daily. The file is created readable only by the owner because it contains the SNMP and SMTP secrets, which the API never sends back to the browser.

## Web UI and API

The UI is plain JavaScript and CSS, embedded in the binary with its fonts (Fira Sans and Fira Code) and icons, so it works on an air-gapped network. The same JSON API it uses is open to scripts, along with CSV exports and a Prometheus `/metrics` endpoint.

## Security without a login

NetWatch has no accounts. To keep that safe:

- **It listens on 127.0.0.1 by default.** Other computers can reach it only when you start it with `-addr :8080`.
- **Changes must be JSON.** A form on another website can't send JSON, so pages you visit can't change settings (CSRF).
- **Host-name check.** The server only answers requests addressed to an IP, `localhost` or this computer's name. This blocks DNS-rebinding attacks, where a hostile site points its own domain at your NetWatch to read it through your browser.
- **Strict Content-Security-Policy:** no inline scripts, no third-party resources and no framing.

## Running as a service

`-install` registers the binary with the operating system using the flags you give, with paths made absolute:

- **Windows:** a real Windows service, set to start automatically and to restart after 5 seconds if it fails. It logs to `<data>/netwatch.log`.
- **Linux:** a systemd unit at `/etc/systemd/system/netwatch.service` with `Restart=always`, then enabled and started.

`-uninstall` stops and removes the service and keeps the data folder.
