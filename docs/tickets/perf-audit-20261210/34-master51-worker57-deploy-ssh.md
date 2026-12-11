# 34 — Master 51 / Worker 57: deploy e canary bloccati dall'accesso SSH

**Data:** 2026-12-10
**Priorità:** P0 (blocca i ticket 21/22/23/24, il canary enforce, la diagnosi
dell'incidente 03 e le misure live)
**Area:** Master 51 (`51.91.11.36`), Worker 57 (`57.129.132.133`,
`host_57_129_132_133`, v1.4.61), deploy `VeloxEditiingg f52a42b5`
**Stato:** **APERTO — BLOCCATO**: il Master è raggiungibile in HTTPS e la
porta 22 è aperta, ma nessuna credenziale SSH disponibile viene accettata.

## Evidenza

### Rete e host corretti

```text
$ getent hosts veloxmanager.duckdns.org
51.91.11.36     veloxmanager.duckdns.org

$ hostname -I
77.93.152.122 172.17.0.1 ...
```

`51.91.11.36` è il **Master 51**. `77.93.152.122` è il **Producer 77**, cioè
questo host: i tentativi SSH verso `77.93.152.122` erano diretti all'host
sbagliato. La correzione è registrata anche in
[`../audit-lean-20261207/15-verifica-master51-remoto.md`](../audit-lean-20261207/15-verifica-master51-remoto.md).

La porta 22 del Master risponde:

```text
$ timeout 6 bash -c 'cat < /dev/null > /dev/tcp/51.91.11.36/22'
tcp22_exit=0
```

### Autenticazione SSH

Con le chiavi presenti in `~/.ssh` e `BatchMode=yes`:

```text
root@51.91.11.36:    Permission denied (publickey,password).
pierone@51.91.11.36: Permission denied (publickey,password).
velox@51.91.11.36:   Permission denied (publickey,password).
ubuntu@51.91.11.36:  Permission denied (publickey,password).
pierone@veloxmanager.duckdns.org:
                     Permission denied (publickey,password).
```

`ssh -G veloxmanager.duckdns.org` usa `User pierone` e le identity file
predefinite (`~/.ssh/id_rsa`, `id_ecdsa`, `id_ed25519`, …): nessuna è
autorizzata sul Master. Non è un problema di rete né di firewall.

### Cosa funziona già

- Le API del Master rispondono con il token M2M del Producer:
  `GET https://veloxmanager.duckdns.org/api/v1/jobs/{id}` restituisce lo stato
  dei job (usato per l'incidente 03).
- Il Producer 77 è locale e già deployato: `1d0a19ff9`, `/ready` = `ready`,
  `running_jobs=0`.
- RenderingGen `a0c414e` e il set BrainRust completo `07caec1` sono installati;
  `make verify-rust-binary` è verde.
- Manca **solo** l'accesso operativo a Master 51 / Worker 57.

## Impatto

1. **Ticket 21/24 non distribuiti.** Master e Worker restano sulla build
   precedente: niente prefetch 6, download chunked, transport HTTP pooled,
   `DeliveryRunner` asincrono, cooldown 30 s, wake READY,
   `certify → prefetch`, executor versionati.
2. **Canary enforce impossibile.** Non si possono confrontare 3 artefatti
   (SHA-256 e durata) contro lo shadow né decidere il passaggio a `enforce`.
3. **Incidente 03 non diagnosticabile alla radice.** I due remote job
   (`job_9837d78746558c1a`, `job_5c5f58e00c4f4d49`) vengono cancellati durante
   `asset_preparation` sul Worker 57; senza i suoi log non si distingue
   drain/lease/heartbeat da una cancellazione esplicita.
4. **Misure live 21/24/29 bloccate.** `wait_before_assets`,
   `asset.download` p50/p95, `capacity_full`, `delivery_slot_idle` e la
   latenza di handoff richiedono il deploy congiunto.
5. **Belén/Stefano resta in dead letter.** Ogni nuovo retry passa dal Worker 57
   e viene cancellato allo stesso modo finché la causa non è rimossa.

## Procedura di sblocco

### 1. Fornire una credenziale SSH al Master 51

Preferire un utente dedicato al deploy (non `root`) e una chiave nuova:

```bash
# Sul Master, come utente di deploy:
mkdir -p ~/.ssh && chmod 700 ~/.ssh
cat >> ~/.ssh/authorized_keys   # incollare SOLO la chiave pubblica
chmod 600 ~/.ssh/authorized_keys
```

In alternativa, fornire all'operatore la chiave privata e l'utente corretto;
non salvarla nel repository né in questo ticket. Verifica dal Producer 77:

```bash
ssh -o BatchMode=yes -o ConnectTimeout=6 <deploy-user>@51.91.11.36 \
  'hostname; id; docker ps --format "{{.Names}}" | head'
```

Il comando deve terminare con exit `0` **senza** prompt di password.

### 2. Verificare il Worker 57

Se il Worker è raggiunto dal Master:

```bash
ssh -o BatchMode=yes <deploy-user>@51.91.11.36 \
  'ssh -o BatchMode=yes <worker-user>@57.129.132.133 "hostname; docker ps"'
```

Se il Worker ha una chiave propria, ripetere il punto 1 anche su
`57.129.132.133`. Annotare l'unità/container del worker (`velox-worker` o
equivalente) e il path dei log.

### 3. Deployare `VeloxEditiingg f52a42b5`

Su una copia pulita del repository:

```bash
git fetch --all
git checkout f52a42b5
cd VeloxEditiingg/DataServer && go build ./...
cd ../RemoteCodex/native/worker-agent-go && make build
```

Poi, secondo la procedura già usata per `71e2936b`/`1f39a3f5`:

1. restart **rolling del Worker 57**;
2. attesa di `/health` verde e di un lease di prova;
3. restart del Master 51;
4. verifica che l'endpoint di versione/health esponga `f52a42b5` (o il commit
   che lo contiene) su entrambi.

### 4. Canary enforce su 3 artefatti

Con la procedura del ticket [21](21-master-shadow-worker-prefetch.md):

- scegliere 3 artefatti già presenti in shadow, con SHA-256 noto;
- passare a `enforce` solo per il canary;
- confrontare SHA-256 e durata prodotti con lo shadow;
- se uno dei tre differisce, tornare a `shadow` e aprire un ticket dati.

Solo dopo il canary si può estendere `enforce` al resto del traffico.

### 5. Leggere i log del Worker 57 per l'incidente 03

Con l'unità o il container identificato al punto 2:

```bash
ssh <deploy-user>@51.91.11.36 \
  'journalctl -u <worker-unit> --since "2026-12-10 18:15" --no-pager' \
  | grep -E 'job_9837d78746558c1a|job_5c5f58e00c4f4d49|asset_preparation|lease|heartbeat'
```

Se il worker è containerizzato, usare `docker logs <container>` con lo stesso
intervallo. Allegare l'estratto al ticket
[03 dell'incidente](../incident-2026-12-10/03-remote-final-job-cancelled-asset.md),
in particolare:

- chi ha chiuso la sessione/lease alle 18:19:26 e alle 19:28:04;
- se è arrivato un `cancel` esplicito o un drain;
- lo stato dell'asset `21f07afd…` al momento della cancellazione.

### 6. Applicare il fix dell'incidente 03

Solo dopo aver letto i log:

- Master: `cancel_reason`/`cancel_source`, `completed_at`, stato terminale
  riconciliato, `FAILED` tipizzato per asset;
- Producer: `CANCELLED` senza motivo → nuovo handoff, non dead letter.

Dettagli e test: [incidente 03](../incident-2026-12-10/03-remote-final-job-cancelled-asset.md).

### 7. Ritentare Belén/Stefano e misurare

Solo a fix distribuito:

- rilanciare il job con una nuova idempotency key;
- seguirlo fino a `SUCCEEDED` e verificare il file Drive;
- registrare le misure dei ticket 21/24/29.

## Criteri di chiusura

- [ ] `ssh -o BatchMode=yes <deploy-user>@51.91.11.36 true` esce `0`.
- [ ] Master e Worker 57 espongono `f52a42b5` (o il commit che lo contiene).
- [ ] Canary enforce su 3 artefatti: SHA-256 e durata coerenti con lo shadow.
- [ ] I log del Worker 57 per `job_9837d78746558c1a` e
      `job_5c5f58e00c4f4d49` sono allegati all'incidente 03.
- [ ] La causa della cancellazione è identificata (lease/drain/cancel esplicito).
- [ ] Il fix Master/Producer dell'incidente 03 è distribuito e testato.
- [ ] Un job Belén/Stefano arriva a `SUCCEEDED` con file Drive presente.
- [ ] Le misure 21/24/29 sono registrate nei rispettivi ticket.

## Rollback

- **Master/Worker**: ripristinare il binario/immagine precedente e riavviare
  nello stesso ordine (Worker, poi Master); verificare `/health` e un lease.
- **Canary**: tornare a `shadow` alla prima divergenza di SHA o durata; non
  cancellare gli artefatti già prodotti.
- **Producer**: backup `bin/pipelinegen.bak-f7cdd82ac` e
  `bin/pipelinegen.bak-e39122d62`; rollback con `systemctl restart pipelinegen`.
- **BrainRust**: `bin/semantic-engine.bak-20261210-pre-full` e
  `bin/pipelinegen-muscles.bak-20261210-fa1ac34d`.

## Riferimenti

- Piano di deploy: [31](31-ESECUZIONE-E-PROSSIMI-PASSI.md), sezione 2.
- Prefetch/transport: [21](21-master-shadow-worker-prefetch.md).
- Scheduler/handoff: [24](24-overlap-cooldown-ready-wake.md).
- Cancellazione remote job: [incidente 03](../incident-2026-12-10/03-remote-final-job-cancelled-asset.md).
- Correzione IP Master: [`../audit-lean-20261207/15-verifica-master51-remoto.md`](../audit-lean-20261207/15-verifica-master51-remoto.md).

## Riverifica 2026-12-10 20:45 UTC

- `51.91.11.36:22` e `57.129.132.133:22` rispondono (TCP aperto).
- `ssh -o BatchMode=yes pierone@51.91.11.36 true` → `Permission denied (publickey,password)`; `~/.ssh` non contiene chiavi.
- Lo scope M2M `social.channels.read` **non è più** il blocco:
  `GET /api/v1/social/channels?workspace_id=5&platform=youtube` → HTTP 200 con
  canali reali. Resta solo l'accesso SSH per deploy/log del Worker 57.
