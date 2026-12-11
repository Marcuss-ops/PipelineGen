# [P2] `delivery_replay_window_seconds` validato ma non applicato

**Priorità:** P2
**Stato:** CLOSED (2026-12-05)
**Area:** 2 — contratti e validazione
**Owner suggerito:** `internal/platform/config` + owner del contratto webhook
**Rischio regressione:** Basso se si documenta/rimuove; Medio se si implementa un receiver

## Evidenze

- `internal/platform/config/types_security.go:15` — `DeliveryReplayWindowSec int \`yaml:"delivery_replay_window_seconds" env:"VELOX_DELIVERY_REPLAY_WINDOW_SECONDS" default:"300"\``
- `internal/platform/config/config.go:316-318` — validazione:

  ```go
  if c.Security.DeliveryReplayWindowSec < 0 {
      return fmt.Errorf("invalid delivery_replay_window_seconds: %d (must be ≥0, 0 = no protection)", …)
  }
  ```

- Nessun consumer che applichi la finestra:

```text
$ rg -n 'ReplayWindow|replay_window' internal/platform/httpserver internal/capabilities/jobs internal/platform/delivery
(non trova un uso del campo; solo commenti su "replay" generici)
```

- `internal/capabilities/jobs/handlers/delivery.go:27-28` — il commento delega esplicitamente il controllo al receiver:

  > "receiver is expected to enforce a 5-min replay window. The outbox does NOT enforce replay rejection itself because replay …"

- Nessuna route inbound di webhook: `architecture/routes.yaml` e `docs/api/ACTIVE_API_GENERATED.md` non contengono "webhook".

## Perché è un problema architetturale

Il campo è trattato come una protezione: ha un default (300 s), una validazione che rifiuta i negativi, e un messaggio che distingue "0 = no protection". Ma nel repository **non esiste il receiver** che dovrebbe consumarlo. La protezione dichiarata è interamente a carico di un sistema esterno, e il nostro default non ha alcun effetto.

Questo è il pattern "validazione che crea una falsa aspettativa": un operatore vede la chiave, la regola, il default, e assume che cambiarla cambi il comportamento. In realtà qualsiasi valore è equivalente.

C'è anche un'incoerenza con `webhook_secret` (ticket 08): due knob della stessa area (webhook inbound) validati al boot, entrambi senza consumer.

## Fatto duplicato / owner

- Il fatto "finestra di replay accettata" è dichiarato in configurazione ma posseduto (quando esisterà) dal receiver.
- **Owner canonico raccomandato:** il receiver inbound, se e quando esisterà; fino ad allora il campo non deve essere presentato come una protezione attiva.

## Intervento consigliato

1. Documentare nel campo che il valore è un **contratto verso il receiver esterno** (non applicato da questo processo), oppure
2. Rimuoverlo dal blocco `security` e farlo vivere nella configurazione del sistema che lo applica.
3. Se in futuro si aggiunge un receiver: leggere il campo, rifiutare timestamp fuori finestra, confronto digest in tempo costante, test negativo.

## Cosa eliminare dopo la migrazione

- La validazione in `config.go:316-318` se il campo viene ritirato.
- Il commento in `delivery.go:27-28` che descrive il receiver come se fosse parte di questo repository.

## Verifica

```text
go test ./internal/platform/config/ -run 'Delivery|Security' -count=1
rg -n 'delivery_replay_window_seconds' config*.yaml internal/ docs/ | head
```

## Esito (chiuso 2026-12-05)

**Cosa è cambiato.** `delivery_replay_window_seconds` rimosso (config, esempio, validazione) e il commento in `delivery.go` riscritto: la finestra di replay non era applicata da nessun consumer, quindi la documentazione non può più prometterla. Per evitare che il problema si ripeta è stato aggiunto un test che confronta gli esempi con i campi realmente consumati.

**Verifica eseguita.**

```text
go test ./internal/platform/config/ ./internal/capabilities/delivery/... -count=1   → ok
nuovo test: TestConfigExamples_DoNotExposeKeysWithoutConsumers
```
