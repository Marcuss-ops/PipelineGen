# 19 — A2: doppio freno yt-dlp e `--version` a ogni chiamata

**Stato:** fatto nel repository; richiede restart del Producer.

## Sintomo

`max_concurrent_stock_downloads: 6` e `VELOX_CONCURRENT_VIDEO_EXTRACTS=6`, ma
il gate reale restava 3. In più ogni probe/sezione/frammento pagava l'avvio di
un processo Python aggiuntivo solo per il controllo versione.

## Causa

1. `internal/platform/downloader/downloader.go:254-276` legge
   `cfg.External.YoutubeGlobalConcurrency`, che non era impostato né in
   `config.yaml` né nel systemd → default 3 (`ytGateWidthDefault`).
2. `sectionConcurrency: 3` era hardcoded: il fan-out reale per video non era
   né visibile né configurabile.
3. `scripts/yt-dlp-pipeline` eseguiva `"$REAL_BIN" --version` a **ogni**
   invocazione (tranne `--version`), cioè un boot Python completo per ogni
   probe, sezione e frammento.

## Fix applicato

- `config.yaml` → `external.youtube_global_concurrency: 6` e
  `external.youtube_section_concurrency: 3`, con commento sul rapporto con
  `concurrency.max_concurrent_stock_downloads`.
- Nuovo campo `YoutubeSectionConcurrency`
  (`VELOX_YOUTUBE_SECTION_CONCURRENCY`, default 3) in
  `internal/platform/config/types_external.go`; `downloader.go` lo usa al posto
  del letterale.
- Guard versione con cache: stamp in
  `${XDG_CACHE_HOME:-$HOME/.cache}/pipelinegen/ytdlp-guard-<cksum>` contenente
  `size:mtime|MIN_VERSION|ok`. Il binario viene interrogato solo se lo stamp
  manca o non corrisponde. La sostituzione del binario (size/mtime) e un cambio
  di `PIPELINEGEN_YTDLP_MIN_VERSION` invalidano la cache.
- `PIPELINEGEN_YTDLP_VERSION_CACHE_DIR` permette di spostare la cache (utile
  per utenti di servizio con home read-only).

## Verifica misurata

Con un finto `yt-dlp` che incrementa un contatore solo su `--version`:

```text
first=0
second=0
version_launches=1
stamp=139:1796919114|2026.12.08|ok
```

Due invocazioni del wrapper → una sola esecuzione di `--version`.

## Rimanente / note

- `VELOX_CONCURRENT_VIDEO_EXTRACTS` nel systemd live va allineato a 6; il gate
  Go ora è 6, ma il limite del pool di estrazione è un'altra leva.
- Non alzare `youtube_section_concurrency` oltre 3 senza misurare: il prodotto
  gate globale × sezioni è il vero fan-out verso YouTube.
- Dopo il restart controllare i log per `429` e il contatore
  `VELOX_YOUTUBE_429_COOLDOWN_SECONDS`.

## Rollback

Riportare `youtube_global_concurrency` a 3 (o rimuoverlo) e riavviare. Il fix
della cache versione è indipendente e non ha effetti funzionali.
