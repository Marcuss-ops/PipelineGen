# 14 — Deriva dell'audit: affermazioni non più vere

**Priorità:** P0 documentale (un audit che descrive codice inesistente produce
lavoro inutile)
**Stato:** **FATTO** (2026-12-09)
**Oggetto:** le affermazioni dell'audit del 2026-12-09 confrontate con
`HEAD` di PipelineGen (`94f33904c`) e con il working tree
**Effetto:** cinque ticket corretti (01, 02, 06, 09, 10) e un ticket nuovo (15)

## 1. Il problema

L'audit è stato scritto su una fotografia mista: in parte `HEAD`, in parte il
working tree di un'altra sessione, in parte misure storiche del 2026-11-26 e
del 2026-12-07. Il risultato è che tre interventi erano **già fatti** e tre
avevano una **premessa falsa**. Se fossero stati presi come backlog, avrebbero
prodotto:

- una "correzione" di `GetAssetsByIDs` già presente (e per giunta non
  committata): rischio di riscriverla o di perderla;
- una seconda cache render, quando `clip_render_cache` ha già la chiave
  destination-independent;
- un backoff aggiunto a un client che ne ha già uno, con il rischio di
  peggiorare `poll_lag`;
- la rimozione di un resolver SQLite che per clip.render non esiste più, o
  l'opposto: dichiarare chiuso un fallback di identità ancora presente.

## 2. Matrice delle affermazioni

| # | Affermazione | Verdetto | Prova | Ticket |
|---|---|---|---|---|
| 1 | `derivePlacement` crea un container per ogni posizione ripetuta | **CONFERMATO** | `placement.go:28`; `final_job_plan_prepare.go:136-139` | 03 |
| 2 | `GetAssetsByIDs` fa N query | **CONFERMATO a HEAD, corretto nel working tree** | `git show HEAD:...media_repository.go` | 01, 15 |
| 3 | `fetchAssetForWorkspace` fa N query | **CONFERMATO a HEAD, corretto nel working tree** | diff `fetchAssetsForWorkspace` | 01, 15 |
| 4 | Il fallback di lane riesegue l'intero handoff | **CONFERMATO** | `final_job_plan_prepare.go:349-363` | 04 |
| 5 | Oggetto nuovo = 3 HEAD + 1 PUT | **CONFERMATO** | `final_job_objectstore.go:160-210,318-345` | 05 |
| 6 | La chiave del coalescer è l'identità fisica dei byte | **FALSO** | un solo call site, mappa in-process (`runner_localized_render_coalesce.go:124`) | 06 |
| 7 | Manca il backoff nel polling | **FALSO** | `client.go:498-501,533-535,590-592,600-611` | 10 |
| 8 | V2 e V3 convivono | **CONFERMATO** | `contract_version.go:9-31,37-70` | 08 |
| 9 | Il resolver SQLite del media plane è selezionato | **FALSO per clip.render** | `app/modules/clips/runtime.go:116-121` | 09 |
| 10 | Nessun resolver SQLite resta nel repository | **FALSO** (identità) | `canonical_identity_adapter.go:41-55` + `TestNewCanonicalIdentityResolver_LegacyFallback` | 09 §0.1 |
| 11 | La validazione placement del worker è O(n²) | **CONFERMATO a HEAD del worker, già corretto** | `video_assemble_copy.go:389-399`; test PASS | 02 |
| 12 | I timer di manutenzione non sono deduplicati | **FALSO** | `maintenanceWindowCorrelation` (`maintenance.go:168-177`) | 11 |
| 13 | 149 duplicati / 39 funzioni > 40 sono lo stato attuale | **NON VERIFICATO** | misure dell'audit 2026-11-26 | 13 |

Riepilogo: **4 confermati** (1, 4, 5, 8), **3 confermati ma già corretti**
(2, 3, 11), **5 falsi** (6, 7, 9, 10, 12), **1 non verificato** (13).

## 3. Perché è successo

1. **HEAD vs working tree.** Il fix batch è stato scritto alle 16:44 nel
   working tree; l'audit descriveva `HEAD`. Nessuno dei due stati è sbagliato,
   ma un ticket deve dichiarare quale dei due sta descrivendo.
2. **Misura storica trattata come codice.** Le 149 duplicazioni e i 36 encode
   su 73 segmenti sono misure di giorni diversi; l'audit le usa come stato
   corrente.
3. **Inferenza da un nome.** `localizedRenderCoalesceKey` "sembra" una chiave
   di cache; il codice mostra che è la chiave di una `map` in memoria.
4. **Ricerca per nome parziale.** Cercare "SQLite resolver" trova il resolver
   di identità e lo confonde con quello di clip.render, che è stato rimosso.

## 4. Regola per i prossimi audit

Prima di scrivere un ticket "da fare", eseguire **tre** comandi e incollare
l'output nel ticket:

```bash
cd refactored

# 1. Lo stato a HEAD (quello che un checkout pulito contiene)
git show HEAD:<file> | sed -n '<range>p'

# 2. Lo stato nel working tree (quello che gira, se il binario è stato
#    ricostruito dopo la modifica)
sed -n '<range>p' <file>

# 3. Chi usa davvero il simbolo (non il nome che sembra)
rg -n '<simbolo>' internal --glob '*.go'
```

Se (1) e (2) differiscono, il ticket deve dire **quale dei due** descrive e
quale comando porta l'altro stato in HEAD. Se (3) trova un solo call site che
non è una cache persistente, il ticket non può chiamarla "identità fisica".

Un ticket che non riporta l'output di questi comandi è una ipotesi, non un
finding.

## 5. Cosa è stato corretto in questa passata

| File | Correzione |
|---|---|
| `01-batch-sql-media-hydration.md` | §0: il fix è nel working tree, non in HEAD; output dei test rieseguiti; procedura di commit |
| `06-render-coalesce-identity.md` | riscritto: la chiave è in-process, la cache fisica esiste già, resta solo la verifica sul percorso localized |
| `09-sqlite-media-resolver-retirement.md` | §0.1: distinzione tra resolver clip.render (rimosso) e resolver di identità (ancora presente e testato) |
| `10-polling-compact-status.md` | riscritto: il backoff esiste; il tetto a 15 s peggiorerebbe `poll_lag`; resta l'endpoint compatto lato Master |
| `02-worker-placement-validation-lineare.md` | §5.1: verifica indipendente nel repo worker, test PASS |
| `00-INDEX.md` | matrice verdetto→ticket e stati reali |
| `15-lavoro-non-committato.md` | nuovo: il fix non committato è a rischio di perdita |

## 6. Criteri di accettazione

| Criterio | Verifica | Stato |
|---|---|---|
| Ogni ticket dichiara HEAD o working tree | lettura dei ticket 01-15 | **PASS** |
| Nessun ticket chiede di rifare un lavoro già fatto | matrice §2 | **PASS** |
| Ogni "FATTO" ha un comando e un output | ticket 01, 02, 09 | **PASS** |
| Ogni "APERTO" ha un blocco nominato | §1 e §3 dell'indice | **PASS** |
| Le misure storiche sono etichettate come tali | ticket 07, 12, 13 | **PASS** |

## 7. Dipendenze

- Nessuna. Questo ticket è documentale e non modifica codice.
- Il ticket 15 è la conseguenza operativa del punto 2 della matrice.
