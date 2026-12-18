# 16 — [P2] Materializzazione sottotitoli per lingua richiesta, non inglese eager

**Stato:** aperto / da implementare o certificare. **Data:** 2026-12-18. **Owner tecnico:** PipelineGen. Fonte: report telemetrico fornito (13–17/12), repository main consultato il 18/12; i dati live non sono stati riletti. I target sono proposti, non risultati già ottenuti.

## Evidenza
Report 978 job asset.text.materialize, 11,49 h cumulate in 5 giorni su tutte le materializzazioni; non sono automaticamente 11,49 h di sole traduzioni EN. Config deploy citata [it,en] e produzioni IT, supporto EnsureTranslatedSubtitleTrack riferito. config.yaml live non tracciata; verificare override effettivo e consumer. Collegato #125/#135.
## Implementazione
1. Query telemetria raggruppata per source_lang/target_lang, source SHA, project series, reason eager/on-demand, provider/queue, success/error/cache; misurare quota EN mai letta in finestra retention, distinguere ASR italiano necessario da traduzione inglese.
2. Definire policy per progetto: lingue obbligatorie = source canonical + espliciti target voiceover/subtitle/index richiesti. Per serie solo IT, canary config materialize_languages:[it] se il significato della chiave confermato; se [] significa default all, NON usarlo come disabilitazione. Conservare tracce esistenti, niente delete massiva/backfill.
3. Su cambio target EN/altro o richiesta reale, gate preflight invoca EnsureTranslatedSubtitleTrack con source SHA, target, version traduttore/cue recipe; singleflight e outbox dedup, idempotency, language normalization. Definire stati NO_SPEECH/READY/PENDING/FAILED e retry; non generare traduzione se NO_SPEECH dichiarato.
4. Evitare eager da ingest e da reconciler, non impedire indexing o search multilingue dove richiesti. Feature flag per progetto, metrics per target e trigger; timeout on-demand esplicito, readiness per consumer.
## Accettazione
- Ingest italiana nuova -> nessun job EN salvo richiesta; ASR/track IT e cue preflight invariati. Avviare episodio EN -> materializzazione demand una volta anche con richieste concorrenti, successivo reuse.
- Test source multilingue, lingua non normalizzata, no speech, failure/retry e cambi policy, consumer che richiede EN. Misurare ore risparmiate attribuibili SOLO a EN evitato e p95 latenza prima richiesta; zero regressioni funzionali.
- Rollback policy [it,en] per serie che necessitano; mantenere cache esistente, non ritardare transcodifica per falsi risparmi.

## Tracciamento
https://github.com/Marcuss-ops/PipelineGen/issues/143
