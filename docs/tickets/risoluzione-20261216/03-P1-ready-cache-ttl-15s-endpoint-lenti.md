# 03 — [P1] `/ready` risponde ancora 3,3–4,4 s: TTL 15 s scade tra un poll e l'altro

**Data:** 2026-12-16
**Stato:** PARZIALE — parte A chiusa e live; parte B (endpoint lenti) aperta. **Chiusura parte A (20:13Z):** commit `9dddca580` + `cc03093a3`, deploy live `cc03093a3` (`/health` `git_dirty=false`), test `go test ./internal/platform/httpserver/transport/ -run TestReady|TestHealthHandler_Ready` verdi e `bash scripts/tests/submit-and-poll_test.sh` verde. TTL default 60 s, override `VELOX_READY_CACHE_TTL_SECONDS` (5..300), `?fresh=true` invariato; i probe falliti non vengono più messi in cache (durante il VACUUM del cleanup il 503 restava 60 s) e il gate `ready_is_green` di `submit-and-poll.sh` aspetta 20 s invece di 3 (il probe freddo costa 2,6–3,1 s). Verifica live: prima chiamata `GET /ready` 2,63 s, seconda 1,71 ms, `gpu_admission 3/3 parity_ok=true`.
**Area:** `internal/platform/httpserver/transport/health.go:36-40, 381-421`, `health_test.go`; endpoint residui: `internal/capabilities/assets/youtube/`, `/api/clips/info`, `/api/assets/:id/assets`

## Evidenza (19:03–19:14Z, binario 164648f30)

- Sei chiamate `GET /ready` nel journal: `4.417 s`, `3.437 s`, `3.487 s`, `3.298 s`, `3.297 s`, `3.946 s`.
- Causa nel codice: `readyCacheTTL = 15 * time.Second` (`health.go:40`). Il poll esterno arriva ogni ~37–70 s, quindi **ogni chiamata trova la cache scaduta** e rifà tutti i ~17 probe live (`drive_canary` 699 ms, `drive_folder` 555 ms, `drive_root` 630 ms, Ollama, TTS, yt-dlp…).
- La cache singleflight funziona solo per chiamate concorrenti (`readyResponse`, righe 385–421); `?fresh=true` esiste già.

## Soluzione passo-passo — parte A: TTL

1. In `internal/platform/httpserver/transport/health.go` rendi il TTL configurabile e alza il default:
   ```go
   // readyCacheTTL: default 60s, override VELOX_READY_CACHE_TTL_SECONDS (min 5, max 300).
   var readyCacheTTL = readyCacheTTLFromEnv()

   func readyCacheTTLFromEnv() time.Duration {
       raw := strings.TrimSpace(os.Getenv("VELOX_READY_CACHE_TTL_SECONDS"))
       if v, err := strconv.Atoi(raw); err == nil && v >= 5 && v <= 300 {
           return time.Duration(v) * time.Second
       }
       return 60 * time.Second
   }
   ```
   In alternativa minima: `readyCacheTTL = 60 * time.Second`.
2. Aggiungi un test in `internal/platform/httpserver/transport/health_test.go`:
   - costruisci `NewHealthHandler(svc, ready)` con un `ReadyChecker` finto che conta le chiamate;
   - con TTL 50 ms: due chiamate ravvicinate → 1 chiamata al checker; dopo 60 ms → 2; con `?fresh=true` → sempre una nuova.
   - ripristina il valore globale in `t.Cleanup`.
3. Test e build:
   ```bash
   go test ./internal/platform/httpserver/transport/ -run 'TestHealthHandler_Ready' -count=1
   scripts/build-release.sh   # o la build pulita standard usata per 164648f30 → bin/pipelinegen
   scripts/systemd/pipelinegenctl restart-verify
   ```
4. Verifica live:
   ```bash
   for i in 1 2 3; do
     curl -sS -o /dev/null -w '%{time_total}s\n' http://127.0.0.1:8000/ready
     sleep 40
   done
   ```
   Atteso: la prima chiamata ~3–4 s, le successive < 50 ms. `curl '/ready?fresh=true'` resta ~3–4 s.

## Soluzione passo-passo — parte B: endpoint lenti residui (ticket 05 aperto)

Misure pre-deploy del 16/12: `/api/clips/transcript` 174 call, avg **2.935 ms** (tot 511 s), max 12,9 s; `/api/clips/info` avg **9,6 s**; `/api/assets/:id/assets` avg **682 ms** (199 call); `/api/script/preflight` avg 7,2 s (60 call, 20 check ora paralleli); `/api/script/generate` avg 3,1 s (riesegue il preflight).
1. `/api/clips/transcript`: cache + singleflight per chiave `(video_id, language, prefer_original)` con TTL 1 h; cache anche gli errori classificati (5 min); il fetch yt-dlp resta fuori dal lock HTTP.
2. `/api/assets/:id/assets`: eliminare N+1 con una query unica + indice sul lookup; cache TTL breve.
3. `/api/clips/info`: stessa cache del transcript (dipende dallo stesso fetch).
4. `/api/script/generate`: saltare `Validate` inline se il payload porta il token del preflight appena passato (o riusare la cache di preflight TTL 5 min).
5. Verifica: rieseguire i job del 16/12 e confrontare i tempi con `run_operation_observations`/journal; criterio: p95 `/transcript` < 100 ms su cache hit, `/assets` < 100 ms.

## Rollback

Riporta `VELOX_READY_CACHE_TTL_SECONDS=15` (o il default 15 s) e riavvia: lo stato di readiness torna aggiornato ogni 15 s. `?fresh=true` resta sempre disponibile per deploy e canary.

## Criteri di chiusura

- [ ] 3 chiamate `/ready` a 40 s di distanza: solo la prima > 1 s.
- [ ] Test cache verdi; `?fresh=true` ignora la cache.
- [ ] Endpoint della parte B con numeri p95 registrati.

## Esito 20:13Z (parte A)

- `go test ./internal/platform/httpserver/transport/ -run 'TestReadyCacheTTLFromEnv|TestReadyResponseReusesCacheWithinTTLAndHonorsFresh|TestHealthHandler_Ready' -count=1` → `ok`.
- `bash scripts/tests/submit-and-poll_test.sh` → `PASS`.
- Live: `/ready` prima 2,63 s, seconda 1,71 ms (TTL 60 s).
- Resta aperta la parte B (cache/singleflight `/api/clips/transcript`, `/api/clips/info`, `/api/assets/:id/assets`, preflight riusato in generate): nessuna modifica di codice in questa tornata.

## Esito 20:22Z (stale-while-revalidate, non ancora deployato)

- `readyResponse` ora serve l'ultimo esito buono scaduto e lancia UN probe in background (`refreshReadyCache`); cache fredda e `?fresh=true` restano sincroni. Vedi ticket 14.
- Test: `TestReadyResponseReusesCacheWithinTTLAndHonorsFresh` e `TestReadyResponseServesStaleWhileBackgroundProbeRuns` → `ok`; build `./cmd/server` ok.
- Deploy/restart rimandati: servizio e repo in uso da un'altra sessione (`onboard-folder` attivo).
