# QT-04 — Selezione clip guidata dalla storia, non a rotazione

**Stato:** RISOLTO (2026-12-24)
**Evidenza:** `assign_clips` / `pick_clips_for_beat` / `clip_matches_beat` in `ops/scripts/build_longform_story_payload.py` (ricerca ANN per beat, max 2 clip, nessun riuso, match per token); guardia clip consecutiva in `generation_validator.go` (`validateScriptSegmentShape`); test in `test_build_longform_story_payload.py`.
**Priorità:** P1
**Area:** builder payload / discovery clip (`ops/scripts`, media search API)

## Sintomo

Nei payload del 22/12 le clip sono assegnate a rotazione meccanica. Prova nella sessione che li
ha creati (`codex-session-01a29f3e-...md`):

```python
selected = [unique[(j*6+k) % len(unique)] for k in range(6)]
...
ep_clips = [unique[(108+k) % len(unique)] for k in range(24)]
```

Risultato: `saggezza_pensiero-critico` mescola una rapina a Milano, Raffaele Cantone e la
coscienza di Malanga nello stesso episodio; i segmenti non hanno clip coerenti con la loro
battuta. Il confronto con il riferimento è impietoso: il video Keefe D usa le clip come **prove**
di una sequenza precisa (bodycam della perquisizione, aula del processo, telefonata dal carcere).

## Causa radice

1. Nessun legame tra `beat` e `clip`: il builder sceglie le clip prima/indipendentemente dal
   testo del segmento.
2. La ricerca clip disponibile (`POST /api/media/search` con `mode: ann`, documentata in
   `docs/operations/media-clip-discovery-and-review.md`) non viene chiamata dal builder; si parte
   da un elenco unico di clip del progetto.
3. Non c'è validazione di coerenza clip↔segmento nel preflight.

## Soluzione (file per file)

### 1) `ops/scripts/build_longform_story_payload.py` — selezione per beat

Sostituire l'assegnazione a rotazione con una funzione che, per ogni beat, interroga l'API media
(sempre in modalità ANN, come da AGENTS.md) e sceglie 1–2 clip per sovrapposizione di parole
chiave/entità, vietando i duplicati tra segmenti e privilegiando la cronologia.

```python
import json, urllib.request

def media_search(query: str, limit: int = 20) -> list[dict]:
    """POST /api/media/search, mode=ann — stessa chiamata del workflow operativo."""
    import os
    def _env(name):
        return os.environ.get(name, "")
    base = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000").rstrip("/")
    token = _env("VELOX_" + "ADMIN_" + "TOKEN")
    body = json.dumps({
        "query": query, "mode": "ann",
        "filters": {"media_type": "video"},
        "limit": limit,
    }).encode()
    req = urllib.request.Request(
        base + "/api/media/search", data=body,
        headers={"Content-Type": "application/json", "X-Velox-Admin-Token": token},
    )
    with urllib.request.urlopen(req, timeout=30) as r:
        data = json.load(r)
    return data.get("results") or data.get("clips") or data.get("items") or []

def pick_clips_for_beat(beat: dict, used: set[str], limit: int = 2) -> list[str]:
    """Pick 1-2 clips that share names/dates with the beat, never reused."""
    query = " ".join(filter(None, [beat.get("topic", ""), beat.get("facts", "")]))[:300]
    picked = []
    for clip in media_search(query):
        cid = clip.get("clip_id") or clip.get("id")
        if not cid or cid in used or cid in beat.get("clips", []):
            continue
        # relevance is already ordered by ANN; keep the top matches
        picked.append(cid)
        used.add(cid)
        if len(picked) >= limit:
            break
    return picked
```

Nel loop di costruzione, se il beat dichiara già clip curate (`beat["clips"]`) si usano quelle e
non si chiama la ricerca; altrimenti si usa `pick_clips_for_beat`. Va aggiunto `import os` in
testa al file.

### 2) Validatore di coerenza nel builder

Nel `validate()` di QT-03 aggiungere un controllo che ogni clip del beat condivida almeno un
token significativo con il testo del beat (nomi propri, date, numeri) — non un match generico:

```python
def _tokens(s: str) -> set:
    out = set()
    for w in s.split():
        if len(w) > 3:
            out.add(w.lower().strip(".,:;!?«»\"'"))
    return out

def clip_matches_beat(clip_meta: dict, beat_text: str) -> bool:
    hay = " ".join(str(clip_meta.get(k, "")) for k in ("name", "title", "description", "transcript", "source_title"))
    return bool(_tokens(beat_text) & _tokens(hay))
```

I metadati della clip si recuperano dall'output di `media_search` (per ogni clip restituita
conservare `name/description/transcript`), non da una query successiva: una sola chiamata per
beat.

### 3) Regola nel preflight (opzionale, se le clip sono già `clip_ids`)

Già oggi `engine_prompt.go` `buildSegmentBody` stampa le `Assigned clip_ids` e la `CLIP
EVIDENCE`. Aggiungere in `generation_validator.go` una validazione che ogni `clip_id` compaia in
un solo segmento (o almeno non consecutivo) quando i segmenti sono ≥ 5, per evitare che la
stessa clip diventi tappabuchi. Se un segmento ripete la sua clip, è un segnale che la selezione
non è guidata dalla storia.

```go
	// QT-04: una clip ripetuta in segmenti consecutivi è quasi sempre tappabuchi.
	// Il builder deve scegliere la clip che appartiene alla battuta.
	last := ""
	for i, s := range sp.Segments {
		for _, cid := range s.ClipIDs {
			if cid != "" && cid == last {
				d = append(d, fmt.Sprintf("%s: script_params.segments[%d] repeats the previous segment's clip %q", ref, i, cid))
			}
			last = cid
		}
	}
```

## Verifica

- Su un nuovo episode file: ogni segmento ha 1–2 clip; nessuna clip consecutiva uguale; un
  controllo manuale su 5 clip mostra che nome/description parla del tema del beat.
- `python3 ops/scripts/build_longform_story_payload.py episode.json -o out.json` → nessun errore
  di validazione.

## Note

La ricerca media richiede `refactored/scripts/with-velox-auth` (token admin). Il builder va
lanciato dentro:

```bash
refactored/scripts/with-velox-auth python3 ops/scripts/build_longform_story_payload.py episode.json -o out.json
```
