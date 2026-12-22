# VS-01 · Separare identità visiva e ricevuta FrameGate

**Stato:** PRONTO — codice/test completati; chiusura live bloccata
**Priorità:** P0
**Area:** `internal/capabilities/localization/fingerprint.go`, `internal/capabilities/scripts/runner_localized_render.go`, `internal/capabilities/scripts/framegate/`, `internal/capabilities/localization/fingerprint_test.go`
**Evidenza:** tre richieste `overlay-v7:<hash diverso>:ass:9eccd6fa…` per `yt_mkhYN7mKd9w_2_12_v1` con lo stesso SHA finale `c0b169de…a278876`; ricevuta FrameGate con `PlanRevision` (che contiene `RunID`, `SceneID`) inclusa nel fingerprint. Storicamente lo stesso errore con `RenderJobID` in `overlayFingerprint` (675 render duplicati, 16/12).

[Indice della wave](00-INDEX.md) · Correlati: [VS-02](VS-02-deduplicazione-preventiva-piano.md), [VS-04](VS-04-cache-persistente-cross-run.md), [VS-06](VS-06-telemetria-cache-miss.md)

## Problema ed evidenza verificata

L'audit ha confrontato SHA256 degli artefatti RenderingGen con clip sorgente e identità ASS. Su Sauce Walka 02, per la clip `yt_mkhYN7mKd9w_2_12_v1`, tre richieste con plan overlay diverso hanno prodotto byte identici:

```text
overlay-v7:41c2ae02575be87d:ass:9eccd6faa16d88a4
overlay-v7:56962538545de7c1:ass:9eccd6faa16d88a4
overlay-v7:e064d3570de22150:ass:9eccd6faa16d88a4
→ c0b169de29ff7c736a6ba6365caeb5e3bf1944f7801adae870df438e7a278876
```

Il codice campionato costruiva la revisione del piano FrameGate con dati di run/scena:

```go
// runner_localized_render.go:93 (prima della correzione)
plan := framegate.Plan{Revision: strings.Join([]string{
    input.RunID, input.SceneID, clipID,
    fmt.Sprint(input.SourceInMS), fmt.Sprint(outMS), fmt.Sprint(input.MaxDurationMS),
}, ":")}
```

e `fingerprint.go` marshallava l'intera ricevuta:

```go
raw, err := json.Marshal(plan.FrameGateReceipt)
parts = append(parts, "framegate-receipt:"+string(raw))
```

`Receipt.PlanRevision` e `Receipt.Scenes[].SceneID` variano per scena anche quando i pixel sono identici. Due scene con la stessa clip, lingua, ASS e finestra ottenevano fingerprint diverso → render duplicato.

## Stato attuale del codice (verificato in HEAD)

Il commit `3ff228b71` ha introdotto in `fingerprint.go` la proiezione `framegateRenderFacts`, che conserva solo fatti fisici certificati e **esclude** `PlanRevision`/`SceneID`:

```go
certified := struct {
    Version string                 `json:"version"`
    Gate    string                 `json:"gate"`
    Policy  string                 `json:"policy"`
    Scenes  []framegateRenderFacts `json:"scenes"`
}{...}
```

`sealFrameGateReceipt` in `runner_localized_render.go` continua a usare `RunID`/`SceneID` nella revisione, ma ora quell'identificatore serve solo alla **validazione** FrameGate, non al fingerprint dell'artefatto. La separazione richiesta dall'audit è quindi implementata nel punto principale. Non riscrivere quel commit.

## Cosa resta da fare, passo per passo

1. **Attribuire la quota reale di duplicati a questa causa (prima di chiudere).**
   - Ricostruire per i sette job di oggi la coppia `(fingerprint, SHA256)` prima e dopo `3ff228b71` usando i log del worker e le ricevute del DB.
   - Per ogni SHA ripetuto, classificare: (a) ricevuta con `PlanRevision` diversa e fatti visivi identici → VS-01; (b) ricevuta identica ma fingerprint diverso per `overlayFingerprint` → VS-02; (c) fingerprint identico e cache miss → VS-04/VS-06.
   - Salvare la matrice in `refactored/ops/jobs/goal_batch_20261221/REPORT_fingerprint_attribution.md` con job ID, clip, hash ASS, fingerprint, SHA e tempo worker. È la prova che il fix copre 81m 17s e non solo un caso teorico.
2. **Rivedere i campi rimasti nella proiezione.** `framegateRenderFacts` include `CertificateMS`. È un timestamp di certificazione: se la stessa sorgente viene ricertificata più tardi con gli stessi byte, il fingerprint cambia di nuovo. Verificare sui dati reali se `CertificateMS` varia tra scene equivalenti. In caso positivo:
   - conservare `CertificateMS` nell'identità di **certificazione** (VS-18);
   - rimuoverlo da `framegateRenderFacts`, mantenendo `SourceSHA256`, `StartFrame`, `EndFrame`, `RequestedFrames`, `FPSNum/FPSDen` e le finestre MS;
   - aggiungere un test con due ricevute same-bytes/certificate-in-momenti-diversi che asserisce fingerprint uguale.
3. **Bloccare le altre fughe di identity nel fingerprint.** Controllare che nessuno dei seguenti campi sia entrato in `Fingerprint()`: `plan.JobID`, `plan.SceneID`, `plan.ClipID`, `plan.Required*?` (solo `RequiredExtradataSHA256` è un fatto byte-variante, quindi resta), `RunID`, indirizzi Drive, `Priority`, ID dei track. Il commento in cima al file già lo dichiara; il test deve verificarlo, non solo il commento.
4. **Istituzionalizzare le due identità con un tipo esplicito**, senza cambiare i valori ora usati:
   - `VisualArtifactIdentity` = SHA sorgente + finestre/frame + FPS/timebase + ASS + stile/font + lingua + overlay/effetti + crop/zoom/watermark/background + risoluzione + profilo encoder/avcC + versione renderer + seed/parametri temporali.
   - `CertificationIdentity` = RunID, SceneID, PlacementID, revisione piano, ricevuta FrameGate completa, certificazione sorgente, contesto editoriale.
   - `Fingerprint()` continua a restituire la prima; la seconda va nel receipt del job (VS-18). Non sovrapporre i due tipi: più scene possono certificare lo stesso MP4.
5. **Aggiungere test di regressione sui piani completi**, non solo sulla ricevuta:
   - due `LocalizedClipPlan` identici tranne `RunID`, `SceneID` e `PlanRevision` → stesso fingerprint;
   - stessi piani ma `StartFrame`/`EndFrame` diversi → fingerprint diverso (non si deve mai nascondere un changed-window);
   - stessa clip ma ASS diverso → fingerprint diverso;
   - ricevuta con `CertificateMS` diverso a parità di byte → fingerprint uguale (dopo punto 2);
   - il test esistente `fingerprint_test.go:291` (caso `overlay-v7:episode-07` vs `episode-05`) resta verde.
6. **Verificare il deploy**: il fingerprint è calcolato nel Producer/PipelineGen. Finché il binario attivo non contiene `3ff228b71`, i job continueranno a duplicare anche se il codice in HEAD è corretto. Registrare in questo ticket lo SHA distribuito letto da `/health`.
7. **Chiudere solo dopo un job canary reale**: due episodi che condividono almeno 10 clip con fingerprint precedentemente diverso; asserire `render richiesti < placement` e conteggio cache hit > 0 nella telemetria VS-06.

## Test da aggiungere

- `fingerprint_identity_test.go`: RunID/SceneID/PlanRevision diversi → fingerprint uguale; finestre, ASS o avcC diversi → fingerprint diverso.
- `fingerprint_certificate_ms_test.go`: due ricevute same-bytes con `CertificateMS` diverso → fingerprint uguale dopo lo spostamento nella certification identity.
- `fingerprint_full_plan_test.go`: due piani completi con overlay revision diversa ma stessi fatti visivi → stessa chiave.

## Comandi di verifica

```bash
cd refactored
go test ./internal/capabilities/localization -run 'Fingerprint' -count=1
go test ./internal/capabilities/localization -run 'RenderReuse' -count=1
git show --stat 3ff228b71
# SHA distribuito (non ancora verificato al momento dell'audit):
curl -sS "${VELOX_BASE_URL:-http://127.0.0.1:8000}/health" | jq '.git_sha, .build_time'
```

## Criteri di chiusura

- [x] `PlanRevision`/`SceneID` non entrano più nel fingerprint (`3ff228b71`).
- [ ] Attribuzione quantitativa dei 319+172 duplicati salvata con job ID e SHA.
- [ ] `CertificateMS` o dimostrato innocuo o spostato nella certification identity.
- [ ] Test sui piani completi verdi e canary cross-episodio con cache hit osservabili.
- [ ] SHA distribuito registrato; il solo HEAD corretto non chiude il ticket.

## Non fare

- Non rimuovere `sealFrameGateReceipt` né `preflightLocalizedRenderWave`: la validazione deve restare per ogni utilizzo.
- Non riaggiungere `RenderJobID`/`JobID` al fingerprint per "sicurezza": è esattamente il bug del 16/12.
- Non cambiare l'ordine dei `parts` in `Fingerprint()`: cambierebbero tutti i fingerprint storici e invalidi la cache esistente. Aggiungere solo nuovi componenti con chiave esplicita e versione, se serve.

## Stato operativo aggiornato — 22/12 15:10 UTC

**Completato:** Test in `internal/capabilities/localization/fingerprint_test.go` dimostrano che `CertificateMS` è durata fisica e che RunID/SceneID/PlanRevision non possono entrare nell’identità visiva; attribuzione scritta in `ops/jobs/goal_batch_20261221/REPORT_fingerprint_attribution.md`.

**Verifica eseguita:** `go test ./internal/capabilities/localization -run Fingerprint -count=1` → OK.

**Resta per la chiusura:** Verificare `/health` con SHA ≥ `3ff228b71` e raccogliere almeno un job reale con fingerprint stabile; i 319 duplicati intra-episodio restano imputati a VS-02.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** PRONTO — codice/test completati; chiusura live bloccata — **non chiuso**.

**Manca per la chiusura:** Verificare `/health` con SHA ≥ `3ff228b71` e raccogliere almeno un job reale con fingerprint stabile; i 319 duplicati intra-episodio restano imputati a VS-02.

**Evidenza del controllo:** i comandi offline del ticket sono stati eseguiti il 22/12; non risulta l’evidenza live richiesta (job ID, metriche, deploy). Riepilogo e gate in `00-INDEX.md`.


## Canary `final_job=false` — 22/12 20:07 UTC

Job reale `job_1797970021225456422_11033cdf` (payload `ops/jobs/vs-canary-20261222/payloads/vs-canary-nofinal-v4.generate.json`, copia non storica con `final_job=false`): **SUCCEEDED**, `retry_count=0`, 17 fasi, `wall=1.061s`, `queue=0s`, bottleneck `audio_compile` (25,07%). `CERTIFIED_SUMMARY`: `duration_video_s=900.91`, `duration_audio_s=900.91`, `av_delta_frames=0`, `manifest_sha256=5b95f34d1a9675778340fd3f182a8cde913c6cd6d85f3e4ee401acc45dfc99b3`.

Il canary è tuttavia `scene_assets_only`: `localized_renders=0`, `overlay_render=0s`, `final_mp4_sha256` vuoto, nessuna ricevuta di consegna MP4. Dimostra deploy `c3d320e6e` e assenza di retry identici, ma **non soddisfa i criteri specifici di questo ticket** (replay mirati, hit GPU/cache, baseline, MP4 o ricevuta). Stato invariato: **PRONTO — non chiuso**.
