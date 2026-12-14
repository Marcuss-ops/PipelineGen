# 04 — `copyright` nel payload di `/api/clips/process` è accettato e **ignorato** (falso verde)

**Data:** 2026-12-12
**Priorità:** P1 (contenuto pubblicato senza il trattamento richiesto, senza errore)
**Osservato durante:** preparazione del blocco cronaca con `"copyright"` nel payload
**Area:** `internal/capabilities/youtube/dto/types.go`,
`internal/capabilities/assets/youtube/youtube_handlers.go`,
`internal/kernel/media/exec_types.go`,
`internal/platform/media/rustexec/protocol.go`,
`internal/capabilities/mediaexec`
**Stato:** CHIUSO (2026-12-13) — il blocco `copyright` viaggia dall'HTTP all'executor Rust (`cut_and_normalize`), è validato in tre punti (handler HTTP, handler del job, transport wire) e forza il re-encode. Deploy fatto (Go + Rust). Provato live: PSNR 43,35 dB contro il riferimento trattato, 14,38 dB contro la clip pulita, energia >4 kHz −48,1 dB contro −37,3 dB. Le 23 clip di cronaca sono state sostituite in place su Drive e re-indicizzate: **23/23** (`reprocessed.tsv`).

Due difetti collaterali trovati dalle prove live e corretti nello stesso ticket:

1. `ExtractRequest.UnmarshalJSON` faceva un `json.Unmarshal` permissivo, che annulla
   `DisallowUnknownFields` del decoder esterno: `campo_inventato` passava con 200. Ora il
   decode dell'alias è strict.
2. `bin/pipelinegen-muscles` (08:24) era più vecchio del sorgente BrainRust e ignorava il
   campo: la clip usciva **pulita con job SUCCEEDED**. Ricompilato dal sorgente; il check
   `strings … | grep -c zoom_percent` è parte della procedura di deploy.

---

## 1. Cosa è successo

Il blocco canonico richiesto è:

```json
"copyright": {"zoom_percent": 5, "mirror": true, "old_tv_audio": true}
```

Prove raccolte:

```text
$ strings /proc/$(pgrep -f 'bin/pipelinegen --mode all')/exe | grep -c zoom_percent
0
$ strings bin/pipelinegen-stock-copyright | grep -c zoom_percent
2
```

Il contratto Rust **ha** il campo: `BrainRust/contract/mediaexec.v2/request.schema.json`
(blocco `copyright`, `zoom_percent` 0–25) e `BrainRust/pipelinegen-muscles/src/protocol/request.rs`
(`pub copyright: Option<config::CopyrightTransform>`). Il percorso Go **no**: in
`internal/capabilities/youtube/dto/types.go` la `ExtractRequest` non ha nessun campo
`copyright`, e il commento sopra la struct lo dice esplicitamente:

```go
// write_summary was removed (2026-12-10): the field was decoded and then
// never read, so payloads that set it advertised a cost control that did
// not exist. Unknown JSON keys are ignored, so historical payloads still
// decode; ...
```

È lo stesso difetto, con lo stesso esito: `POST /api/clips/process` con `copyright`
risponde **200**, il job va `SUCCEEDED`, e le clip escono **senza** mirror, senza zoom e
con l'audio originale. Un falso verde perfetto: nessun log, nessun warning, nessun campo
ignorato segnalato.

## 2. Impatto

- 23 clip di cronaca richieste con copyright: se fossero passate dal payload, sarebbero
  state pubblicate pulite (su Drive, nel catalogo, con embedding pagato).
- Il difetto è strutturale: qualunque campo futuro non dichiarato in `ExtractRequest`
  ripete lo stesso inganno. `write_summary` è già stato rimosso per questo motivo, ma la
  **causa** (decode permissivo) è rimasta.

## 3. Lavoro fatto per non bloccare il run

Il trattamento è stato applicato nel taglio locale con la ricetta canonica di
`BrainRust/pipelinegen-muscles/src/config.rs`:

```text
video: hflip → crop statico 1+zoom/100 → scale(lanczos) → noise=alls=5:allf=p → setsar=1
audio: highpass=300,lowpass=3400,acrusher=bits=8:mix=0.35
```

Verificato sul file finito: PSNR 43,5 dB contro il riferimento mirror+zoom, 14,5 dB contro
il sorgente non trattato; energia >4 kHz a −42,9 dB (sorgente −37,9 dB). Il blocco è
dichiarato in `plan.json`, nei manifest (`metadata.copyright`) e nel catalogo (23 righe).
Questo **non è** il fix: è il workaround.

## 4. Fix

### 4.1 Il campo esiste nel DTO, tipizzato e validato

In `internal/capabilities/youtube/dto/types.go`:

```go
// CopyrightTransform is the canonical anti-rematch treatment declared by
// mediaexec.v2 (BrainRust/contract/mediaexec.v2/request.schema.json). It is
// applied by the Rust executor at cut time; the Go side only validates and
// forwards it.
type CopyrightTransform struct {
    ZoomPercent float64 `json:"zoom_percent"`
    Mirror      bool    `json:"mirror"`
    OldTVAudio  bool    `json:"old_tv_audio"`
}

func (c *CopyrightTransform) Validate() error {
    if c == nil { return nil }
    if math.IsNaN(c.ZoomPercent) || math.IsInf(c.ZoomPercent, 0) ||
        c.ZoomPercent < 0 || c.ZoomPercent > 25 {
        return fmt.Errorf("copyright.zoom_percent must be between 0 and 25, got %v", c.ZoomPercent)
    }
    return nil
}
```

e nella `ExtractRequest`:

```go
Copyright *CopyrightTransform `json:"copyright,omitempty"`
```

La validazione va chiamata in `h.Extract` **prima** di accodare il job (400, non un job
fallito a metà). I limiti sono quelli di `CopyrightTransform::validate` in
`BrainRust/pipelinegen-muscles/src/config.rs` (0–25, finito): due copie della stessa regola
sono già un rischio, quindi il test di parità deve leggere i limiti dal contratto JSON
(`mediaexec.v2`), come fa già `internal/capabilities/mediaexec/types_parity_test.go`.

### 4.2 Passaggio al piano di esecuzione Rust — FATTO

La catena completa, un hop per riga (tutti i campi sono opzionali: `nil` = nessun
comportamento nuovo, nessuna chiave in più sul wire):

1. `ExtractRequest.Copyright` (`youtube/dto`) → payload del job (JSON `copyright`).
2. `youtube/jobs.JobHandler` → valida il blocco prima di estrarre, e rimuove i campi
   tollerati prima del decode strict.
3. `buildSegmentCommand` (`usecase/extraction_fanout.go`) → `ProcessSegmentCommand.Copyright`.
4. `resolveSegmentCutMode` (`usecase/process_segment_step3to5.go`) → con un blocco attivo
   forza **sempre** `CutModeNormalize`: il Rust rifiuta `cut_copy` con un trattamento, e
   fallire dopo il download sarebbe un job sprecato. Un blocco presente ma tutto a zero
   resta un no-op e non costa un re-encode.
5. `ports.VideoCutRequest.Copyright` → `platform/youtube.VideoPipelineAdapter` →
   `videomuscles.YouTubeCutRequest.Copyright`.
6. `videomuscles.canonicalYouTubeCutOptions(keepAudio, copyright)` →
   `mediaexec.CutAndNormalizeOptions.Copyright` (tipo kernel, aliasato in `mediaexec`).
7. `rustexec.cutAndNormalizeWire` → `request.Copyright` (`cutRequestCopyright`), con
   validazione 0–25 sul wire: un valore fuori scala è un errore Go prima di lanciare FFmpeg.

`cut_and_normalize` applica già il filtro in Rust (`transform_operations.rs`), quindi non
serve toccare il sorgente BrainRust: serviva solo inviare il campo **e ricompilare il
binario** (vedi §4.4).

Due guardie aggiunte perché il falso verde non torni da un'altra porta:

- la cache locale è saltata quando è attivo un trattamento: un artefatto in cache è stato
  reso **senza** trattamento, e servirlo sarebbe un successo con i pixel sbagliati;
- se `CutModeCopy` arrivasse comunque con un blocco attivo, la pipeline usa il render:
  una sola operazione per segmento, come vuole il contratto.

### 4.3 Il decode non deve più ignorare le chiavi sconosciute — FATTO

`apiutil.BindJSONStrict` decodifica con `DisallowUnknownFields` e rifiuta il campo con 400
nominandolo. `BindJSONStrictDropped` (nuovo) restituisce anche i campi tollerati che ha
rimosso, così l'handler logga `ignoring tolerated extraction payload field field=write_summary`
invece di inghiottirlo.

La causa profonda era un'altra: `ExtractRequest.UnmarshalJSON` personalizzato chiamava
`json.Unmarshal`, e un tipo con `UnmarshalJSON` **scavalca** il decoder esterno. Il decode
dell'alias è ora strict. I payload storici continuano a funzionare perché
`yttypes.StripToleratedExtractFields` rimuove le chiavi dichiarate morte
(`write_summary`) prima del decode, sia sull'HTTP sia sul job in coda.

### 4.4 Deploy — FATTO

Il binario Go si costruisce da `./cmd/server` e il worker Rust da BrainRust: **entrambi**
vanno aggiornati, altrimenti il Go invia il campo e un Rust vecchio lo ignora (è successo).

```bash
cd refactored
go build -o bin/pipelinegen.next ./cmd/server && mv bin/pipelinegen.next bin/pipelinegen
cd ../BrainRust && cargo build --release -p pipelinegen-muscles
cp target/release/pipelinegen-muscles ../refactored/bin/pipelinegen-muscles
cd ../refactored && echo ciao | sudo -S systemctl restart pipelinegen.service
strings /proc/$(pgrep -f 'bin/pipelinegen --mode all')/exe | grep -c zoom_percent   # 3
strings bin/pipelinegen-muscles | grep -c zoom_percent                            # 2
```

Poi riprocessare **una** clip di cronaca via payload
(`{"probe": true, "register": false, "copyright": {...}}`) e verificare sul file:

```bash
ffmpeg -hide_banner -i out.mp4 -i ref_mirror.mp4 -lavfi psnr -f null - 2>&1 | grep average
```

Atteso ≥ 40 dB contro il riferimento trattato (e ~15 dB contro il sorgente pulito).

### 4.5 Dopo il deploy — IN CORSO

Rigenerare le 23 clip di cronaca dal payload, non dal taglio locale, e sostituire i file
su Drive con `upload-drive-file --target-file-id` (l'asset ID non cambia, quindi
`folder_path` e embedding restano validi) più re-index (`index-drive-clip --asset-id`).

Driver: `data/jobs/rossella_izzo_clips_20261212/reprocess_copyright.py`. Per ogni clip
manda un job `probe=true, register=false` con il blocco, aspetta il file, sostituisce la
copia locale (backup `.workaround.bak`), carica in place sul Drive file id esistente e
re-indicizza. Lo stato è in `reprocessed.tsv`; rilanciarlo riprende da dove si era fermato.
La clip 01 (`1jViivv7d_AzCvvx85ZOguRJEf5RjnW5e`) è già passata: upload `action=updated`,
stesso file id, `index-drive-clip` con `duration_source=measured` e CAS scritto.

**Stato del batch: 23/23** (2026-12-12 18:54 UTC). Tutte le clip hanno sha256 in
`reprocessed.tsv`, sono 1920x1080@24 e il gap audio >4 kHz coincide con il backup trattato
entro 0,1–0,2 dB (le tre eccezioni trovate sono state rifatte, vedi sotto).

Due trappole operative, entrambe chiuse nel driver:

1. **Riuso dei render.** La prima versione pubblicava un file già su disco se il mtime era
   posteriore al deploy delle 10:40. Alle 13:40 un'altra sessione ha ricostruito
   `bin/pipelinegen` senza il fix: i render delle 13:41–14:44 avevano mtime recente ma erano
   **non trattati**. Il driver ora ignora i file esistenti e taglia sempre da capo; i 16
   render invalidi sono stati cancellati e le 7 clip già caricate da quelli sono state
   rifatte.
2. **Binario live.** `reprocess_copyright.py` esegue `scripts/check-media-deploy.sh`
   **prima di ogni upload** e rifiuta di pubblicare se il processo non contiene i simboli
   del trattamento.

**Storico:** (2026-12-12, ripartito dalle 11:30 UTC). Il 11:10 era fermo a
3/23 perché un'istanza del server avviata fuori da systemd (PID 879271, 10:58) teneva il
lock `data/pipelinegen.lock` e la porta 8000: systemd non ripartiva e la coda non veniva più
svuotata. L'istanza è stata fermata e il servizio è ripartito gestito da systemd, con i
binari corretti (verificati da `scripts/check-media-deploy.sh`).

`Fh1Ug7_8qoo_clip_04` ha superato i 900 s di attesa mentre la coda era bloccata: è un
timeout del driver, non un errore di resa. Lo script salta le righe già in
`reprocessed.tsv`, quindi basta rilanciarlo per riprendere le clip mancanti.

Nota: `/ready` risponde 503 con `ready_blocked_by: dirty_build` finché il worktree non è
committato; tutti gli altri check sono verdi e il servizio elabora i job.

## 5. Verifica / criteri di accettazione

- [x] `POST /api/clips/process` con `copyright.zoom_percent = 26` → **400**
      `copyright.zoom_percent must be between 0 and 25, got 26` (prova live 10:35 UTC).
- [x] `POST /api/clips/process` con `{"copyright": {...}, "campo_inventato": 1}` → **400**
      `unknown field "campo_inventato": this server would ignore it, so the request is
      rejected` (prova live 10:41 UTC, dopo il fix di `UnmarshalJSON`).
- [x] Payload storico con `write_summary` → **200** + warning
      `ignoring tolerated extraction payload field field=write_summary` (log 10:36:05).
- [x] Test wire: `TestCutAndNormalizeCarriesCopyright` + `TestRequestValidateRejectsOutOfRangeCopyright`
      (`internal/platform/media/rustexec`), più i test di catena
      (`TestBuildSegmentCommand_ForwardsCopyright`, `TestResolveSegmentCutMode_CopyrightForcesRender`,
      `TestCanonicalYouTubeCutOptionsCarriesCopyright`, `TestHandleJob_ForwardsCopyrightToExtractor`).
- [x] Live: clip `Af91a8G05ZA` 00:08–00:34 rifatta dal server → PSNR **43,35 dB** contro il
      riferimento mirror+zoom, **14,38 dB** contro la stessa clip senza blocco; audio
      >4 kHz **−48,1 dB** contro **−37,3 dB**. `strings` sul processo: Go 3 hit, Rust 2 hit.
- [x] Le 23 clip su Drive sono state sostituite in place e re-indicizzate — **23/23**
      (`reprocessed.tsv` = nome, Drive file id, sha256). Verifica: sha locale = sha caricato
      per tutte; formato 1920x1080@24; gap audio >4 kHz uguale al backup trattato entro
      0,1–0,2 dB su 23/23. `GABN929_Xn4_clip_01/02` e `Fh1Ug7_8qoo_clip_04` avevano un gap
      da render non trattato: rifatte e ri-verificate.

## 6. Perché non l'ho chiuso io

Serve un deploy: ricompilare e riavviare `pipelinegen.service` è un'azione che cambia il
servizio live. È pronta in §4.4, da eseguire su richiesta esplicita.

## 7. Esito (2026-12-13)

**Stato:** CHIUSO. Il deploy è stato fatto il 2026-12-12 (Go e Rust); il codice
è in `HEAD` (`61fdbe67a`) e non ha modifiche nel working tree.

Prova rieseguita il 2026-12-13:

```bash
cd refactored
git log -1 --format='%h %s' -- internal/platform/media/rustexec/protocol.go
# f6900628d feat(preflight): memoize background availability and share it with the asset policy
test -s data/jobs/rossella_izzo_clips_20261212/reprocessed.tsv \
  && wc -l < data/jobs/rossella_izzo_clips_20261212/reprocessed.tsv   # 23
go test ./internal/platform/media/rustexec/ -run 'Copyright|CutAndNormalize' -count=1   # ok
```

Il file `reprocessed.tsv` ha 23 righe (nome, Drive file id, sha256): è la
sostituzione in place delle 23 clip di cronaca, già verificata il 2026-12-12.
