# P0-02 · Catena locale di capability e certificazione del canary

**Stato:** APERTO · **Priorità:** P0 · **Repository:** `PipelineGen` (`refactored/`). La configurazione del worker 57 e l'advertise del Master 51 restano fuori ambito: qui si dimostra che il lato locale è chiuso e quali prove runtime servono.

## Evidenza locale

| File · funzione | Comportamento verificato |
|---|---|
| `internal/capabilities/scripts/finaljob/final_job.go:72` | `FinalJobStockSourceCertificationCapability = "video_source_certification.v1"`: il nome è unico, non ricostruito dalle stringhe dei payload. |
| `internal/platform/remotejob/client_capabilities.go:25` · `CheckCapabilities` | Legge l'inventario remoto, costruisce un set, restituisce `CapabilityUnavailableError` con le capability mancanti ordinate. Non inferisce il supporto da un HTTP 200 generico. |
| `internal/platform/remotejob/client_capabilities.go:14` | Cache 60 s, timeout probe 4 s, 3 tentativi, `singleflight`: un errore di probe è retryable, una capability assente è definitiva. |
| `internal/platform/remotejob/client_capabilities.go:53` · `CheckFinalJobRoutes` | Verifica con `OPTIONS` che `/api/v1/jobs/pre`, `/api/v1/jobs/route-probe/finalize` e `/api/v1/assets/prewarm` esistano: separa "capability dichiarata" da "route realmente servita". |
| `internal/app/modules/script/remote_final_job.go:219` | Chiama `CheckCapabilities(ctx, FinalJobStockSourceCertificationCapability)` prima di costruire il piano finale. |
| `internal/capabilities/scripts/runner/execution.go:239` | Allo stage `PREFLIGHT` emette `REMOTE_CAPABILITY_MISSING` se il gate non è cablato. |
| `internal/capabilities/scripts/jobs/failure_class_rules.go` | `REMOTE_CAPABILITY_MISSING` è classificato come configurazione, non come outage: nessun retry cieco sullo stesso piano. |
| `internal/capabilities/jobs/m2m_module.go:94` | L'inventario M2M locale dichiara `video_source_certification.v1` e `overlay_projection_finalize` come costante in memoria. È l'**inventario del Producer**, non la verità sul Master. |
| `client_capability_test.go`, `remote_final_job_split_test.go:261` | Test già presenti: capability assente ⇒ errore tipizzato; capability presente ⇒ accettazione; probe timeout ⇒ retry; cache scaduta + refresh fallito ⇒ non usata. |

**Conclusione:** non c'è un buco implementativo locale nella verifica della capability. Il blocco R43 (`preflight rifiutato`, `video_source_certification.v1` non advertise) è un fatto del Master. Aggiungere codice qui non lo risolverebbe e sarebbe una falsa chiusura.

## Cosa fare nel repository locale

### 1. Non modificare il gate, ma renderlo osservabile

Aggiungere un test di integrazione in `internal/platform/remotejob/client_capability_test.go`:

```text
TestCapabilityGateReportsBothSources
```

Il test deve:

- servire `/api/v1/jobs/capabilities` con un inventario vuoto;
- servire l'endpoint M2M locale con la costante che dichiara la capability;
- chiamare `CheckCapabilities` e verificare che **fallisca** (la verità è il remoto);
- verificare che il messaggio includa il nome esatto `video_source_certification.v1`.

Questo impedisce che qualcuno scambi l'advertise locale del Producer per una prova che il Master la esponga.

### 2. Aggiungere una registrazione strutturata del verdetto

In `internal/app/modules/script/remote_final_job.go`, nel punto in cui `CheckCapabilities` restituisce errore, includere nel receipt di PREFLIGHT:

- capability richiesta;
- URL dell'inventario remoto (senza token);
- età della cache (`capabilityCacheTTL`);
- classificazione `REMOTE_CAPABILITY_MISSING`.

Il campo può essere un `Reason` opzionale in `contract.RemoteFinalJobResult`: non cambia la semantica, rende il rifiuto diagnosticabile da `/api/jobs/<id>/full`.

### 3. Verifiche da eseguire, nell'ordine

```bash
# gate locale (già verde sul checkout 15accc3d51)
go test ./internal/platform/remotejob ./internal/app/modules/script \
  ./internal/capabilities/scripts -run 'Capabilit|FinalJobSplit' -count=1

# inventario visto dal Producer (M2M locale)
scripts/with-velox-auth bash -c '
  curl -fsS -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
    "${VELOX_BASE_URL:-http://127.0.0.1:8000}/api/v1/jobs/capabilities"
'

# capability vista dal Master: usare l'URL reale del server 51,
# NON l'endpoint locale di default di with-velox-auth.
curl -fsS -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
  "$VELOX_MASTER_BASE_URL/api/v1/jobs/capabilities"
```

I due output devono essere confrontati: il primo può essere positivo mentre il secondo è negativo. Solo il secondo sblocca R43.

### 4. Stato runtime da ricontrollare prima di rilanciare

Stato osservato il 29/12 alle 10:09 UTC: R41 `FAILED` in `PUBLISHING_DOCUMENTS`; R42 `CANCELLED` dopo ~42 minuti di poll Master; R43 mai sottomesso; R44 `QUEUED`; due job Cuba `RUNNING` dalle 08:44. Questi valori non sono prove odierne: vanno riletti da `/api/jobs/<id>/full` prima di ogni azione.

## Catena di certificazione del canary

Il canary non si chiude con un preflight verde. Serve, in ordine:

1. [ ] M2M diagnostico raggiungibile e inventario remoto con `video_source_certification.v1`.
2. [ ] Worker registrato con la versione distribuita; `make deploy-status` senza MISMATCH.
3. [ ] Nessun job Cuba attivo che contenda gli slot: `finalize_ms` e `execution_ms` devono essere coerenti con la ricevuta del Master.
4. [ ] Rilancio di `job_eade1d450f4eab20` e completamento del canary 287/287 asset logici verificati, 0 evidenze mancanti.
5. [ ] R43 sottomesso dopo preflight verde; sealed plan con casi Pavia/Iloilo, `Uomini e donne`, `C'è posta per te`, Amici e Milano.
6. [ ] MP4 finale con checksum, durata, AV sync, metadati Drive e revisione visiva/audio.
7. [ ] MD-01…MD-13 chiusi su quel file, non su R41/R42.

## Criteri di chiusura del ticket locale

- [ ] Test `TestCapabilityGateReportsBothSources` verde.
- [ ] Verdetto `REMOTE_CAPABILITY_MISSING` registrato nel receipt con nome capability e origine remota.
- [ ] Comandi di verifica eseguiti e output salvati nel job folder.
- [ ] Un canary completo certificato come sopra.

Il fatto che il Master non esponga ancora la capability resta un blocco esterno, dichiarato e non mascherato.
