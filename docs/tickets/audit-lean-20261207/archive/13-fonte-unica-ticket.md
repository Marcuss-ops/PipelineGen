# 13 — Ticket sparsi e stati contraddittori: 833 file in 8 cartelle

**Data:** 2026-12-07
**Priorità:** P2 (costo cognitivo ricorrente per ogni operatore/agente)
**Area:** documentazione operativa, issue GitHub
**Impatto:** 833 ticket `.md` attivi (1.382 includendo gli snapshot) in 8
cartelle di 5 repository, più le issue su
`Marcuss-ops/VeloxEditiingg`, con stati non sincronizzati.
**Stato:** FATTO (2026-12-07) — indice unico + `make verify-tickets` in `verify-foundation`; i ticket chiusi dichiarano l'evidenza.
**Piano:** [PIANO-COMPLETAMENTO.md](../PIANO-COMPLETAMENTO.md) — come risolverlo e come completarlo.
**Evidenza:** `make verify-tickets` → `19 file(s) OK`; script `scripts/ci/check-tickets.sh`. Esclusioni: `.gitignore` di root, righe 278-280 (`.r15-build/`, `.pg-fixbuild/`, `.trash-cleanup-*/`) verificate con `git check-ignore -v`. Codice e indice committati e pushati su `origin/main` (`9ef3f0231`; il `.gitignore` di root è nel repo VeloxEditing, `01816a1e`).

## Sintomo

- Ticket in `refactored/docs/tickets/`, `RenderingGen/docs/tickets/`,
  `VeloxEditiingg/docs/tickets/`, `BrainRust/docs/tickets/`,
  `Chronon3d/docs/tickets/`, `ops/tickets/`, `docs/tickets/`.
- Snapshot duplicati in `.r15-build/`, `.pg-fixbuild/`, `.cache/`, che
  gonfiano i risultati di ricerca.
- Stati contraddittori: l'audit cita il ticket #21 come "bug driver non
  risolvibile" mentre il fix `913f189e1` era già su `main`; l'indice
  produzioni dichiara #03/#26 risolti mentre il codice è non committato
  (ticket 03).
- L'audit stesso sbaglia lo stato di #03/#26: è la prova che la fonte non è
  affidabile.

## Causa

Non esiste un indice unico con stato e prova. Ogni repository tiene i propri
ticket, le issue GitHub vivono altrove, e la chiusura è un atto manuale non
verificato.

## Fix

1. **Un indice per area attiva** (`refactored/docs/tickets/00-INDEX.md`),
   con: ID, titolo, priorità, stato, commit di chiusura, link all'evidenza,
   link alla issue GitHub.
2. **Regola di chiusura**: un ticket `RESOLVED` deve contenere uno SHA e un
   comando/output di verifica. Un check CI fallisce se manca.
3. **Archivio**: i ticket chiusi si spostano in `archive/YYYY-MM/`.
4. **Sincronizzazione GitHub**: la issue viene chiusa con lo stesso SHA;
   l'indice è la fonte, GitHub è la vista.
5. **Escludere gli snapshot** dalle ricerche (già in `AGENTS.md`): aggiungere
   `.r15-build/`, `.pg-fixbuild/`, `.cache/` a `.gitignore` o a
   `.rgignore`.

## Implementazione (2026-12-07)

- `docs/tickets/00-INDEX.md`: punto di ingresso unico, con stato, priorità,
  prossimo passo e problemi incontrati.
- `scripts/ci/check-tickets.sh`: verifica che ogni link locale risolva e che
  ogni ticket dell'audit dichiari `Stato`, `Priorità`, `Area`; un ticket
  `FATTO`/`RISOLTO`/`IMPLEMENTATO` deve dichiarare anche `Evidenza`.
- `make/verify.mk`: target `verify-tickets`, prerequisito di
  `verify-foundation`; quindi gira in `make verify-main` e in CI.
- Scope iniziale: `docs/tickets/00-INDEX.md` + `audit-lean-20261207/`. Le
  cartelle legacy restano fuori finché non vengono migrate, per non rendere
  rosso il gate su ticket che precedono il contratto di stato.

## Criteri di accettazione

- [x] Un solo punto di ingresso per i ticket aperti.
- [x] Zero ticket chiusi senza `Evidenza` (enforced da `check-tickets.sh`).
- [x] Le ricerche non restituiscono snapshot: `.r15-build/`, `.pg-fixbuild/` e
  `.trash-cleanup-*/` sono nel `.gitignore` di root (`.cache/` c'era già), quindi
  `rg`/`git grep`/`git status` li saltano senza doverlo ricordare a mano.

## Verifica

```bash
rg -L 'RESOLVED' refactored/docs/tickets/**/*.md   # controllo spot
rg --files -g '!*.r15-build*' -g '!*.pg-fixbuild*' | wc -l
```
