# Render long-form bloccato: `PACKET_COPY_FAILED` su un asset condiviso con `video avcC extradata`

**Data:** 2026-12-07
**Priorità:** P0 — nessun MP4 consegnato per il video Albano e per ogni long-form con intro + corpo stock
**Area:** renderer remoto `video.assemble.copy.v1` (`staging_copy_inputs`) + materializzazione asset del Master
**Stato:** APERTO
**Ticket collegati:** [05 — avcC canonico](audit-lean-20261207/archive/05-avcc-profilo-canonico-unico.md), [03 — failure non persistita](audit-lean-180-20261207/archive/03-run-duplicati-e-failure-non-persistita.md), decisione Master [STOCK-POOL-MASTER-FIX-2026-11-16](../../../docs/stato/STOCK-POOL-MASTER-FIX-2026-11-16.md), [profilo video canonico](../operations/canonical-video-profile.md)

## Riassunto per l'operatore

Il voiceover del video Albano è pronto (6/6 segmenti, **37,6 min**, voce Giuseppe basso),
il payload è valido e il preflight è verde. Il video non esiste perché il renderer remoto
rifiuta **sempre lo stesso file**, prima di montare: `video.assemble.copy.v1` risponde
`PACKET_COPY_FAILED` con

```
media signature mismatch: video avcC extradata (decoder configuration)
for /var/lib/velox-worker/asset-cache/assets/audio/cb/cb391896….bin
```

Lo stesso hash `cb391896925b5a4555d7687bc86948c300fb0d0d97e404e6e34bdc36a3abdc68`
compare su **4 job di oggi** con payload diversi (BGM sì/no, ducked/voiceover_only,
594/595/596 scene) e su un job non Albano. Non è quindi il testo, la voce, le immagini,
la BGM o il piano: è un **asset condiviso materializzato dal Master** (o una voce di cache
del worker) che non rispetta il contratto `avcC` della lane copy-only. Le sorgenti stock
del Producer sono tutte canoniche, quindi la discordanza si introduce **dopo** il Producer.

Il fix bloccante è sul Master: normalizzare (o preservare) l'`avcC` canonico nei file che
consegna al mux. Lato worker serve solo rendere l'errore diagnosticabile (oggi nomina lo
SHA della cache, non l'asset sorgente) e invalidare la cache `cb391896…` dopo il fix.
Nello stesso giro sono emersi due difetti indipendenti: `audio_finalize` che fallisce in
0 ms senza codice (r4d) e `data/media/sound_effects/bgm6.mp3` che è in realtà un MP4.

## Sintomo

Errore completo del job `job_1796673207730235467_0c1c7384` (r4e):

```text
remote final job: remote job job_4b7eb6d1aa618d64 ended FAILED:
executor video.assemble.copy.v1@1 failed: code="PACKET_COPY_FAILED"
detail="executor returned non-success status \"failed\"
  (code=\"PACKET_COPY_FAILED\" detail=\"engine failed: exit status 1 ...\")"
engine stderr:
  media signature mismatch: video avcC extradata (decoder configuration)
  for /var/lib/velox-worker/asset-cache/assets/audio/cb/cb391896925b5a4555d7687bc86948c300fb0d0d97e404e6e34bdc36a3abdc68.bin
```

Job con lo stesso hash (query sul DB Producer):

```bash
sqlite3 -readonly data/jobs/jobs.db.sqlite \
  "select id, created_at from jobs where error like '%cb391896%' order by created_at;"
```

| Job | Finestra UTC | Payload | Scene | Remote job | Esito |
|---|---|---|---|---|---|
| `job_1796670757384889684_62f35900` | 19:12:37–19:18:45 | ducked + BGM | 596 | `job_a72e72ede30a44de` | `PACKET_COPY_FAILED` |
| `job_1796671353456245246_0bd0502c` | 19:22:33–19:29:05 | ducked + BGM (replay del precedente) | 595 | `job_6a7b4f5f1a6f2e32` | `PACKET_COPY_FAILED` |
| `job_1796671889748380039_d44ac6c4` | 19:31:29–19:36:35 | voiceover_only + BGM | 595 | `job_ba7f12611a746ba3` | `PACKET_COPY_FAILED` |
| `job_1796673207730235467_0c1c7384` | 19:53:27–19:58:06 | ducked, **no BGM** | 594 | `job_4b7eb6d1aa618d64` | `PACKET_COPY_FAILED` |

Il quarto job è la prova che la BGM non c'entra: `background_music` è vuoto e il file
rifiutato è lo stesso. Il primo tentativo della giornata (`job_1796669953709597671_3934af02`,
18:59) è morto prima, in `GENERATING_SCENE_TEXT`, e non conta come evidenza di questo difetto.
In sessione lo stesso hash è stato osservato anche su un job DJ Vlad, con un video e una
voce completamente diversi (evidenza di sessione, non presente nel DB di questo progetto).

## Cosa NON è

| Sospetto | Prova che lo esclude |
|---|---|
| Testo / payload | 5.756 parole, 6 segmenti, 4 clip intro, 15 overlay/scena, preflight verde; 4 payload diversi falliscono sullo stesso hash |
| Voce / TTS | 6/6 MP3 generati, **2.257,6 s = 37,63 min**, pitch Giuseppe `-12 Hz`; tutti cache-miss per fingerprint nuovo |
| BGM | r4e ha `background_music: []` e fallisce ugualmente |
| Mix policy | falliscono sia `voiceover_with_ducked_clip` sia `voiceover_only` |
| Immagini entità | le 155 immagini e i 524 eventi Drive sono stati scritti prima del render (vedi ticket audit 01) |
| Libreria stock del Producer | `ops/jobs/albano_romina_20261206/normalization.json`: 132 clip, tutte H.264 High 4.0, 24/1, `extradata_sha256=7201ce80…ae5a` |

## Perché l'errore è ambiguo

Il file rifiutato sta sotto `asset-cache/assets/audio/…`, cioè nella lane **audio**, ma
l'errore parla di **video avcC extradata**. Due letture possibili, entrambe compatibili
con il messaggio:

1. il file consegnato al mux è una **copia video** finita nella lane audio;
2. il file è un derivato audio ma porta con sé l'`avcC` del video sorgente (re-mux che
   non ha rimosso la configurazione del decoder).

In tutti e due i casi il worker fa la cosa giusta: il contratto copy-only rifiuta una
sorgente che non è un frammento certificato. Il difetto è a monte, nella copia che il
Master produce. È la stessa famiglia del caso documentato il 2026-11-16
([STOCK-POOL-MASTER-FIX-2026-11-16](../../../docs/stato/STOCK-POOL-MASTER-FIX-2026-11-16.md)):
il Master risolve il pool stock e consegna una propria copia
`asset-cache/assets/audio/<sha>`, il pin canonico del worker la rifiuta perché l'`avcC`
non è `7201ce80…`. In quel ticket la decisione era: **il Master normalizza l'extradata
prima del mux**. Oggi il difetto si ripresenta su un asset condiviso da job diversi.

Il fatto che lo SHA sia identico su 4 job con piani diversi (594–596 scene) indica una
sorgente **fissa e riusata** — per esempio una clip intro o un plate di background — non
un artefatto generato dal singolo payload.

## Follow-up Albano r4s — 2026-12-08

Il task remoto `job_91a4091db7b9f6c1`, lanciato dal Producer `job_1796714587697819928_7e226fd5`,
ha fallito sullo stesso SHA durante `staging_copy_inputs`: il record del worker identifica
il **segmento 299 di 580** e l'asset `cb391896…a3abdc68`, dichiarato MP4 video di 5 secondi.
Il Producer conferma nel log `final_job producer asset index=50 … kind=video role=clip`;
`index=50` è l'indice della lista runtime degli asset, non il numero del segmento.
La directory worker `asset-cache/assets/audio/` è quindi solo un namespace di cache
fuorviante: non classifica il contenuto come audio. Il piano e il record del worker
concordano che qui si tratta di un clip video.

La firma H.264 (`avcC`/SPS/PPS) dell'asset consegnato non coincide con quella richiesta
dal mux packet-copy. L'errore emerge nell'assemblaggio remoto; questa run non prova una
ricodifica locale dello stock e non è un problema del voiceover Giuseppe. Il mismatch
resta un difetto di preflight/materializzazione del percorso copy-only: va intercettato
dal Master prima dell'handoff, oppure la sorgente va corretta e certificata prima di
costruire il piano. Non rilanciare il payload invariato.

Il record indicato dall'operatore riporta worker `1.4.56` e Master `1.4.58`. I log
Producer locali non riportano queste due versioni, perciò la differenza è registrata come
contesto da verificare, non come causa dimostrata. La versione diversa da sola non spiega
il mismatch: per chiudere la diagnosi servono la firma `avcC` dei byte effettivamente
materializzati sul worker e quella attesa dal piano, con provenienza del clip (ID/URL
Drive o catalogo) collegata al segmento 299.

### Retry dopo certificazione sorgenti — 2026-12-08

Dopo l'aggiornamento dichiarato a Master/worker `1.4.61`, il retry con chiave
`albano-romina-20261208-r4s-giuseppe-v1461-retry1` ha raggiunto la certificazione
sorgenti e si è fermato **prima dell'assembly**:

| Job | Final job remoto | Segmento | Asset/SHA-256 | `avcC` osservato | `avcC` richiesto |
|---|---|---|---|---|---|
| `job_1796720023147363342_1856db1f` | `job_45e2f1c1958a4f8a` | `segment-0299` | `cb391896925b5a4555d7687bc86948c300fb0d0d97e404e6e34bdc36a3abdc68` | `19491ca1f3d2e512ccc80fb86a21f1c945ce0e133076086991948fbbfead1519` | `7201ce80a2b2b32a0c1a89501851099f267c1767d59ff799db744f72032aae5a` |

Il codice `SOURCE_CERTIFICATION_INCOMPATIBLE` conferma che non è partita alcuna codifica
o ricodifica. La certificazione ora restituisce segmento, asset, SHA e firme, ma non la
provenienza Drive/catalogo del contenuto: la mappa asset SHA → sorgente è ancora necessaria
per sostituire il clip con byte già certificati. Non reinviare questo SHA e non disabilitare
la certificazione.

## Ipotesi e come verificarle

| # | Ipotesi | Verifica |
|---|---|---|
| 1 | La copia del Master perde l'`avcC` canonico (re-cut/re-mux) | `ffprobe -show_data_hash sha256` sul `.bin`: se `extradata_hash != 7201ce80…` è confermata |
| 2 | Voce di cache poisoning: un derivato video è salvato sotto `assets/audio/<sha>` e riusato da tutti | `ffprobe` del `.bin` (stream video/audio) e confronto con il piano compilato |
| 3 | Il piano certifica un file e il Master ne consegna un altro | confronto tra `compiled_render_plan_json` (sha asset) e il file consegnato; il worker rifiuta per contratto |

In tutti i casi serve un dato che oggi manca: **la mappa SHA cache → asset sorgente /
indice di piano**. Senza, dal Producer non si può risalire alla clip colpevole.

## Fix proposto

1. **Master (bloccante).** Per ogni asset materializzato in
   `asset-cache/assets/audio/<sha>` (stock pool, intro, background): preservare i byte
   della sorgente o normalizzare all'`avcC` canonico (49 byte,
   `7201ce80a2b2b32a0c1a89501851099f267c1767d59ff799db744f72032aae5a`) prima del mux.
   Se il file cambia, aggiornare l'asset nel piano e ricalcolare
   `compiled_render_plan_sha256` (nessuna sostituzione silenziosa).
2. **Worker (diagnostica).** In `PACKET_COPY_FAILED` includere `source_asset_id`,
   indice/segmento del piano, `expected_kind` e gli stream realmente trovati. Oggi
   l'errore nomina solo lo SHA della cache.
3. **Cache.** Dopo il fix del Master, invalidare `cb391896…` sul worker e rifare la
   derivazione; aggiungere un comando di eviction documentato per i casi di cache
   poisoning.
4. **Producer.** Nessuna modifica al payload: sorgenti e piano sono già canonici.
   Non aggirare il problema togliendo le intro o il corpo stock (cambierebbe il
   deliverable richiesto).
5. **`audio_finalize` (difetto separato).** r4d:
   `audio_finalize FAILED duration_ms=0 error_code=""`, run ancora `RUNNING` /
   `UNKNOWN_STAGE`, job chiuso con `NO_ERROR_CODE`. Va persistito codice e stage
   (ticket 03), altrimenti il fallimento non è diagnosticabile.
6. **`bgm6.mp3` (difetto separato).** Il file è un MP4 H.264 1920×1080 + AAC:
   `ffprobe` mostra stream 0 `h264 Main`, stream 1 `aac LC`; SHA-256
   `16310809f570d87cfa53dad3e5ac55f9624a93f36df271903e845f0742ffbb3b`.
   Va sostituito con un audio-only. Non è la causa di questo blocco (r4e non usa BGM),
   ma qualunque job con BGM infila un video nella lane audio.

## Criteri di accettazione

- Replay del payload r4e → job `SUCCEEDED`, MP4 finale 35–50 min, 15 overlay/scena,
  voce `it-IT-GiuseppeMultilingualNeural` a `-12 Hz`, zero `PACKET_COPY_FAILED`.
- Stesso payload eseguito due volte: la seconda run usa la cache e non fallisce.
- L'errore `PACKET_COPY_FAILED` contiene l'asset sorgente e il segmento, non solo lo
  SHA della cache.
- `ffprobe` del file rifiutato → `extradata_hash=SHA256:7201ce80…ae5a` (dopo il fix).
- `ffprobe data/media/sound_effects/bgm6.mp3` → solo stream audio.
- Un fallimento tipo r4d ha `error_code` e `stage` persistiti, con `finished_at` valorizzato.

## Comandi di verifica

```bash
# 1. Sul worker/Master: il file rifiutato deve avere l'avcC canonico
ffprobe -v error -select_streams v:0 -show_data_hash sha256 \
  -show_entries stream=extradata_hash -of default=nw=1 \
  /var/lib/velox-worker/asset-cache/assets/audio/cb/cb391896925b5a4555d7687bc86948c300fb0d0d97e404e6e34bdc36a3abdc68.bin
# atteso: extradata_hash=SHA256:7201ce80a2b2b32a0c1a89501851099f267c1767d59ff799db744f72032aae5a

# 2. Replay del payload (dopo il fix del Master e l'eviction della cache)
cd refactored
scripts/submit-and-poll.sh \
  ops/jobs/generated/albano-romina-20261207-6scenes-r4e-giuseppe-basso.json \
  albano_romina_20261207 r4e-replay 3600
# atteso: SUCCEEDED, nessun PACKET_COPY_FAILED

# 3. BGM6 deve essere audio-only
ffprobe -v error -show_entries stream=codec_type -of csv=p=0 data/media/sound_effects/bgm6.mp3
# atteso: audio
```

## Cronologia della giornata

| Ora UTC | Revisione | Payload | Esito |
|---|---|---|---|
| 18:59 | r4 | ducked + BGM | FAILED in `GENERATING_SCENE_TEXT` (non questo difetto) |
| 19:12 | r4b | ducked + BGM | `PACKET_COPY_FAILED` (`cb391896…`) |
| 19:22 | replay r4b | ducked + BGM | `PACKET_COPY_FAILED` (stesso hash) |
| 19:31 | r4c | voiceover_only + BGM | `PACKET_COPY_FAILED` (stesso hash) |
| 19:41 | r4d | voiceover_only, no BGM | `audio_finalize` FAILED 0 ms, `NO_ERROR_CODE` |
| 19:53 | r4e | ducked, no BGM | `PACKET_COPY_FAILED` (stesso hash) |

Il voiceover delle run è in
`data/media/voiceovers/cleaned_scene_run_18353cfe-0ed4-_5d425b71_produzioni-20261207_*_it.mp3`
(6 file, 37,63 min totali). Il payload r4e è in
`ops/jobs/generated/albano-romina-20261207-6scenes-r4e-giuseppe-basso.json`.

## Note

- Questo ticket è un **fallimento hard** del mux, diverso dal ticket 05 (35/74 segmenti
  ri-encodati a fine pipeline per `source_decoder_configuration`, un problema di costo).
- Il repo del Master non è in questo workspace (come già il 2026-11-16): la modifica e la
  verifica del punto 1 vanno fatte nel repository del Master.
- Il worker è fail-closed di proposito: non va allentato il pin per far passare il job.
  Un MP4 con decoder configuration mista sarebbe peggio di un job rosso.

## Aggiornamento Producer locale — 2026-12-08

L'errore `segment-0299` del job Albano r4s non proveniva da un asset condiviso
alterato dal Master. Il Producer aveva creato a runtime il frammento
`cb391896…a3abdc68` dal clip Drive `1C83J9yAfugKqeJGRQhGHWpCTt1hvdLG5`
(`post_segments[2]`, scena `scene-3-sanremo`, 5 s). La sorgente catalogata ha SHA
`29b6e14f…b1` e il frammento non certificato non era entrato nella cache locale.

Correzioni applicate al Producer:

- Il `SegmentPreparer` ora rifiuta la preparazione quando il packet-copy
  certificato non è possibile; non ripiega sulla codifica locale. L'errore
  riporta segmento, asset, Drive file ID e SHA sorgente. La versione della cache
  è stata incrementata per non riusare frammenti creati dal vecchio fallback.
- Il frammento viene sondato e certificato prima di pubblicazione o inserimento
  in cache; il fallimento della certificazione è ora bloccante.
- Il preflight dei clip video legge i fatti `assemblyready` dal catalogo e
  rifiuta le righe non misurate o non conformi prima di TTS e rendering.
- `DefaultCutModeResolver` ammette il packet-copy YouTube solo quando l'hash
  dell'extradata corrisponde al profilo canonico.

Questo chiude i percorsi fail-open osservati, ma non rende assembly-ready i clip
YouTube preesistenti: vanno normalizzati e re-indicizzati off-runtime prima di
un nuovo job. I byte del file Drive non stati modificati in questo intervento.

### Reindex in place delle clip Bolloré — 2026-12-08

Separato da questo blocco, ma chiude il residuo «i clip YouTube preesistenti
vanno re-indicizzati»: 5 righe `yt_*` del payload `bollore-clip-verify` sono
state ri-indicizzate **in place** con `admin index-drive-clip --asset-id`
(conservano l'asset ID), passano da extradata assente a `7201ce80…ae5a` e il
preflight risponde `ok:true` con 0 problemi. Il clip
`1C83J9yAfugKqeJGRQhGHWpCTt1hvdLG5` di r4s **non** è stato toccato: la sua
normalizzazione e il replay r4e restano aperti.
