# Postmortem Belén/Stefano — 2026-12-11

**Data:** 2026-12-11
**Sessione analizzata:** `codex-session-01a25fe4-a127-73e2-918f-e91025f981cc.md`
(2026-12-10, 12:30–22:12 UTC)
**Ambito:** `refactored` (Producer 77), `VeloxEditiingg` (Master 51 / Worker 57),
`BrainRust`, `Chronon3d`, operatività multi-agente sullo stesso host.
**Obiettivo:** ogni problema osservato ha un ticket con causa, prova, procedura
completa, verifica e criterio di chiusura. Nessun ticket si chiude con un
commit: serve la prova live nel ticket.

## Esito verificato

Per consegnare **3 video** (36:38, 37:07, 33:21) sono stati lanciati **65 job
`script.generate`** della wave `produzioni-20261210`:

| Stato | Job |
|---|---:|
| `CANCELLED` | 28 |
| `FAILED` | 28 |
| `SUCCEEDED` | 9 |

Query usata (DB del Producer):

```sql
SELECT j.status, COUNT(*)
FROM jobs j JOIN job_payloads p ON p.job_id = j.id
WHERE j.video_name LIKE 'belen-stefano-%'
GROUP BY j.status;
```

I 28 `CANCELLED` includono **18** `job deferred: script longform lane busy`
(corsia longform singola), **1** worker shutdown, **1** Ollama irraggiungibile
e **8** run terminali propagate come `CANCELLED` dal Master con errore vuoto o
`context canceled`. I 28 `FAILED` includono 3 `range offset no longer valid`,
3 `SOURCE_CERTIFICATION_INCOMPATIBLE` (`timestamp_origin 0.021`), 3 conflitti
di identità `04fc1e33…`, 3 `final_job preflight` a zero entity-image, 3
`stock binding index does not match scene position`, 1 zero image overlays e
2 remote `CANCELLED` muti.

## Ticket della wave

| # | Problema | Priorità | Stato | Prova che chiude |
|---|---|---|---|---|
| [01](01-stock-pts-videofacts.md) | PTS iniziale ≠ 0 e VideoFacts assenti sui clip stock | **P0** | `CHIUSO-CODICE/TEST`: PTS/known corretti e `ClipCertifier` prima di hash/upload/commit; backfill live aperto | 255 clip certificate; 0 `timestamp_origin`; backfill misurato |
| [02](02-ingest-parallelo-drive-id.md) | Basename duplicati nell'ingest parallelo e clip troncate | **P0** | `CHIUSO-CODICE/TEST`: test drive verdi; prova live non eseguita | due run parallele senza collisioni; 3 clip ripristinate |
| [03](03-drive-identity-duplicati.md) | Righe duplicate PG, `ORDER BY created_at`, cache Master senza SHA | **P0** | `CHIUSO-CODICE/TEST`: test drive verdi; 4 locator bloccati dal DB | 0 locator ambigui; cache Master legata allo SHA |
| [04](04-durata-stream-vs-container.md) | Durata container usata al posto dello stream video | **P0** | `CHIUSO-CODICE/TEST`: test durata/reconcile verdi; re-index/deploy aperti | clip 3.333 ms; nessun `source_range_out_of_bounds` |
| [05](05-master-fail-fast-contratto.md) | Il Master va in loop su contratto invalido invece di fallire | **P0** | `RISOLTO-CODICE` integrato in `integration/20261211`; deploy aperto | job `FAILED` in <1 s con errore esatto |
| [06](06-master-cancel-tipizzato.md) | `CANCELLED` muto e riconciliazione lenta | **P1** | `RISOLTO-CODICE` integrato in `integration/20261211`; deploy aperto | `cancel_reason/source`; riconciliazione nello stesso tick |
| [07](07-streaming-ordinal-scene.md) | `bodyOrdinal` fuori ordine con streaming | **P1** | `CHIUSO-CODICE/TEST`: test ordinal verdi; verifica live aperta | 5 run con `concurrency=3` senza `index mismatch` |
| [08](08-preflight-immagini-anticipato.md) | Immagini/entity richieste ma zero asset verificati | **P0** | `CHIUSO-CODICE/TEST`: gate statico al submit + `PreTTSImageGate` sui run `required`; copertura "ritratto verificato" resta al gate finale | submit rifiutato prima di LLM/TTS |
| [09](09-contesa-multi-agente.md) | Deploy/build/restart concorrenti uccidono i run | **P0** | `CHIUSO-CODICE/TEST`: selftest 11/11 verdi; drill live aperto | lock unico e `running_jobs=0` prima del restart |
| [10](10-cli-disco-drift.md) | CLI senza env, GC bloccato, drift del poller | **P1** | `CHIUSO-CODICE/TEST`: env loader, GC marker, disk guard e `admin doctor` verdi; GC live aperto | preflight CLI, GC osservato, drift esplicito |
| [11](11-calibrazione-parole-durata.md) | Parole ↔ durata audio non calibrate prima del TTS | **P1** | `CHIUSO-CODICE/TEST`: profili WPS/stima verdi; confronto live aperto | stima pre-TTS entro ±10%; nessun run da 52 min |
| [12](12-getfilemeta-seriale.md) | `GetFileMeta` seriale aggiunge ~40 s/job | **P0** | `CHIUSO-CODICE/TEST`: test verdi; misura live aperta | `handoff_resolve_ms` < 5 s su 113 file |
| [13](13-worktree-allineamento-velox.md) | 20 worktree aperti e VeloxEditiingg ahead 6/behind 67 | **P0** | `PARZIALE`: worktree ridotti a 1; Velox ora su `integration/20261211` allineato a `origin/main`; restano 2 file di fix non committati | worktree ≤ 3; branch allineato e deployato |
| [14](14-guardrail-processo-batch.md) | Errori di processo che hanno moltiplicato le ore | **P1** | `APERTO`: checklist pronta, non applicata a una nuova wave | checklist applicata alla prossima wave |

## Mappa delle cause

| Voce dell'analisi | Ticket |
|---|---|
| A1 stock PTS/VideoFacts | 01 |
| A2 race nomi file | 02 |
| A3 righe duplicate + cache SHA | 03 |
| A4 durata container vs stream | 04 |
| A5 loop + CANCELLED muto | 05, 06 |
| A6 ordinal fuori ordine | 07 |
| A7 preflight immagini | 08 |
| A8 contesa multi-agente | 09 |
| A9 CLI/disco/drift | 10 |
| A10 calibrazione parole/durata | 11 |
| B1 diagnosi al contrario | 04 §5 |
| B2 re-index incompleto | 04 §4 |
| B3 prompt “poco stock” frainteso | 14 |
| B4 guerra di deploy | 09 |
| B5 `GetFileMeta` seriale | 12 |
| B6 batch da 3 job su lane singola | 14 |
| C1 binario live vecchio | 13 |
| C2 +40 s `GetFileMeta` | 12 |
| C3 asset legacy bloccati | 01, 03 |
| C4 worktree + Velox dietro | 13 |
| C5 nessun guardrail concorrenza | 09 |

## Già committato, non ancora distribuito

| Commit | Cosa copre | Ticket |
|---|---|---|
| `d177b02c1` | durata dallo stream, isolamento per Drive ID, upload in place, ordinamento canonico, clamp delle durate | 01, 02, 03, 04 |
| `6738fb956` | prewarm cache-only a t=0, split `PREPARE` con fallback | 12 (contesto), 09 |
| `f92d4ac3a` | epoch del renderer, `execution.force` | 07 (contesto) |
| `e3eed6f3c` | ordinal deterministico delle scene | 07 |

Il Producer live è ancora `73329a0e0` (build 2026-12-10 20:58Z): **nessuno** dei
fix del 2026-12-11 è in esecuzione. VeloxEditiingg è `ahead 6, behind 52`
rispetto a `origin/main` (`0b1a0356`).

## Ordine di esecuzione consigliato

1. **12** — togliere il `GetFileMeta` seriale: è il guadagno immediato e non
   dipende da un deploy remoto.
2. **04** — re-index delle clip troncate e deploy del Producer: sblocca il
   render Belén/Stefano.
3. **05, 06** — fail-fast e cancel tipizzato sul Master: eliminano i loop da
   50 minuti e i `CANCELLED` muti.
4. **03, 01** — chiudere i 4 locator residui e il backfill PTS.
5. **02, 07, 08** — verifica live delle correzioni già committate.
6. **09, 10, 13** — guardrail operativi, igiene e allineamento repository.
7. **11, 14** — calibrazione e checklist per la prossima wave.

## Chiusura verificata

Il dettaglio dei comandi, delle prove e dei blocchi residui è in
[`CHIUSURA-20261211.md`](CHIUSURA-20261211.md). La checklist riutilizzabile per
la prossima wave è in [`WAVE-CHECKLIST.md`](WAVE-CHECKLIST.md).

## Regola di chiusura

Un ticket passa a `RISOLTO` solo quando la sezione **Verifica** è stata
eseguita e l'output è incollato nel ticket. Un fix solo committato resta
`CHIUSO-CODICE`; se richiede deploy, resta `APERTO` finché `/ready` non
riporta lo SHA distribuito.
