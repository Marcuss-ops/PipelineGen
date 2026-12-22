# Pulizia del codice doppio — 22/12 2026 15:25 UTC

Intervento fatto solo sul codice della wave VS: nessuna modifica a servizi, config, job o binari distribuiti.

| Duplicazione | Prima | Dopo | Impatto |
|---|---|---|---|
| Hashing identità render | `json.Marshal` + `SHA256String` in `renderdedupe.VariantKey.String` e in `localizedRenderCoalesceKey` | `digest.CanonicalJSONSHA256` in `internal/kernel/digest/canonical_identity.go` | Stessi hash; test golden su `digest` |
| Int-a-stringa locale | `itoa(int64)` riscritto in `renderdedupe`, con copia nei test | `strconv.FormatInt` / `strconv.Itoa` | Meno codice, zero dipendenze nuove |
| Codici preflight stabili | Lista in `runner_retry.deriveErrorCode` e lista quasi uguale in `jobs.classifyRunFailure` | `mediapreflight.StableCodes` + `StableCodeIn`, consumati da entrambi | Un solo verdetto per lo stesso messaggio |
| Dedup SHA del piano finale | Loop dedup in `FinalPlanEvent.AssetSHAs` e loop parallelo in `FetchPlanFromEvent` | `FetchPlanFromEvent` riutilizza `AssetSHAs()` | Ordine first-seen invariato |

## Verifica

```bash
cd refactored
gofmt -w <file toccati>
go test ./internal/kernel/digest ./internal/capabilities/finalization \
  ./internal/capabilities/scripts/renderdedupe ./internal/capabilities/scripts/mediapreflight \
  ./internal/capabilities/scripts/jobs ./internal/capabilities/scripts \
  ./internal/capabilities/localization ./internal/platform/overlays -count=1
```

Tutti gli 8 package sono OK. `git diff --check` pulito, 0 link rotti nella wave.

## Non fare

- Non sostituire `digest.ArtifactKeyDigest`: ha un contratto diverso (source+operazione+parametri+versione) e resta SSOT per artifactcache/prefetch.
- Non allargare `StableCodes` a errori provider transienti: la lista è solo per verdict deterministici.
- Non cambiare l’ordine dei segmenti nel piano finale: `AssetSHAs()` è first-seen per costruzione.
