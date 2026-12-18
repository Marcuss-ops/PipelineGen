# 16 — [P1] Materializzazione sottotitoli per lingua richiesta, non inglese eager

**Stato:** parziale; codice e test unitari presenti, policy live, telemetria di domanda e A/B ancora da certificare. **Data:** 2026-12-18. **Owner tecnico:** PipelineGen. Priorità P1 per la misura corretta di 837 job it→en e 8,02 h di runtime associato (lettura live 13–19/12 UTC); è un candidato quick win, non risparmio già dimostrato.

## Evidenza
La lingua sorgente dei job batch è annidata in `items[].source_language`; una query al solo campo root falsifica la distribuzione. La lettura live corretta associa 837 job riusciti it→en a 8,02 h e 139 en→it a 3,55 h nella finestra 2026-12-13–19 UTC. Il database non registra il motivo di enqueue né prova che EN non sia stato consumato: le 8,02 h non vanno presentate come risparmio certo. Il codice versionato limita `materialize_languages` a `[it]` in `config.yaml`; il valore effettivo del servizio e i consumer EN restano da certificare. Collegato #125/#135.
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
