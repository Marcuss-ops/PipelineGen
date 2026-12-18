# PipelineGen #139 — [P1] Tagli YouTube: copy-first certificato, encode solo quando necessario

Fonte: https://github.com/Marcuss-ops/PipelineGen/issues/139

Stato GitHub: open; aggiornamento: 2026-12-18T06:44:49Z

# 13 — [P1] Tagli YouTube: copy-first certificato, encode solo quando necessario

**Stato:** aperto / da implementare o certificare. **Data:** 2026-12-18. **Owner tecnico:** PipelineGen. Fonte: report telemetrico fornito (13–17/12), repository main consultato il 18/12; i dati live non sono stati riletti. I target sono proposti, non risultati già ottenuti.

## Evidenza
Report 2.262 cut media 26,5s, config.example.yaml:239 codec libx264 (la config live non è nel repo). NVENC poco utilizzato non significa che x264 sia inutilmente incompatibile: stock/Clips Process devono mantenere profilo canonico, input YouTube variabile. Collegato #135 e ticket 11.
## Implementazione
1. Strumentare youtube.cut per download/source probe, decode/scale, encode, fsync, cert/index; distinguere queue da runtime. Campionare file sorgente e risultato; estrarre codec, avcC, GOP closed/keyframe, dimensioni, frame rate, color metadata, frame counts, timestamp/audio.
2. Decisione unica per cut: se source già certificata target e start allineato a IDR e finestra chiusa su frame grid, usare packet-copy su range esatto e post-probe; altrimenti encode una sola volta nel target richiesto. Non dichiarare stream-copy se trimming non allineato, GOP aperto, VFR incongruente o scaling necessario.
3. Per library canonica x264 mantenere target e ottimizzare preset/threads solo con certificazione qualità/avcC invariata. NVENC lane solo con target native ammesso dal registry e reale downstream omogeneità; no passaggio globale codec a h264_nvenc, no doppia codifica. Concordare planner output identity e cache recipe; preservare audio/slates e subtitles allineati.
4. Ottimizzare batching per source (download unico ove conveniente, indicizzazione keyframe una volta, parallelismo bounded CPU/GPU, cleanup on cancel); contenuti già processati riusati per SHA + finestra + target + recipe/version. Backpressure su GPU/IO/VRAM.
5. Canarizzare flags copy_first/native target per nuovi asset, non reingest massivo o mutazione old SHA. Certificare output frame count, timestamp starts/monotonicity, avcC e decoded representative frames prima indexing.
## Accettazione
- Corpus YouTube AVC/VP9/AV1, VFR, GOP aperto, non-IDR, target canonico già pronto, mixed stock, audio non allineato. Output byte copy dove eleggibile, exact decoded target frame range dove encode; final assembly copy-only valido.
- P50/P95 cut per lane e percentuale copy/encode, CPU/NVENC, ingest wall/queue, qualità/cost; obiettivo 2–4s solo per casi copy/native dimostrati. Rollback x264 certificato, non eliminare cache vecchia finché referenziata.

## Documento operativo
[Ticket Markdown](https://github.com/Marcuss-ops/PipelineGen/blob/docs/perf-forensic-20261218/docs/tickets/perf-forensic-20261218/13-youtube-copy-first-ingest.md) (branch di documentazione, non produzione).
