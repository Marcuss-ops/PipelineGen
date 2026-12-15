# Autorizzazione tracciata per `allow_script_overlap`

**Stato** — IMPLEMENTATO E TESTATO IN LOCALE — live non verificato: nessun job/binario/servizio avviato; canary reale bloccata da job attivi e divieto di avvio
**Priorità** — P1
**Collegati** — [07 · Retry tecnico e overlap](07-retry-tecnico-e-overlap.md), [14 · Revisione editoriale e identità del retry](14-revisione-editoriale-e-identita-retry.md)

## Sintomo

`allow_script_overlap: true` disattiva il rifiuto del controllo antiduplicazione e produce solo un warning `ALLOWED ...` nel report di preflight. Non esiste alcun campo che dica **chi** ha autorizzato l'override, **perché** e **quale** job/script precedente è stato preso come riferimento. Un payload copiato o modificato può quindi aggirare il gate tra episodi distinti senza lasciare una prova auditabile, e la documentazione schema non descrive l'override.

## Causa tecnica nel checkout attivo

- `internal/kernel/script/generation_envelope.go:58` dichiara solo il booleano `AllowScriptOverlap bool json:"allow_script_overlap,omitempty"`. Non esiste un blocco di autorizzazione né validazione associata in `generation_validation.go`.
- `internal/capabilities/script/preflight_script_overlap.go:197` se il booleano è vero aggiunge `ALLOWED ` al messaggio ma non riporta operatore o riferimento; non c'è traccia in `PipelineReport`/`GenerateRequest`.
- `contract.GenerateRequest` non riceve il campo; il payload job conserva solo il booleano dell'envelope.
- `docs/operations/script-generate-payload-schema.md` non documenta `allow_script_overlap`, quindi non esiste una regola operativa vincolante.

## Soluzione completa passo per passo

1. **Estendere il contratto kernel** in `internal/kernel/script/generation_envelope.go`:
   - aggiungere il tipo `ScriptOverlapAuthorization` con campi JSON `operator`, `reference`, `reason`, `authorized_at` (UTC RFC3339, opzionale ma consigliato);
   - aggiungere `ScriptOverlapAuthorization *ScriptOverlapAuthorization json:"script_overlap_authorization,omitempty"` a `GenerationEnvelopeV2` (o a `GenerationItemV2` se l'override deve essere per episodio; per questa serie è sufficiente a livello envelope perché il payload contiene un solo episodio, ma il gate deve riportare l'item);
   - aggiungere una funzione unica `ValidateScriptOverlapAuthorization(allow bool, auth *ScriptOverlapAuthorization) error`: se `allow=true` richiedere `operator`, `reference` e `reason` non vuoti; se `allow=false` e `auth != nil` rifiutare il payload per non lasciare autorizzazioni orfane.
2. **Validazione all'ingresso**: chiamare la funzione in `generation_validation.go` e in `payloadcheck` (regola `SCRIPT_OVERLAP_AUTHORIZATION_REQUIRED`, errore, non warning). Aggiornare anche la validazione v3/HTTP se il payload passa dal gateway con `DisallowUnknownFields`: i nuovi campi devono essere nel contratto canonico e nei test di schema.
3. **Propagare ai contratti operativi**:
   - aggiungere `AllowScriptOverlap bool` e `ScriptOverlapAuthorization *ScriptOverlapAuthorization` a `contract.GenerateRequest` (`internal/capabilities/scripts/contract/model.go`) e copiarli in `BuildGenerateRequest` (`builder.go`);
   - includerli nella risposta del preflight (`preflight_script_overlap.go`): nuovo campo `OverlapAuthorization` con operatore/riferimento/motivo e warning `ALLOWED ... authorized_by=<operator> reference=<reference> reason=<reason>`;
   - persistiti automaticamente nel payload del job e nel `GenerationRun.Request` (che serializza `GenerateRequest`); aggiungere inoltre il blocco `script_overlap_authorization` ai metadati dello script ledger in `processor_persistence.go`, così la prova resta anche dopo la consegna.
4. **Documentazione operativa**: in `docs/operations/script-generate-payload-schema.md` descrivere che `allow_script_overlap` serve solo per un remake identico motivato, che richiede autorizzazione completa e che non va usato per aggirare il controllo fra episodi distinti. Aggiungere un esempio JSON valido e uno non valido.
5. **Test**:
   - `internal/kernel/script/generation_validation_test.go`: `allow=true` senza autorizzazione → errore; con operatore/riferimento/motivo → valido; autorizzazione senza flag → errore.
   - `internal/capabilities/script/preflight_script_overlap_test.go`: due episodi al 96% con `allow=false` → errore; con `allow=true` e autorizzazione → warning con operatore/riferimento; con `allow=true` senza autorizzazione → errore di validazione e nessun `ALLOWED` silenzioso.
   - `internal/capabilities/scripts/builder_force_refresh_test.go` o test builder dedicato: i campi arrivano a `GenerateRequest`.
   - `cmd/payloadlint`/`payloadcheck`: payload con override non autorizzato viene rifiutato in modalità strict.
   - Eseguire `go test ./internal/kernel/script/... ./internal/capabilities/script/... ./internal/capabilities/scripts/payloadcheck/... ./cmd/payloadlint/... -count=1`.
6. **Verifica operativa senza inviare job**: creare un payload di prova con `allow_script_overlap=true` e autorizzazione completa, eseguire solo il preflight e controllare che il report JSON riporti l'autorizzazione. Non lanciare il job se ci sono job attivi e non toccare gli altri nove episodi.

## Criteri di accettazione

- [x] `allow_script_overlap=true` senza operatore, riferimento o motivo viene rifiutato alla validazione e al preflight.
- [x] Con autorizzazione completa il gate passa con warning che nomina operatore e riferimento.
- [x] `allow_script_overlap=false` con autorizzazione presente viene rifiutato.
- [x] La prova è presente nel payload job, nel `GenerationRun.Request` e nei metadati dello script.
- [x] La documentazione schema contiene regola ed esempi.
- [x] Tutti i test elencati passano; nessun job viene avviato per la verifica.

## Esito verifica (15 dicembre 2026)

- Contratto: `script_overlap_authorization` con `operator`, `reference`, `reason` obbligatori; `authorized_at` opzionale RFC3339. Il solo booleano è rifiutato; l'autorizzazione orfana è rifiutata.
- Gate attivo in validazione kernel, preflight (`OverlapAuthorization`, warning `authorized_by=... reference=...`) e payloadcheck (`SemanticErrors`/`SubmissionErrors`).
- Persistenza: prova in payload job, `GenerationRun.Request` e metadati lineage dello script ledger.
- Payload canary corretti: `garlasco-ep01-metodo-garofano-ris-canary2-stock.generate.json` e `garlasco-ep01-metodo-garofano-ris-canary3-stockorig.generate.json` con `operator=marcuss-ops`, `reference=garlasco-ep01-canary-pre-ticket13`.
- Payload storici con `"allow_script_overlap": true` senza autorizzazione saranno rifiutati dalla nuova validazione. Vanno corretti uno per uno prima di un nuovo invio; non sono stati corretti in massa e l'override non va rimosso per nascondere l'errore.
- Test verdi (locale): `episode_identity_test.go`, `payloadcheck_overlap_authorization_test.go`, test overlap in `capabilities/script`, `TestGenerationRunStarterStampsEpisodeIdentityAndReplays`, `TestPersistence_RecordsOverlapAuthorizationAndEpisodeRevision`; `go vet ./...` e `go build ./...` verdi.
- Non verificato: preflight/canary live con binario installato. Bloccato da job attivi e divieto di avviare job/binari/servizi.

## Rischi e rollback

Nessuna migrazione dati è necessaria. I payload storici con `allow_script_overlap=true` senza autorizzazione diventeranno invalidi: prima della chiusura elencarli con `rg '"allow_script_overlap": true' refactored/ops/jobs` e correggerli o rimuovere l'override. Il rollback consiste nel rimuovere i nuovi campi e la validazione, mantenendo il gate di default che rifiuta l'overlap.
