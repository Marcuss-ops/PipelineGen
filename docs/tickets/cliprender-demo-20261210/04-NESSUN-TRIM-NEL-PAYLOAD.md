# 04 — `clip.render` non ha un trim: la durata è sempre quella della sorgente

**Data:** 2026-12-10
**Priorità:** P2 (limitazione di contratto, workaround: scegliere una sorgente
già corta)
**Area:** `internal/capabilities/cliprender/request.go`,
`internal/capabilities/cliprender/plan.go`,
`RenderingGen/renderinggen/internal/overlay/semantic_contract_types.go`
**Stato:** RISOLTO (2026-12-13) — il trim è nel payload: vedi
[cliprender-styles/04](../../cliprender-styles-20261211/04-TRIM-NEL-PAYLOAD.md).

---

## 1. Sintomo

La richiesta della demo imponeva “massimo 10 secondi”. Il payload
`clip.render` non contiene alcun campo di trim: `SourceAssetID` identifica
l'intero asset, `Plan.DurationMS` viene dal probe della sorgente e Chronon
decodifica l'intero file.

Per rispettare il limite è stato scelto un asset già corto:
`128795TMCnsXpL_Y4-sYbQUyYOaZETrKj` (`clip 09`, 8.041 s). Con una sorgente di
13,5 s non esiste un modo supportato di renderizzarne solo i primi 10 s.

## 2. Causa

`RenderRequest` espone:

```go
SourceAssetID string `json:"source_asset_id"`
SourceRevision string `json:"source_revision,omitempty"`
```

e `CompileInput`/`ClipRenderPlanV1` non hanno né `start_ms` né `end_ms`. Il
renderer riceve `source.path` e `duration_ms` e non ha un'interfaccia per
ritagliare. L'unica strada attuale è creare un asset derivato a monte (clip
extraction) e passare quello.

## 3. Workaround

- Scegliere una clip sorgente con durata ≤ limite (fatto: 8.041 s).
- Oppure creare prima un asset tagliato con il cutter canonico
  (`/api/clips/...` o il comando di estrazione) e usare il suo asset ID.
- Non usare `sound_effects`/`effects` per “simulare” un taglio: non cambiano
  la durata video.

## 4. Fix definitivo — trim dichiarativo nel payload

1. **Contratto** — aggiungere a `RenderRequest`:
   ```go
   SourceTrim *SourceTrimSpec `json:"source_trim,omitempty"`
   ```
   con:
   ```go
   type SourceTrimSpec struct {
       StartMS int64 `json:"start_ms,omitempty"`
       EndMS   int64 `json:"end_ms,omitempty"`
   }
   ```
2. **Normalizzazione e validazione** — in `Normalize`: `EndMS=0` significa
   “fine sorgente”; in `Validate`: `StartMS >= 0`, `EndMS > StartMS`,
   `EndMS <= source.DurationMS` (il limite si conosce in preparazione; il
   boundary può validare solo la forma e la preparazione i limiti reali).
3. **Fingerprint** — includere `start_ms`/`end_ms` in `fingerprint.go`: due
   trim diversi sono due render diversi e due cache key diverse.
4. **Piano** — aggiungere `StartMS`/`EndMS` a `PlanSource` e impostare
   `Plan.DurationMS = EndMS - StartMS`. Il piano sigillato deve dichiarare la
   finestra esatta, non farla ricalcolare al renderer.
5. **RenderingGen** — in `semantic_contract_types.go` aggiungere
   `start_ms`/`end_ms` a `semanticSource`, e nel lowering del layer `source`
   passare `TrimStartFrames`/`DurationFrames` (o il campo equivalente del
   chronon plan). Il layer video deve partire da `start_ms` e durare
   `end_ms-start_ms`.
6. **Sottotitoli e overlay** — i cue del transcript vanno shiftati di
   `-start_ms` e clippati alla finestra; gli overlay con `StartUS/EndUS`
   devono essere rifiutati o riancorati se cadono fuori dalla finestra.
   Questo è il punto più delicato: il trim non è solo video.
7. **Test**:
   - unit: `Normalize`/`Validate` per start/end, end oltre durata, finestra
     vuota;
   - fingerprint: trim diverso ⇒ fingerprint diverso;
   - integrazione: sorgente 13,5 s, trim 0–10 s ⇒ output 10,0 s, cue
     sottotitoli entro la finestra;
   - regressione: payload senza `source_trim` ⇒ byte identici a prima.
8. **Verifica**:
   ```bash
   ffprobe -v error -show_entries format=duration -of csv=p=0 out.mp4
   # 10.0 circa
   ```
9. **Criterio di accettazione**: un payload con `source_trim` produce un
   asset con durata `EndMS-StartMS` (±1 frame), sottotitoli allineati, e il
   piano sigillato riporta la finestra.

## 5. Esito (2026-12-13)

**Stato:** RISOLTO. Il ticket è superato da
[cliprender-styles/04](../../cliprender-styles-20261211/04-TRIM-NEL-PAYLOAD.md),
che ha implementato il taglio con un nome diverso da quello proposto qui:

```json
{"source_asset_id": "clip:albano-romina", "trim": {"start_ms": 12500, "end_ms": 22500}}
```

- campo `Trim *TrimSpec` in `internal/capabilities/cliprender/request.go`;
- `internal/capabilities/cliprender/trim.go::applyTrim` valida la finestra,
  taglia la sorgente, aggiorna hash/durata e sposta i cue;
- `end_ms` oltre la durata sorgente è un errore, non un clamp;
- il piano porta `trim: {start_ms, end_ms}`: il renderer non ricalcola nulla.

Prova rieseguita il 2026-12-13:

```bash
cd refactored
go test ./internal/capabilities/cliprender/ -count=1   # ok
```
