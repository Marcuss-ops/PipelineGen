# 06 — [P1] Long polling dello status e dry run senza side-effect

**Server:** Master 51 (+ Producer 77 per l'uso). **Priorità:** P1. **Data:** 2026-12-18. **Correlati:** PipelineGen #140 (dry-run V2 Producer-side), #134 punto 4 (status/event Producer-side).

**Stato 2026-12-18:** lato Producer IMPLEMENTATO — `Client.PollLongWait` (default 25s in `New`), `attach()` invia `GET /api/v1/jobs/{id}?wait=<wait>` con attesa limitata al budget residuo e degradazione automatica a polling semplice se il Master rifiuta (400/405/406/422/501) o ignora il parametro (risposta pending immediata < 500ms). Test: `client_longpoll_test.go` (wait onorato con poche richieste; fallback su 400; degradazione su pending immediato; sentinella `errRemoteLongPollUnsupported`). Resta lato Master: endpoint `?wait=25s` e `?dry_run=true`.

## Problema

715 richieste HTTP per episodio: il Producer polla ogni 3 s (`PollInterval: 3*time.Second`, `client.go:214`) per tutta la durata del render, con `PollTimeout: 2h`. Il polling stretto occupa risorse che servono ai trasferimenti e non c'è modo di chiedere al Master "avvisami quando cambia qualcosa entro 25 s".

## Implementazione per filo e per segno

1. **Long poll:** `GET /api/v1/jobs/{id}/status?wait=25s` — risponde alla **prima** variazione di stato significativa o allo scadere dell'attesa (204/`still-pending`). Il Master blocca la richiesta su un canale di notifica per job, non su busy-loop.
2. **Cosa è "variazione significativa":** transizione di macchina a stati, cambio di `RuntimeAssetsPending`, errore registrato, completamento fase. Basso rumore: non ogni progresso di byte.
3. **Limiti:** `wait` cap lato server (es. 30 s) per stare sotto ogni timeout intermedio; rilascio immediato su cancellazione del job; nessuna connessione long-poll tiene occupati i percorsi di trasferimento (pool separato o limite dedicato).
4. **Producer:** `client.attach()` usa il long poll come tick primario, mantenendo l'intervallo legacy come fallback se il Master non supporta il parametro (negoziazione per risposta/404). `PollInterval` resta il default di compatibilità.
5. **Dry run:** `POST /api/v1/jobs/prepare?dry_run=true` valida completamente il manifest **senza**: creare job, riservare slot, scaricare asset, avviare FFmpeg, generare effetti collaterali. Idempotente e cacheabile per `plan_sha256`.
6. **Composizione:** il dry-run del Master riusa la stessa funzione di validazione del prepare reale (una sola verità): struttura, finestre, identity, compatibilità stream-copy (ticket 04). Il Producer lo chiama nel gate post-TTS del ticket #140, prima di qualunque lavorazione costosa.

## Test obbligatori

- Job che cambia stato dopo 8 s con `wait=25s`: risposta entro ~8 s con il nuovo stato.
- Job che non cambia nulla in 25 s: risposta di scadenza, nessun errore.
- Dry-run su piano invalido: 422 deterministico con violazioni elencate, **zero** righe job/slot/asset create nel DB (verifica post-condizione).
- Dry-run su piano valido due volte consecutive: stessa risposta, nessun side-effect duplicato.
- Saturazione: 50 long-poll concorrenti non degradano il throughput dei PUT CAS (ticket 03).

## Accettazione

- Richieste HTTP per episodio in calo misurato (obiettivo indicativo: ordine di grandezza in meno, da validare su canary).
- Incompatibilità del piano scoperte nel dry-run, mai dopo il render (con #140).
- Rollback: Producer torna a `PollInterval` puro con un flag; endpoint dry-run ignorable.

## Tracciamento

Ticket locale; da aprire sul repo del Master. Producer-side: #140 (gate e validator V2), #134 punto 4.
