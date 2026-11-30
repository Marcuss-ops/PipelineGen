# rustexec: verify-agent supera il timeout per cold start ripetuti

**Stato:** CLOSED
**Priorità:** P1
**Rilevato:** 2026-11-30

## Evidenza

`make verify-agent` è rimasto oltre quattro minuti sul componente
`internal/platform/media/rustexec/...` e il processo è terminato con exit 143.
La selezione dei componenti usa `--run-all-when-unmapped`; file locali sporchi o
non mappati possono quindi attivare la suite rustexec anche per una modifica
documentale. Su un worktree pulito, una modifica solo docs va verificata con
`make verify-docs`.

La suite rustexec esegue più test E2E che avviano separatamente il binario
`semantic-engine`. Con `bin/semantic-engine` presente, i test non fanno skip:
almeno 13 cold start competono con `pipelinegen.service`, Ollama e job di
materializzazione. È stato osservato un singolo test cache oltre 20 secondi in
attesa sul runner persistente; la moltiplicazione dei processi supera il budget
di `verify-agent` sotto carico.

La suite ora usa un executor persistente condiviso a singolo worker, chiuso da
`TestMain`, e una cache semantica temporanea condivisa per il run. Il test di
propagazione della cache mantiene invece il proprio executor e la propria
directory isolata. Una prima esecuzione completa ha evidenziato che il helper
con output limit standard non era adatto ai manifest Garlasco; la configurazione
con output limit del semantic-engine è stata ripristinata prima della nuova
certificazione.

## Correzione e verifica

I test E2E reali condividono ora un executor a singolo worker, chiuso una volta
da `TestMain`; il package usa una cache temporanea comune e il test che verifica
la propagazione della cache resta isolato. L'executor conserva l'output limit
semantico grande richiesto dai manifest Garlasco. Verificato con
`go test ./internal/platform/media/rustexec -count=1`: PASS in 162,836 ms
(prima esecuzione completa: 303,028 ms e fallimenti da output limit standard).

## Risultato richiesto

- Rendere deterministica la selezione del componente per le modifiche docs e
  usare `make verify-docs` per il controllo documentale isolato.
- Condividere un solo executor/binario tra i test E2E `semantic_engine_*`,
  oppure introdurre un fixture di package che gestisca un processo persistente e
  lo chiuda una volta sola.
- Conservare copertura di cache, batch e quality gate; non risolvere il timeout
  saltando i test quando il binario è disponibile.
- Eseguire la suite rustexec e `make verify-agent` in condizioni riproducibili,
  registrando durata e numero di processi semantic-engine.

## Impatto

Il gate di verifica è lento e sensibile al carico concorrente; inoltre una
modifica non mappata può trascinare test binari non pertinenti e bloccare la
verifica dell'agente.
