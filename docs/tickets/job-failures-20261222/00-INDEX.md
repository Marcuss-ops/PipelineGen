# Wave job-failures — 21/22 dicembre 2026

**Aggiornato:** 2026-12-22 · **4 ticket aperti** · 2 P0 · 2 P1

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

| Ticket | Priorità | Causa osservata | Job |
|---|---|---|---:|
| [JF-01 · durata visiva non certificata classificata come provider](01-visual-source-duration-unverified.md) | P0 | `VISUAL_SOURCE_DURATION_UNVERIFIED` → `VOICEOVER_FAILED` → retry inutile | 6 |
| [JF-02 · frozen plan change classificato sconosciuto](02-frozen-plan-changed.md) | P0 | `frozen plan changed` → `ENQUEUE_FAILED` → retry su piano identico | 1 |
| [JF-03 · cancel remoto dell'owner non tipizzato](03-remote-owner-cancel.md) | P1 | `cancelled by job owner` → `PUBLISHING_DOCUMENTS_FAILED` → classe `unknown` | 3 |
| [JF-04 · griglia frame violate dopo il render](04-frame-grid-mismatch.md) | P1 | 336 frame richiesti su asset da 168 → classe `unknown` | 1 |

## Convenzione di verifica

Ogni ticket riporta job ID, timestamp UTC, progresso e messaggio troncato
senza segreti né URL firmati. Le cause sono ricavate da `jobs.error` e da
`internal/capabilities/scripts/{runner_retry.go,jobs/failure_class.go}`.
La chiusura richiede: codice stabile, classe deterministica, test di
regressione e assenza di retry identici in un job reale. Per verificare i
link: `bash scripts/ci/check-tickets.sh docs/tickets/00-INDEX.md docs/tickets/job-failures-20261222`.
