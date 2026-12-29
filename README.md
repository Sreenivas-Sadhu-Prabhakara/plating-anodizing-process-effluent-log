# Plating / Anodizing Process & Effluent Log

Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)** — free, offline, single-purpose
tools for micro and small businesses in India and the Philippines.

A single Go binary for an electroplating, anodizing or surface-treatment job unit. It keeps three things in one
plain JSON file on your own machine, with no network access of any kind:

1. **A per-batch process log** — line/bath, process, and the readings you take (bath chemistry, temperature,
   current or current density, process time), under your own names and units.
2. **An ETP / effluent log** — per sample, the measured parameters, each judged against the limit on file for that
   parameter *at the moment it is recorded*. The limit is sealed into the entry, so changing it later never alters
   a reading already taken.
3. **A consent-document shelf** — your Consent to Operate, hazardous-waste authorisation and the like, with
   escalating renewal reminders before a validity or fee date runs out.

The whole log is an **append-only, SHA-256 hash chain**: no edit, no delete, no back-dating. A mistake is fixed by
recording a correction that supersedes the wrong entry; both stay on the file, and totals are always derived by
replaying the log, never stored. *Tamper-evident* here means an edit cannot be hidden — a verify step re-walks the
chain and names the first entry where it breaks.

## Who it is for

Electroplating, anodizing and surface-treatment job units that must keep process and effluent records for quality
and environmental audits and keep a pollution-board consent current (CPCB/SPCB consent in India; DENR/ENRO permit
in the Philippines).

## The named rules it implements

This tool ships **no discharge standard, bath target, or fee figure** — those are set by regulation, revised, and
differ by authority and discharge, so they are yours to enter (with source and date) and are marked *unverified*
until you confirm them. The one external rule it builds in is the 2026 change to how long an Indian Consent to
Operate stays valid:

| Rule | What this tool does | Source | Date |
|------|--------------------|--------|------|
| **Consent guidelines 2025, as amended by G.S.R. 63(E) of 23 January 2026** — a Consent to Operate, once granted, stays valid **until cancelled**; the State may collect a one-time fee covering **5 to 25 years**, due again when that period ends; many consents already issued still print a fixed validity date. | Makes a consent's expiry date **optional**; offers a *valid until cancelled* state; tracks **fee paid until** as its own date for the renewal alert; keeps any printed validity date you enter as history. | [scconline.com summary](https://www.scconline.com/blog/post/2026/01/30/government-amends-consent-guidelines-2026/) · [notification (PPCC, dste.py.gov.in)](https://dste.py.gov.in/ppcc/pdf/Notification/Water%20Pollution%20\(Grant,%20Refusal%2023.01.2026.pdf) | In force **27 January 2026**; verified via Open MSME `law_check` on **22 December 2026** |
| **Effluent discharge limits, bath targets, hazardous-waste rules** | **Not shipped.** `law_check` records these as not settled for this tool, and an authoritative-looking wrong limit is worse than a blank one. You enter each limit yourself from your consent conditions or the applicable standard; readings of a parameter with no limit on file are recorded and marked *not assessed*, never as a pass. | — (operator-supplied) | — |

The reminder tiers (60 / 30 / 7 days) are this tool's own convention, not a requirement of any board; set your own
in Settings.

## Install and run

Needs [Go](https://go.dev/dl/) 1.25 or newer. From the project folder:

```sh
go build -o plating-anodizing-process-effluent-log .
./plating-anodizing-process-effluent-log
```

It prints a loopback address to open in your browser. Defaults: listens on `127.0.0.1:8080`, keeps the log in
`plating-anodizing-process-effluent-log-data.json` in the current folder. Change either:

```sh
./plating-anodizing-process-effluent-log -addr 127.0.0.1:9000 -data /path/to/your-log.json
```

Run the tests:

```sh
go test ./...
```

Back up the log by copying that one file. It is written with owner-only permissions and holds your production and
effluent records and your consent numbers.

## Scope and accuracy — what it does NOT do

- It ships **no discharge standard, bath target or fee figure**. Every limit is yours to enter, with its source and
  effective date, and is stamped *unverified* until you confirm it against the current standard.
- It does **not decide whether your discharge is lawful** and does not make you compliant, certified or eligible.
  A verdict is an arithmetic check against a figure you entered, and it always shows the limit it used.
- A reading in a different unit from its limit is flagged (**units differ — check**); the tool does not convert
  units.
- The CSV exports use **this tool's own working layout**, stated in the first line of each file and in the
  interface. They are **not** Form V or any prescribed return — transcribe into the current prescribed form before
  filing.
- It makes **no outbound network connection**: no telemetry, no portal, no update check, no cross-device sync. A
  separate device or browser cannot see this log; it is one file on one machine.
- It stores **no certificate or analysis report**. Each consent holds only a note, in your own words, of where you
  keep the paper.
- Confirm every limit, deadline and consent condition with your own pollution-control authority.

## Licence

MIT. See [LICENSE](LICENSE).
