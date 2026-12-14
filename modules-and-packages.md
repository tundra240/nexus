# Go TUI — Module & Package Specification

> **Status:** Proposed architecture and module backlog  
> **Target:** Windows-first, standalone Go TUI  
> **Framework:** Bubble Tea v2, Lip Gloss v2, Bubbles v2  
> **Product:** Modular cybersecurity, digital forensics, OSINT and CTF workspace

## 1. Overview

Build a premium terminal application combining a retro-futuristic purple, magenta and cyan visual identity with a consistent, modular interface. Native utilities, optional external tools and approved APIs should share the same navigation, result presentation and error-handling conventions.

The application is intended for educational CTFs, owned files, authorised systems, organisation-level public research and personal privacy self-audits. Avoid features that expose private individuals' locations, aggregate personal information without consent or facilitate account abuse.

### Priority scale

| Score | Meaning |
|---:|---|
| 10 | Essential infrastructure or functionality |
| 8–9 | Core product feature |
| 6–7 | Valuable addition |
| 4–5 | Optional functionality |
| 1–3 | Low priority |
| Deferred | Requires further review before implementation |

Scores are proposed development priorities, not measured customer demand.

## 2. External Go dependencies

| Package | Purpose | Priority /10 |
|---|---|---:|
| Bubble Tea v2 | TUI engine and event management | 10 |
| Lip Gloss v2 | Styling, borders and layouts | 10 |
| Bubbles v2 | Interactive components | 9 |
| go-toml/v2 | Persistent configuration | 9 |
| Testify | Automated testing | 8 |
| Harmonica | Smooth animations | 7 |
| SQLite driver (TBD) | Local research and report storage | 7 |
| Glamour | Markdown rendering | 6 |
| gopsutil | System information | 5 |
| Cobra | Optional CLI arguments and commands | 4 |

Prefer the Go standard library where practical. Dependency versions and licences must be checked before release; a specific SQLite driver has not yet been selected.

## 3. Module catalogue

### 3.1 OSINT

Public organisation and infrastructure research, self-auditing and evidence management.

| Module | Functionality | Priority /10 |
|---|---|---:|
| Domain Intelligence | Public domain registration information | 9 |
| IP Intelligence | ASN and network ownership information | 9 |
| DNS Inspector | DNS records | 9 |
| Evidence Workspace | Organise research findings | 9 |
| Certificate Inspector | Public TLS certificate information | 8 |
| Digital Footprint Audit | Audit your own public information | 8 |
| Source Manager | Record sources and reliability | 8 |
| Website Archive | Historical website records | 7 |
| Wi-Fi Inspector | Inspect your own wireless network | 7 |
| Organisation Intelligence | Public company information | 7 |
| Image Metadata | Inspect authorised image metadata; redact sensitive location information when exporting | 7 |
| Research Timeline | Chronological research visualisation | 7 |

### 3.2 Networking & reconnaissance

Scope: owned networks, authorised systems and cybersecurity labs.

| Module | Functionality | Priority /10 |
|---|---|---:|
| Nmap Results Viewer | Visualise authorised scan results | 9 |
| HTTP Inspector | HTTP headers and responses | 8 |
| TLS Inspector | Certificate and encryption analysis | 8 |
| Packet Visualiser | Analyse authorised packet captures | 8 |
| Network Topology | Visualise your own local network | 8 |
| Ping | Connectivity diagnostics | 7 |
| Traceroute | Network route diagnostics | 7 |
| Subnet Calculator | CIDR and subnet calculations | 7 |
| Network Monitor | Latency, jitter and packet loss | 7 |
| MAC Vendor Lookup | Hardware manufacturer identification | 6 |

### 3.3 Cryptography

| Module | Functionality | Priority /10 |
|---|---|---:|
| Encoder / Decoder | Base64, hexadecimal, binary and URL encoding | 10 |
| Hash Identifier | Identify possible hash formats | 9 |
| Hash Generator | SHA-256, SHA-512 and legacy hashes for comparison | 9 |
| Hash Comparator | Verify file integrity | 8 |
| AES Utility | Encrypt and decrypt your own files | 8 |
| JWT Inspector | Inspect sample JWT structures locally | 8 |
| Entropy Analyser | Measure data randomness | 8 |
| XOR Lab | Educational XOR operations | 7 |
| RSA Visualiser | Educational RSA demonstrations | 7 |
| Password Strength Analyser | Evaluate password strength locally | 7 |
| Password Generator | Generate secure random passwords | 6 |
| Caesar Cipher | Classical cipher experiments | 5 |
| Vigenère Cipher | Classical cipher experiments | 5 |

Legacy hashes are for identification and compatibility, not secure password storage. Use established cryptographic libraries and never log passwords or secrets.

### 3.4 Digital forensics

Scope: owned files and authorised educational samples. Prefer read-only analysis and preserve originals.

| Module | Functionality | Priority /10 |
|---|---|---:|
| Steganography Lab | Analyse owned files and CTF samples for hidden data | 9 |
| EXIF Inspector | Image metadata analysis | 9 |
| Hex Viewer | Binary file inspection | 9 |
| Strings Extractor | Extract readable strings | 9 |
| File Signature Inspector | Identify actual file formats | 8 |
| PE Inspector | Windows executable structure analysis | 8 |
| File Integrity Checker | Compare file hashes | 8 |
| Digital Signature Inspector | Examine executable signatures | 8 |
| File Carver | Recover embedded data from authorised samples | 7 |
| Binary Diff | Compare binary files | 7 |
| Log Analyzer | Search and filter logs | 7 |
| ELF Inspector | Linux executable structure analysis | 6 |
| Archive Inspector | Inspect archive contents | 6 |

### 3.5 Discord utilities

| Module | Functionality | Priority /10 |
|---|---|---:|
| Snowflake Decoder | Discord ID timestamp extraction | 7 |
| Permission Calculator | Permission bitfield calculations | 7 |
| Embed Builder | Custom embed creation | 6 |
| Bot Diagnostics | Debug your own Discord bots | 6 |
| Bot Permission Auditor | Review your own bot's permissions | 6 |
| Timestamp Generator | Discord timestamp formatting | 4 |

Use permitted bot functionality only; exclude user-account automation, token collection and raiding features.

## 4. Optional tool and service integrations

External integrations are optional and must not prevent the core application from launching.

| Integration | Proposed role | Priority |
|---|---|---|
| Nmap | Authorised network diagnostics and result viewing | 9/10 |
| Stegseek | Owned-file and CTF steganography analysis | 8/10 |
| ExifTool | Metadata analysis | 8/10 |
| Wireshark / TShark | Authorised packet analysis | 7/10 |
| GeoWiFi | Requested candidate; privacy and consent review required | Deferred |
| Opsis (useopsis.com) | Requested candidate; API capabilities and privacy review required | Deferred |
| OSINT Arsenal (GitHub) | Requested reference collection; exact repository not yet identified | Deferred |

### Integration review

- Check software licences and redistribution rights before bundling third-party code.
- Check Windows compatibility and runtime requirements.
- Check API pricing, commercial usage terms and data retention practices.
- Do not automatically download and execute unreviewed third-party scripts.
- Reject integrations that enable tracking private individuals or exposing their personal information without consent.
- Do not treat the deferred candidates as approved dependencies.

## 5. Internal application packages

| Package | Responsibility | Priority /10 |
|---|---|---:|
| `app` | Application state and lifecycle | 10 |
| `tui` | Interface rendering | 10 |
| `components` | Reusable interface components | 10 |
| `navigation` | Screen management | 10 |
| `registry` | Module registration | 10 |
| `runner` | Background module execution | 10 |
| `results` | Standardised module results | 10 |
| `validation` | Input and scope validation | 10 |
| `theme` | Colours and styling | 9 |
| `config` | Persistent TOML settings | 9 |
| `permissions` | Authorised-use boundaries | 9 |
| `dependencies` | External dependency detection | 9 |
| `logging` | Application logs | 8 |
| `storage` | Local data storage | 8 |
| `reports` | Result exporting | 8 |
| `search` | Global module search | 8 |
| `animation` | ASCII animation engine | 7 |
| `licensing` | Commercial licence verification | 7 |
| `updates` | Application updates | 6 |

### Module conventions

Every module should have a unique ID, category, display name, description, input validation, availability status and consistent result format. Long-running tasks should support cancellation and clear error states. Keep presentation separate from business logic and avoid storing sensitive input in logs or reports by default.

### Proposed directory structure

```text
project/
├── main.go
├── go.mod
├── go.sum
├── assets/
│   ├── ascii/
│   └── themes/
├── internal/
│   ├── app/
│   ├── tui/
│   │   ├── components/
│   │   ├── screens/
│   │   ├── theme/
│   │   ├── navigation/
│   │   └── animation/
│   ├── core/
│   │   ├── registry/
│   │   ├── runner/
│   │   ├── results/
│   │   ├── validation/
│   │   └── permissions/
│   ├── modules/
│   │   ├── osint/
│   │   ├── recon/
│   │   ├── crypto/
│   │   ├── forensics/
│   │   └── discord/
│   ├── integrations/
│   ├── config/
│   ├── logging/
│   ├── storage/
│   ├── reports/
│   └── licensing/
└── tests/
```

## 6. Development roadmap

All checkboxes are initially unchecked because implementation progress has not been confirmed.

### v0.1 — Application foundation

- [ ] MVP application shell: responsive ASCII header, navigation, content and footer
- [ ] Dashboard, Modules and Settings screens
- [ ] Centralised theme system
- [ ] Persistent TOML settings
- [ ] Optional, skippable startup animation
- [ ] Module registry
- [ ] Module execution lifecycle
- [ ] Unified results engine

### v0.2 — Native utilities

- [ ] Encoder / Decoder
- [ ] Hash Generator
- [ ] Hash Identifier
- [ ] Snowflake Decoder
- [ ] Subnet Calculator
- [ ] File Integrity Checker

### v0.3 — Digital forensics

- [ ] Hex Viewer
- [ ] Metadata Inspector
- [ ] Strings Extractor
- [ ] Entropy Analyser
- [ ] PE Inspector
- [ ] File Signature Inspector

### v0.4 — OSINT & networking

- [ ] Domain Intelligence
- [ ] IP Intelligence
- [ ] DNS Inspector
- [ ] Certificate Inspector
- [ ] HTTP Inspector
- [ ] Evidence Workspace

### v0.5 — External integrations

- [ ] Dependency detection
- [ ] Review and approve authorised tool integrations
- [ ] API infrastructure for approved services
- [ ] Unified report exporting

### v1.0 — Commercial release

- [ ] Licence verification
- [ ] Documentation
- [ ] Release testing
- [ ] Windows executable distribution
- [ ] Third-party licence and privacy review

## 7. Flagship features

| Feature | Commercial priority /10 |
|---|---:|
| Unified cybersecurity workspace | 10 |
| Interactive result visualisation | 10 |
| Digital forensics suite | 9 |
| Research and evidence management | 9 |
| Consistent premium TUI design | 9 |

Target approximately 15 polished modules for the initial public release rather than implementing the entire backlog before validating demand.

## 8. Open decisions

- Final application and brand name.
- Which modules will make the first public release.
- SQLite driver and exact dependency versions.
- Exact OSINT Arsenal repository.
- Whether deferred external integrations satisfy privacy, licence and commercial requirements.
- Pricing and distribution model.

This document consolidates the proposed catalogue from the preceding discussion. It is a planning specification, not a verified dependency manifest or proof of market demand. Related functions (for example, TLS and certificate inspection, metadata inspection and hash comparison) may share a single implementation.
