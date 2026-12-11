# 05 — Payload Belén/Stefano: perché 36 minuti hanno solo 2 immagini

**Data:** 2026-12-11
**Priorità:** P0 (configurazione, non codice: il gate non parte proprio)
**Area:** `ops/jobs/belen_stefano_20261210/*.generate.json`,
`internal/capabilities/scripts/vidrush/pipeline.go:208-224`,
`internal/kernel/media/plan.go:341-365`
**Stato:** `APPLICATO (2026-12-11) — PREFLIGHT BLOCCATO DA PTS`
**Evidenza:** i tre payload `retry26` passano `jq -e`; preflight
`VELOX_PREFLIGHT_ONLY=1` → `ok:false` con **21 errori** tutti
`video non assembly-ready: timestamp iniziale video non misurato` (8 intro +
13 pool stock) e **0 warning** sulla cartella Drive. Il blocco è il ticket 01
della wave postmortem (`belen-stefano-postmortem-20261211/01-stock-pts-videofacts.md`).

## 1. Cosa c'è nei payload finali

```json
{
  "media_mode": "stock_only",
  "max_image_overlays": 24,
  "media_plan": {
    "provider_policy": { "internet_images": "disabled" },
    "extraction": {
      "include": ["entities"],
      "max_entities_per_segment": 6,
      "entity_images": {
        "enabled": true,
        "required": false,
        "entity_types": ["PERSON"],
        "max_per_entity": 1,
        "upload_to_drive": true
      }
    },
    "planner": { "candidate_limit": 24, "max_images_per_scene": 2 }
  },
  "overlay_categories": { "images": "enabled" },
  "overlay_images": [ 6 voci manuali ]
}
```

Tre difetti di configurazione, tutti verificati:

1. `provider_policy.internet_images = "disabled"` ⇒
   `stockBoundEntityImageSearchEnabled`
   (`vidrush/pipeline.go:220-224`) restituisce `false` e la ricerca runtime è
   `BYPASSED` su tutte le scene stock-only.
2. `entity_images.scope` assente ⇒ `PerScene()` è `false`
   (`kernel/media/plan.go:362-364`), quindi anche con il provider acceso la
   lane stock-bound non parte.
3. `max_per_entity: 1` ⇒ al massimo un ritratto per persona. Su una storia di
   coppia non basta nemmeno se tutto il resto funziona.

## 2. Perché 6 overlay manuali sono diventati 2 immagini

Codex ha inserito 6 voci in `overlay_images`, ma riusando gli stessi due
file/SHA (3× Belén, 3× Stefano). Il planner deduplica per contenuto: 2 SHA
distinti ⇒ 2 immagini, non 6. Il campo `max_image_overlays: 24` non crea
immagini: limita quelle che il planner riesce a bindare.

## 3. Payload corretto

Applicare a tutte e tre le storie (`storia-completa`, `due-carriere`,
`ritorni-e-separazioni`), sull'ultimo retry:

```bash
cd refactored
for f in ops/jobs/belen_stefano_20261210/*.retry26.generate.json; do
  jq '
    .items[0].media_plan.provider_policy.internet_images = "enabled"
    | .items[0].media_plan.extraction.entity_images.enabled = true
    | .items[0].media_plan.extraction.entity_images.scope = "per_scene"
    | .items[0].media_plan.extraction.entity_images.max_per_entity = 5
    | .items[0].media_plan.extraction.entity_images.upload_to_drive = true
    | .items[0].media_plan.extraction.include = ["entities"]
    | .items[0].media_plan.planner.max_images_per_scene = 2
    | .items[0].overlay_categories.images = "enabled"
    | .items[0].max_image_overlays = 24
    | .items[0].overlay_images = ([.items[0].overlay_images[]] | unique_by(.sha256))
  ' "$f" > "$f.tmp" && mv "$f.tmp" "$f"
done
```

Perché deduplicare `overlay_images`: le 6 voci riusano solo 2 SHA (3× Belén,
3× Stefano) e il planner le riduce comunque a 2 immagini. La deduplica lascia
**2 fallback verificati** (uno per persona) senza far credere che siano 6. Con
la discovery accesa le altre immagini arrivano dalla entity-image lane; un
fallback manuale non blocca la discovery.

### 3.1 Campi che restano volutamente invariati

- `entity_types: ["PERSON"]`: i ritratti sono persone; luoghi/programmi
  arrivano dalla lane `images` di scena, non dal catalogo PERSON (vedi 04).
- `required: false`: un video può degradare a card testo; `required: true`
  farebbe fallire il job in preflight, non è la richiesta.
- `candidate_limit: 24`: sufficiente per 13 scene × 2.
- `max_entities_per_segment: 6`: alzarlo senza motivo aumenta le query; si
  misura prima.

## 3.2 Applicazione eseguita (2026-12-11)

Applicato ai tre `*.retry26.generate.json`:

- `provider_policy.internet_images: "enabled"`;
- `entity_images.enabled: true`, `scope: "per_scene"`, `max_per_entity: 5`,
  `upload_to_drive: true`;
- `planner.max_images_per_scene: 2`, `overlay_categories.images: "enabled"`;
- `overlay_images`: da 6 voci a **2 SHA distinti** (Belén + Stefano), come
  fallback verificato;
- `output.render.drive_subfolder_name`: `...-entityimages-r1`, per non
  sovrascrivere la consegna chiusa del retry26.

Validazione: `jq -e` OK su tutti e tre. Preflight: la cartella non è più un
warning; restano 21 errori PTS (8 intro + 13 pool stock). **Nessun submit
eseguito.**

Il warning `IMAGES_ENTITY_ONLY_IN_MEDIA_MODE` conferma che in `stock_only` la
lane di scena generica non acquisisce nulla: le immagini possono venire solo
dalle entity images PERSON. È coerente con la decisione del ticket 04.

## 3.3 Aggiornamento 2026-12-11 (wave 2): i cinque payload `20261211` sono diversi

I cinque file `ops/jobs/belen_stefano_20261211/01..05-*.generate.json` non
sono i tre `retry26` di questo ticket. Verificati con `jq` l'11/12:

```text
overlay_categories.images            = "disabled"
entity_images.enabled                = true
entity_images.required               = false
entity_images.scope                  = "per_scene"
entity_images.max_per_entity         = 5
entity_images.upload_to_drive        = false
media_plan.extraction.image_search_mode = "explicit_only"
overlay_images                       = 2
```

Questa combinazione non è coperta dal fix di questo ticket: `explicit_only`
spegne la lane identità in `entityImageSurfaceEnabled`, e `required=false`
fa saltare i controlli di `required_entity_images.go`. La diagnosi e il fix
sono nel [ticket 06](06-explicit-only-spegne-la-lane-e-contraddizione-images.md).
Non applicare il §3 di questo ticket a questi cinque file senza il fix 06:
`images: "enabled"` da solo non basta.

## 4. Validazione del payload (senza inviare)

```bash
for f in ops/jobs/belen_stefano_20261210/*.retry26.generate.json; do
  jq -e '
    .items[0].media_plan.provider_policy.internet_images == "enabled"
    and .items[0].media_plan.extraction.entity_images.enabled == true
    and .items[0].media_plan.extraction.entity_images.scope == "per_scene"
    and .items[0].media_plan.extraction.entity_images.max_per_entity == 5
    and .items[0].media_plan.planner.max_images_per_scene == 2
    and .items[0].overlay_categories.images == "enabled"
    and (.items[0].overlay_images | length) == 2
  ' "$f" >/dev/null || echo "NON VALIDO: $f"
done
```

Poi il preflight reale:

```bash
VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh \
  ops/jobs/belen_stefano_20261210/belen-stefano-storia-completa.retry26.generate.json \
  <project>
```

Il preflight deve accettare senza inviare. Se rifiuta, il messaggio va nel
ticket: non aggirare con `force`.

## 5. Ordine di esecuzione (importante)

1. Deploy del binario con i fix **02** (cascata provider) e **03** (riuso
   catalogo).
2. Diagnosi **01**: un'estrazione di prova deve restituire entità. Senza
   entità, questo payload resta inerte.
3. Applicare il payload qui sopra.
4. Eseguire **una** storia come canary, non tutte e tre.
5. Solo se il canary produce immagini reali, applicare alle altre due.

## 5.1 Esito del preflight dell'11/12

```text
exit=1
ok:false
errors: 21
first: asset 1K4wzOjCG_Z3lQdVTDekKS451tz-S98Cs (intro):
  video non assembly-ready: timestamp iniziale video non misurato (atteso 0)
folder_warnings: 0
```

I 21 errori sono 8 intro + 13 pool: nessuno riguarda il payload o le immagini.
Sono la stessa classe del ticket postmortem 01 (PTS non misurato sui clip
stock). Finché quei clip non sono certificati/normalizzati e re-indicizzati,
nessun run di questa wave può passare il preflight, indipendentemente dalla
configurazione immagini. Il passo successivo è la procedura di
`belen-stefano-postmortem-20261211/01-stock-pts-videofacts.md`, non un secondo
cambiamento di payload.

## 6. Cosa misurare sul canary

```bash
jq '{
  detected: .overlay_audit.detected_entity_count,
  pipeline: .overlay_audit.entity_images.pipeline,
  by_provider: ([.segments[].assets.candidates[].provider] | group_by(.) | map({p: .[0], n: length})),
  planned_images: [.overlay_audit.planned_overlays[]? | select(.kind=="image")] | length
}' /tmp/canary-result.json
```

Soglie minime:

| Metrica | Soglia | Note |
|---|---|---|
| `detected_entity_count` | `> 0` | se 0, torna al ticket 01 |
| `entity_images.pipeline.retrieved` | `>= 15` | 5 per Belén + 5 per Stefano + altre persone |
| `entity_images.pipeline.verified` | `>= 12` | il gate identità può scartare |
| `entity_images.pipeline.bound` | `>= 10` | immagini realmente nel piano |
| provider distinti | `>= 2` | prova che 02 è nel binario |
| SHA distinti | `>= 10` | niente 3× lo stesso file |

Se `retrieved > 0` ma `verified = 0`, il problema è il gate identità o il
materializer, non il payload. Se `verified > 0` ma `bound = 0`, il problema è
il planner/overlay, non la ricerca.

## 7. Criteri di accettazione

1. I tre payload validano con il `jq -e` e passano il preflight.
2. Un canary produce `detected_entity_count > 0` e `bound >= 6`, con il run ID
   e i conteggi nel ticket.
3. Le immagini bindate hanno SHA distinti (niente 3× lo stesso file) e almeno
   due provider.
4. `overlay_images` è vuoto o contiene solo asset verificati e non duplicati.

## 8. Rischi e rollback

- Abilitare `internet_images` aumenta le chiamate provider e il tempo di
  materialization. Il canary serve a misurare, non a "provare tutte e tre".
- `required` resta `false`: un fallimento della lane non deve uccidere un
  render già costoso. Se in futuro si vuole il fail-fast, si usa il gate
  pre-TTS del ticket 08 della wave postmortem, non `required` alla cieca.
- Rollback: ripristinare `internet_images="disabled"` e `overlay_images` alle
  6 voci originali. I payload sono file, non DB: il rollback è un `git diff`
  inverso.

## 9. Dipendenze

- **01**: entità.
- **02**: provider.
- **03**: riuso.
- **04**: solo se si vuole la copertura contestuale durevole; per questo video
  basta `planner.max_images_per_scene`.
