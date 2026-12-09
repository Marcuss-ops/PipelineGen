# 04 — Audio parallelo BrainRust: distribuire e misurare, non riscrivere

**Data:** 2026-12-09
**Priorità:** P1 (guadagno reale su ogni longform, rischio basso)
**Copre:** B5
**Repository:** `BrainRust` (implementazione), worker 57 (distribuzione),
`refactored` (solo consumo del risultato: **nessun nuovo parallelizzatore**).
**Stato:** ESTERNO — l'implementazione esiste, manca il deploy e la misura.

---

## 1. Cosa esiste già

| Commit | Contenuto |
|---|---|
| `1a590d9` | master audio lineari ≥ 180 s divisi in massimo 16 finestre, codificate in parallelo e riunite con stream copy |
| `9177f42` | documenta esplicitamente che la distribuzione ai worker **non era completata** |

Quindi il ticket non chiede di scrivere codice: chiede di **portare quella
build sul worker** e di misurare l'effetto end-to-end.

Errore da non fare: implementare una seconda segmentazione dentro PipelineGen.
Due parallelizzatori producono due politiche di priming e due formati di
concat, e il primo disallineamento A/V sarà indistinguibile.

---

## 2. Perché non è "solo più veloce"

La codifica AAC a segmenti ha tre trappole note:

1. **Encoder priming**: ogni segmento ha un ritardo iniziale di 1024 campioni.
   Se il concat non lo compensa, il master audio si accorcia di ~21 ms per
   giunzione (16 segmenti → ~340 ms) o produce un click.
2. **Discontinuità**: il taglio in mezzo a una sillaba produce un artefatto
   udibile anche se la durata torna.
3. **Contesa CPU**: 16 processi ffmpeg saturano i core e rallentano TTS,
   embedding e alimentazione della GPU. Il guadagno sull'audio può diventare
   una perdita sul video.

Per questo la misura va fatta **sul job completo**, non sul solo audio.

---

## 3. Procedura di distribuzione

```bash
# 1) verificare che la build del worker contenga 1a590d9
git -C BrainRust log --oneline -5
git -C BrainRust rev-parse --short HEAD
# 2) build isolata (non deve affamare i servizi)
sudo refactored/scripts/build-isolated.sh cargo build --release
# 3) installare sul worker e riavviare il servizio
sudo systemctl restart brainrust-worker 2>/dev/null || \
  sudo systemctl restart renderinggen-worker
systemctl show -p MainPID --value renderinggen-worker
# 4) confermare che il codice attivo sia quello nuovo
journalctl -u renderinggen-worker --since -2min | grep -i 'brainrust\|version'
```

Se il worker non ha un servizio dedicato a BrainRust, la funzione è caricata dal
worker RenderingGen: in quel caso la verifica è la versione riportata in
`/health` del worker, non l'hash del checkout.

---

## 4. Matrice di misura

Stesso master audio (un longform ≥ 30 min), stessi asset, stessa configurazione
GPU/lane. Quattro celle, 3 ripetizioni:

| Cella | Segmenti audio | Processi ffmpeg max | CPU budget |
|---|---|---|---|
| A | 1 (baseline seriale) | 1 | invariato |
| B | 4 | 4 | `nice` normale |
| C | 8 | 8 | `nice` normale |
| D | 16 | 8 (cap) | `nice 10` |

Il cap a 8 nella cella D è deliberato: serve a distinguere "più parallelo è
meglio" da "più processi affamano il resto".

### 4.1 Cosa verificare per ogni cella

| Controllo | Comando | Soglia |
|---|---|---|
| durata identica al master | `ffprobe -show_entries format=duration` | differenza < 50 ms |
| nessun click ai tagli | analisi dei campioni al confine (RMS/jump) | nessun picco > soglia |
| continuità | `ffmpeg -af silencedetect` non trova silenzi nuovi | 0 nuovi |
| sync A/V | confronto con il master sul primo e ultimo cue | < 1 frame |
| priming compensato | durata = somma segmenti − compensazione dichiarata | documentata |
| contesa | `pidstat -u 1` durante il job | TTS/embedding non oltre +30% |
| wall time del video | `run_observability.wall_time_ms` | deve scendere, non solo l'audio |

### 4.2 Come leggere il risultato

Il numero da riportare non è "audio più veloce di X": è

```text
delta_wall_video = wall(job con audio parallelo) - wall(job con audio seriale)
```

Se `delta_wall_video` è positivo o nullo mentre l'audio è più veloce, la cella
non si adotta: significa che la contesa CPU ha mangiato il guadagno.

---

## 5. Interazione con il resto della pipeline

- **Ollama/TTS**: il budget CPU globale deve essere rispettato; se il TTS è in
  corso, l'audio finale non deve monopolizzare i core.
- **GPU**: la codifica audio non usa la GPU, ma se la alimenta in ritardo il
  render resta in attesa. Misurare `lane_wait_ms` insieme all'audio.
- **Checkpoint**: l'audio finale ha già checkpoint per fase
  (`job_checkpoints`); la segmentazione non deve invalidarli.
- **`force_refresh`**: non è un rimedio ai retry audio; va lasciato `false`.

---

## 6. Criteri di accettazione

- [ ] Worker sulla build che contiene `1a590d9`, verificato da `/health` o hash.
- [ ] Matrice A/B/C/D eseguita con 3 ripetizioni.
- [ ] Durata entro 50 ms dal master in tutte le celle.
- [ ] Nessun click/silenzio nuovo ai confini (analisi allegata, non "a orecchio").
- [ ] Sync A/V entro un frame.
- [ ] `delta_wall_video` negativo nella cella adottata.
- [ ] Configurazione scritta nel ticket di deploy con il numero di segmenti
      scelto e il cap dei processi.

## 7. Rischi

- **Segmentazione senza compensazione**: audio più corto di ~20 ms per taglio.
- **16 processi su host condiviso**: TTS e embedding rallentano, il video non
  finisce prima.
- **Doppia implementazione**: due segmentatori = due formati di concat.
