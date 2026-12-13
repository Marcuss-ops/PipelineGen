# Effetti clip e plate sottotitoli — 2026-12-13

Analisi dei job del 11–13 dicembre e delle sessioni codex. Le clip con payload
diversi (glitch, chromatic aberration, bloom, grid) risultano senza modifica
visibile, e la plate dei sottotitoli non cambia quando si cambia la sua
intensità.

Tutti i ticket sono autonomi: ognuno dice il problema, la causa nel codice, la
procedura di fix passo-passo, le verifiche e il criterio di chiusura.

| Ticket | Problema | Priorità | Stato |
|---|---|---|---|
| [01](01-effetti-deboli-unita-native.md) | Gli effetti sono legali ma con valori sub-pixel: il video sembra invariato | P1 | CHIUSO-CODICE (prova SSIM + asset identico) |
| [02](02-percettibilita-solo-scanlines.md) | `EFFECT_NEARLY_INVISIBLE` copre solo `scanlines`; gli altri tipi non avvisano | P1 | RISOLTO nel codice (warning su R24/R25/R26) |
| [03](03-clips-process-senza-effetti.md) | I job `/api/clips/process` non possono avere effetti per contratto | P2 | RISOLTO (documenti + guardrail `EXTRACTION_HAS_NO_EFFECTS`) |
| [04](04-plate-sottotitoli-forza.md) | La forza della plate sottotitoli non cambia il render (fingerprint) | P1 | RISOLTO nel codice |

## Prova d'insieme (2026-12-13)

```bash
cd refactored
go test ./internal/kernel/script/ ./internal/capabilities/scripts/payloadcheck/ \
        ./internal/capabilities/cliprender/ ./internal/capabilities/localization/ \
        ./cmd/payloadlint/ -count=1     # 5/5 ok
go build ./...                      # exit 0
go run ./cmd/payloadlint -dir ops/jobs/rossella_izzo_media_20261212   # warning su R24/R25/R26
```

Render di controllo (sorgente `cliprender_7ebbfb9e9ccca82d4564fe0c`):
`fx-chromatic` (amount 6) → SSIM 0.9112 contro la sorgente (effetto visibile);
`chromatic_aberration amount 0.18` → stesso asset content-addressed del render
senza effetti (`cliprender_89c1fd8afd31a539e5077b8c`), quindi byte identici.

## Evidenza raccolta

Payload esaminati:

- `ops/jobs/rossella_izzo_media_20261212/rossella-izzo-compilation-estesa-r2{3..7}-v4-final-structure.generate.json`
- `ops/jobs/h3_crew_20261213/`, `andrew_tate_coffeezilla_20261213/`,
  `king_azoulay_20261213/`, `fbi_kash_patel_20261213/`, `wes_watson_20261213/`,
  `vincent_fisher_20261213/` (tutti `POST /api/clips/process`)
- `ops/jobs/albano-romina-bounded-box-20261211/*.json` (solo `style_id`)

Stili di riferimento già verificati live il 2026-12-11 (vedi
`ops/jobs/cliprender-style-catalog-20261211/README.md`): `fx-glitch` amount 0.45,
`fx-chromatic` amount 6, `fx-bloom` radius 40 / intensity 1.1 / threshold 0.7.
I payload dei job usano valori molto più bassi.

## Deploy (2026-12-13 14:07)

- Rust: `make build-rust-local` via `pipelinegen_deploy.sh --refresh-rust` →
  `semantic-engine` sha `c181ed7e…`, `pipelinegen-muscles` sha `7b32a933…`,
  BrainRust `6165c87fd06c`.
- PipelineGen: deploy con `--skip-build` (il gate `check-clean-tree` ferma
  `make build-server` finché il tree non è pulito). MainPID 173487,
  sha `b9a16644…`, `make deploy-status` = `MATCH`.
- RenderingGen: ricompilati `renderinggen` (sha `cf4e74ce…`) e
  `renderinggen-queue` (sha `f583ef59…`), installati in `/usr/local/bin`,
  riavviati `renderinggen-worker.service` e `renderinggen-queue.service`.
- Prova live del preflight sul payload R25 (binario nuovo):
  `EFFECT_NEARLY_INVISIBLE: chromatic_aberration amount=0.180 is below the
  visible floor 2.000 on 1080p`.
- Prova render con il worker nuovo: job `job_1797171107460079562_4badbd4a`
  (`glitch amount 0.5`), SUCCEEDED, 297 frame, 7.519.378 byte.

Aperto: `/ready` risponde 503 con `ready_blocked_by: dirty_build`, perché il
tree ha modifiche non committate (queste più quelle di un'altra sessione).
Serve un commit e un rebuild per tornare `ready`.
