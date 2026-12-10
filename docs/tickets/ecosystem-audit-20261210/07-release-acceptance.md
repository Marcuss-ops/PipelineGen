# 07 — Release riproducibili e test di accettazione corretti

**Priorità:** P1
**Stato:** drift documentato; il manifest di release non esiste ancora; tre test
di accettazione vanno corretti prima di usarli come prova.

## Parte A — Il problema del drift

Nello stesso workspace convivono:

- modifiche locali non committate in `refactored`, `VeloxEditiingg`,
  `RenderingGen`, `BrainRust`;
- binari ricostruiti da worktree diversi;
- metadata di build senza Git SHA;
- commit locali non pushati;
- un superproject che punta a revisioni precedenti.

Una misura su un binario senza SHA non certifica il codice che sarà distribuito
domani.

### Distinta di release

Salvare un file `release-manifest.yaml` accanto al deploy:

```yaml
release: 2026-12-10T22:00Z
pipelinegen:
  sha: <40 hex>
  dirty: false
  build_time: <RFC3339>
brainrust:
  sha: <40 hex>
  binary_sha256: <64 hex>
renderinggen:
  sha: <40 hex>
  queue_image_digest: sha256:<64 hex>
  worker_image_digest: sha256:<64 hex>
veloxeditiingg:
  sha: <40 hex>
  master_image_digest: sha256:<64 hex>
  worker_image_digest: sha256:<64 hex>
chronon3d:
  sha: <40 hex>
contracts:
  media_profile_revision: <string>
  avcc_profile_revision: <string>
config:
  hash: <sha256 of effective env>
```

### Procedura

1. Partire da un checkout pulito per ogni repository.
2. `git rev-parse HEAD` e `git status --porcelain` vuoto.
3. Build con il target di release del repository.
4. Registrare lo SHA del binario e il digest dell'immagine.
5. Avviare il servizio e leggere `/ready` o `/health`: lo SHA esposto deve
   combaciare con il manifest.
6. Aggiornare i pin del superproject `VeloxEditing` alle stesse revisioni.
7. Archiviare il manifest con il run ID del canary.

### Criterio di chiusura

- [ ] Ogni servizio distribuito espone lo SHA del manifest.
- [ ] Nessun binario distribuito proviene da un worktree dirty.
- [ ] I pin del superproject combaciano con il manifest.
- [ ] Un checkout pulito ricostruisce lo stesso binario (o differenza spiegata).

## Parte B — Test di accettazione: correzioni obbligatorie

| Test | Criterio corretto |
| --- | --- |
| Whisper | daemon attivo, modello corretto, zero miss, soglia 6 s documentata |
| Cutter Rust | suite Cargo e Go sulla **stessa** revisione distribuita |
| Probe 20 clip | target 120 s x264, a host scarico **e** sotto carico |
| E2E delivery | zero failed, terminale, tail post-processing ≤ 25 s |
| Stock | cut e upload sovrapposti, 100% asset previsti indicizzati |
| Bitstream | tutti i fatti canonici, non solo avcC |
| NVENC cutter | non attivabile finché il profilo non è certificato |

### Misurare il timestamp giusto

`updated_at` cambia anche per aggiornamenti successivi. La durata terminale si
misura su `completed_at` o sul campo canonico equivalente. Per il tail:

```text
completed_at - timestamp dell'ultimo artifact pubblicato
```

### Comando Python corretto

La forma con heredoc e glob dopo il delimitatore non funziona: il glob viene
passato come argomento a `python3`, non allo script. Usare:

```bash
python3 - '/percorso/clip/*.mp4' <<'PY'
import sys
import glob

clips = sorted(glob.glob(sys.argv[1]))
assert clips, "Nessuna clip trovata"

# Verifica canonica dei file.
PY
```

Meglio ancora: usare il certificatore già presente nel progetto, per non
mantenere due definizioni del contratto video.

### Tre casi mancanti

1. Prewarm con **nuova** certificazione realmente riuscita (non solo cache hit).
2. Emissione delle scene fuori ordine con binding per identità (vedi
   [02](02-streaming-scene-ordinal.md)).
3. Replay di un delivery verso una nuova cartella con gli stessi byte (vedi
   [04](04-prewarm-delivery.md)).

## Parte C — Residui P2

| Attività | Criterio |
| --- | --- |
| Ritirare V2 | nessun chiamante sul ramo legacy; test del contratto V2 rimossi solo dopo migrazione |
| Ritirare il fallback SQLite identità | la migrazione è completa e il fallback non ha lettori |
| Re-index solo su cambi semantici | un nuovo embedding viene calcolato solo se cambia il documento indicizzato |
| `DEFERRED` vs `FAILED` | la telemetria distingue i due stati |
| Polling compatto | endpoint ridotto, backoff già implementato |
| Pin superproject | tutte le revisioni del manifest |
| Codice morto | nuova baseline per simbolo dopo il consolidamento |

### Nota sull'outbox

Non sopprimere l'index iniziale solo per ottenere un contatore pari a uno. Se
l'enrich finisce in dead letter, eliminare quell'evento lascia l'asset non
indicizzato per sempre. Il criterio corretto è: nuovo embedding solo quando
cambia il documento semantico realmente indicizzato.

## Criterio di chiusura

- [ ] Manifest di release archiviato per il run certificato.
- [ ] I sette test usano il timestamp terminale corretto.
- [ ] I tre casi mancanti sono eseguiti.
- [ ] I residui P2 hanno un owner e una data, non solo una riga in tabella.
