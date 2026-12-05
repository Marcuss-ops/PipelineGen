# [P1] `jobs.new_jobs_paused` accettato e mai letto: la pausa operativa è un no-op

**Priorità:** P1
**Stato:** CLOSED (2026-12-05)
**Area:** 2 — contratti e validazione
**Owner suggerito:** `internal/capabilities/jobs` (enqueue) + `internal/platform/config`
**Rischio regressione:** Basso se si rimuove il knob; Medio se lo si cabla (un `true` in produzione fermerebbe gli ingressi)

## Evidenze

- `internal/platform/config/jobs.go:39` — `NewJobsPaused bool \`yaml:"new_jobs_paused" default:"false"\``
- Unica occorrenza in tutto il repository (esclusi `data/`, `ops/jobs/` e un oggetto `.git/lost-found`):

```text
$ rg -n 'NewJobsPaused' .
./internal/platform/config/jobs.go:39
```

- Nessun riferimento a `Paused`/`paused` in `internal/capabilities/jobs` né in `internal/platform/httpserver` (gate di ingresso HTTP).
- `internal/capabilities/jobs/service.go` non espone alcun controllo di pausa nell'enqueue.

## Perché è un problema architetturale

`new_jobs_paused` è una leva **operativa**: un operatore la usa durante un incidente per fermare nuovi ingressi mantenendo il drain dei job esistenti. Oggi il file di configurazione accetta la chiave, il boot la decodifica, e **nessun percorso la consulta**. Il risultato è un fail-open silenzioso: l'operatore crede di aver fermato il sistema mentre i job continuano ad essere accodati.

È anche un caso di `default:"false"` che descrive un comportamento mai implementato: la documentazione implicita ("esiste una pausa") è falsa.

Il repo ha già affrontato lo stesso pattern in modo corretto con `max_concurrent_script_generations` (`internal/platform/config/config.go:131-138`): chiave ritirata e **rifiutata fail-closed** al boot se presente. Questo knob dovrebbe seguire uno dei due destini: cablato o rimosso con lo stesso trattamento.

## Fatto duplicato / owner

- Fatto: "il sistema accetta nuovi job". Owner naturale: il punto di enqueue (`internal/capabilities/jobs`) e la route HTTP che lo invoca.
- Il knob vive nel layer `config` ma la decisione appartiene al layer `capabilities/jobs`: ownership nel posto sbagliato.

**Owner canonico raccomandato:** `internal/capabilities/jobs` (funzione `AcceptingNewJobs() bool` o equivalente), cablata dal composition root con il valore di config.

## Intervento consigliato

Opzione A (preferita, basso rischio): **rimuovere** il campo e aggiungere il rifiuto fail-closed al boot, come per `max_concurrent_script_generations`.

Opzione B (se la leva serve): iniettare un `func() bool` nel servizio di enqueue e testare che con `true`:
- `POST` di un nuovo job restituisca un errore tipizzato (es. `ErrNewJobsPaused`);
- i job già in coda continuino a essere processati;
- il backpressure non venga confuso con un errore di validazione.

## Cosa eliminare dopo la migrazione

- Il campo `NewJobsPaused` se si sceglie l'opzione A, insieme alla chiave nei file `config*.yaml` di esempio.
- Qualunque commento/doc che prometta la pausa senza un consumer.

## Verifica

```text
go test ./internal/platform/config/ -run 'Jobs|Paused' -count=1
go test ./internal/capabilities/jobs/ -count=1
# opzione B: test end-to-end che con pausa attiva l'enqueue fallisce e il drain prosegue
```

## Esito (chiuso 2026-12-05)

**Cosa è cambiato.** Invece di cablare un consumer, il knob è stato **rimosso** e il boot ora rifiuta fail-closed un payload che lo usa, con lo stesso pattern di `max_concurrent_script_generations`: campo eliminato da `jobs.go`, rifiuto esplicito in `config.go` sia per YAML sia per env.

**Verifica eseguita.**

```text
go test ./internal/platform/config/ ./internal/app/wiring/ -count=1   → ok
nuovo test: TestConfigLoaderRejectsRetiredNewJobsPaused
```
