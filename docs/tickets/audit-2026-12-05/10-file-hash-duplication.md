# [P1] Nove implementazioni locali di hash file/SHA-256 fuori da `kernel/digest`

**Priorità:** P1
**Stato:** CLOSED (2026-12-05)
**Area:** 5 — utility e duplicazioni / SSOT
**Owner suggerito:** `internal/kernel/digest` + i package elencati
**Rischio regressione:** Basso (delega a `digest.SHA256File` è behavior-preserving)

## Evidenze

`CANONICAL.md` dichiara un'unica autorità:

> Content-address verification of a file before it is trusted or published → `internal/kernel/digest` (`Verifier`, `SHA256File`) — one memoized authority.

L'API esiste ed è usata da 200 file:

- `internal/kernel/digest/sha256.go:53` — `SHA256File(path string) (string, int64, error)`
- `internal/kernel/digest/verifier.go:65` — `NewVerifier(hash FileHasher) *Verifier` (memoizzazione)

Ciononostante, implementazioni locali dello stesso fatto:

**Hash di file (`fileSHA256` / `sha256File` / `hashFile`):**

| File:linea | Funzione |
|---|---|
| `internal/platform/acquisition/filesystem_stager_prepare.go:238` | `fileSHA256` |
| `internal/capabilities/scripts/overlay_join_runner.go:355` | `fileSHA256` |
| `internal/app/wiring/mediahttp/media_content.go:450` | `fileSHA256` |
| `internal/app/modules/voiceover/chunked_voiceover_tts.go:348` | `fileSHA256` |
| `internal/capabilities/jobs/worker/runner_upload.go:50` | `sha256File` |
| `internal/capabilities/remote/artifact_preparation.go:112` | `sha256File` |
| `internal/app/modules/audio/source_resolver.go:236` | `sha256File` |
| `internal/platform/stager/http_source_stager.go:219` | `hashFile` |
| `internal/app/modules/vidrush/vidrush_materialization.go:435` | `hashFile` |

Contro-esempio corretto (unica delegate):

- `internal/platform/cas/store.go:268-270`

  ```go
  // Delegates to the canonical kernel/digest SSOT (godlike/06).
  func hashFile(path string) (sha256hex string, size int64, err error) {
      return digest.SHA256File(path)
  }
  ```

**Hash di stringhe/byte (`sha256Hex`), 6 copie:**

`internal/platform/renderinggen/chunk_producer.go:178`, `internal/platform/sqlite/migrations_apply.go:192`, `internal/platform/sqlite/controlplane/verifier.go:312`, `internal/capabilities/acquisition/helpers.go:91`, `internal/capabilities/scripts/adapters/processor/artifacts/generation_identity.go:63`, `internal/kernel/script/fingerprint.go:409`.

## Perché è un problema architetturale

1. **Nessuna memoizzazione.** `digest.Verifier` esiste per non ri-hashare lo stesso file (grandi MP4/clip) più volte nello stesso processo. Le copie locali aprono il file e ricostruiscono `sha256.New()` ogni volta: su un job longform questo è I/O e CPU ripetuti sui path di upload/staging.
2. **Semantica errori divergente.** Ogni copia avvolge l'errore a modo suo (`open %q`, `hash %q`, oppure nessun wrapping), quindi il chiamante non può fare `errors.Is` su una tassonomia comune.
3. **`kernel/script/fingerprint.go:409` è nel layer kernel** e duplica `digest.SHA256String`: un consumer kernel che importa `kernel/digest` (già 200 file lo fanno) non ha motivo di avere una copia locale.
4. **Change amplification**: ogni futura decisione (es. hashing streaming con limite di memoria, o algoritmo) va replicata in 15 punti.

## Fatto duplicato / owner

- Fatto: "SHA-256 dei byte di un file / di una stringa".
- **Owner canonico raccomandato:** `internal/kernel/digest` (`SHA256File`, `SHA256Bytes`, `SHA256String`, `Verifier`).

## Intervento consigliato

1. Sostituire i 9 hash di file con `digest.SHA256File`; dove serve solo il digest, scartare `size`.
2. Sostituire le 6 `sha256Hex` con `digest.SHA256String` / `SHA256Bytes`.
3. Dove il file è letto più volte nello stesso job, iniettare un `*digest.Verifier` condiviso invece di hashare due volte.
4. Valutare un gate: `percheck` che vieti `crypto/sha256` + `io.Copy` fuori da `internal/kernel/digest` (esiste già la allowlist `digest-sha256-imports-allowlist.txt`, da riallineare).

## Cosa eliminare dopo la migrazione

- Le 9 funzioni `fileSHA256`/`sha256File`/`hashFile` locali e le 6 `sha256Hex`.
- Le entry corrispondenti in `docs/migrations/digest-sha256-imports-allowlist.txt` (oggi 14 entry), che dopo la migrazione diventano stale e devono fallire il gate.

## Verifica

```text
go build ./...
go test ./internal/kernel/digest/ ./internal/platform/acquisition/ ./internal/platform/cas/ -count=1
rg -n 'crypto/sha256' internal -g '*.go' -g '!*_test.go' | wc -l   # deve scendere
```

## Esito (chiuso 2026-12-05)

**Cosa è cambiato.** Gli 8/9 hasher e le 6 `sha256Hex` delegavano già a `internal/kernel/digest`; il debito reale erano **15 file** che importavano `crypto/sha256` direttamente. Sono stati migrati a `digest.NewSHA256()` / `digest.SHA256File` / `SHA256Bytes` / `SHA256String`, e `docs/migrations/digest-sha256-imports-allowlist.txt` è ora vuota (con header datato che spiega perché può solo restringersi).

**Verifica eseguita.**

```text
go build ./...                                            → exit 0
go test dei package toccati (incluso ./internal/platform/sqlite/...) -count=1 → ok
percheck_digest_sha256_ban (dentro archcheck --strict)     → verde, 0 entry stale
```
