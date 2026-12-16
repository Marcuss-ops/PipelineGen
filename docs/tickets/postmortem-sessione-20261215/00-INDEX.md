# Postmortem completo sessione Codex — 15 dicembre 2026

**Fonte analizzata:** `codex-session-01a2756f-930b-7c51-8eb8-f7ef31a0ef74.md` (85.321 righe, inclusi i richiami alla sessione `codex-session-01a27353-bd6a-7803-ab6a-d43af9d40816.md`), stato reale del repository `refactored/` (`main` a `ff9d63a7e`, dirty) e worktree isolato `PipelineGenRelease` (`codex/garlasco-canary-release2` a `0067bc223`).
**Data:** 2026-12-15
**Obiettivo:** catalogare **ogni singolo problema** incontrato nella sessione, spiegare **per filo e per segno** come risolverlo completamente e distinguere in modo netto cosa si chiude con una patch locale da cosa richiede un **cambiamento strutturale**.

**Wave collegate:**
- [`../garlasco-longform-20261214/00-INDEX.md`](../garlasco-longform-20261214/00-INDEX.md) (14+3 ticket originari del 14/12)
- [`../garlasco-risoluzione-20261215/00-INDEX.md`](../garlasco-risoluzione-20261215/00-INDEX.md) (ticket operativi 01–14 della sessione del 15/12; il ticket 15 è rimasto nel worktree separato `PipelineGenRelease`)

---

## Mappa completa dei 13 problemi

| # | Ticket | Problema | Priorità | Stato attuale | Cambiamento strutturale? |
| --- | --- | --- | --- | --- | --- |
| 01 | [Gate `cmd/archcheck` rosso su `origin/main` (`pkg_size`)](01-archcheck-pkg-size-baseline-blocco-rilascio.md) | 4 package sforano `max_loc` già su `origin/main`; `make verify-main` e `pre-push` bloccano ogni rilascio | **P0** | APERTO (blocco attivo) | **SÌ (obbligatorio)** |
| 02 | [Proiezione `ResolvedScenes` obsoleta in `FinalJobAudioInput`](02-finaljob-resolved-scenes-doppia-proiezione.md) | Canarino fallisce in `COMPILING_AUDIO` (`intro-clip-01 clip audio asset is missing`) dopo 50/50 render | **P0** | PATCHATO E TESTATO IN LOCALE; canarino non ancora rilasciato; proiezione mutabile ancora da rimuovere | **SÌ (consigliato)** |
| 03 | [Voce/pitch TTS non certificata sui byte e riuso asimmetrico](03-voce-pitch-tts-provenienza-byte-e-cache.md) | Cambio percepito di narratore/pitch; resume bypassa fingerprint; master non lega SHA byte TTS; `force_refresh` globale | **P0** | PARZIALE (manca certificazione live byte) | **SÌ (obbligatorio)** |
| 04 | [Epilogo 724s legato a clip da 62s fallito al 98%](04-epilogo-durata-oltre-sorgente-e-copertura-visiva.md) | 50/51 render sprecati; preflight non intercetta `estimated_tts > source_duration_ms` | **P0** | APERTO nel codice (aggirato via stock nel payload) | **SÌ (obbligatorio)** |
| 05 | [Onboarding stock rotto, CLI senza Postgres media e pool Drive misti](05-onboarding-stock-committer-e-pool-misti.md) | `onboard-folder` fallisce su 240/240 file (`canonical AssetCommitter is required`); 216/240 file non assembly-ready richiedono sovrascrittura in-place | **P0** | PARZIALE (patch CLI non rilasciata; pool misto aperto) | **SÌ (obbligatorio)** |
| 06 | [`final_job` V2: 2–3 frame mancanti in coda](06-finaljob-frame-mancanti-coda-quantizzazione.md) | `segment-0091 needs 2/3 more frames but source has no spare frames` all'85% | **P0** | APERTO (solo diagnostica aggiunta) | **SÌ (obbligatorio)** |
| 07 | [Violazione `percheck_media_identity_no_location_fields`](07-media-identity-vs-location-debito-architetturale.md) | `RenderArtifact.LocalPath` ha rotto il ratchet (250→251); 250 struct mescolano identità e path | **P1** | PATCHATO (regressione rimossa; `RenderArtifact.LocalPath` eliminato; Wave 1+2: ratchet 250→164, restano 164 campi in 99 struct: ticket 14–17) | **SÌ (progressivo)** |
| 08 | [Identità multi-placement, `master_asset_bridge` e intro multi-clip](08-identita-placement-asset-bridge-e-intro-multiclip.md) | Collisione stessa clip con finestre diverse, `asset not found` su `video.source.certify.v1`, intro multi-durata | **P0** | PARZIALE (fix parziali da certificare live) | **SÌ (obbligatorio)** |
| 09 | [Mix audio, doppia voce ducked e budget editoriale reale](09-mix-audio-alternanza-e-budget-editoriale-reale.md) | `voiceover_with_ducked_clip` sovrappone parlato a Giuseppe; epiloghi 1.800–3.250 parole; stime parole ≠ durata MP4 | **P0** | PARZIALE (guardie nel codice; manca prova live) | **SÌ (obbligatorio)** |
| 10 | [Lineage episodio, overlap invertito e `allow_script_overlap`](10-lineage-episodio-retry-overlap-e-audit.md) | Retry bloccato dallo stesso progetto; `episode_id` non propagato a job/run/idempotenza; override non auditabile | **P1** | PARZIALE (patch non rilasciate) | **SÌ (obbligatorio)** |
| 11 | [Frammentazione git/worktree, `dirty_build`, disco al 99% e `gitleaks`](11-frammentazione-worktree-release-disco-e-gitleaks.md) | Codice spaccato fra `refactored/` dirty e `PipelineGenRelease`; `/ready` 503 `dirty_build`; disco al 4% blocca deploy e test `overlayjoin` | **P1** | APERTO | **SÌ (obbligatorio)** |
| 12 | [Test concorrente flaky e lentezza/cache di `make verify-main`](12-test-concorrente-flaky-e-ergonomia-verify-main.md) | `TestYouTubeClipDriveDelivery_UploadsVideoAndSidecar` fallisce per ordine goroutine; cache fredda rallenta i gate | **P2** | PATCHATO (non rilasciato; audit suite aperto) | **PARZIALE** |
| 13 | [Guardrail operativi anti-spreco (bypass preflight, retry ciechi, restart)](13-guardrail-operativi-preflight-retry-e-canarino.md) | Bypass sistematico del preflight locale, 4 job bruciati su `hook-01`, script Python ad-hoc, chiusure da soli log | **P1** | APERTO | **SÌ (guardrail nel codice)** |

---

## Follow-up aperti dopo Wave 1+2 (2026-12-16)

| # | Ticket | Problema | Priorità | Stato attuale |
| --- | --- | --- | --- | --- |
| 14 | [Drenaggio residuo `percheck_media_identity_no_location_fields`](14-media-identity-residuo-164-indice-e-piano.md) | 164 campi location in 99 struct su 82 file; piano wave 3–6 (164 → 127 → 78 → 15 → 0) | **P1** | APERTO (piano pronto) |
| 15 | [91 campi location su payload JSON/wire](15-media-identity-wire-json-91.md) | 55 struct con tag JSON esplicito: separare `ContentRef` da `Location` o rimuovere | **P1** | APERTO |
| 16 | [73 campi location untagged](16-media-identity-runtime-untagged-73.md) | 44 struct interne/checkpoint: `Located[T]`/`AssetLocator`, `json:"-"` solo se process-local | **P1** | APERTO |
| 17 | [Governance: esenzioni, vocabolario, follow-up Wave 1+2](17-media-identity-governance-esenzioni-followup.md) | Esenzioni per file intero, `DriveFolderID` fuori vocabolario, 86 campi `json:"-"` non tracciati | **P1** | APERTO |

---

## Ordine rigoroso di esecuzione consigliato

Per sbloccare davvero il rilascio e arrivare a produrre il canarino Ep.01 certificato **senza più cicli a vuoto**, seguire questa sequenza esatta:

1. **Riallineamento Git e spazio disco ([Ticket 11](11-frammentazione-worktree-release-disco-e-gitleaks.md)):** consolidare il lavoro di `PipelineGenRelease` (`0067bc223`) e del worktree dirty `refactored/` su un unico stato pulito di `main`, eliminare i 5 worktree orfani e rendere ermetico il test `overlayjoin` rispetto allo spazio disco.
2. **Sblocco strutturale del gate `cmd/archcheck` ([Ticket 01](01-archcheck-pkg-size-baseline-blocco-rilascio.md)):** riportare sotto `max_loc` i 4 package oltre budget (`internal/app/wiring`, `internal/capabilities/scripts`, `internal/capabilities/scripts/vidrush`, `internal/platform/postgres/media`) con estrazioni reali, così `make verify-main` torna verde senza bypass.
3. **Chiusura strutturale dei bug di pipeline già emersi ([Ticket 02](02-finaljob-resolved-scenes-doppia-proiezione.md), [Ticket 04](04-epilogo-durata-oltre-sorgente-e-copertura-visiva.md), [Ticket 05](05-onboarding-stock-committer-e-pool-misti.md), [Ticket 06](06-finaljob-frame-mancanti-coda-quantizzazione.md)):**
   - eliminare la doppia proiezione `ResolvedScenes` mutabile;
   - aggiungere il gate preflight `estimated_tts > source_duration_ms`;
   - unificare il wiring `CanonicalAssetWriter` + supporto pool stock misti non distruttivi;
   - eliminare lo scarto 2–3 frame in coda con griglia frame-quantized.
4. **Consolidamento identità, voce, audio e lineage ([Ticket 03](03-voce-pitch-tts-provenienza-byte-e-cache.md), [Ticket 07](07-media-identity-vs-location-debito-architetturale.md), [Ticket 08](08-identita-placement-asset-bridge-e-intro-multiclip.md), [Ticket 09](09-mix-audio-alternanza-e-budget-editoriale-reale.md), [Ticket 10](10-lineage-episodio-retry-overlap-e-audit.md)):** completare e portare su `main` i fix già scritti + le correzioni strutturali mancanti; per il residuo `media-identity` seguire il piano dei ticket 14–17.
5. **Stabilizzazione suite e guardrail ([Ticket 12](12-test-concorrente-flaky-e-ergonomia-verify-main.md), [Ticket 13](13-guardrail-operativi-preflight-retry-e-canarino.md)):** eliminare la flakiness concorrente e introdurre circuit-breaker / rimozione bypass distruttivi in `submit-and-poll.sh`.
6. **Release immutabile + Canarino Ep.01 unico:** `make verify-main` verde → push standard → `scripts/build-release.sh` → `scripts/deploy/deploy-release.sh <sha> --drain` → verifica `/ready` (`git_dirty: false`) → invio **solo Ep.01** → certificazione sui byte (SHA, f0/ascolto voce, durate reali 25–30m clip + 10–15m epilogo, zero frame mancanti). Solo dopo approvazione dell'utente sbloccare gli altri 9 episodi.
