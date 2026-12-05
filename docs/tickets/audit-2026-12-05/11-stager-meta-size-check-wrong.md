# [P2] Il sidecar di staging confronta `SizeBytes` del payload con la lunghezza del JSON

**Priorità:** P2
**Stato:** CLOSED (2026-12-05)
**Area:** 6 — gestione errori / logica morta
**Owner suggerito:** `internal/platform/acquisition`
**Rischio regressione:** Basso (la correzione rende il check reale o lo rimuove)

## Evidenze

`internal/platform/acquisition/filesystem_stager_meta.go:64-85`:

```go
func (f *FilesystemStager) readMeta(metaPath string) (*appacq.PrepareContext, bool) {
    raw, err := os.ReadFile(metaPath)
    …
    var envelope metaFileEnvelope
    if err := json.Unmarshal(raw, &envelope); err != nil { … return nil, false }
    if envelope.LocalPath != "" && envelope.SizeBytes != int64(len(raw)) {
        f.log.Warn("acquisition: meta size mismatch; cache miss",
            zap.String("meta_path", metaPath),
            zap.Int64("expected", envelope.SizeBytes),
            zap.Int("actual", len(raw)),
        )
        _ = envelope
    }
    return &appacq.PrepareContext{ … SizeBytes: envelope.SizeBytes, … }
}
```

- `envelope.SizeBytes` è la dimensione del **file media staged**, scritta da `writeMeta` (`:44`, `SizeBytes: ctx.SizeBytes`) e validata contro `info.Size()` in `filesystem_stager_prepare.go:223`.
- `len(raw)` è la dimensione del **file JSON di sidecar**.
- Il ramo non fa `return nil, false` e termina con `_ = envelope`: dopo il warning il codice prosegue con il valore "mismatch".

## Perché è un problema architetturale

Il confronto è semanticamente sbagliato: due grandezze diverse (byte del media vs byte del metadata) non possono coincidere, quindi il warning scatta su **ogni cache hit** con un `LocalPath` valorizzato. Il log di produzione accumula un allarme permanente che non indica nulla, e il vero controllo di integrità (dimensione del file staged) avviene altrove (`filesystem_stager_prepare.go:223`).

Inoltre `_ = envelope` è un'asserzione vuota: il compilatore Go non segnala una variabile usata solo per sopprimere un warning, ma il ramo **sembra** un controllo fail-closed e non lo è. Un operatore che legge il warning conclude che il sidecar è incoerente e che la cache è stata invalidata, mentre il codice continua a usarla.

## Fatto duplicato / owner

- La verifica di integrità della dimensione esiste già in `VerifyStaged`/prepare (`filesystem_stager_prepare.go:223`, `:231`): questo ramo è una seconda verifica dello stesso fatto, eseguita con la grandezza sbagliata.
- **Owner canonico raccomandato:** `filesystem_stager_prepare.go` (verifica contro `os.Stat` del file staged), non il lettore del sidecar.

## Intervento consigliato

1. Rimuovere il confronto `SizeBytes != len(raw)` e `_ = envelope`.
2. Se si vuole un checksum del sidecar, confrontare `len(raw)` con un campo dedicato (es. `meta_bytes`) scritto in `writeMeta`, oppure verificare `sha256(raw)`.
3. Se si vuole verificare l'integrità del file staged ad ogni cache hit, usare `os.Stat(envelope.LocalPath).Size() != envelope.SizeBytes` e in caso di mismatch **restituire `nil, false`** (cache miss), non proseguire.

## Cosa eliminare dopo la migrazione

- Il blocco `if … { warn; _ = envelope }` in `readMeta`.
- Ogni test che si aspetti il warning sul mismatch JSON (verificare `filesystem_stager_test.go`).

## Verifica

```text
go test ./internal/platform/acquisition/ -count=1
# nuovo test: un sidecar valido non deve produrre alcun warning e deve tornare un PrepareContext
# nuovo test: se il file staged viene troncato, readMeta deve restituire (nil,false) o un errore tipizzato
```

## Esito (chiuso 2026-12-05)

**Cosa è cambiato.** Rimosso il confronto sbagliato in `readMeta` (`SizeBytes` del payload contro `len` del JSON del sidecar): la verifica canonica — `stagedArtifactUsable`, che confronta il file su disco con il sidecar — esiste già nel prepare. Il vecchio check poteva solo fallire per un payload legittimo.

**Verifica eseguita.**

```text
go test ./internal/platform/acquisition/... -count=1   → ok
```
