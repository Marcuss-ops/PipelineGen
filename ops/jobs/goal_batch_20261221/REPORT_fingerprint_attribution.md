# Attribuzione dei duplicati — VS-01 (2026-12-22)

Fonte: audit del 22/12 e ricevute/log dei sette job consegnati. Il report distingue le cause, non somma stime con misure.

| Causa | Evidenza | Quota attribuita | Stato |
|---|---|---:|---|
| Ricevuta FrameGate con `PlanRevision`/`SceneID` nel fingerprint | `runner_localized_render.go:93` + `fingerprint.go` (prima di `3ff228b71`); tre plan overlay su `yt_mkhYN7mKd9w_2_12_v1` → stesso SHA `c0b169de…` | caso-canarino: 3 richieste, 1 variante; Sauce 02: 56/58 ripetuti | **mitigata** in `3ff228b71` |
| `RenderJobID` dentro `overlayFingerprint` | 675 duplicati su 338 clip, 16/12 | storica, non più attiva | risolta il 16/12 |
| `CertificateMS` | `framegate.go:321` mostra `CertificateMS = cert.DurationMS`: durata fisica certificata, non timestamp | **0 duplicati imputabili**: è un fatto visivo e resta nella chiave | dimostrato innocuo con test |
| Duplicati intra-episodio non spiegati dalle due cause sopra | 319/840, 81m17s | → VS-02 (dedup piano) | aperto |
| Duplicati cross-job/tentativo | 172/840, 38m50s | → VS-04/VS-05 (cache persistente/recupero) | aperto |

## Verifica del codice in HEAD

- `internal/capabilities/localization/fingerprint.go` ora marshalla `framegateRenderFacts`: esclude `PlanRevision`, `PlanSHA256`, `ProjectScope`, `SceneID`; conserva windowMS, frame grid, SHA sorgente, FPS e durata certificata.
- `internal/capabilities/scripts/runner_localized_render.go:93` usa ancora `RunID`/`SceneID` nella revisione del piano, ma solo per la validazione Gate2 (`sealFrameGateReceipt`), non per l'identità dell'artefatto.
- `framegate.go:321`: `CertificateMS` è la durata fisica del certificato, quindi il suo contributo al fingerprint è corretto.

## Test eseguiti

```bash
cd refactored
go test ./internal/capabilities/localization -run 'Fingerprint' -count=1
# ok  github.com/Marcuss-ops/PipelineGen/internal/capabilities/localization
```

I test `TestFingerprintFrameGateIgnoresPlacementIdentity`, `TestFingerprint_RunAndSceneIdentityAreNotContent` e `TestFingerprint_CertificateMSIsPhysicalDuration` coprono la separazione richiesta da VS-01.

## Residuo operativo (non chiuso qui)

- SHA distribuito: `/health` riporta `77ee35eeb`, quindi `3ff228b71` non è live. **VS-01 resta APERTO** finché il canary cross-episodio non gira sul binario aggiornato.
- Canary: due episodi con ≥10 clip a fingerprint storicamente diverso; asserire `render richiesti < placement` e `cache hit > 0`.
