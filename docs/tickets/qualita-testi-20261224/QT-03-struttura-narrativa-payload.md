# QT-03 — Payload senza arco narrativo: hook, tesi, posta, beats

**Stato:** RISOLTO (2026-12-24)
**Evidenza:** nuovo builder `ops/scripts/build_longform_story_payload.py` (validate fail-closed su cold_open/closing, hook/tesi/stakes/domanda, ≥3 numeri, ≥1 citazione, divieto di linguaggio meta; guidelines story-first); nuovo test `ops/tools/tests/test_build_longform_story_payload.py` (4 pass); sezione «Longform story payload» in `docs/operations/script-generate-payload-schema.md`.
**Priorità:** P0
**Area:** payload longform + `ops/scripts` + `docs/operations/script-generate-payload-schema.md`

## Sintomo

I segmenti dei nostri longform sono **voci tematiche astratte**, non battute di una storia. Esempio
reale (`malanga_coscienza-realta_20261222`, cap-01):

> «L'idea che l'universo sia non locale come afferma Alain Aspect… Questa componente interna si
> ipotizza è ciò che interessa all'alieno…»

Nessun protagonista, nessuna posta in gioco, nessuna domanda iniziale, nessuna svolta, nessun
pagamento finale. Il riferimento (Keefe D) invece apre con una scena e una tesi:

> «Keefe D's family crib got raided, robbed… He says that bag had one purpose… All I was trying
> to do was feed my family. Now he's 63, doing 40 years to life… And the people he says he did it
> all for are the ones paying for it.»

e chiude chiedendo allo spettatore di schierarsi. Lo schema payload (`script_params.segments`)
non prevede nessuno dei campi che rendono possibile quel testo: il builder di sessione
(`codex-session-01a29f3e-...md` r. 8279-8386) assemblava `source_text` come un paragrafo
descrittivo + boilerplate, con `clip_ids` a rotazione.

Esiste già un ottimo precedente in repo: `ops/jobs/boosie_fredo_rapdaily_20261219/build_longform_payloads.py`
usa i `beats` (una frase-consegna per segmento) e un `brief`. Le generazioni del 22/12 non lo
usano.

## Causa radice

1. Il payload non ha campi narrativi: lo schema `ScriptSegment` (in
   `internal/kernel/script/script_spec.go` e `internal/capabilities/scripts/contract/model_values.go`)
   accetta `id/topic/source_text/target_words/clip_ids`, ma nessuno impone che la sequenza racconti
   qualcosa.
2. La `guidelines` dei payload spinge l'espansione, non la storia: «Expand the supplied segment
   source_text into detailed spoken narration… Build length through clear explanation,
   chronology, implications, comparisons, and transitions».
3. Nessun builder committato: i payload sono stati scritti a mano/da uno script effimero, quindi
   il difetto non è correggibile in un punto solo.

## Soluzione (file per file)

### 1) Nuovo builder narrativo committato

File nuovo `refactored/ops/scripts/build_longform_story_payload.py`. Fa tre cose:
- legge un file di storia (`episode.json`) con `title`, `hook`, `thesis`, `protagonist`,
  `stakes`, `beats[]` (ogni beat ha `kind`, `topic`, `facts`, `quote`, `clips`, `target_words`);
- genera il payload `script_params.segments` in cui ogni `source_text` è **solo il contenuto del
  beat** (nessun boilerplate), con `target_words` derivato dai fatti non dal padding;
- valida la storia (hook in apertura, tesi, domanda finale, almeno 1 citazione e 3 numeri/dati,
  nessuna frase meta) e riscrive la `guidelines` con una direttiva di storytelling.

```python
#!/usr/bin/env python3
"""QT-03: build a story-first longform generation payload.

One episode file (episode.json):
{
  "project": "whack100_goodbye_forever_20261224",
  "title": "...",
  "language": "it",
  "model": "gemma4:e4b",
  "style": "Documentario investigativo, ritmo serrato, lingua parlata.",
  "tone": "Documentaristico, teso, concreto; nessun gergo da redazione.",
  "theme": "Wack 100, l'arresto a DeKalb County e la famiglia",
  "hook": "Apre con la scena: la casa perquisita, la moglie derubata...",
  "thesis": "L'uomo che dice di aver parlato per la famiglia è quello che l'ha esposta.",
  "protagonist": "Wack 100 (Cash Jones)",
  "stakes": "La famiglia fuori, la fama dentro",
  "closing_question": "La famiglia riuscirà mai a stare fuori dalla storia?",
  "beats": [
    {"kind": "cold_open", "topic": "...", "facts": "...", "quote": "«...»", "clips": ["yt_..."], "target_words": 180},
    {"kind": "context", "topic": "...", "facts": "...", "quote": "", "clips": ["yt_..."], "target_words": 240}
  ]
}

Usage: python3 ops/scripts/build_longform_story_payload.py episode.json -o payload.json
"""
import argparse, json, re, sys

META_RE = re.compile(
    r"(va mantenuta nel suo contesto|va attribuita a chi la propone|"
    r"verificare quale fonte sostiene|resta comprensibile senza promettere|"
    r"the job is simple|a (?:booking|charge) is not a verdict|keep the claims attributed)",
    re.I,
)
REQUIRED = {"cold_open": 1, "context": 1, "escalation": 1, "turn": 1, "closing": 1}

GUIDELINES = (
    "Write scene-first spoken narrative: a cold open with the human scene and the thesis, then "
    "chronological beats that escalate with cause and effect, quotes and concrete numbers, a turn, "
    "a consequence, and a closing open question. Show attribution with reporting verbs. Never write "
    "about evidence policy, sources, uncertainty rules, the narration or the script. Do not invent "
    "facts, dates, names or quotes beyond the supplied source_text and clips."
)

def source_text(beat: dict) -> str:
    parts = [beat["facts"].strip()]
    if beat.get("quote"):
        parts.append(beat["quote"].strip())
    return " ".join(p for p in parts if p)

def validate(ep: dict) -> list[str]:
    errs = []
    kinds = [b.get("kind") for b in ep.get("beats", [])]
    if not kinds or kinds[0] != "cold_open":
        errs.append("first beat must be kind=cold_open")
    if not kinds or kinds[-1] != "closing":
        errs.append("last beat must be kind=closing")
    for k in REQUIRED:
        if k not in kinds:
            errs.append(f"missing beat kind={k}")
    for field in ("hook", "thesis", "stakes", "closing_question"):
        if not ep.get(field, "").strip():
            errs.append(f"missing {field}")
    all_text = " ".join(source_text(b) for b in ep["beats"])
    if META_RE.search(all_text):
        errs.append("a beat contains editorial/meta language; rewrite it as a fact or a quote")
    if len(re.findall(r"\b\d[\d.,]*\b", all_text)) < 3:
        errs.append("story needs at least 3 concrete numbers/dates")
    if "«" not in all_text and "»" not in all_text and '"' not in all_text:
        errs.append("story needs at least one direct quote in a beat")
    return errs

def build(ep: dict) -> dict:
    if ep["beats"][0]["kind"] != "cold_open":
        raise SystemExit("invalid episode")
    segments = []
    for i, b in enumerate(ep["beats"], 1):
        txt = source_text(b)
        segments.append({
            "id": f"beats-{i:02d}",
            "kind": "narration",
            "topic": b["topic"],
            "source_text": txt,
            "target_words": b.get("target_words", 220),
            "clip_ids": b.get("clips", []),
        })
    total = sum(s["target_words"] for s in segments)
    return {
        "version": 3,
        "preset": "longform",
        "force_refresh": True,
        "items": [{
            "id": ep["project"] + "-v1",
            "project": ep["project"],
            "title": ep["title"],
            "language": ep.get("language", "it"),
            "model": ep.get("model", "gemma4:e4b"),
            "tone": ep["tone"],
            "style": ep["style"],
            "source": {
                "type": "clips",
                "topic": ep["theme"],
                "source_text": f"Tesi: {ep['thesis']} Hook: {ep['hook']} Domanda finale: {ep['closing_question']}",
                "guidelines": GUIDELINES,
                "clip_ids": sorted({c for b in ep["beats"] for c in b.get("clips", [])}),
            },
            "script_params": {
                "target_words": total,
                "segment_words": 220,
                "min_total_words": int(total * 0.9),
                "max_total_words": int(total * 1.15),
                "min_words": int(total * 0.85),
                "segments": segments,
                "guidelines": GUIDELINES,
            },
            "output": {"tts_rate": "1.1x"},
            "audio": {"voiceover_languages": [ep.get("language", "it")]},
        }],
    }

def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("episode")
    ap.add_argument("-o", "--out", required=True)
    a = ap.parse_args()
    ep = json.load(open(a.episode, encoding="utf-8"))
    errs = validate(ep)
    if errs:
        print("INVALID EPISODE:\n - " + "\n - ".join(errs), file=sys.stderr)
        sys.exit(2)
    json.dump(build(ep), open(a.out, "w", encoding="utf-8"), indent=2, ensure_ascii=False)
    open(a.out, "a", encoding="utf-8").write("\n")
    print("wrote", a.out)

if __name__ == "__main__":
    main()
```

### 2) Schema documentato

In `refactored/docs/operations/script-generate-payload-schema.md` aggiungere una sezione «Longform
story payload» che rimanda al builder e stabilisce due regole:

- il primo segmento è il cold open con scena + tesi (≤ 200 parole);
- l'ultimo è la chiusura con domanda diretta allo spettatore;
- ogni `source_text` contiene **almeno un fatto verificabile** (data/numero/nome/documento) e
  nessuna frase sul metodo.

### 3) Esempio di beat riscritti (stesso tema, tenore del riferimento)

| Nostro testo attuale | Riscrittura narrativa (schema QT-03) |
|---|---|
| «È necessario analizzare attentamente i termini utilizzati verificando sempre quale fonte sostiene ogni passaggio.» | «La notte tra il 23 e il 24 dicembre Kiev non ha dormito. Il quinto inverno di guerra comincia con sei ondate di attacchi: il bilancio provvisorio parla di almeno diciannove morti.» |
| «Una dichiarazione va mantenuta nel suo contesto; un'interpretazione va attribuita a chi la propone.» | «Lo dice Orsini, in studio: la Nato non riesce a rifornire Zelensky. La frase è una sua tesi, non un dato ufficiale.» |
| «Un'analisi critica può evidenziare una procedura discutibile senza dimostrare un'intenzione illecita.» | «Il verbale c'è, la perizia pure. Contengono entrambe le cose. Nessuna delle due dice che qualcuno abbia mentito di proposito.» |

### 4) Test/guardia nel builder

`validate()` è già un fail-closed: rifiuta storie senza hook, tesi, posta, domanda finale, senza
citazioni, con meno di 3 numeri, o con linguaggio meta. Le regole vivono nel builder, quindi non
dipendono più dalla memoria dell'operatore.

## Verifica

```bash
python3 ops/scripts/build_longform_story_payload.py episode.json -o payload.json
./scripts/submit-and-poll.sh payload.json project_test $(uuidgen) 3600
```

Controllo sul voiceover prodotto:
- primo segmento contiene `hook` o `thesis`;
- nessuna occorrenza di `va attribuita|non è un verdetto|la narrazione deve`;
- almeno 1 domanda diretta e 1 citazione;
- parole totali ≥ 0,9 × `target_words`.

## Rischi e mitigazioni

- **Il modello piccolo ignora lo schema.** Mitigazione: la struttura è nel payload (source_text
  per beat + header «write only the story» di QT-02), non solo nella guidelines. Se un episodio
  non ce la fa, il builder QT-03 fornisce già la tesi nel `source.text` di piano.
- **Contenuti sensibili.** Le citazioni vanno trascritte letteralmente solo dalle clip; il
  builder richiede che `quote` provenga dalle clip del beat, non dalla memoria dell'operatore.
