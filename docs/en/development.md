# Development

*English · [Français](../fr/development.md)* · [Documentation index](README.md)

## Layout

| Path | Content |
| --- | --- |
| `cmd/sizer` | The command: `serve`, `deploy`, `status`, `uninstall`, `version` |
| `internal/sizing` | The model: demand, node count, fit, recommendation, messages with codes |
| `internal/network` | Cross-AZ and XDR traffic |
| `internal/plan` | The answer of `POST /api/plan`: generic estimate, rows, prices, notes, clamps |
| `internal/catalog` | The instance catalog (`catalog.json`), shared with Aerospike Wellness |
| `internal/pricing` | Live prices (AWS price list, Azure Retail Prices API), cache, reference fallback |
| `internal/units` | Units of the texts: decimal bytes for storage, binary for memory |
| `internal/service` | The two launchd instances, the handover and the shared listener |
| `internal/config` | The environment variables |
| `internal/buildinfo` | The version stamped into the binary at build time |
| `internal/web` | The HTTP server, `index.html` and the embedded assets (`static/app.js`, `static/app.css`, the dictionaries `static/i18n/en.json` and `fr.json`, the help `static/help/en.html` and `fr.html`) |
| `docs/decisions.md` | The design decisions, in French; read it before changing the model, the catalog or the API |

Go standard library only; the front end is vanilla HTML, CSS and JavaScript embedded in the binary
(`//go:embed`), with no build chain. The interface is in English; `static/i18n/fr.json` holds its
French, which the header switches on (decision T32).

## Checks

```bash
make ci
```

runs `gofmt`, `go vet`, `staticcheck`, the tests with `-race` and the build. It is the check that
counts: there is no GitHub CI. Run it before every push and every merge into `main`.

Other targets: `make fmt`, `make lint`, `make test`, `make build`, `make run`, `make deploy`,
`make status`.

## Tests worth knowing

- `internal/sizing`: the model, vector by vector; `TestFlashIndexVectorsSharedWithWellness` holds
  the same all-flash vectors as its twin in Wellness; `TestEveryCodeIsRecordedInT22OrT32` checks
  that decisions T22 and T32 list every message code with its arguments.
- `internal/plan`: `TestEveryTextHasACode` makes sure every text of an answer comes with its
  message and that every code is used; `TestEveryBoundedFieldHasALabel` that every field the server
  bounds is named in its note as the page labels it; `testdata/wellness-requests.jsonl` replays
  requests Wellness sends.
- `internal/catalog`: `TestCatalogMatchesWellness` compares the catalog with Wellness's when its
  checkout sits next to this one (`../aerospike-wellness`, or `WELLNESS_CATALOG`); it is skipped
  otherwise.
- `internal/web`: the page, its assets, the API; `TestFormBoundsAreTheServers` checks that every
  bound of the form is the server's, apart from the floors the form adds (a record has bytes, a
  generic node has resources); `TestTranslationsAreComplete` checks that the French dictionary
  translates every text of the page, of the script and of the server's messages, and nothing else.
- `internal/service`: the launchd manager with a fake `launchctl`.

## Conventions shared with Aerospike Wellness

For the same node shape and the same hypotheses, both tools give the same node count. The
conventions (defaults, bounds, growth, floors, loss, IO in 4 KiB blocks, all-flash sprigs, the
catalog, the recommendation rule, shadow drives, nodes per rack, message codes) are listed in
`CLAUDE.md` and in the decisions of both repositories. A change of convention is made in both tools
and logged in both `decisions.md`.

## Workflow

One branch per change from an up-to-date `main` (`feat/…`, `fix/…`, `refactor/…`, `chore/…`,
`docs/…`), Conventional Commits, `make ci` green before every push and before the `--no-ff` merge
into `main`, then `make deploy`. Every decision that changes the model, the catalog, the API or the
interface is logged in `docs/decisions.md`.

## How to

- **Add an instance type**: add it to `internal/catalog/catalog.json` with its regions and reference
  prices, and to Wellness's catalog alike (the parity test compares them). Planning IOPS are half of
  the published random write IOPS.
- **Add a hypothesis or a workload field**: add it to the request types in `internal/sizing`, its
  default and its bounds (`Bounded`), the form in `index.html` with the same bounds (`data-path`,
  `data-scale`) and its French (`data-i18n`), the field label in `internal/plan/clamps.go`
  (`TestEveryBoundedFieldHasALabel`), its French as `field.<path>` in `static/i18n/fr.json`, with
  its unit in `CLAMP_UNITS` of `static/app.js` when it has one, and log the decision.
- **Add a text to an answer**: give it a code in `internal/sizing/message.go` (arguments and
  English; a new argument name gets its kind in `argKinds`, and in `KINDS` of `static/app.js`),
  list it in decision T22 (T32 for the network), make a scenario of `TestEveryTextHasACode`
  use it, add its French as `msg.<code>` in `static/i18n/fr.json`, and its wording to Wellness.
- **Add a text to the page**: the English in `index.html`, on an element with `data-i18n="key"`
  (`data-i18n-title`, `data-i18n-aria-label` for an attribute) that holds no control, and its French
  under the key in `static/i18n/fr.json`, with the same tags.
- **Add a text the script composes**: `t("key", {values})` in `static/app.js`, the English in
  `static/i18n/en.json` and the French in `fr.json`, with the same `{placeholders}`; numbers go
  through `count`, `pct`, `si`, `iec` or `usd`, which follow the language.
- **Change the help**: `static/help/en.html` and `fr.html`, one `<section data-section>` per panel of
  the screen, the same sections in both languages (`TestHelpDescribesEveryPanel`).
- **Change the assets**: `static/app.js` and `static/app.css` are served with a cache parameter
  derived from their content; nothing to bump.
