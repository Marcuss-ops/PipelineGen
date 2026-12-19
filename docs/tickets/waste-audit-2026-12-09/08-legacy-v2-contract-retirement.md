# 08 — Ritiro del contratto legacy V2

**Stato:** COMPLETATO — commit `d12c782d1` (2026-12-19)
**Contratto supportato:** envelope V3 soltanto

## Risultato

- `script.generate` rifiuta V2 con istruzione per convertirlo offline e reinviarlo.
- `velox payload upgrade-v3 --in FILE --out FILE` converte payload storici senza inviarli né sovrascrivere l'input. Rifiuta valori ambigui in conflitto.
- I produttori attivi nel repository emettono V3. I fixture V2 usati come input storico sono archiviati in `tests/fixtures/script-generation/v2/`.
- I reader runtime non reinterpretano più i duplicati `script_params.force_refresh`, `script_params.voiceover_group`, `output.audio` e gli alias scalari basemap/camera/label. I campi mantenuti per la decodifica sono tombstone e non hanno effetto.
- Guida e schema operativo descrivono V3 come unico contratto accettato.

Il convertitore è volutamente offline: non chiama preflight, submit o API. Il normale invio da `scripts/submit-and-poll.sh` resta disponibile sul computer e continua a delegare l'esecuzione al worker remoto.

## Verifica

Passati i test mirati:

```bash
go test -count=1 ./cmd/velox ./cmd/payloadlint ./internal/kernel/script ./internal/capabilities/script ./internal/capabilities/scripts/... ./internal/capabilities/jobs ./tests/operational/worker-integration
```

Passati anche i gate pre-commit e il gate pre-push `verify-main`, inclusi `go vet ./...`, test del repository, `go build ./...`, gitleaks e archcheck. Archcheck segnala 14 avvisi non bloccanti preesistenti e zero hard gate.

## Limiti

Il corpus di job storici sotto `ops/jobs/` resta prova operativa immutata; i payload V2 storici vanno convertiti in un nuovo file prima di un replay. Non è stata fatta una migrazione bulk del corpus né una scansione della telemetria di client esterni. Il ticket #8 resta aperto per il purge di history/rotazione GCP e per gli altri workstream architetturali.
