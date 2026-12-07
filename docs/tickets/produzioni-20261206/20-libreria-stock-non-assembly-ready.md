# 20 — Il Master rifiuta la libreria stock: 132/132 clip non sono assembly-ready

**Data:** 2026-12-06
**Area:** dati (libreria stock) + contratto Master `VELOX_ASSEMBLY_READY_V1`
**Impatto:** bloccante per ogni run che usa questa libreria come pool
**Stato:** risolto (Opzione 2, ricodifica una tantum della libreria; Opzione 3 implementata e re-index live completato il 2026-12-07)

**Esito:** run `job_1796567384989843940_80a37ebd` → SUCCEEDED, MP4 1920×1080 24/1 consegnato il 2026-12-06.
`data/tickets` non è il deliverable: il video è su Drive, cartella `albano-romina-20261206`
(file `18vn2DeIjAqonIxYZDSxen3lpkJGjz94Y`).

## Sintomo

Run r3, `job_1796564810741910631_dd3a1181`: voce, overlay e render locale OK
(39/39 overlay, audio finale 1.049.125 ms, artefatti riusati da r2), pool
espanso correttamente (69 asset unici risolti, nessun `stockpool:`), poi in
`PUBLISHING_DOCUMENTS` il worker remoto chiude `job_8d01614e5fc38d65` con:

```
SOURCE_CERTIFICATION_INCOMPATIBLE
Source location: Drive file ID "1EWyFZA0LIzhtS1okcJAJeNSgG_PdHxRy" (1.884.104 byte)
Required profile: "VELOX_ASSEMBLY_READY_V1"
Observed vs required: level=41 (want 4.0); b_frames=2 (want 0);
  extradata_sha256="0556bdf2…f8b2" (want canonical "7201ce80…ae5a")
```

## Misura

`ffprobe` sulle 132 clip già indicizzate in
`data/media/stock/albano_romina_power_stock/**/*.mp4` (nessun download nuovo):

```
132 × 1920,1080,has_b_frames=2,level=41,24/1
```

**Nessuna** clip della libreria è certificabile: level 4.1 invece di 4.0,
2 B-frame invece di 0, extradata non canonico. Il rifiuto non dipende dal file
singolo nominato: il primo della sequenza è solo il primo che il certificatore
incontra.

## Causa

Il worker remoto monta con packet copy e pretende sorgenti con lo stesso
`avcC` del contratto `VELOX_ASSEMBLY_READY_V1` (H.264 High, level 4.0,
1920×1080, 24/1, yuv420p, GOP 48, B-frame 0). La decisione del 2026-11-16
(`docs/stato/STOCK-POOL-MASTER-FIX-2026-11-16.md`, «Opzione 2») assegna al
Master la normalizzazione delle sorgenti stock che produce; quella parte non è
implementata nel worker, e comunque il repository del Master non è in questo
workspace.

La libreria di Al Bano/Romina è composta da download YouTube grezzi, quindi
nessuna clip nasce canonica. Non è un difetto del Producer né del payload: il
Producer ha consegnato riferimenti metadata-only con SHA-256 e durata
certificati, senza scaricare né ricodificare nulla.

## Opzioni

1. **Master (strutturale, fuori da questo repo).** Implementare l'Opzione 2 del
   16/11: quando una sorgente stock non è canonica, il Master la ricodifica con
   i knob del contratto e aggiorna l'asset nel piano (nuovo SHA-256 +
   `compiled_render_plan_sha256`), oppure la rifiuta in preflight **prima** di
   avviare il job. È l'unica opzione che lascia intatto il confine «lo stock lo
   lavora solo il worker remoto».
2. **Libreria (una tantum, locale).** Ricodifica delle 132 clip al profilo
   canonico (`-profile:v high -level 4.0 -bf 0 -g 48 -r 24 -vf scale=1920:1080`),
   sostituzione su Drive e re-indicizzazione. Va autorizzata esplicitamente:
   contraddice il confine del punto 1, perché è una lavorazione locale di stock,
   fuori però dal percorso `script.generate`.
3. **Fail-fast Producer (parziale).** Il gate stock rifiuta le clip non
   assembly-ready citando i file, invece di scoprirlo dopo TTS e render. Serve
   però che le fatti di bitstream siano in catalogo: oggi `index-drive-clip`
   registra solo durata e SHA-256 del file, non level/B-frame/extradata.

## Risoluzione (2026-12-06)

Scelta dell'operatore: **Opzione 2**, ricodifica una tantum della libreria al
profilo canonico, fuori dal percorso `script.generate`. Lo stock continua a non
passare dal job: il job legge solo metadati e riferimenti.

Ricetta (verbatim da `internal/kernel/media/canonical_video.go`,
`CanonicalVideoEncoderArgs()`), script riutilizzabile in
`ops/jobs/albano_romina_20261206/normalize_stock_library.sh`:

```
-preset veryfast -crf 23 -refs 1 -profile:v high -level:v 4.0 -pix_fmt yuv420p
-g 48 -keyint_min 48 -sc_threshold 0 -bf 0 -flags +cgop
-x264-params scenecut=0:open-gop=0:keyint=48:min-keyint=48
-colorspace bt709 -color_primaries bt709 -color_trc bt709 -color_range tv
-video_track_timescale 90000   +  scale/crop 1920:1080, setsar=1, audio copy
```

Misura: prima `132 × has_b_frames=2, level=41, extradata 0556bdf2…`; dopo
`132 × has_b_frames=0, level=40, extradata 7201ce80…ae5a, durata 5.000 s`. La
ricetta riproduce **esattamente** l'avcC certificato dal worker: è la stessa
lane, non un'approssimazione nominale del profilo.

Pubblicazione: `ops/jobs/albano_romina_20261206/upload_normalized_stock.sh`
sostituisce ogni file con `upload-drive-file` (ConflictOverwrite → Drive
`Files.Update`), quindi **i 132 file ID restano gli stessi** e né il catalogo né
i manifest vanno riscritti per identità. 132/132 OK, 0 errori.

Catalogo: `ops/jobs/albano_romina_20261206/run_reindex.sh` ri-indicizza i 132
manifest (132/132 ok, 0 fail), quindi ogni riga porta lo SHA-256 e la durata dei
byte che il worker scarica davvero. Verifica: le 132 copie riscaricate da Drive
dopo l'upload sono byte-identiche ai canonici locali (`sha256` uguale per tutte,
0 mismatch) — prova che il file servito è quello certificato.

Esito run r4 (`job_1796567384989843940_80a37ebd`):

- stato **SUCCEEDED**, Master `job_a42580a122767bcf` su `host_57_129_132_133`,
  `delivery_status=SUCCEEDED`, handoff 57,7 s;
- MP4 finale: `18vn2DeIjAqonIxYZDSxen3lpkJGjz94Y`, 367.507.928 byte, sha256
  `e3db12b3…f925e`, in `Drive:1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS/albano-romina-20261206`;
- probe del file consegnato: 1920×1080, 24/1, H.264 **High 4.0, bf=0**, AAC,
  durata **1059,958 s (17:40)**, 2,77 Mbps — uguale alla timeline certificata
  (1.059.917 ms) entro 41 ms;
- 7 scene (intro 30 s + 5 scene + epilogo), 39 overlay resi e compositati,
  45 segmenti video preparati, nessun `stockpool:` e nessun rifiuto di
  certificazione.

## Opzione 3 — guardia preventiva (2026-12-06, implementata)

**Problema.** L'indicizzazione registrava solo durata e SHA-256 del file: una
libreria non canonica veniva scoperta dal worker dopo voce, overlay e render, e
la stessa libreria poteva tornare non assembly-ready senza che nulla lo dicesse.

**Fatti di bitstream nel catalogo.** `internal/platform/media/assemblyready` è
l'unico owner della definizione «questo file è `VELOX_ASSEMBLY_READY_V1`» e della
sua misura. `index-drive-clip` (e quindi ogni ingestione) sonda ogni file con
`ffprobe -select_streams v:0 -show_streams -show_data_hash sha256` e scrive nei
metadata dell'asset, nella stessa riga dello SHA-256 del contenuto:

| Chiave | Valore |
|---|---|
| `video_probe` | `ffprobe` — marcatore di presenza: senza di esso i fatti sono **sconosciuti**, non canonici |
| `video_codec`, `video_profile` | `h264`, `high` |
| `video_level` | `4.0` (level ffprobe 40) |
| `video_has_b_frames` | `0` |
| `video_width`, `video_height`, `video_pix_fmt` | `1920`, `1080`, `yuv420p` |
| `video_fps` | `24/1` |
| `video_extradata_sha256` | avcC misurato dal file servito (`7201ce80…ae5a` per la lane canonica) |
| `video_gop_frames` | distanza fra i primi due keyframe (`0` = file a GOP singolo) |
| `video_gop_aligned` | `true` se ogni confine 0/48/96… è keyframe e nessun packet fuori griglia lo è |
| `video_first_frame_keyframe` | frame 0 con flag packet `K` |
| `video_closed_gop` | `true` con griglia allineata, frame 0 keyframe e zero B-frame |

I valori di confronto non sono ridichiarati: vengono da
`internal/kernel/media/canonical_video.go` e `assembly_contract.go`, la stessa
dichiarazione usata dagli assembler locali e dal certificatore del final job.
Se la sonda fallisce, l'indicizzazione fallisce: un file che non si riesce a
descrivere non entra nel catalogo come se fosse a posto.

**Gate in preflight.** `internal/app/wiring/scriptpreflight` ricostruisce i
fatti dalla riga (`assemblyready.FromMetadata`) e li confronta col contratto. Il
verdetto distingue tre casi, con messaggi diversi perché la rimedio è diversa:

- **file assente dal catalogo** → `Unindexed` (comportamento dei ticket 50/54);
- **riga presente ma non certificabile** (non attiva, senza durata, senza hash)
  → `NotAssemblyReady`, col difetto esatto;
- **riga presente e indicizzata prima dell'audit** (nessun `video_probe`) →
  `NotAssemblyReady` con «profilo video non misurato: re-indicizza il file».
  È fail-closed di proposito: sconosciuto non è canonico.

Il 422 nomina fino a 5 file con il difetto misurato (`level=4.1 (atteso 4.0);
b_frames=2 (atteso 0); extradata=0556bdf2… (atteso 7201ce80…)`) e indica il
rimedio. Il verdetto vale anche sul path `generate` (stesso gate), quindi non è
aggirabile inviando direttamente il job.

**Comando bulk.** Il rimedio è un solo comando per cartella:

```bash
set -a; . ./.env; set +a
./bin/admin ingest-stock-folder --folder-id <Drive folder>
```

Percorre ricorsivamente la cartella (relativa preservata: `lib/clip_00.mp4`),
sonda ogni clip, ricodifica **solo** quelle fuori lane con la ricetta canonica
(`CanonicalVideoEncoderArgs()` + `scale/crop/setsar/fps=24/format=yuv420p`, audio
copiato), ricarica in place (ConflictOverwrite: stesso file ID, altrimenti il
comando fallisce) e indicizza i byte serviti da Drive, completi dei fatti.
Flag utili: `-dry-run` (solo audit), `-limit N`, `-parallel N`, `-normalize=false`
(indicizza ma rifiuta le clip fuori lane), `-local-subdir`, `-category`, `-group`,
`-source`, `-tags`.

**Verifica misurata (2026-12-06).**

- `admin ingest-stock-folder -folder-id 19l0pp0RwY4eUwRwxIcsq_TgyWOUMeYL2 -dry-run -limit 2`:
  2/2 clip riconosciute già assembly-ready, nessuna ricodifica.
- `... -limit 1` (reale): `OK … id=1o5defbT70Wdc2gAsuj5Wepmq4r6RwCRy`,
  `normalized=false level=4.0 b_frames=0 avcC=7201ce80a2b2…`, riga scritta.
- Gate eseguito contro catalogo e Drive reali sulla stessa cartella:
  `drive_files=132 certified=1 unindexed=0 not_assembly_ready=131`, con motivo
  «profilo video non misurato» per le 131 righe precedenti all'audit. È il
  comportamento atteso: la libreria torna verde dopo aver rieseguito il comando
  su tutta la cartella.
- Test: `go test ./internal/platform/media/assemblyready/ ./internal/app/wiring/scriptpreflight/ ./internal/capabilities/script/ ./cmd/admin/internal/drive/` PASS;
  `go build ./...` OK.

**GOP, closed-GOP e primo keyframe (2026-12-07).** La sonda ora legge anche i
packet flag (`ffprobe -show_entries packet=flags`, nessuna decodifica) e misura
tre fatti che il worker usa per il packet copy:

- `video_gop_aligned` — ogni confine canonico (0, 48, 96…) è un keyframe e
  nessun packet fuori griglia lo è; un file più corto di un GOP ha come unico
  confine lo 0 ed è allineato quando il frame 0 è keyframe;
- `video_first_frame_keyframe` — il primo packet ha flag `K`;
- `video_closed_gop` — griglia allineata + frame 0 keyframe + zero B-frame.

La regola replica `gopCloses()` del certificatore dei frammenti final-job, non
una sua approssimazione. Una riga misurata prima di questa estensione non ha le
chiavi GOP: `assemblyready.FromMetadata` la rifiuta con «primo frame non
keyframe / GOP non allineato / GOP aperto», quindi il 422 chiede il re-index
invece di lasciar passare un profilo verificato solo a metà.

Misura reale: un clip 1920×1080@24 `libx264` con `-g 48 -bf 0` produce 72
packet, keyframe a 0 e 48; la sonda restituisce `gop_frames=48`,
`gop_aligned=true`, `first_frame_keyframe=true`, `closed_gop=true`. I test
`TestProbeVideoMeasuresCanonicalGOPGrid`, `TestProbeVideoRejectsFractionalGOPGrid`,
`TestProbeVideoRejectsNonKeyframeFirstPacket` e
`TestProbeVideoAcceptsShortSingleGOPClip` coprono i quattro esiti.

**Chiusura live (2026-12-07).** Il re-index è stato eseguito sul catalogo reale
con il servizio attivo:

```bash
set -a; . ./.env; set +a
./bin/admin ingest-stock-folder \
  --folder-id 19l0pp0RwY4eUwRwxIcsq_TgyWOUMeYL2 --parallel 4
```

- **132/132 file OK, 0 falliti**; nessuna ricodifica (`normalized=false` per
tutte): la libreria era già canonica, mancavano solo i fatti GOP. Ogni riga
  riporta `level=4.0 b_frames=0 avcC=7201ce80a2b2… gop=48 gop_aligned=true
  first_keyframe=true closed_gop=true`.
- **Catalogo PostgreSQL** (`pipelinegen_media`): 132 righe con
  `video_gop_aligned`, 132 `drive_file_id` distinti, 132 con
  `video_first_frame_keyframe=true`, 132 con `video_closed_gop=true`, 132 con
  `video_has_b_frames=0`.
- **Servizio riavviato** il 2026-12-07 11:47 UTC (PID 948349, build
  `ceeac593a`, che contiene il gate `31c736860`).
- **Gate HTTP reale**: `POST /api/script/preflight` sul payload
  `albano-romina-20261207-deployed-validation.generate.json` (con un nome
  cartella di consegna nuovo, perché quello originale è già usato da un job
  SUCCEEDED) risponde **200 `ok:true`**: il pool rigenerato passa il gate.

Restano solo le avvertenze editoriali già note del payload (`stock_only` con
sottotitoli attivi e immagini generiche disattivate), non difetti della
libreria.

## Nota

`payloadcheck` e l'espansione del pool (ticket 19) sono verificati da questa
stessa run: il payload è stato accettato, gli asset risolti e il Master è
arrivato al certificatore delle sorgenti passandolo.
