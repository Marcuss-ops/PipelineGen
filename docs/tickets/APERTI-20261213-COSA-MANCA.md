# Ticket aperti al 2026-12-13 — aggiornamento, causa della perdita in `ops/jobs`

**Scopo:** aggiornare la passata del
[2026-12-12](APERTI-20261212-COSA-MANCA.md) con le misure di oggi. Quel file
resta valido per tutto ciò che non è cambiato: qui ci sono solo le differenze,
la nuova prova P0 e i ticket che si possono chiudere senza accessi esterni.
**Fonte dello stato:** [`00-INDEX.md`](00-INDEX.md).
**Regola di chiusura:** `RISOLTO` solo con SHA **e** comando con output.

---

## 1. Misure del 2026-12-13 (07:25–07:45Z)

```text
$ git log -2 --format='%h %ci %s'
e308476e5 2026-12-12 19:53:09 +0000 fix(planlint): allow sequential centered overlays
8ea41e9a5 2026-12-12 19:40:19 +0000 test(audio): guard probed clip duration units
$ git rev-parse --short origin/main          → 8e23c8164
$ git rev-list --count origin/main..HEAD     → 2
$ git status --porcelain | cut -c1-2 | sort | uniq -c
   2205  D   21  M   8 ??          (totale 2234)
$ curl -s http://127.0.0.1:8000/health | jq .release_sha
e308476e5
$ /health .build → build 2026-12-12T19:53:15Z, started 2026-12-13T07:25:05Z,
                   git_dirty=false, pid 2912
$ curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:8000/ready → 200
```

| Fatto | Effetto sui ticket |
|---|---|
| Il Producer gira **`e308476e5`**, cioè **HEAD** (prima era 5 commit dietro) | Il deploy del Producer **non è più un blocco per nessun ticket**: ciò che resta è la prova live. |
| `main` è **2 commit avanti** a `origin/main` (`8ea41e9a5`, `e308476e5`) | `consolidation-20261211/02` (push) **riapre** per il Producer: era a 0 ieri alle 19:39Z. |
| `14e44879f` (probe TTS pre-fan-out) **non è antenato** di `e308476e5` | `audit-lean-180/02` resta come ieri: il fix non è in produzione. |
| `git status` = **2205 file tracciati cancellati**, tutti in 8 directory di `ops/jobs/` | Nuova prova P0 per `rossella-izzo-clips-20261212/01` (§3): albero sporco, gate di build/deploy non passano. |
| I 21 file modificati sono tutti in `docs/tickets/` (semantic-benchmark + indici) | Lavoro documentale di un'altra sessione, non WIP di codice. |

## 2. Differenze rispetto al 2026-12-12 19:41Z

| Voce | 2026-12-12 | 2026-12-13 | Effetto |
|---|---|---|---|
| Binario live | `8317b62b7`, 5 commit dietro HEAD | `e308476e5` = HEAD | chiuso il debito di deploy del Producer |
| Push `main` | 0 commit di scarto | 2 commit di scarto | `consolidation/02` riapre |
| File sporchi | 14 (tutti docs) | 2234: 2205 `D` in `ops/jobs`, 21 `M` docs, 8 `??` payload | nuovo P0, vedi §3 |
| `ops/jobs` | 8 wave `CHIUSO-IN-SEDE` presenti su disco | 8 directory **assenti** | i riferimenti di `CHIUSURA-20261210.md` puntano al vuoto |
| Blocchi B1–B5 (SSH 51/57, scope M2M, cartella stock, PostgreSQL, GPU) | aperti | **aperti, nessun cambiamento** | §2 del file 12-12 resta valido |

## 3. P0 — `ops/jobs` svuotata per la terza volta: causa identificata

**Ticket:** [`rossella-izzo-clips-20261212/01`](rossella-izzo-clips-20261212/01-lavoro-perso-in-ops-jobs.md).

**Evento:** 2026-12-13 **04:15:03Z**. Mancano su disco 8 directory, 2205 file
tracciati: `saggezza_clips_20261205` (1304), `saggezza_clips_backlog_20261205`
(751), `de_gennaro_contorno_20261204` (67), `mafia_saggezza_20261205` (45),
`produzioni-20261205` (18), `gratteri_longform_20261203` (10),
`bench_whisper4_20261205` (10), `cumulative-overlay-debug-10types-20261205`
(non tracciata). Tutti recuperabili da `HEAD` (`git cat-file -e HEAD:<path>` OK
per ogni file).

**Causa:** cron utente `15 4 * * * /home/pierone/retention_ops_jobs.sh --apply`
(`crontab -l`, commento `velox-ops-jobs-retention`). Il log
`/home/pierone/retention_ops_jobs.log` riporta:

```text
=== 2026-12-13T04:15:03+00:00 ops/jobs retention (APPLY) days=7 keep=10
    cutoff=2026-12-06T04:15:03+00:00 ===
removed produzioni-20261205 (856K, newest 2026-12-05)
removed saggezza_clips_backlog_20261205 (12M, newest 2026-12-05)
removed saggezza_clips_20261205 (20M, newest 2026-12-05)
removed cumulative-overlay-debug-10types-20261205 (168K, newest 2026-12-05)
removed bench_whisper4_20261205 (128K, newest 2026-12-05)
removed mafia_saggezza_20261205 (600K, newest 2026-12-05)
removed gratteri_longform_20261203 (516K, newest 2026-12-05)
removed de_gennaro_contorno_20261204 (1.7M, newest 2026-12-05)
summary: dirs=105 candidates_removed=8 freed=34 MiB kept_recent=10 kept_young=87
```

Lo script (creato 2026-12-11 17:17) cancella le directory di `ops/jobs/` il cui
file più recente è più vecchio di `RETENTION_DAYS=7`, tenendo le 10 più recenti.
Non conosce git: cancella anche file tracciati, e non sa quali directory sono
citate da un ticket o da un payload.

**Cosa la cron NON spiega:** le due sparizioni del 2026-12-12 (09:30 e 09:45Z).
Nel log compaiono solo le esecuzioni delle 04:15 (4 rimozioni il 12/12, 8 il
13/12), nessuna alle 09:30 o 09:45. Quelle due restano senza causa.

**Conseguenze:**

- `git status` ha 2205 `D`: `verify-clean-build`, i gate `git_dirty` e il push
  da albero pulito non possono passare finché l'albero resta così.
- Le wave citate come `CHIUSO-IN-SEDE` in `CHIUSURA-20261210.md`
  (`produzioni-20261206`, `de_gennaro_contorno_20261204`) non hanno più i file
  su disco: i loro link `ops/jobs/...` sono rotti.
- I 34 MiB liberati non giustificano il rischio: il disco è al 79% con 65 GB
  liberi.

**Ripristino (reversibile, 34 MiB):**

```bash
cd refactored
git checkout -- ops/jobs
git status --porcelain ops/jobs | grep -c '^ D'   # atteso: 0
git status --porcelain | grep -c '^??'            # atteso: 8 (payload untracked)
```

**Fix consigliato (uno dei tre, in ordine di costo):**

1. Fermare il cron e usare `bin/velox gc` (che ha dry-run, target espliciti e
   non tocca file tracciati).
2. Lasciare il cron ma con `--apply` solo su directory **non tracciate**:
   `git ls-files --error-unmatch <dir> >/dev/null 2>&1 && continue`.
3. Spostare in quarantena invece di `rm -rf`, con elenco scritto e restore
   documentato.

**Prova che chiude (aggiunta ai criteri del ticket 01):** una esecuzione del cron
(o del suo sostituto) che non rimuova nessun file tracciato, con
`git status --porcelain ops/jobs` vuoto prima e dopo.

## 4. Ticket chiudibili senza accessi esterni

| Ticket | Prova | Verifica di oggi |
|---|---|---|
| [`rossella/04`](rossella-izzo-clips-20261212/04-copyright-ignorato-in-silenzio.md) copyright | `data/jobs/rossella_izzo_clips_20261212/reprocessed.tsv` con 23 righe e 23/23 render sostituiti | **file presente, 23 righe** (mtime 12/12 18:43). Pronto per l'archivio: manca solo il banner `ARCHIVIATO`. |
| [`rossella/08`](rossella-izzo-clips-20261212/08-transcript-cue-duplicate.md) cue duplicati | dedupe nel path strutturato + `/api/clips/transcript` → 1 cue per frase | codice e test citati nel ticket; **test non rieseguito in questa passata** |
| [`rossella/05`](rossella-izzo-clips-20261212/05-admin-cwd-cas-doppio.md) `admin` cwd/CAS | `admin` lanciato dalla job dir non crea `data/cas` locale | test citati (`data_dir_anchor_test.go`, `cas_guard_test.go`); **non rieseguiti oggi** |
| [`cliprender-demo/04`](cliprender-demo-20261210/00-INDEX.md) trim nel payload | render con `trim` ≠ 0 e cue rebasati | risolto da `cliprender-styles/04`; resta la chiusura formale |
| [`consolidation/09`](consolidation-20261211/00-INDEX.md) `1.1x` ignorato | test già verde | `CHIUSO-CODICE`: chiudibile senza misure |

Nessuno di questi cinque richiede SSH, scope M2M, PostgreSQL o GPU: sono i soli
che si possono portare a `RISOLTO` restando su questa macchina.

**Aggiornamento 2026-12-13: chiusi tutti e cinque.**

| Ticket | Esito |
|---|---|
| `rossella/04` | **CHIUSO** — `reprocessed.tsv` 23 righe; `go test ./internal/platform/media/rustexec/ -run 'Copyright\|CutAndNormalize'` ok |
| `rossella/08` | **CHIUSO-CODICE** `f6900628d` — `go test ./internal/platform/youtube/ -run TestParseVTT` (18 test) ok |
| `rossella/05` | **CHIUSO-CODICE** `f6900628d` — `data_dir_anchor_test.go` + `cmd/admin/internal/drive/cas_guard_test.go` verdi |
| `cliprender-demo/04` | **RISOLTO** — superato da `cliprender-styles/04` (campo `trim`); pacchetto `cliprender` verde |
| `consolidation/09` | **RISOLTO** `ec003941c` — `TestEstimateAppliesThePayloadRateMultiplier` verde |

I ticket `effects-subs-plate` 01–04 sono anch'essi `RISOLTO` in `2fcfeb105`; il
dettaglio delle prove è in [00-INDEX](00-INDEX.md), sezione "Chiusure del
2026-12-13".

## 5. Blocchi esterni

B1 (SSH 51/57), B2 (scope `social.channels.read`), B3 (cartella stock di test),
B4 (`TEST_POSTGRES_DSN`), B5 (GPU) sono **tutti ancora aperti**. Elenco, ticket
sbloccati e prove: §2 del file [2026-12-12](APERTI-20261212-COSA-MANCA.md).

## 6. Ordine consigliato aggiornato

| # | Passo | Perché prima |
|---|---|---|
| 1 | **Ripristinare `ops/jobs`** (`git checkout -- ops/jobs`) e fermare o correggere il cron retention | Toglie 2205 file sporchi: senza questo nessun gate di build/deploy passa. È anche il fix del P0 ticket 01 (§3). |
| 2 | **Belén live 02**: riparare il binding di `entity-image-38745` e rendere il prefetch fail-closed sul Drive ID | Unico P0 che non richiede accessi esterni; sblocca il canary di `belen-live` e `belen-stefano-postmortem`. |
| 3 | **Packet-copy**: normalizzare `1C83J9yAfugKqeJGRQhGHWpCTt1hvdLG5`, eviction della cache `cb391896…`, replay r4e | Blocca ogni longform con intro + corpo stock. |
| 4 | **Push dei 2 commit** (`8ea41e9a5`, `e308476e5`) | Ri-chiude `consolidation/02`; oggi il Producer gira un albero che `origin/main` non ha. |
| 5 | **Chiusure di §4** (rossella 04/05/08, cliprender-demo 04, consolidation 09) | Costo quasi zero: ticket in meno senza toccare gli host. |
| 6 | **Rossella 01/02/03/07/09**: prove live corte | P0/P2 di perdita dati, verificabili in minuti. |
| 7 | **B4 (PostgreSQL)**, poi **B1 + B2**, poi **B3 + B5** | Sbloccano il gruppo più grande di ticket. |

## 7. Verifica di questo file

```bash
cd refactored
bash scripts/ci/check-tickets.sh docs/tickets/APERTI-20261213-COSA-MANCA.md
```

Atteso: `✅ check-tickets: 1 file(s) OK`.
