# Stato Implementazione — Ticket Strutturali 01–08 (2026-12-03)

**Scopo:** chiudere ogni criterio di accettazione raggiungibile in questo
workspace e distinguerlo esplicitamente da quelli che richiedono Master 51,
worker remoti o un job longform reale.

---

## 1. Verifiche eseguite

| Comando | Esito |
|---|---|
| `cd refactored && go build ./...` | **exit 0** |
| `cd refactored && make verify-main` | **exit 0** (`verify-main passed`; dead-code ratchet, secrets e architecture verdi) |
| `go test ./internal/platform/media/finaljob/ ./internal/kernel/script/... ./internal/capabilities/scripts/finaljob/` | **exit 0** |
| `go test ./internal/capabilities/scripts/ ./internal/capabilities/scripts/usecase/gencore/ ./internal/capabilities/scripts/overlayplan/ ./internal/capabilities/scripts/editorialgate/ ./internal/app/modules/script/ ./internal/app/modules/voiceover/ ./internal/platform/media/finaljob/` | **exit 0** |
| `cd RenderingGen/renderinggen && go test ./internal/media/... ./internal/processor/...` | **exit 0** |
| `cd RenderingGen/objectstore && go test ./...`; `cd queue && go test ./cmd/artifact-keys/` | **exit 0** |
| `git diff --check` | **exit 0** |

---

## 2. Esito per ticket

### 01 — Zero ricodifica clip.render → final job
**Implementato:** negoziazione dell'`avcC` per handoff (`identity.go`), identità
propagata a ogni finestra, fallback dell'intero piano alla lane canonica quando
una finestra non è copiabile (`ErrFragmentNotCopyable`), chiave di cache e
prepared-ref che includono l'identità, figli chunk già video-only
(`MapClipPlanToOverlayPlanVideoOnly`, `VELOX_OVERLAY_VIDEO_ONLY_V3`).

**Test:** `TestFinalJobCertificateIsRelativeToTheHandoffIdentity`,
`TestFinalJobExactFragmentAcceptsTheVideoOnlyLane`,
`TestFinalJobNegotiatesTheSingleCopyableSourceIdentity`,
`TestFinalJobNegotiationFallsBackToTheCanonicalIdentity`,
`TestFinalJobPreparedRefCarriesTheNegotiatedIdentity`,
`TestFinalJobCopyMissReasonNamesTheBlocker`.

**Non locale:** `segment_prep.encode == 0` e `split_prepare_ms < 5s` su un
longform reale; richiedono il job di produzione.

### 02 — Finestra frame limitata per i tappeti narrati
**Implementato:** `MaxDurationMS` propagato da runner/voiceover worker al
servizio di localizzazione, `boundedRenderDurationMS` applica la durata sigillata
e non estende mai la sorgente; la durata entra nella revisione/fingerprint del
piano.

**Implementato (coalescing multi-scena):** `localizedRenderCoalescer` fonde le
richieste narrative della stessa clip, lingua e spec senza sottotitoli in un solo
render alla finestra massima (`clip + lang + overlay_spec_without_duration`),
unendo le richieste in volo più corte e riusando un artefatto completato che
copre la finestra richiesta. Il fan-out consegna l'artefatto certificato a ogni
scena con il proprio `SceneID`/`SceneIndex`, quindi ogni scena mantiene il suo
prodotto video nel run; un burn-in ASS, una clip fixed-media o un'unità ripresa
dall'upload non vengono mai coalesciati.

**Test:** `render_window_test.go`, `render_duration_bound_test.go`,
`runner_localized_render_coalesce_test.go`.

**Non locale:** riduzione ≥ 35% del tempo GPU `RENDERING_VIDEO`, misurabile solo
sul job longform.

### 03 — Closed GOP su clip brevi e retry non mascherati
**Implementato:** la sonda GOP certifica il prefisso esatto di una clip corta
(`1..96` frame) e rifiuta scene-cut o boundary mancanti; un fallimento
deterministico del profilo canonico è permanente; `resumableRender` riusa
`result.mp4` + receipt di un attempt precedente invece di reinviare lo stesso
`JobID` a Chronon.

**Test:** casi esatti **24/48/96/120 frame** più scene-cut a 30, boundary 48
mancante, clip lunga incompleta; `TestResumableRenderRequiresPriorArtifactAndReceipt`.

### 04 — TTS breaker, backoff e checkpoint pre-TTS
**Implementato:** solo errori infrastrutturali incrementano il breaker; `422` e
`context.Canceled` non lo aprono; il fallback whole-scene non parte con contesto
scaduto; `ErrTTSCircuitBreakerOpen` porta il cooldown residuo e il retry lo
attende; i testi validati sono salvati nel run prima di `scene_ready_wait`; il
preflight segnala `kind: "clip"` senza `no_voiceover` né testo esplicito.

**Test:** `TestRetryableTTSProvider_ContentErrorsNeverOpenBreaker`,
`TestTTSCircuitBreakerOpenCarriesRemainingCooldown`,
`TestChunkedTTSProviderDoesNotFallBackOnCanceledContext`,
`TestPreTTSSceneTextSnapshotReusesTextsOnRetry`,
`TestSemanticErrorsRejectsUndeclaredClipVoiceover`.

**Non locale:** prova end-to-end “attempt 2 = 0 chiamate Ollama”; il checkpoint è
unit-testato ma richiede una run reale per la prova di integrazione.

### 05 — Durata fixed-media e preflight
**Implementato:** `FixedPlayback.SourceOutMS` resta `0` (sentinel intera clip)
quando il chiamante non dichiara `duration_ms`; una durata senza provenienza non
diventa `ProviderDuration`; il preflight rifiuta un trim esplicito oltre la
durata certificata prima di LLM/TTS/render.

**Test:** `TestFixedMediaUnprovenancedDurationCannotExceedPhysicalSource`,
`TestApplySegmentNoVoiceoverScenesDefersUnprovenancedClipDuration`,
`TestPreflightRejectsOutOfRangeNoVoiceoverSegmentDuration`.

### 06 — Word budget SSOT, repair bidirezionale, required facts
**Implementato:** `min_words`/`max_words` espliciti sono hard bounds; il ramo
`clipOnlySegments` non applica più `Target*2` e controlla anche il minimo; un
unico contatore parole; repair **anche in compressione** (nuovo port
`SceneTextBoundsRepairer`, brief dedicato, selezione del candidato per distanza
dal range); prompt gencore specifico per il superamento del massimo;
`required_facts` verificati case-insensitive prima del TTS.

**Test:** `TestValidateSegmentTexts_ClipIntroExplicitRangeIsHard`,
`TestValidateSegmentTexts_EpilogueExplicitMinimumIsHard`,
`TestValidateSegmentTexts_RequiredFactsMustAppear`,
`TestRepairShortClipScenesCompressesOverMaximum`,
`TestRepairShortClipScenesCompressesWithLegacyRepairPort`,
`TestSegmentRepairSuffixCompressesOverExplicitMaximum`.

### 07 — Master 51: consegna diretta, auth, DB, CAS
**Implementato (lato Producer 77):** `folder_id`, `subfolder_name` e `filename`
nel delivery plan; nome file canonico condiviso con il manifest; credenziale
M2M proprietaria del job per `HEAD`/`GET artifact` con fallback admin esplicito;
`401` trattato come terminale, non come “range non supportato”.
Secondo il ticket, i Passi 1 (consegna diretta per-job) e 2 (auth `HEAD`/`Range`)
sono già stati **certificati live il 2026-12-03**; i test locali qui sopra sono la
regressione di quel contratto.

**Test:** `TestAttachFinalJobDriveDeliveryPlanPinsPerJobFolder`,
`TestArtifactCredentialPrefersTheJobM2MToken`,
`TestProbeArtifactTreats401AsTerminal`,
`TestFinalVideoFilenameSanitizesAndExtends`,
`TestDeliveryPlanEntryKeepsLegacyWireShape`.

**Passo 3 (reconciler `storage_provider=local`) implementato e certificato live
il 2026-12-03:** package `DataServer/internal/assetreconcile` + comando
`velox-admin reconcile-local-storage` (dry-run di default, `--apply` esplicito,
audit per asset) e probe read-only nel supervisor Master. Dry-run sulla copia del
DB: 9.041 finding (8.362 `ephemeral_missing_file`, 679 `external_missing_file`);
apply in produzione: 0 righe `READY/local` residue, 8.362 `DELETED`, 679
`QUARANTINED`, 9.041 audit, replay `scanned=0`. Patch:
`patches/0001-master51-asset-storage-reconciler.patch`. La `CHECK` live ammette
solo `DELETED`/`QUARANTINED`, quindi `EXPIRED/PURGED/REMOTE_ONLY/DEFERRED` del
ticket sono mappati su quegli stati persistenti. Codice non committato nel repo
Master (assente dal workspace).

**Passo 4 (placement cache-aware) implementato in codice il 2026-12-03:**
normalizzazione dei prefissi delle identità CAS (`sha256:` del worker vs digest
nudo o Drive id del piano, con preferenza al digest verificato) e scoring per
frazione degli input già locali; il dispatcher lascia il
task READY quando un altro worker eleggibile è strettamente più caldo; pin
automatico `PREPARE → FINALIZE` persistito con
`_placement_pin_origin=prepare_finalize`, con fallback fail-open se il worker
pinnato non è più in grado di eseguire il task (session/ready/drain/executor/slot).
Patch `patches/0002-master51-cache-aware-placement.patch`; test verdi su
`internal/placement`, `internal/store`, `internal/handlers/server/pipeline`
(FINALIZE) e `internal/grpcserver`. Non deployato: il repo Master non è
raggiungibile dal workspace. Baseline pre-fix: CAS aggregato 7 giorni 64,4%
(9.422/14.636), 0–21% sulle run sequenziali Totti/Ilary, un solo worker connesso,
nessun executor FINALIZE negli ultimi 7 giorni. `worker_timing` completo e cancel
gRPC restano non implementati; `CAS reuse ≥ 95%` non è ancora misurato live.

### 08 — Audio, auto-repair editoriale, retention, verify-main
**Area A (BGM):** `mix_policy: voiceover_only` non inietta BGM né ducking, salvo
BGM esplicita nel payload.
**Area B (auto-repair):** nuovo `RepairOverlayPlanGaps`, eseguito prima di
`editorialgate.Evaluate` solo in policy `strict`. Riempie ogni intervallo
scoperto > 25s con still verificati e non usati della scena (pool
`SceneImageCandidates`), oppure replica uno still già certificato del piano se il
pool è esaurito; il piano viene rivalidato e il fingerprint/righi di render
rimessi. Il report espone `auto_repaired_gaps`; senza candidati il gate resta
fail-closed.
**Area C (RG-AUD-10):** export riferimenti atomico con `.prev`, età massima
configurabile, sweeper che salta il ciclo e segnala la staleness; unit systemd
`renderinggen-artifact-keys.service/.timer`.
**Area D:** `make verify-main` verde.

**Test:** `TestApplyEditingAssetPolicyKeepsVoiceoverOnlySingleLayer`,
`TestApplyEditingAssetPolicyKeepsExplicitBGMonVoiceoverOnly`,
`TestRepairOverlayPlanGapsFillsWithVerifiedUnusedStills`,
`TestRepairOverlayPlanGapsFailsClosedWithoutCandidates`,
retention/GC e artifact-keys in `RenderingGen`.

**Limiti dichiarati:** la compilazione audio di 20 minuti sotto 5s non è stata
misurata in questo workspace (dipende dal binario `pipelinegen-muscles` e da un
asset reale); il repair a frase di fallback **non è implementato** — se non
restano immagini verificabili, il gate fallisce chiuso come previsto. La prova
live del gap repair su un payload reale resta da eseguire.

---

## 3. Criteri non raggiungibili in questo workspace

1. Job longform reali su Master 51 / worker remoto (ticket 01, 02, 07).
2. Modifiche al repository `Marcuss-ops/VeloxEditiingg`: `worker_timing` e cancel
   gRPC (ticket 07). Il reconciler DB del Passo 3 è stato implementato e applicato
   live il 2026-12-03 (patch archiviata); il placement cache-aware del Passo 4 è
   implementato in codice con patch e test (0002), ma nessuno dei due è ancora
   committato/deployato nel repo Master.
3. Misure di wall-clock/GPU (`split_prepare_ms`, `RENDERING_VIDEO`, audio
   compile) che richiedono l'ambiente di produzione.
4. Prova end-to-end “0 chiamate Gemma” al secondo attempt (ticket 04).

Nessuno di questi criteri è stato dichiarato superato: sono elencati come
verifica live pendente, non come risultato.
