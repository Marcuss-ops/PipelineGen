# 05 — Estrazione clip: un solo passaggio e riuso tra episodi

**Data:** 2026-12-16
**Priorità:** P1 — 19.225 s di taglio e tre transcode per clip evitabili
**Area:** `refactored/internal/capabilities/assets/videomuscles/youtube_pipeline.go`,
`internal/capabilities/mediaexec/cut_mode_resolver.go`,
`internal/capabilities/youtube/ports/ports.go`,
`internal/app/modules/assets/register_sourcing.go`,
`config.yaml` (`youtube_global_concurrency`, `youtube_section_concurrency`)
**Spreco:** Sovra-elaborazione (transcode in più) + lavoro ripetuto
**Stato:** APERTO

## Sintomo misurato (2026-12-16, fino ~16:20 UTC)

| Voce | Valore |
|---|---:|
| `youtube.cut` | **771** × 24,9 s medi = **19.225 s** |
| `youtube.segment_fanout` | 93 × 168,5 s medi |
| `youtube.section_staging` | 85,3 s medi |
| Transcode per clip | **3**: x264 estrazione → Chronon (NVENC) → x264 canonico |
| Video con doppia estrazione | **5 su 89** |
| Clip comuni tra episodi malanga | **20–38** per coppia (83 uniche per episodio, 84 segmenti) |

Il percorso attuale taglia ogni clip con un canonico x264, poi un render
localizzato la ricodifica su GPU (Chronon/NVENC) e infine RenderingGen la
ricodifica di nuovo in x264 per l'`avcC` canonico. Tre passaggi di encoder
per lo stesso minuto di video.

## Evidenza nel codice (verificata)

- `internal/capabilities/assets/videomuscles/youtube_pipeline.go:208-330`:
  il commento dichiara «single-pass contract» ma il percorso usa
  `CutAndNormalize` (encoder canonico) o `CutCopy`; non c'è riuso tra
  chiamate né chiave per finestra `(video, start, end)`.
- `internal/capabilities/mediaexec/cut_mode_resolver.go`: il resolver decide
  copy vs normalize in base alla conformità della sorgente al profilo
  canonico (`CutModeCopy` solo se già canonica e boundary-safe).
- `internal/capabilities/youtube/ports/ports.go:218-227`:
  `YouTubeClipExistencePort.FindExistingClipID(ctx, videoURL)` deduplica
  solo per URL di video, non per finestra `[start, end]`.
- `internal/app/modules/assets/register_sourcing.go:418-451`:
  implementazione del probe sopra.
- `config.yaml:97,100`: `youtube_global_concurrency: 6`,
  `youtube_section_concurrency: 3`.

## Passo 0 — misura della catena

Per 3 clip reali, seguire i tempi con i log e i receipt:

```bash
# taglio YouTube: durata e comando/encoder
journalctl -u pipelinegen --since '20 minutes ago' --no-pager -o cat \
 | grep -E 'youtube\.cut|using pre-downloaded video|local cut'
# ricevute e passaggi canonici
journalctl -u renderinggen-worker --since '20 minutes ago' --no-pager -o cat \
 | grep 'canonical output emitted'
```

Scrivere nel ticket: tempo di estrazione per clip, tempo Chronon,
tempo canonical, e quanti `CutModeCopy` vs `CutModeNormalize` sono stati
scelti (per capire se il canonico iniziale è davvero necessario).

## Passo 1 — un solo passaggio: non produrre il canonico x264 che verrà ricodificato

Il taglio iniziale serve solo a passare al render overlay o a essere
pubblicato tal quale:

1. se la clip è destinata a un render localizzato/overlay (caso malanga):
   l'output del taglio è un **intermedio** che verrà ricodificato da
   Chronon; usare `CutModeNormalize` con un encoder rapido (o copy se il
   resolver lo consente) e **non** il profilo canonico x264. La certificazione
   canonica avviene una sola volta sull'output finale.
2. se la clip è pubblicata da sola (nessun overlay): tenere il percorso
   canonico attuale, che è già single-pass (`CutCopy` o `CutAndNormalize`).
3. il punto di decisione è il payload/executor che conosce l'uso finale:
   aggiungere un campo esplicito (es. `extraction_target: "overlay"` /
   `"publish"`) vicino a `canonicalYouTubeCutOptions` in
   `youtube_pipeline.go:141`, e usarlo in `cut_mode_resolver.go` per non
   imporre l'identità canonica a un intermedio.
4. non emettere l'evento di certificazione canonica né il receipt di
   assembly-readiness per un intermedio.

Dipendenza: se il ticket 04 (render unico episodio) è attivo, il percorso
overlay non ha nemmeno bisogno del taglio canonico per-segmento; questa
voce resta utile per i clip pubblicati singolarmente.

## Passo 2 — riuso per finestra `(video_id, start_ms, end_ms)` tra episodi

1. Definire la chiave di contenuto della finestra:
   `(source_video_id, start_ms, end_ms, keep_audio, audio_profile)`.
2. Nuovo port `ClipWindowExistencePort` in
   `internal/capabilities/youtube/ports/ports.go` (stesso stile di
   `YouTubeClipExistencePort`), con adapter in
   `internal/app/modules/assets/register_sourcing.go` che cerca in
   `media_assets` / `media_asset_sources` la finestra esistente e
   restituisce l'asset id; errore = fail-closed (non «non trovato»).
3. Chiamarlo nel fan-out di estrazione **prima** di pianificare
   `youtube.cut` (`youtube.segment_fanout`): su hit, saltare il taglio e
   referenziare l'asset esistente; su miss, estrarre e registrare.
4. Indice unico in PostgreSQL sulla chiave della finestra (migrazione con
   `CREATE UNIQUE INDEX ... WHERE ...`); attenzione alle clip con stesso
   range e audio diverso.
5. Riusare anche la sorgente mirrorata: la stessa `(video_id, finestra di
   sezione)` non deve essere scaricata due volte (i 5 video su 89 estratti
   due volte); `youtube.section_staging` deve consultare prima la cache
   del mirror.

## Passo 3 — parallelismo staging e fan-out

Dopo 1–2, misurare: `youtube.segment_fanout` a 168,5 s medi e
`youtube.section_staging` a 85,3 s medi. Con `youtube_global_concurrency: 6`
e `youtube_section_concurrency: 3`, verificare nel log quante estrazioni
sono davvero sovrapposte. Se il fan-out è seriale per costruzione,
applicare la concorrenza già presente in configurazione e rifare la misura;
non alzare i valori senza una misura del collo reale.

## Criteri di accettazione

- [ ] Passo 0: catena di 3 clip con tempi e scelte copy/normalize scritti.
- [ ] Clip destinate all'overlay: un solo passaggio canonico finale
      (nessun canonico x264 intermedio); `ffprobe` dell'artefatto pubblicato
      ok.
- [ ] Riuso finestra attivo: sulle 5 clip comuni tra episodi, 0 nuovi
      `youtube.cut`; indice unico e test fail-closed.
- [ ] 0 download doppi della stessa sezione; test dedicato.
- [ ] Misura prima/dopo su un episodio: tempo di estrazione e conteggio
      `youtube.cut` in calo.

## Rischi e rollback

- **Riuso di un asset sbagliato** (stessa finestra ma audio non identico):
  la chiave deve includere `keep_audio` e il profilo audio; test di
  collisione.
- **Intermedio non certificato usato per pubblicazione diretta**: la
  decisione `overlay`/`publish` deve essere esplicita nel payload e validata
  in preflight; un'intermedia non deve mai essere assembly-ready.
- **Indice unico parziale**: se lo schema non copre i campi audio, usare
  una tabella dedicata di lookup finestra→asset.
- **Rollback**: flag di configurazione che riporta al percorso canonico
  per-segmento; il lookup finestra è additivo e si disattiva con flag.
