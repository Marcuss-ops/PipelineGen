# PipelineGen #143 — [P1] Materializzazione sottotitoli per lingua richiesta, non inglese eager

Fonte: https://github.com/Marcuss-ops/PipelineGen/issues/143

Stato GitHub: open; aggiornamento: 2026-12-18T06:47:58Z

# 16 — [P1] Materializzazione sottotitoli per lingua richiesta, non inglese eager

**Stato:** implementazione parziale; verifica funzionale locale superata, canary non eseguito. **Data:** 2026-12-18. **Owner tecnico:** PipelineGen.

## Evidenza
Query read-only su SQLite locale, 2026-12-13..19 UTC, payload deduplicati per job e lingua annidata in `items[]`: 837 job `it→en` (8,02 h) e 139 `en→it` (3,55 h). Questi tempi sono runtime associato alle coppie, non prova che tutte le traduzioni EN fossero inutili. Il `config.yaml` corrente limita il fan-out a `[it]`; il processo attivo non espone un override `PIPELINEGEN_TEXTTRACKS_MATERIALIZE_LANGUAGES`. Il motivo storico delle richieste EN non è registrato nei payload disponibili.
## Implementazione
1. Query telemetria raggruppata per source_lang/target_lang, source SHA, project series, reason eager/on-demand, provider/queue, success/error/cache; misurare quota EN mai letta in finestra retention, distinguere ASR italiano necessario da traduzione inglese.
2. Definire policy per progetto: lingue obbligatorie = source canonical + espliciti target voiceover/subtitle/index richiesti. Per serie solo IT, canary config materialize_languages:[it] se il significato della chiave confermato; se [] significa default all, NON usarlo come disabilitazione. Conservare tracce esistenti, niente delete massiva/backfill.
3. Su cambio target EN/altro o richiesta reale, gate preflight invoca EnsureTranslatedSubtitleTrack con source SHA, target, version traduttore/cue recipe; singleflight e outbox dedup, idempotency, language normalization. Definire stati NO_SPEECH/READY/PENDING/FAILED e retry; non generare traduzione se NO_SPEECH dichiarato.
4. Evitare eager da ingest e da reconciler, non impedire indexing o search multilingue dove richiesti. Feature flag per progetto, metrics per target e trigger; timeout on-demand esplicito, readiness per consumer.
## Accettazione
- Ingest italiana nuova -> nessun job EN salvo richiesta; ASR/track IT e cue preflight invariati. Avviare episodio EN -> materializzazione demand una volta anche con richieste concorrenti, successivo reuse.
- Test source multilingue, lingua non normalizzata, no speech, failure/retry e cambi policy, consumer che richiede EN. Misurare ore risparmiate attribuibili SOLO a EN evitato e p95 latenza prima richiesta; zero regressioni funzionali.
- Rollback policy [it,en] per serie che necessitano; mantenere cache esistente, non ritardare transcodifica per falsi risparmi.

## Documento operativo
[Ticket Markdown](https://github.com/Marcuss-ops/PipelineGen/blob/docs/perf-forensic-20261218/docs/tickets/perf-forensic-20261218/16-subtitle-language-demand-driven.md) (branch di documentazione, non produzione).

## Verifica locale — 2026-12-18

- `materialize_languages: [it]` filtra i target della fan-out e la lingua
  sorgente viene esclusa; per un asset italiano nuovo non viene accodata una
  traduzione inglese. Il fan-out vuoto conserva intenzionalmente il vecchio
  comportamento, quindi `[it]` è una policy esplicita e non una disattivazione
  implicita.
- `EnsureTranslatedSubtitleTrack` normalizza BCP-47, riusa una traccia READY,
  accorpa richieste concorrenti, rifiuta NO_SPEECH e restituisce errori di
  materializzazione al chiamante senza fallback alla lingua sorgente.
- Passano i test dei pacchetti `assets/texttracks`, `youtube/jobs`,
  `youtube/usecase`, `app/wiring/buildbundle` e `postgres/media`.
- Non sono ancora dimostrati provider retry/cache su un canary reale, p95 della
  prima richiesta, né ore effettivamente risparmiate. Il ticket resta aperto in
  attesa di canary e metriche attribuite alla causa della richiesta.
