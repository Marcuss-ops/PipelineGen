# 15 — [P0] Finestra video insufficiente dopo il TTS blocca i canarini

**Stato:** IMPLEMENTAZIONE LOCALE E REGRESSIONI VERIFICATE, ANCORA APERTO — i canary live dipendono dalla capability remota `video_source_certification.v1`. **Aggiornato il 2026-12-18.**
**Area:** generazione, binding delle scene, render localizzato e riuso del voiceover  
**Dipendenze:** [05 — Malanga 01](05-P1-consegna-malanga-01.md), [06 — Garlasco 06](06-P1-consegna-garlasco-only-06-canary.md), [10 — verifica post-deploy](10-P1-canary-post-deploy-e-misure-chiusura.md)

## Evidenza

Nel DB job, sui `script.generate` creati dopo le 19:00 UTC del 16/12,
tutti i 18 fallimenti osservati riportano
`LOCALIZED_RENDER_WINDOW_EXCEEDS_CLIP`. La somma delle durate di esecuzione
dei tentativi falliti è 673,1 minuti. I tentativi si sovrappongono, quindi
questa somma misura lavoro accumulato sui job, non tempo trascorso né
tempo GPU puro.

| Job | Scena | Richiesta render | Copertura |
|---|---|---:|---:|
| `job_1797452082015431418_4d2494df` — Garlasco 06 | `cap-06` | 16,0 s | 14,8 s |
| `job_1797452569305058031_41930f3f` — Garlasco 06, tentativo successivo | `cap-08` | 12,0 s | 11,6 s |
| `job_1797452109970187236_b6db9c23` — Malanga 01 | `cap-02` | 12,0 s | 11,2 s |
| `job_1797493375020595596_f2672d4a` — Crepet 03, voiceover riusato | `cap-03` | 8,0 s | 6,4 s |

`00938e996` aggiunge un controllo sulla durata misurata nella
[finalizzazione della generazione](../../../internal/capabilities/scripts/usecase/gencore/generation_finalize.go).
`536e2f5ff` corregge il fallback che attribuiva alla clip la durata della
scena su dati stimati. La presenza nel checkout va distinta dalla prova
nel binario attivo. Inoltre il renderer convalida anche il limite
effettivo della richiesta dopo l'allineamento, che può superare la
durata TTS grezza.

## Come completare

1. Per ogni scena del canarino, estrarre dal job e dagli artefatti
   durevoli lingua, audio nuovo o riusato, durata TTS misurata, window
   sorgente certificata e richiesta finale che arriva al renderer.
   Controllare sia `source_out_ms` sia `max_duration_ms` in
   [`localized_render_request.go`](../../../internal/app/wiring/localizedrender/localized_render_request.go).
   Usare la durata fisica o il limite della finestra nel catalogo come
   fonte. Verificare tutte le scene prima di reinviare.
2. Correggere per scena il deficit confermato con una clip o uno stock
   abbastanza lungo, uno split coerente con le finestre o una revisione
   del parlato. Se cambia il testo, rigenerare la voce interessata e
   rimisurarla. Conservare durata certificata, frame grid e sincronismo
   A/V nel piano. Un corretto riallineamento deve stare nella finestra
   effettivamente decodificabile.
3. Usare la medesima logica di costruzione e validazione della finestra
   prima di inviare lavoro alla GPU, anche per il
   [voiceover riusato](../../../internal/capabilities/scripts/runner_phase_voiceover_metrics.go).
   Verificare con un test di integrazione se la validazione di
   `00938e996` intercetta la richiesta effettiva prima del fan-out per
   entrambi i percorsi. Anticipare il controllo nel percorso che
   risulti scoperto. Restituire un errore deterministico con scena,
   asset, durata misurata, richiesta arrotondata e copertura.
4. Preparare una release attribuibile contenente almeno il gate di
   copertura e la correzione dei render unit. Dopo il drain, controllare
   `/health` con commit e `/ready` con parità GPU. Usare
   `VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh` sul payload
   corretto con `VELOX_REQUIRED_FIX` alla revisione che contiene la
   correzione. Il preflight certifica l'input prima del submit. La
   durata TTS effettiva si conferma quando esiste un audio misurato.
5. Avviare un solo Garlasco 06 con nuova chiave per il payload corretto e
   ack del fallimento motivato dalla modifica reale, se richiamato dal
   ledger. Registrare il job ID, attendere la consegna e chiudere i
   controlli del [ticket 10](10-P1-canary-post-deploy-e-misure-chiusura.md).
   Usare poi Malanga 01 come secondo canarino con un controllo
   esplicito delle clip condivise prima di misurare il riuso cache.

Da `refactored/`, dopo aver preparato il payload e drenato la coda, usare
la stessa chiave e lo stesso payload per preflight e submit. Impostare
`required_fix` alla revisione minima effettivamente necessaria al canarino
e usare il motivo del fallimento già risolto nel payload revisionato.

```bash
payload=ops/jobs/garlasco_clips_only_serie10_20261215/payloads/garlasco-only-06-garofano-modificato-pedali-stasi.generate.json
project=garlasco_only_06_garofano_modificato_pedali_stasi
key='NUOVA_CHIAVE_PER_IL_PAYLOAD_CORRETTO'
required_fix=536e2f5ff
reason='Finestre delle scene verificate contro copertura certificata dopo il TTS'
VELOX_REQUIRED_FIX="$required_fix" VELOX_PREFLIGHT_ONLY=1 \
  scripts/submit-and-poll.sh "$payload" "$project" "$key" 0 \
  --ack-previous-failure "$reason"
# Dopo exit 0 del preflight
VELOX_REQUIRED_FIX="$required_fix" \
  scripts/submit-and-poll.sh "$payload" "$project" "$key" 4200 \
  --ack-previous-failure "$reason"
```

## Prova di chiusura

- Test con dati di `cap-08` (12,0 s richiesti su 11,6 s disponibili)
  e `cap-02` (12,0 s su 11,2 s). L'errore deve precedere il dispatch
  GPU, anche con audio già sintetizzato. Coprire il caso conforme
  dopo split o binding più lungo e il fallback di durata non certificata.
- Garlasco 06 `SUCCEEDED` con `CERTIFIED_SUMMARY`, file Drive, durata
  audio/video certificata e nessuna scena fuori finestra. Ripetere la
  verifica su Malanga 01 prima di rilasciare i batch dipendenti.

## Evidenza verificata — 2026-12-18

**La "copertura" della tabella sopra era la stima TTS della scena, non la durata
fisica della clip.** Le quattro cifre coincidono esattamente con `parole / 150 wpm`:
37 parole → 14,8 s (cap-06), 29 parole → 11,6 s (cap-08), 28 parole → 11,2 s
(cap-02), 16 parole → 6,4 s (cap-03).

**Durata fisica certificata nel catalogo media** (`media_assets.duration_ms`,
`metadata_json.video_stream_duration_ms`, `video_fps`, query read-only su
`pipelinegen_media`):

| Scena | Clip | Parole | Stima TTS (vecchia "copertura") | Durata fisica catalogo | fps | Richiesta render |
|---|---|---:|---:|---:|---:|---:|
| Garlasco 06 `cap-06` | `yt_o7RqneY0p7Y_1202_1237_v1` | 37→34 | 14,8 s | **35,0 s** | 24/1 | 16,0 s |
| Garlasco 06 `cap-08` | `yt_0qYStIsqLOo_70_85_v1` | 29 | 11,6 s | **15,0 s** | 24/1 | 12,0 s |
| Malanga 01 `cap-02` | `yt_fJkLLRZiMhQ_440_464_v1` | 28 | 11,2 s | **24,0 s** | 24/1 | 12,0 s |
| Crepet 03 `cap-03` | `yt_fJkLLRZiMhQ_91_118_v1` | 16 | 6,4 s | **27,0 s** | 24/1 | 8,0 s |

Con `536e2f5ff` (la durata fisica della clip non ricade più sulla durata della
scena su finestre stimate) e `7b4514f5b` (propagazione di `SourceWindowEstimated`
attraverso i checkpoint) tutte e quattro le richieste stanno dentro la clip
fisica: **nessuno split o cambio clip necessario** per questi casi. Il payload
di Garlasco 06 ha già `cap-06` a 34 parole (`11c8ffa83`).

**Test di regressione aggiunti** (`internal/capabilities/scripts/renderunits/render_units_ticket15_test.go`):
- `TestTicket15CatalogPhysicalDurationCoversEveryFailedScene` — le 4 scene con le
  durate reali da catalogo: finestra ≤ copertura fisica, durata fisica = catalogo.
- `TestTicket15EstimatedWindowNeverExceedsPhysicalClip` — stima TTS più lunga
  della clip: finestra tagliata al fine fisico (15 s), nessuna richiesta di
  frame mancanti.
- `TestTicket15UnknownPhysicalDurationIsNeverTheTTSEstimate` — clip senza durata
  misurata: `LocalizedRenderClipFields` restituisce 0 e la finestra resta non
  risolta (misurata dall'adapter), mai la stima TTS (28 parole → 11,2 s).
- Verdi insieme ai test di `internal/app/wiring/localizedrender`
  (`LOCALIZED_RENDER_WINDOW_EXCEEDS_CLIP` su `source_out_ms` e `clip_duration_ms`)
  e di `internal/capabilities/scripts/usecase/gencore` (copertura voiceover).

**Residuo (ticket ancora aperto)**
- La prova di chiusura richiede un job reale `SUCCEEDED` (Garlasco 06, poi Malanga 01).
  Oggi il preflight di `garlasco_only_06` è rifiutato a monte:
  `FINAL_JOB_CAPABILITY_UNAVAILABLE: video_source_certification.v1`, perché il
  Master 51 risponde `GET /api/v1/jobs/capabilities` → `{"capabilities":[]}`.
  Bloccante lato server (RemoteMasterWorker 04), non lato Producer.

**Aggiornamento regressione cap-06/cap-08 — 2026-12-18:**
I valori 14,8 s e 11,6 s sono stime del parlato ricavate dalle parole, non
durate fisiche delle clip. Le durate fisiche da catalogo sono rispettivamente
35 s e 15 s, quindi le richieste da 16 s e 12 s sono valide. I test sono stati
corretti per fissare questa distinzione: le finestre stimate si risolvono dopo
il TTS misurato, restano vincolate alla durata fisica e vengono rifiutate solo
quando il TTS supera davvero la sorgente fisica. Le clip senza misura fisica
restano fail-closed. Questa è prova locale del guard, non prova di consegna.

## Checklist di completamento

- [x] Verificare le durate fisiche da catalogo per le quattro scene del ticket:
  cap-06 35 s, cap-08 15 s, cap-02 24 s, cap-03 27 s.
- [x] Coprire cap-06 richiesta 16 s e cap-08 richiesta 12 s con test usando i
  valori fisici, non le stime 14,8 s/11,6 s.
- [x] Risolvere la finestra stimata col TTS misurato, limitandola alla sorgente
  fisica; rifiutare deficit fisici reali e durata fisica non verificata.
- [x] Applicare il controllo post-TTS anche al batch, al voiceover riusato e al
  percorso streaming; il batch trattiene il fan-out render finché tutti i gate
  TTS non passano; `TestRunVoiceoverPhaseLateInvalidSceneSubmitsZeroLocalizedRenders`
  verifica che una scena finale invalida produca zero submit renderer e
  `TestApplySceneVoiceoversUsesSourceLanguageDurationForEstimatedWindow` fissa
  la durata scena sulla lingua sorgente.
- [x] Test mirati verdi e regressione completa: `go test ./internal/capabilities/scripts/... ./internal/capabilities/script/... ./internal/app/wiring/localizedrender/... -count=1`.
- [x] `git diff --check` completato senza errori.
- [ ] `make verify-agent`: fermato da `verify-no-secrets`/Gitleaks con 2
  rilevamenti della checkout; verifica complessiva non certificata.
- [ ] Verificare binario/release deployata, salute `/health` e parità `/ready`.
- [ ] Ottenere esito preflight dal Master con capability `video_source_certification.v1`.
- [ ] Eseguire un canary Garlasco 06 riuscito; quindi Malanga 01 e i controlli
  del ticket 10. Nessun job live è stato inviato in questa sessione.

**Prossimi passi:** completare prima la capability del Master e il preflight
readiness; quindi distribuire la revisione, attendere il drain, lanciare il
canary Garlasco 06 seguendo `scripts/submit-and-poll.sh`, verificare asset e
durate finali, ripetere su Malanga 01 e aggiornare i ticket 10/15 con ID dei job.
- Durata TTS effettivamente misurata e riuso voiceover: si confermano solo con
  audio reale nel job; il preflight certifica l'input, non la durata finale.
