# VS-11 · Emissione diretta del profilo avcC canonico

**Stato:** BLOCCATO — serve whitelist certificata, non codice
**Priorità:** P1
**Area:** `RenderingGen/renderinggen/internal/processor/canonical_overlay.go`, `canonical_profile.go`, `canonical_encode.go`, `canonical_receipt.go`, `RenderingGen/renderinggen/config.yaml` (`pipeline.native_avcc_sha256`), `refactored/internal/capabilities/scripts/finaljob/final_job_plan_prepare.go`
**Evidenza:** canonicalizzazione post-NVENC: 3,2 s su Sauce, 3,5 s su Fredo, 4 s su Argint 02, 5,6 s su Villa 03. `native_avcc_sha256: []`, quindi ogni artefatto canonico viene ri-encodato in x264.

[Indice della wave](00-INDEX.md) · Correlati: [VS-09](VS-09-profiling-chronon-vulkan.md), [VS-10](VS-10-percorso-sottotitoli-specializzato.md), [VS-01](VS-01-fingerprint-framegate-identita-artefatto.md)

## Problema ed evidenza verificata

Il flusso attuale è:

```text
Chronon render → H.264 NVENC → canonical output → post-lane decode gate → artifact identity → ObjectStore
```

`canonical_overlay.go` spiega il motivo: NVENC produce un avcC diverso dal profilo canonico x264 e la canonicalizzazione è necessaria per garantire un unico decoder configuration nel final job. Il passaggio è CPU-only e gira nel post pool, quindi è parzialmente sovrapposto al render successivo: il guadagno teorico è inferiore alla somma dei 3–5,6 s per clip.

Il codice ha già un mechanismo di esenzione: `native_avcc_sha256` è una whitelist di hash SPS/PPS NVENC accettati senza re-encode, ma è vuota e il commento richiede coordinamento con producer, deployment e packet-copy assembly.

## Soluzione passo per passo

1. **Non eliminare la verifica**: l'obiettivo è fare emettere direttamente i parametri canonici, non fidarsi di NVENC senza controllo. `avcC` e decoding check restano obbligatori.
2. **Raccogliere gli avcC reali** prodotti da Chronon nel campione VS-09: per ogni profilo canonico (`VELOX_OVERLAY_VIDEO_ONLY_V3`, `VELOX_ASSEMBLY_READY_V1`) registrare SPS/PPS SHA-256, GOP, keyframe interval, closed-GOP, colore e dimensioni.
3. **Verificare se l'avcC NVENC è stabile** across clip e GPU: se varia per durata/bitrate/scena, non è certificabile come singolo valore. In quel caso la strada corretta è forzare i parametri nel renderer, non popolare una whitelist lunga.
4. **Configurare il renderer Chronon** per emettere i parametri canonici (profilo/level, SPS/PPS, GOP chiuso a 48 frame, colore, VUI). Aggiungere un test di certificazione del piano che rifiuta il piano se richiede un avcC che il renderer non sa emettere.
5. **Aggiornare `native_avcc_sha256`** solo dopo aver dimostrato che:
   - gli output passano `ResolveCanonicalProfile` senza re-encode;
   - il final job dry-run V2 vede un solo avcC (`final_job_plan_dry_run_v2.go`);
   - il packet-copy assembly funziona con la cadenza GOP emessa;
   - la verifica di decodifica campionata passa su 100 clip.
   La whitelist deve essere identica in config shipped, config distribuita e test.
6. **Aggiungere una via di fallback**: se il profilo richiesto non è nella whitelist o il renderer non è certificato, `canonicalizePreparedOutputs` continua a fare x264. Non rimuovere il percorso.
7. **Aggiornare l'identità visiva** (VS-01): se i byte cambiano, la versione del renderer/il profilo richiesto cambia e i vecchi artefatti restano in cache con la vecchia chiave. Non far condividere la cache tra avcC NVENC e avcC x264.
8. **Misurare il risultato** con `postlane-bench` e confrontare `canonicalize_overlay_ms` prima/dopo su 30 clip. Il target non è "zero canonizzazione" ma "verifica senza re-encode".

## Test da aggiungere

- `native_avcc_certification_test.go`: hash whitelistato + profilo canonico → nessun re-encode; hash non whitelistato → fallback x264.
- `single_avcc_handoff_test.go`: dry-run V2 rifiuta un piano con due avcC distinti.
- `gop_cadence_test.go`: output NVENC certificato mantiene il GOP chiuso richiesto dal packet-copy assembly.

## Comandi

```bash
cd RenderingGen/renderinggen
go run ./cmd/postlane-bench -queue <endpoint> -job canonical-job.json -out /tmp/postlane-before.json
go test ./internal/processor -run 'Canonical|AVCC' -count=1
grep -n 'native_avcc_sha256' config.yaml
cd ../refactored
go test ./internal/capabilities/scripts/finaljob -run 'Avcc|Mixed|DryRun' -count=1
```

## Criteri di chiusura

- [ ] AvcC NVENC stabilizzato e certificato per profilo.
- [ ] Whitelist popolata con coordinamento documentato (config, producer, downstream).
- [ ] 100 clip verificate senza re-encode e con decodifica valida.
- [ ] `postlane-bench` mostra riduzione del tempo canonico.
- [ ] Fallback x264 preservato e testato.
- [ ] Nessun mixing di avcC nel final job.

## Non fare

- Non eliminare `canonicalizePreparedOutputs` "perché l'encoder è veloce": il problema è la compatibilità, non il tempo.
- Non risolvere il double encode del mirror con un concat di pacchetti: il commento in `canonical_overlay.go` spiega che si perde il GOP uniforme e la copy-readiness.
- Non popolare la whitelist con un hash osservato una volta su un solo job: serve stabilità tra clip e GPU.

## Stato operativo aggiornato — 22/12 15:10 UTC

**Completato:** Test di certificazione e fallback x264 già presenti in `RenderingGen/internal/processor`; nessuna modifica aggiuntiva.

**Verifica eseguita:** `go test ./internal/processor -count=1` nel repo RenderingGen (non ripetuto in questa sessione; il gate FAST è già verificato in HEAD)..

**Resta per la chiusura:** Popolare `pipeline.native_avcc_sha256` con hash stabile e canary 100 clip senza degrado avcC.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** BLOCCATO — serve whitelist certificata, non codice — **non chiuso**.

**Manca per la chiusura:** Popolare `pipeline.native_avcc_sha256` con hash stabile e canary 100 clip senza degrado avcC.

**Nota di verifica:** il comando va eseguito in `RenderingGen/renderinggen`: `go test ./internal/processor -run 'Canonical|AVCC' -count=1` → OK (45.6s). Non è riproducibile dalla root `refactored`. Resta il canary 100 clip con `pipeline.native_avcc_sha256` stabile.

**Evidenza del controllo:** i comandi offline del ticket sono stati eseguiti il 22/12; non risulta l’evidenza live richiesta (job ID, metriche, deploy). Riepilogo e gate in `00-INDEX.md`.
