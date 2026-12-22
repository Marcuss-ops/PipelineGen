# Wave job-failures — 21/22 dicembre 2026

**Aggiornato:** 2026-12-22 · **4 ticket** · 3 RISOLTI · 1 PARZIALE · 2 P0 · 2 P1

[Indice generale](../00-INDEX.md) · [Script Generate 20/12](../script-generate-20261220/00-INDEX.md)

Questa wave nasce dallo sweep dei job non terminali del database
`data/jobs/jobs.db.sqlite` (`created_at >= 2026-12-21`). La creazione dei
ticket non modifica la coda, non rilancia job e non certifica video.

## Inventario dei 41 esiti non terminali

| Tipo | Esito | Numero | Stato della diagnosi |
|---|---|---:|---|
| `asset.text.materialize` | FAILED | 10 | Canary del 21/12, poi riusciti con chiave identica; rientrano nella chiusura Rai/Garlasco. |
| `youtube_clip.extract` | FAILED | 2 | Canary Garlasco/Ballando, risolti e documentati in `ops/jobs/rai_garlasco_20261221/CANARY-RESOLUTION.md` e nei `attempts.jsonl` dei batch. |
| `youtube_clip.extract` | CANCELLED | 1 | Job in `delivery_pending` (3 Drive + 3 indice) annullato a distanza di 68 s da un identico job riuscito; coperto da SG-14 e dal ticket outbox. |
| `script.generate` | FAILED | 15 | 4 cause già note, 4 cause nuove in questa wave. |
| `script.generate` | CANCELLED | 13 | 7 con `NO_ERROR_CODE` mentre il run era ancora `RUNNING` (SG-11), 1 `delivery_pending`, 5 senza motivo. |

In parallelo era presente 1 `script.generate` `RUNNING` (`job_1797930283952385637_1c5983a1`, 09:04Z), lasciato intatto.

## Già coperto da ticket esistenti (non duplicato qui)

- [SG-11 · errori deterministici](../script-generate-20261220/11-errori-terminali.md):
  7 job annullati con `NO_ERROR_CODE`/`UNKNOWN_STAGE` a progresso 70–85%.
  L'evidenza del 21–22/12 è stata aggiunta al ticket.
- [SG-41 · contatore `render N/5`](../script-generate-20261220/41-render-progress-denominator.md):
  `job_1797926967692216037_02c70028` mostra `render 169/5` prima
  dell'annullamento delle 08:55Z. Aggiunto al ticket.
- [SG-47 · epilogo e recupero v23](../script-generate-20261220/47-epilogo-local-code-and-recovery-playbook.md):
  il fallimento `has no certified rendered clip for language "it"` sui job
  `fb44202e` e `40d172b2` è la stessa causa A/C già descritta.
- [incident 15 · sottotitoli senza cue](../../tickets/incident-2026-12-09/15-sottotitoli-senza-cue-falso-verde.md):
  `job_1797873395238212255_10181100` (`LOCALIZED_RENDER_FAILED`) è già
  classificato `deterministic_contract` da `failure_class.go`; resta il
  difetto di preflight, non la classificazione.
- [Risoluzione 2026-12-16 · outbox/Drive](../risoluzione-20261216/00-INDEX.md):
  il job `job_1797865358835456486_dc5b93a2` era in attesa dell'outbox di
  consegna quando è stato annullato.

## Ticket nuovi

| Ticket | Priorità | Stato | Causa osservata | Job |
|---|---|---|---|---:|
| [JF-01 · durata visiva non certificata classificata come provider](01-visual-source-duration-unverified.md) | P0 | RISOLTO | `VISUAL_SOURCE_DURATION_UNVERIFIED` → `VOICEOVER_FAILED` → retry inutile | 6 |
| [JF-02 · frozen plan change classificato sconosciuto](02-frozen-plan-changed.md) | P0 | RISOLTO | `frozen plan changed` → `ENQUEUE_FAILED` → retry su piano identico | 1 |
| [JF-03 · cancel remoto dell'owner non tipizzato](03-remote-owner-cancel.md) | P1 | PARZIALE | `cancelled by job owner` → `PUBLISHING_DOCUMENTS_FAILED` → classe `unknown` | 3 |
| [JF-04 · griglia frame violate dopo il render](04-frame-grid-mismatch.md) | P1 | RISOLTO | 336 frame richiesti su asset da 168 → classe `unknown` | 1 |

## Stato implementativo del 22/12

- **JF-01 — RISOLTO.** Errore typed `ErrVisualSourceDurationUnverified`, codice
  `VISUAL_SOURCE_DURATION_UNVERIFIED`, classe deterministica e certificazione
  pre-TTS in `visual_source_preflight.go`. Replay dei sei job con le identità
  scene/clip esatte; zero nuove chiamate TTS/render per sorgente non certificabile.
- **JF-02 — RISOLTO.** `errDAGJoinBinding` ora è typed con codice
  `FROZEN_PLAN_CHANGED`; la ricevuta può completare al massimo una volta
  dopo il freeze solo con SHA e `RenderJobID` identici. Ogni mutazione
  successiva resta fail-closed.
- **JF-03 — PARZIALE.** Producer: `REMOTE_JOB_CANCELLED`, outcome strutturato
  (`cancel_reason/source/by/at`) e run padre terminale senza rotazione di
  chiave. Resta esterna al repository la prova live sul Master 51 richiesta
  dal ticket 06 del postmortem.
- **JF-04 — RISOLTO.** `ErrFinalJobFrameGridMismatch`, codice
  `SOURCE_FRAME_GRID_MISMATCH`, validazione locale del piano final_job e
  replay offline del messaggio V28 esatto con lo SHA del DB.

I codici sono ora emessi da `runner_stable_failures.go`, derivati in
`runner_retry.go` e classificati in `jobs/failure_class.go`. I test di regressione
sono elencati nei singoli ticket; la verifica canonicale resta `make verify-main`.

**Aggiornamento cross-wave (22/12):** i test mirati di questa wave restano
verdi. `make verify-main` non è ancora verde perché `verify-architecture`
è cresciuto per modifiche concorrenti non legate a JF-01…04
(`media_identity_no_location_budget_grown` 164 → 165 e `warning_budget`
195/31). La wave [clip-persistence](../clip-persistence-20261222/00-INDEX.md)
ha 13 ticket `IMPLEMENTATI` e CP-14 `PARZIALE`; restano trace isolata,
canary reale e prove operative. Nessun job chiuso è stato toccato.

## Convenzione di verifica

Ogni ticket riporta job ID, timestamp UTC, progresso e messaggio troncato
senza segreti né URL firmati. Le cause sono ricavate da `jobs.error` e da
`internal/capabilities/scripts/{runner_retry.go,jobs/failure_class.go}`.
La chiusura richiede: codice stabile, classe deterministica, test di
regressione e assenza di retry identici in un job reale. Per verificare i
link: `bash scripts/ci/check-tickets.sh docs/tickets/00-INDEX.md docs/tickets/job-failures-20261222`.

---

## Verifica chiusura — 22/12 16:20 UTC

- **4 ticket:** JF-01/02/04 dichiarati `RISOLTO`, JF-03 `PARZIALE`.
- **Regola di chiusura:** codice stabile + classe deterministica + test di regressione + **assenza di retry identici in un job reale**.
- **Disponibile:** test mirati verdi; codice nel commit `3dc96533b`; `FROZEN_PLAN_CHANGED` compare una volta il 22/12 con `ENQUEUE_FAILED`.
- **Manca:** deploy ≥ `3dc96533b` (`/health` ancora a `77ee35eeb`, servizio avviato 07:58Z), job ID reali e conteggi retry. `SOURCE_FRAME_GRID_MISMATCH` e `REMOTE_JOB_CANCELLED` hanno 0 eventi dal 22/12.
- **Verdetto:** JF-01/02/04 = codice pronto, chiusura live pending; JF-03 resta `PARZIALE`. Vedi la sezione aggiunta in ciascun ticket.

## Aggiornamento live — 22/12 19:50 UTC

- Deploy `c3d320e6e` attivo (`/health` ok, `git_dirty=false`, `/ready` 200) e contenente i fix JF.
- Job reale `job_1797966384286149173_4350216e`: `retry_count=0`, nessun retry identico, nessun errore terminale registrato (`error=""`). Soddisfa la sola condizione “zero retry identici”, ma non le altre.
- Il job è stato cancellato dopo ~43 minuti di attesa del final job senza ricevuta; non dimostra le classi deterministiche JF-01/02/03/04. **Nessun ticket JF promosso a RISOLTO.**
