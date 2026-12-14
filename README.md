# TUI App

Standalone Go terminal application. See [brief.md](brief.md) for the product scope.

## Metadata Intelligence (ExifTool)

Open **Metadata Intelligence** through Modules or shortcut **8**. Paste a local
file path (surrounding double quotes are accepted) and press Enter, or press
**F2** to browse. In the browser, arrows select, Enter opens a folder or inspects
a file, Backspace opens the parent, and Escape returns to path entry.

Results are grouped by ExifTool metadata family, including camera/device details,
timestamps, GPS, author and software tags when present. Press **/** to filter by
group, tag name or value; Enter finishes filtering and Escape clears it. Arrows,
Page Up/Down and Home/End scroll; long values wrap. **e** exports JSON and **t**
exports text to `reports/` (or `NEXUS_REPORT_DIR`). Exports include all tags,
regardless of the current filter, and never overwrite earlier reports. Enter
edits the path and F5 repeats the inspection. Escape cancels an active read.

Install the Windows executable from the [official ExifTool site](https://exiftool.org/).
Extract the complete package into `tools/exiftool/`, rename `exiftool(-k).exe` to
`exiftool.exe`, and keep its `exiftool_files` folder alongside it. The layout is:

```text
tools/exiftool/exiftool.exe
tools/exiftool/exiftool_files/...
```

Alternatively, put ExifTool on PATH or set its full path before starting Nexus:

```powershell
$env:NEXUS_EXIFTOOL_PATH = 'C:\Tools\ExifTool\exiftool.exe'
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/dev.ps1 run
```

See the [official installation instructions](https://exiftool.sourceforge.net/install.html).
ExifTool is an external dependency, not bundled with the Nexus executable.
Inspection runs locally with fixed read-only arguments and does not change file
contents or upload them. User ExifTool configuration loading is disabled.
Reads have a 30-second timeout, an 8 MiB output limit and cancellation on quit.
File paths support up to 4096 characters; the browser limits each directory to
2000 entries. Metadata may be absent, stripped or edited; it is evidence to
assess, not proof of authenticity. Filesystem timestamps are also shown by
ExifTool and should not be confused with embedded capture timestamps.

Parser, validation, cancellation, browser, filtering and export tests run with
`scripts/dev.ps1 check`. To additionally test an installed ExifTool against a
generated local PDF, set `$env:NEXUS_TEST_EXIFTOOL = '1'` before running checks.

## Network Connectivity

Open **Network Connectivity** from Modules (or screen shortcut **7**). Enter a
single IPv4 or IPv6 address belonging to a device you own or are authorised to
test. Up/down selects IP, interval, packet count and **Start**; Enter advances
fields or activates Start. F5 also starts. During a test, Enter, Escape or Ctrl+X
activates **Stop**. Tab remains available for switching screens.

The Windows implementation sends ordinary 32-byte ICMP echo requests through the
[native ICMP API](https://learn.microsoft.com/en-us/windows/win32/api/icmpapi/).
No receiving-side Nexus installation is needed. Configure 1–300 packets and an
interval of 250–10000 ms before starting (defaults: 20 packets, one second).
Requests never overlap; a timeout can slow the requested rate. Each request has
a one-second timeout, including when stopping or quitting. Other operating
systems currently report that this module requires Windows.

The live view displays address classification, timestamped request/reply events,
a rolling latency graph, sent/reply/failure counts, completed-request loss, and
minimum/mean/maximum RTT with population standard deviation. Windows reports RTT
in whole milliseconds; zero means below its timing resolution. In-flight or
cancelled requests are excluded from loss. A missing reply can mean ICMP is
filtered, not necessarily that the device is offline. Logs retain the most
recent 300 events; the graph retains 80 results.

To observe the actual packets in Wireshark, start a capture on the network
adapter carrying the traffic, then start the Nexus test. For local loopback,
select the Npcap loopback adapter. Use the display filter shown in the module:
`icmp && ip.addr == 192.168.1.10` for IPv4, or
`icmpv6 && ipv6.addr == ::1` for IPv6 (substitute your target).
Wireshark's [ICMP filter reference](https://www.wireshark.org/docs/dfref/i/icmp.html)
documents the request/reply fields. Capturing on the receiving device also shows
incoming requests and outgoing replies. Nexus displays its own echo events;
Wireshark provides full packet inspection and capture-file saving separately.

For opt-in native loopback validation, set `$env:NEXUS_TEST_ICMP = '1'` before
running `scripts/dev.ps1 check`. This tests only `127.0.0.1` and `::1`.

## Prerequisites

- Go 1.27 or newer (initial environment: Go 1.27.4, Windows amd64).
- Git and PowerShell.
- A terminal with ANSI colour support, such as Windows Terminal.
- Network access to the Go module proxy and checksum database for initial setup.

## Development

Run from the project directory:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/dev.ps1 setup
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/dev.ps1 run
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/dev.ps1 fmt
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/dev.ps1 check
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/dev.ps1 build
```

The execution-policy option applies only to the helper's PowerShell process; it
does not change the machine policy. If scripts are already enabled, you can use
`./scripts/dev.ps1 <task>` directly.

`setup` resolves dependencies and generates `go.sum`; commit that file together
with the resulting `go.mod`. `check` checks formatting, verifies downloaded
modules, runs vet and tests, and builds `bin/tuiapp.exe`.

The helper keeps Go caches inside ignored `.cache/` and disables CGO so the
Windows build does not require a C compiler or external runtime. These environment
settings apply to the current PowerShell process only. Standard Go commands also
work with your normal Go environment after dependencies have been resolved.

## Structure

- `main.go`: executable entry point and error reporting.
- `internal/ui/`: Bubble Tea model and Lip Gloss presentation.
- `internal/theme/`: semantic palette tokens and theme registry.
- `internal/config/`: versioned TOML validation and filesystem storage.
- `config.example.toml`: documented configuration example.
- `scripts/dev.ps1`: setup, formatting, checking, testing, running and building.
- `brief.md`: intended product scope.

The local module name is `tuiapp`; replace it and internal imports if a repository
hosting path is selected. Bubble Tea, Bubbles and Lip Gloss start at explicit v2.0.0
versions. TOML is handled by BurntSushi/toml. Keep business logic in separate
internal packages. Harmonica, optional SQLite storage and licence verification
are deferred until needed; the startup reveal uses a bounded Bubble Tea timer.

## Foundation features

- Dashboard, Modules and Settings screens with persistent per-screen state.
- Neonwave, Dusk and Ice palettes, with live theme previews.
- Background colour presets (theme default, black, midnight, plum, slate) and
  solid, vertical-gradient or terminal-default styles. Colours preview immediately;
  press `s` in Settings to save. Choosing a colour enables solid style if the
  terminal-default style was selected.
- Original ANSI-coloured NEXUS title (style 3 from `asciiart.md`), embedded in
  the executable. The full header appears at 79 columns and 25 rows or above;
  smaller windows use a compact NEXUS title. Dashboard cards appear when there
  are at least 80 columns and 17 content rows available.
  Windows below 36 columns or 16 rows show a resize prompt. Content is bounded
  in terminal cells, including wide Unicode characters and ANSI styles.
- Centred splash screen with the original logo, a Launch button, and a Noob Mode
  placeholder. Tab/arrows select a button; Enter/Space or a mouse click activates
  it. Launch opens the configured startup screen; Noob Mode currently does nothing.
  The optional 1.25-second startup animation runs on the splash screen; disabling
  it removes its ticks. The splash waits for Launch either way.
- Scrollable help and screen content, save status and unsaved-change protection.
- Domain Intelligence (OSINT-01) and IP Intelligence (OSINT-02), integrated into
  the module registry and screen navigation.
- Nmap Scanner with a native form, cancellable TCP scans and port results.

## Keyboard controls

| Key | Action |
| --- | --- |
| Tab / Shift+Tab | Next / previous screen, wrapping at either end |
| 1–9 | Open the corresponding screen |
| Esc | Close help, or return to Dashboard |
| ? / F1 | Open or close help |
| PgUp / PgDn | Scroll content |
| Up/down or j/k | Select a setting or module; scroll help |
| Left/right, Enter or Space | Change the selected setting |
| Enter in Modules | Open the selected module |
| s in Settings / Ctrl+S globally | Save settings |
| q / Ctrl+C | Quit; confirm before discarding unsaved changes |

Launch skips any remaining startup animation. Settings changes apply immediately in memory;
press **s** in Settings to persist them. If a save fails, changes remain available
for retry; open help to read the complete error. Quit waits for an in-flight save.

Background settings affect the current terminal while the app runs. Solid and
gradient modes also set the terminal's default background, including unused space
and padding, when the terminal supports dynamic colours. Gradient shading is
rendered across the app's rows; outer terminal padding uses its base colour.
Selecting `terminal` or exiting restores the terminal's configured default.
The original title artwork and selected-tab accents retain their own colours.
For a custom colour, set `background_colour = "#13243A"` in the TOML file.

## Domain Intelligence — OSINT-01

Open screen **4**, enter a domain such as `example.com`, and press Enter. Uses
the [IANA RDAP directory](https://data.iana.org/rdap/dns.json) to retrieve the
public registry record over HTTPS: registrar, dates, status, nameservers,
DNSSEC and published contacts/notices. International domains currently require
their ASCII/Punycode form. Records are queried exactly as entered; a missing
record does not establish availability for registration.

## IP Intelligence — OSINT-02

Open screen **5** or select IP Intelligence from Modules. Enter one IPv4 or IPv6
address, then press Enter. URLs, ports, CIDR ranges and scoped zone IDs are rejected.
IPv4-mapped IPv6 is normalized to IPv4. No scanning or connection to the queried
IP takes place; requests go only to the data providers.

- **Registration:** IANA's [IPv4](https://data.iana.org/rdap/ipv4.json) and
  [IPv6](https://data.iana.org/rdap/ipv6.json) directories select the RIR service
  using longest-prefix matching. Shows the registered range, network name,
  registrant organization when published, RIR and registered country. Country is
  registration data, not a person's or device's location.
- **Routing:** [RIPEstat network-info](https://stat.ripe.net/docs/data-api/api-endpoints/network-info)
  supplies the observed BGP prefix and origin ASNs; AS overview supplies holder
  names. Registered ranges and announced prefixes are displayed separately.
  Multiple origins are retained; holder enrichment is limited to the first eight.
- **Classification:** an offline IANA special-purpose registry snapshot dated
  2026-12-05 identifies private, loopback, link-local, shared/CGNAT, documentation,
  multicast and reserved space. Non-public/special-purpose addresses skip external
  lookups. Classification is not a reachability test. Update the snapshot as IANA
  assignments evolve.
- **Reputation:** optional [AbuseIPDB checks](https://docs.abuseipdb.com/#check-endpoint)
  show its confidence score, report count over 90 days, and last report time.
  Set `NEXUS_ABUSEIPDB_KEY` in the launching process's environment to enable them.
  The key is sent in an HTTP header only to that provider and is never included
  in reports or TOML. Without a key the panel says **Not configured**; errors say
  **Unavailable**. Neither missing data nor a zero score is a safety guarantee.
- **Exports:** after a lookup, press **e** for JSON or **t** for text. Unique files
  are written under `reports/` in the working directory (ignored by Git); set
  `NEXUS_REPORT_DIR` to choose another directory. Reports include timestamps,
  sources, partial-data notes and explicit reputation status. Existing reports
  are never overwritten. Results otherwise remain in memory.

Both modules keep the input visible while scrolling results. Enter edits the
query, arrows/PgUp/PgDn scroll, Esc cancels an active request or leaves input,
Tab changes screens, F1 opens help, and Ctrl+C exits. While editing, printable
characters such as `q` and `1` are input rather than shell shortcuts. Ctrl+U
clears the field; bracketed terminal paste is supported. Ctrl+Backspace deletes the
previous word or domain/IP segment in all module inputs; Ctrl+W and Ctrl+H are
supported as terminal-compatible alternatives. Ordinary Backspace deletes one
character. In-flight lookups may
finish in the background after switching screens. Invalid responses, timeouts,
rate limits and missing fields are handled without inventing results.

IP lookups run independent provider requests concurrently with a 30-second total
budget and preserve available results when another provider fails. Domain
lookups have a 20-second total budget. HTTP responses are bounded to 4 MiB and
redirects must remain HTTPS. No extra runtime or Go dependency was added.

## Nmap Port Scanner

Open screen **6** or select **Nmap Scanner** in Modules. Use it on systems you own
or have permission to test. Set a single hostname, IPv4 or IPv6 address and a TCP
port list or range. The initial target is loopback (`127.0.0.1`). Default ports
are `22,80,443,445,3389,8080`.

- Up/down selects Target or Ports. Enter moves to Ports, then starts the scan;
  F5 starts from either field. Ctrl+U clears the selected field.
- Esc cancels an active scan and terminates its Nmap process. Closing the app also
  cancels and waits for running scans. Switching screens keeps the scan running.
- Results show per-port states and service-name hints, grouped unlisted ports,
  timeout notes and Nmap's summary. Use arrows or PgUp/PgDn to scroll; Enter edits
  the form. Service names come from Nmap's port database, not version detection.
- The integration invokes Nmap directly, with separate arguments and no shell.
  It uses `-sT -Pn -n -T3 --max-retries 2 --host-timeout 120s`, the validated port
  selection, and XML output. IPv6 literals also use `-6`. Host discovery is skipped,
  so an assumed-up host is not proof of reachability. Overall execution is bounded
  to 150 seconds. No NSE scripts, OS fingerprinting or version probes run.

Nmap is an optional external dependency; the rest of the app works without it.
Detection checks `NEXUS_NMAP_PATH`, then `PATH`, then the standard Windows Nmap
installation directories. To specify another location before launching:

```powershell
$env:NEXUS_NMAP_PATH = 'C:\Program Files (x86)\Nmap\nmap.exe'
```

Install Nmap separately using its [official Windows installer](https://nmap.org/book/inst-windows.html).
It is not bundled into the Go executable. See the official documentation for
[TCP connect scans](https://nmap.org/book/man-port-scanning-techniques.html) and
[XML output](https://nmap.org/book/man-output.html). The module shows an actionable
error if the executable is absent or cannot run; it never auto-elevates privileges.

Scanner tests cover input/argument validation, XML parsing, process failures,
cancellation, shutdown, and screen behaviour. To additionally test an installed
Nmap against a temporary listener created on this machine's loopback interface:

```powershell
$env:NEXUS_TEST_NMAP = '1'
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/dev.ps1 test
Remove-Item Env:NEXUS_TEST_NMAP
```

## Configuration

On Windows the default path is `%APPDATA%\tuiapp\config.toml`. On other platforms,
the application uses Go's `os.UserConfigDir()`. The exact path appears in Settings.
The file and directory are created on the first explicit save. See
[config.example.toml](config.example.toml) for the schema.

To use an isolated configuration, set an absolute or relative path before running:

```powershell
$env:TUIAPP_CONFIG = Join-Path $PWD '.cache/local-config.toml'
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/dev.ps1 run
```

Missing files and omitted keys use defaults. Malformed TOML, unknown keys, invalid
values, unsupported versions and unregistered startup screens produce an error
without overwriting the file. Correct the named file, or rename it to keep a
backup and launch with defaults. Saves rewrite the known schema, so comments are
not preserved. Data is written to a temporary sibling and synced before replacing
the destination; failure leaves unsaved changes visible in the UI.

## Adding a module

Implement `ui.Screen` in a package under `internal/`, then pass its initial model
to `ui.New(cfg, store, path, yourmodule.New())` in `main.go`. Modules appear in both
the navigation and Modules library automatically. No shell layout edits are needed.

```go
type Screen interface {
    ID() string
    Title() string
    Init() tea.Cmd
    Update(tea.Msg, ui.Context) (ui.Screen, tea.Cmd)
    View(ui.Context) string
}
```

Use a stable, unique ID and a short title. `Init` runs on first activation, once
per session. `Context` provides current interior dimensions, palette, configuration
and the screen directory; use these dimensions rather than the raw terminal size.
The shell owns outer layout, clipping and page scrolling. A screen can implement
`ui.KeyCapture` to protect a focused input or provide its own result scrolling,
and `ui.FooterProvider` for contextual shortcuts. Ctrl+C stays global; keep Tab
and F1 available. Pasted text is sent only to the visible screen.
Other messages reach all initialized screens, allowing background commands to
finish after navigation. Use module-specific message types and ignore unrelated
messages. Keep I/O in commands and `View` free of side effects.

## Verification

`check` verifies formatting, module checksums, `go vet`, automated tests and a
CGO-free Windows build. Tests cover TOML defaults and round trips, invalid files,
failed writes, save retries and concurrent edits, keyboard routing, screen lifecycle,
animation completion, theme cycling and terminal bounds across all themes.
The executable has also been smoke-tested in a terminal for startup, Settings,
theme changes, saving to an isolated file, help and clean exit.

OSINT tests use local HTTPS fixtures: registration parsing, prefix matching,
IPv4/IPv6 validation, classification, multiple ASNs, unavailable/rate-limited
providers, reputation response validation, API-key redirect protection, query
cancellation, keyboard routing and JSON/text exports. Live provider access may
be blocked in restricted agent sessions; fixture tests do not prove live service
availability.
