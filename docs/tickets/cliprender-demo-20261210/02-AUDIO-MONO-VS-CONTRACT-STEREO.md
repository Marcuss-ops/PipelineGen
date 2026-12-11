# 02 — Sorgente mono + `copy_if_compatible` = render FAILED (`channels 1 != 2`)

**Data:** 2026-12-10
**Priorità:** P1 (il render viene certificato e poi fallisce in settle; costo
GPU già pagato)
**Area:** `internal/capabilities/cliprender/worker_sound_effect.go`,
`internal/capabilities/cliprender/worker_completion.go`,
`internal/capabilities/cliprender/certify.go`,
`internal/capabilities/cliprender/adapters/cliprender_publisher.go`,
contratto `VELOX_ASSEMBLY_READY_V1`
**Stato:** WORKAROUND ATTIVO (SFX); fix definitivo aperto.

---

## 1. Sintomo

Primo submit della demo, payload senza `sound_effects`:

- parent `job_1796919199454557378_46b9e77e` → `SUCCEEDED` con
  `phase=submitted`;
- child settle `job_1796919199856148219_f3663238` → **FAILED**:
  ```
  clip.render: rendered output violates contract:
  clip.render: rendered output violates the output contract: channels 1 != 2
  ```

Il video era stato renderizzato, ma la certificazione lo ha rifiutato: nessun
asset pubblicato, nessun file Drive, slot GPU consumato.

## 2. Causa

Il contratto `VELOX_ASSEMBLY_READY_V1` richiede audio AAC **stereo**
(`channels: 2`). La sorgente `128795TMCnsXpL_Y4-sYbQUyYOaZETrKj` è AAC **mono**
(`ffprobe … channels=1`).

`audio.mode=copy_if_compatible` copia il bitstream audio senza transcodifica
quando è già “compatibile”; con una sorgente mono la copia resta mono. Il
worker non ha un passo di upmix: `AudioModeTranscode` è rifiutato al boundary
(``internal/capabilities/cliprender/request.go``: “the native mux copies the
source stream and has no transcoder”).

Quindi il job supera preparazione e render, e fallisce solo alla fine, quando
`certify.go` confronta i fatti del file con il contratto.

## 3. Workaround usato (e usato dai batch Albano)

Aggiungere un cue SFX breve: il worker crea `source-with-sfx.mp4` con
`amix` e forza `aformat=sample_fmts=fltp:channel_layouts=stereo`, quindi il
file derivato è stereo e la copia audio finale è compatibile.

```json
"audio": {
  "mode": "copy_if_compatible",
  "sound_effects": [
    {
      "asset_id": "1Fgr2jWQC1G6Eho-jhBAwjGtdcZo1PfaX",
      "at_ms": 0,
      "duration_ms": 250,
      "gain_db": -6
    }
  ]
}
```

Con questo blocco il render `cliprender_7d7e4c6bb651a1c0a5cee095` è passato:
AAC 2 canali, 8.041 s, certificazione OK. Il costo è un breve effetto
all'inizio della clip (voluto nei batch Gossipando, da valutare per altre
produzioni).

## 4. Fix definitivo — auto-upmix mono→stereo nel worker

Obiettivo: `copy_if_compatible` non deve produrre un file che il contratto
rifiuta; se la sorgente è mono e il contratto chiede stereo, il worker deve
upmixare una volta e sigillare il derivato.

1. **Rilevare i canali in preparazione** — dopo `Materialize`, probe con
   ffprobe (`-select_streams a:0 -show_entries stream=channels`) e salvare il
   valore in `Prepared`/`CompileInput` (`AudioChannels`).
2. **Decidere nel plan compile** — se
   `contract.AudioChannels == 2 && source.Channels == 1`:
   - creare `source-upmixed.mp4` con
     `ffmpeg -i source.mp4 -map 0:v:0 -c:v copy -map 0:a:0 -c:a aac -ac 2 -ar 48000 -b:a 192k out.mp4`;
   - usare quel file come `Plan.Source` (il piano deve puntare al derivato
     content-addressed, non alla sorgente originale);
   - registrare nel piano `audio.upmixed_from_mono=true` e i digest di input
     e output, così l'audit può provare cosa è stato fatto.
3. **Fingerprint** — includere il flag/layout nel `fingerprint.go`, altrimenti
   due richieste identiche ma con sorgenti di canali diversi condividono la
   stessa cache entry.
4. **Alternativa più semplice (se si vuole restare minimali)** — aggiungere un
   campo esplicito `audio.upmix_mono: true` (default `false`) e rifiutare al
   boundary una sorgente mono senza né SFX né upmix, invece di lasciar
   fallire il render dopo la GPU. Il messaggio deve essere azionabile:
   `source is mono; set audio.upmix_mono=true or add a sound_effect`.
5. **Alternativa a monte** — normalizzare l'audio all'ingest: quando si
   registra una clip con un solo canale, creare una variante stereo e
   registrarla come asset derived. È la scelta migliore se molte clip Belve
   sono mono, ma richiede un backfill dei media già indicizzati.
6. **Test**:
   - unit: piano con sorgente mono + contratto stereo ⇒ derivate creato e
     `Plan.Audio.Channels=2`;
   - integrazione: fixture mono, job completo, `certify` verde;
   - regressione: sorgente stereo non deve essere transcodificata (nessun
     `-c:a` nel comando, `copy_if_compatible` preservato).
7. **Verifica**:
   ```bash
   ffprobe -v error -select_streams a:0 \
     -show_entries stream=channels,codec_name -of csv=p=0 out.mp4
   # deve stampare: aac,2
   ```
8. **Criterio di accettazione**: un payload con sorgente mono, senza SFX e con
   il fix attivo, termina `SUCCEEDED` e produce un asset certificato stereo;
   un payload mono senza fix e senza SFX viene rifiutato **al boundary** con
   un errore esplicito, non in settle dopo il render.
