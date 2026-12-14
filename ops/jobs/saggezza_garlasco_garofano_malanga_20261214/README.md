# Saggezza Garlasco/Garofano + Malanga + Corona — 2026-12-14

Tagli scelti solo dalle trascrizioni API (`/api/clips/transcript`, lingua it), non visti a vista.
Limiti: clips max 40s (Rai max 15s su tutti i segmenti), hook/micro max 15s.
Drive: Malanga `1cNmJFAKBaHTbAhcnNDoDMyuik2CsmvVv`; Garofano (creata 2026-12-14) `1VWuLse3zHSKTwaRgWzjTzmwemuezBay0` dentro Garlasco `1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp`.
Linguaggio Garofano prudente: indagato/presunto/secondo il racconto; nessuna affermazione di colpevolezza come fatto provato.

## Batch 1 (9 job) — jobs.json
- malanga-lTkQscFN7Go job_1797264953638929685_342dc5f0 SUCCEEDED — 14/14 file Drive (subfolder 20261214-malanga-lTkQscFN7Go)
- garofano-35JYkgN-ubY job_1797264953088500745_1d4375c4 FAILED retry exhausted — 9/11 file presenti su Drive, NON reinviato per evitare doppioni
- garofano-ZLELrjz1DBI job_1797264953572022049_8718d324 SUCCEEDED — 10/10 Drive
- garofano-M521rd7e5OA job_1797264953290829036_97fbfcf1 SUCCEEDED — 11/11 Drive
- garofano-vIDUVoKggjU job_1797264953447523274_a7e79e74 FAILED retry exhausted — 9/10 file presenti su Drive, NON reinviato
- garofano-MtbBKKKxu6E job_1797264953365839066_97af8603 SUCCEEDED — 14/14 Drive
- garofano-CVrde2Qtoow job_1797264953154864346_156ad223 SUCCEEDED — 12/12 Drive
- garofano-vR20fwDsaQc job_1797264953508137763_ff2219cb SUCCEEDED — 9/9 Drive
- garofano-h8KXeCYZAZQ job_1797264953223528202_d7020fa2 SUCCEEDED — 14/14 Drive

## Add2 — video lunghi, clip aggiuntive (add2/jobs.json)
Su richiesta utente (video da quasi un'ora, molte più clip):
- malanga-lTkQscFN7Go-add2 job_1797265679933537499_2aa51612 SUCCEEDED — 20/20 Drive (12 clip + 4 hook + 4 micro, subfolder ...-add2)
- garofano-h8KXeCYZAZQ-add2 job_1797265679973628003_7499b554 SUCCEEDED — 22/22 Drive (14 clip + 4 hook + 4 micro)

Combinato Malanga lTkQscFN7Go: 20 clip + 7 hook + 7 micro = 34 segmenti (`output/malanga-lTkQscFN7Go-combined.json`).

## Add3 — video aggiunti dall'utente (add2/jobs-add3.json)
- corona-PfYm8NltfT0 job_1797266301633494146_b994c125 SUCCEEDED — 20/20 Drive (12+4+4), subfolder 20261214-corona-PfYm8NltfT0 in Garofano; soggetto Fabrizio Corona, non Rai
- garofano-o7RqneY0p7Y job_1797266301677017700_f75e7841 SUCCEEDED — 42/42 Drive (32 clip + 5 hook + 5 micro), subfolder 20261214-garofano-o7RqneY0p7Y; Bugalalla Crime 63 min, non Rai

Totale batch: 105 (batch1) + 42 (add2) + 62 (add3) = 209 segmenti pianificati; su Drive verificati con drive-ls --recursive: batch1 103/105 (mancano 2+1 per i due FAILED Rai con file parziali), add2 42/42, add3 62/62.
Audit ANN non eseguito in questo batch.

Note: payloadlint ok su tutti gli envelope; build con snap ai cue (tolleranza 4s) e taglio forzato al limite dopo arrotondamento MM:SS.

## Recover segmenti mancanti (2026-12-14)

Mancavano 3 segmenti dei due job Rai FAILED (35JY: clip4+hook2; vIDU: hook2). Tutti gli altri video del batch erano già completi su Drive (206/209). CLeuZ_O_BMY resta escluso (scartato prima: 150s generico). Nessun nuovo video dal canale @lugarofano aggiunto in questo passaggio.

- Primo reinvio recover: job_1797267540304936715_9b73e239 e job_1797267540333278061_7ed484a3 FAILED al 95% — ffprobe_validation_failed, durata reale ~1,8-1,9s più corta del previsto (tolleranza 1,0s), 0 file nuovi su Drive. Causa: i video Rai finiscono prima del previsto (35JY ultimo cue 179,2-182,7; vIDU frase completa a 82,8).
- Corrette le finestre accorciando le end (35JY 03:03 -> 03:01; vIDU 01:25 -> 01:23), stessi topic/vector/summary, stessa subfolder, limiti Rai 15s, chiavi nuove recover2.
- Recover2: job_1797267659016779984_84f5f86f (35JY, 2 segmenti) SUCCEEDED 100%; job_1797267659048138520_20332dee (vIDU, 1 segmento) SUCCEEDED 100%.
- File nuovi verificati su Drive: yt_35JYkgN-ubY_172_181_v1_chi-controllava-chi...mp4, yt_35JYkgN-ubY_175_181_v1_chi-controllava-chi.mp4, yt_vIDUVoKggjU_73_83_v1_il-sospetto-dei-pm...mp4.
- Drive Garofano finale (drive-ls --recursive, cartella 1VWuLse3zHSKTwaRgWzjTzmwemuezBay0): 175 mp4 — corona-PfYm8NltfT0 20/20, 35JYkgN-ubY 11/11, CVrde2Qtoow 12/12, M521rd7e5OA 11/11, MtbBKKKxu6E 14/14, ZLELrjz1DBI 10/10, h8KXeCYZAZQ 14/14, h8KXeCYZAZQ-add2 22/22, o7RqneY0p7Y 42/42, vIDUVoKggjU 10/10, vR20fwDsaQc 9/9. Malanga lTkQscFN7Go invariato 34/34. Totale batch: 209/209 segmenti su Drive.

## Recheck finale sottotitoli + ANN (2026-12-14)

Sottotitoli:
- Transcript API (GET /api/clips/transcript, language=it): 35JYkgN-ubY ok, 81 cues; vIDUVoKggjU ok, 42 cues. Lingua it in entrambi.
- File sottotitoli separati su Drive: assenti. Conteggi dal drive-ls finale: 175 mp4, 0 .srt, 0 .vtt, 0 .ass, 0 .json nella cartella Garofano.
- Stream sottotitoli incorporati nei mp4: non verificati. ffprobe e presente sul host, ma bin/admin non ha un comando di download Drive documentato (drive-download non esiste); non ho inventato comandi.
- Catalogo media: gli asset dei segmenti recover sono ACTIVE con text_tracks transcript READY (lingua it, provider whisper): yt_35JYkgN-ubY_172_181_v1 (track id 21393), yt_vIDUVoKggjU_73_83_v1 (track id 21394). Anche yt_lTkQscFN7Go_220_256_v1 e ACTIVE con 2 text_tracks transcript READY.

Indicizzazione ANN (POST /api/media/search, mode ann):
- Query ampie senza filtro (es. 'Luciano Garofano Garlasco', 'Corrado Malanga realta virtuale', 'Fabrizio Corona'): 20 hit ciascuna, ma nessun id dei video di questo batch tra i primi 20. Risultati generici (stampa/web), non clip di questo batch.
- Query specifica 'convegno fantasma conti 2014 Garofano': 20 hit, nessun asset di questo batch tra i primi 20; hit Garofano generici da altri contenuti.
- Query con filtro source=youtube 'Viviamo in una Realtita Virtuale Malanga coscienza alieni': trova le clip Malanga di questo batch, es. yt_lTkQscFN7Go_220_256_v1, yt_lTkQscFN7Go_3461_3474_v1, yt_lTkQscFN7Go_1464_1473_v1 e altre clip lTkQscFN7Go. Le clip Malanga risultano quindi indicizzate e trovabili con query sul contenuto.
- Query con filtro source=youtube 'Luciano Garofano 35JYkgN-ubY': 2 hit, nessuno dei due e un asset di questo batch. Gli asset recover risultano nel catalogo (ACTIVE, transcript READY, vedi sopra) ma non emergono con le query ANN provate in questo recheck.
Conclusione ANN: indicizzazione confermata dalle query solo per le clip Malanga; per Garofano/Corona non trovate con le 6 query provate il 2026-12-14. Non eseguo reindex: nessun endpoint documentato invocato in questo passaggio.

payloadlint ok su payload batch1, add2, add3, recover e recover2.
Nessun commit/push in questo passaggio.

## Recheck finale 2 — sottotitoli incorporati e ANN (2026-12-14)

Controllo su campioni reali (non tutti i 209 file uno per uno).
Nessun sudo usato, nessun commit/push.

Sottotitoli incorporati (ffprobe, stream):
- Campioni provati (4 mp4 locali in data/media/clips/general/): yt_35JYkgN-ubY_172_181_v1, yt_lTkQscFN7Go_220_256_v1, yt_PfYm8NltfT0_1464_1475_v1, yt_vIDUVoKggjU_73_83_v1.
- Risultato uguale nei 4 campioni: solo video h264 + audio aac. Nessuno stream sottotitoli dentro gli mp4.
- Trascrizioni presenti fuori dal video: file .txt uguale nome accanto a ogni mp4 provato (testo whisper, lingua it). Esempio: yt_35JYkgN-ubY_172_181_v1_chi-controllava-chi-nel-mondo-piccolo-de.txt.
- Catalogo: asset campione ACTIVE e INDEXED, has_embedding true, text_tracks transcript READY (it, whisper) — yt_35JYkgN-ubY_172_181_v1 e yt_lTkQscFN7Go_220_256_v1 letti da API; track vIDU recover vista nel recheck 1.

ANN (POST /api/media/search, mode ann) — causa dei mancati hit precedenti:
- Le query ampie senza filtro tornano risultati web/stampa generici e non mostrano le clip del batch nei primi 20.
- Con query breve sul tema + filters source=youtube le clip si trovano:
  - 'Garofano Accademia Testi incompatibilita Stasi': trovate clip 35JYkgN-ubY (37_47, 28_42), M521rd7e5OA e vIDUVoKggjU_18_31.
  - Testo esatto 'generale nipote perito avvocato stessa accademia chi controllava chi': primi hit yt_35JYkgN-ubY_172_181_v1 e yt_35JYkgN-ubY_175_181_v1 (segmenti recover2).
  - 'Fabrizio Corona registrazioni Ben Paolo avvocato' e 'Fabrizio Corona': trovate clip PfYm8NltfT0 (1464_1475, 1454_1487, 818_833, 1065_1102).
  - Enumerazione source_id=35JYkgN-ubY: 11/11 clip del video.
  - Query 'Garlasco Garofano' + youtube: 15 hit, nessun asset del batch tra i primi risultati.
- Indici: gli asset campione sono INDEXED con embedding presente. Nessun backfill/reindex eseguito, perche non serviva: il problema era la query, non l'indice.
Conclusione: sottotitoli non incorporati (solo audio/video), trascrizioni disponibili come text_tracks/.txt; ANN confermata per Malanga, Garofano e Corona con query brevi sul tema.

Copyright check 2026-12-14: payloads verified with copyright {zoom_percent:5, mirror:true, old_tv_audio:true} on all jobs of this batch. Sample frame check (Hy_ZyslOgFk 111-124 vs source, offsets 2s and 5s): clip is much closer to mirrored source (mean abs diff ~30-33) than to normal source (~61-65), so mirror treatment is present in the produced files. No reprocessing done, to avoid duplicates.
