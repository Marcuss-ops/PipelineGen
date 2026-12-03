# Main push is blocked by existing architecture gate findings

**Type:** CI / release gate  
**Observed:** 2026-12-02  
**Affected commit:** `93d4d6a47b144ce159b6d25982a7e2c22c89617b`  
**Stato:** CHIUSO (2026-12-02)

## Problem

The repository pre-push hook runs `make verify-main` and rejects the push when
`verify-architecture` fails. The attempted push stopped in
`target-tree-dry-run` with `passed: false` and hard-gate findings across Go
files outside the video/configuration changes in the commit. Other gate stages
reported success, but `verify-main` ended with exit code 2.

The commit remains local on `main`; no hook bypass was used.

## Acceptance criteria

- The architecture findings are triaged into actionable issues and resolved
  without weakening the hard gate.
- `make verify-main` passes on the intended main commit.
- The same commit can then be pushed with the normal pre-push hook enabled.

## Esito implementazione (2026-12-02)

Tutte e sei le segnalazioni sono state risolte senza alzare budget né
aggiungere allowlist/esenzioni:

| Finding | Prima | Dopo | Intervento |
| --- | ---: | ---: | --- |
| `percheck_media_identity_no_location_fields` | 253 / 250 | **250 / 250** | `resolvedAsset` dichiara i tre campi di location runtime `json:"-"`; l'identità resta l'AssetID e le location durature restano in `asset_locations`. |
| `warning_budget` | 325 / 77 | **72 / 77** | Conseguenza del rientro della media-identity: la regola stampa le residue solo su run fallita. |
| `pkg_size` vidrush | 12.106 / 11.889 | **11.880 / 11.889** | Estratto il loader/pin projection di `media_manifest.v1` in `internal/capabilities/scripts/adapters/mediamanifest`; il pacchetto vidrush conserva solo l'aggancio stage/fanout. |
| `percheck_digest_sha256_ban` | import diretto | **SSOT** | `scene_cache.go` usa `digest.SHA256Bytes` invece di `crypto/sha256` + `encoding/hex`. |
| `max_lines_per_file_strict` — `phrase_plan_reanchor.go` | 861 | **632** | Estratti predicati e `resolveReanchoredPhraseOverlaps` in `phrase_plan_reanchor_overlaps.go`. |
| `max_lines_per_file_strict` — `nominatim.go` | 807 | **738** | Estratti `providerIdentity`, `classifyScope`, `waitForPermit` e `nominatimFeatureType` in `nominatim_pacing.go`. |

Verifica eseguita sul working tree: `go run ./cmd/archcheck` → `passed: true`,
0 violazioni, 72 warning; `make verify-main` → exit 0 (257 pacchetti `ok`).
Il push non è stato eseguito in questa sessione: il gate è verde e il commit
può essere pushato con l'hook normale abilitato.

## Aggiornamento 2026-12-03

Il gate è stato rieseguito sull'albero della wave di ripristino della baseline:
`make verify-main` → exit 0, `golangci-lint` → 0 issue, `archcheck` su HEAD
pulito → 0 violazioni. Il criterio "push con hook abilitato" resta l'unico non
provato: non è stata eseguita alcuna push. La prova è tracciata in
[2026-12-03-baseline-audit-closure/03-CI-PUSH-PROOF.md](2026-12-03-baseline-audit-closure/03-CI-PUSH-PROOF.md).

Nota: al momento di questo aggiornamento l'albero condiviso contiene WIP non
committato di un altro attore che rende `archcheck` rosso (media-identity
251/250, warning budget, `pkg_size` vidrush). Non è una regressione di questo
ticket: è tracciato in
[2026-12-03-baseline-audit-closure/04-EXTERNAL-WIP-GATE.md](2026-12-03-baseline-audit-closure/04-EXTERNAL-WIP-GATE.md).
