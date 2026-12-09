# 05 — Delivery resumable e scope M2M: pubblicare senza rifare il render

**Data:** 2026-12-09
**Priorità:** P0 operativo (un 403 o un 429 oggi può costare un render)
**Copre:** C2 (provisioning scope), C3 (delivery diretta resumable)
**Repository:** `refactored` (Producer), Master 51 (`VeloxEditiingg`),
`InstaeditLogin` (publisher), Google Drive / YouTube.
**Stato:** codice in parte presente; la prova live è esterna.

---

## 1. Il sintomo che blocca tutto

```text
403 m2m_scope_rejected
```

Il runbook ufficiale (`docs/operations/m2m-scope-provisioning-and-probes.md`)
dice che la chiave M2M vincolata al workspace deve avere **entrambi** gli scope:

```text
jobs.submit
social.channels.read
```

Nel repo:

| Pezzo | Dove | Stato |
|---|---|---|
| `social.channels.read` nel grant set | `internal/platform/httpserver/routes_m2m_admin.go` | presente |
| script di provisioning | `scripts/provision-key.sh` | presente |
| verifica dello scope | `scripts/ops/verify-master-social-scope.sh` | presente |
| probe live | richiede il Master | **mancante** |

Non si aggira il middleware e non si inventa un endpoint: si concede lo scope
alla chiave giusta e si prova.

### 1.1 Procedura C2

```bash
# sul Master 51, con la chiave del Producer già nota al servizio
sudo scripts/provision-key.sh --workspace <workspace> \
  --scopes jobs.submit,social.channels.read
# verifica che il token emesso contenga lo scope (non "sembra ok")
scripts/ops/verify-master-social-scope.sh
# probe reale: deve rispondere 200 con la lista canali, non 403
curl -sS -o /tmp/ch.json -w '%{http_code}\n' \
  -H "Authorization: Bearer $M2M_TOKEN" \
  "$MASTER_BASE_URL/api/social/channels"
jq '.channels | length' /tmp/ch.json
```

Criterio: `200` e almeno un canale; il log del Master non contiene
`m2m_scope_rejected` per quella chiave. Se lo scope è concesso ma il probe resta
403, il problema è il binding workspace↔chiave, non il grant set.

---

## 2. C3 — Lifecycle della delivery

Stati separati, perché un render riuscito e una pubblicazione fallita sono due
fatti diversi:

```text
render_status:    pending → rendering → rendered → certified
delivery_status:  pending → uploading → published
                            ↘ retry_scheduled (429)
                            ↘ reconcile_required (409)
                            ↘ blocked_configuration (403/scope)
```

Il risultato complessivo del job deriva dalle policy già presenti nel payload
(`output.delivery.drive: required | optional | none`), non da una nuova regola.

| Evento | Azione corretta | Azione vietata |
|---|---|---|
| 429 YouTube | backoff + `retry_scheduled` | nuovo render |
| 409 conflitto | riconciliare il tentativo esistente | creare un secondo upload |
| 403 scope | `blocked_configuration`, allarme operatore | retry automatico |
| timeout upload | riprendere dal checkpoint di trasferimento | riassemblare |
| artifact cancellato | ripubblicare dalla copia locale se esiste | rirenderizzare subito |

### 2.1 Flusso dei byte

```text
Producer  ──artifact_id + sha256 + size──▶  Master  ──stream──▶  Drive/YouTube
   │                                          │
   └── nessuna seconda copia completa su disco ┘
```

Il Producer non deve scaricare il video se il suo unico scopo è pubblicarlo.
Deve ricevere `artifact_id`, `SHA-256`, stato di consegna e `drive_file_id`.
Il Master mantiene le credenziali e orchestra lo streaming.

### 2.2 Checkpoint di trasferimento

Il resume richiede tre cose, tutte già disponibili o quasi:

1. **idempotency key** per (job, destinazione, artifact sha);
2. **offset/part** dell'upload resumable, persistito per tentativo;
3. **lease** con scadenza, così un worker morto non blocca la consegna per
   sempre (il recupero lease esiste già in `InstaeditLogin`, commit `863e2d5`).

### 2.3 Procedura di verifica (fault injection, offline)

| Caso | Come simularlo | Atteso |
|---|---|---|
| 429 | proxy che risponde 429 per 2 tentativi | 2 retry con backoff, poi successo, **0** nuovi render |
| 409 | upload già esistente con stesso nome | riconciliazione, un solo file |
| 403 | chiave senza `social.channels.read` | `blocked_configuration`, nessun retry infinito |
| timeout | interruzione a metà upload | ripresa dall'offset, nessun riassemblaggio |
| artifact mancante | cancellare l'oggetto dal CAS | ripubblicazione dalla copia locale o errore che nomina il rimedio |

Criterio: in tutti e cinque i casi il contatore dei render del job **non
aumenta**.

---

## 3. Cosa non fare

- Non aggiungere un endpoint "publish" che aggira il middleware M2M.
- Non usare `force_refresh: true` come rimedio a un 403/429.
- Non far ripartire il renderer GPU per un problema di consegna.
- Non dedurre "pubblicato" dalla presenza del file su Drive: serve l'ID
  verificato (`drive_file_id` o `youtube_video_id`).

---

## 4. Criteri di accettazione

- [ ] `social.channels.read` concesso alla chiave del Producer sul Master e
      verificato con `verify-master-social-scope.sh`.
- [ ] Probe `/api/social/channels` → 200 con almeno un canale.
- [ ] `render_status` e `delivery_status` distinti nel record del job.
- [ ] I cinque casi di fault injection passano con 0 nuovi render.
- [ ] Upload > 512 MB riprende dall'offset dopo interruzione.
- [ ] Il Producer non scarica l'artifact quando il suo unico scopo è pubblicare.
- [ ] Un 429/409 non cambia lo stato del render.

## 5. Rischi

- **Doppia pubblicazione**: senza idempotency key un retry crea due file.
- **Lease infinito**: senza scadenza, un worker morto blocca la coda.
- **Stato ambiguo**: un solo campo `status` non distingue render e delivery e
  produce i "FAILED" da 400 minuti descritti nell'audit.
