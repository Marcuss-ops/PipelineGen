# 12 — Il fix della maschera arrotondata era solo nel working tree

**Data:** 2026-12-11
**Priorità:** P1 (blocca la riproducibilità del renderer, non il render)
**Area:** `Chronon3d` — `MaskNode` / `mask_rounded_rect_surface`
**Stato:** **RISOLTO** il 2026-12-11 con il commit `41b605b00`.

## Sintomo

Il ticket [07](07-ROUNDED-CLIP-MASK-DROPPED-ON-GPU-NATIVE.md) dichiarava il fix
`RISOLTO` e il render demo era corretto, ma in `Chronon3d` l'ultimo commit era
`9d3db8485` (2026-12-07). Il fix viveva in 16 file modificati e 2 file nuovi
non tracciati:

- `src/render_graph/nodes/mask_node.cpp` (nuovo)
- `tests/backends/test_vulkan_rounded_mask.cpp` (nuovo)

Il binario installato `/usr/local/bin/chronon3d_cli` aveva SHA-256
`dd7a2519…`, ma nessun commit del repository permetteva di ricostruirlo. Un
`git clean -fdx` o un deploy da clone pulito avrebbe perso il fix.

## Causa

La sessione del 2026-12-10 ha modificato il sorgente, compilato e installato il
binario, verificato il render end-to-end, ma non ha creato il commit. Il ticket
07 registrava la build, non uno SHA di commit.

## Risoluzione applicata

Commit unico `41b605b00` in `Chronon3d`, pushato su `origin/main`:

```
fix(render): applicare la maschera rounded-rect sul device
18 files changed, 754 insertions(+), 114 deletions(-)
```

Contenuto: op `mask_rounded_rect_surface`, implementazione Vulkan
(`fill_polygon` + `matte`), `MaskNode::execute` fail-closed, log
`[mask-native]`, contatori `mask_*_frames` nel sidecar, test GPU
`chronon3d_vulkan_rounded_mask_tests`.

## Criteri di accettazione

| # | Criterio | Esito |
|---|---|---|
| 1 | Il fix è in un commit con SHA | `41b605b00` |
| 2 | Il commit è sul remote | `origin/main = 41b605b00` |
| 3 | Il binario installato corrisponde all'epoch | `/health` → `sha256:dd7a2519…` = SHA del binario |
| 4 | Il test GPU esiste nel commit | `tests/backends/test_vulkan_rounded_mask.cpp` |

## Cosa resta (ticket 08)

La ricostruzione da albero pulito e la registrazione del manifest di build
restano nel ticket [08](08-BUILD-TREE-VUOTO-E-DEPLOY-NON-RIPRODUCIBILE.md).
Il commit rende il fix ricostruibile; il deploy non è ancora certificato da uno
script che parta dallo SHA.

## Comando di verifica

```bash
cd Chronon3d
git show --stat 41b605b00
git rev-parse origin/main
sha256sum /usr/local/bin/chronon3d_cli
```
