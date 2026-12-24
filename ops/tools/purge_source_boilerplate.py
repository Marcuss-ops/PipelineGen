#!/usr/bin/env python3
"""QT-01: purge methodology boilerplate and editorial instructions from longform payloads.

The 2026-12-22 longform payloads carry the same ~90-word methodology paragraph
appended to 18/19 segment source_texts (`In questa parte è utile fermarsi...`)
and, for whack100, a second paragraph of editorial instructions
(`Treat the clip as a limited source...`). Both reach the model as `Source
text` and small models expand them into narration.

This script removes only that scaffolding and leaves facts, quotes, target
words and the rest of the payload untouched. Budgets are re-derived by the
story builder (`build_longform_story_payload.py`), not here.

Usage:
  python3 ops/tools/purge_source_boilerplate.py            # all payloads under ops/jobs
  python3 ops/tools/purge_source_boilerplate.py path.json   # explicit files
"""
import glob
import json
import re
import sys

BOILERPLATE = [
    r"In questa parte è utile fermarsi sui termini usati e verificare quale fonte sostiene ogni passaggio\.",
    r"Una dichiarazione va mantenuta nel suo contesto; un[’']interpretazione va attribuita a chi la propone; un dato tecnico va accompagnato da metodo e limiti\.",
    r"Se due ricostruzioni divergono, il disaccordo non autorizza a scegliere quella più spettacolare\.",
    r"Cerchiamo invece quali elementi le distinguono e quali controlli potrebbero risolvere la differenza\.",
    r"È così che il racconto resta comprensibile senza promettere più di quanto le fonti consentano\.",
    r"Ogni conclusione deve quindi restare proporzionata alle fonti disponibili\.",
    r"Le clip aiutano a seguire le parole e le domande, ma una selezione non equivale all[’']intero archivio\.",
    r"Quando il materiale non chiarisce un dettaglio, lo lasciamo aperto invece di completarlo con una supposizione\.",
    r"Il prossimo passo è controllare gli originali, confrontare le versioni e aggiornare il racconto quando emergono informazioni verificabili\.",
    r"La curiosità resta importante, ma va accompagnata da attenzione al contesto, alle date e al metodo\.",
    r"Questa è la sintesi più solida che possiamo offrire oggi\.",
]
BOILERPLATE_RE = re.compile(r"\s*(" + "|".join(BOILERPLATE) + r")\s*", re.S | re.I)

DIRECTIVE_PREFIXES = (
    "treat the clip as a limited source",
    "compare this material with",
    "develop the chapter topic using",
)


def _is_instruction_paragraph(paragraph: str) -> bool:
    low = paragraph.strip().lower()
    return low.startswith(DIRECTIVE_PREFIXES) or "focus for this passage:" in low


def clean_source_text(text: str) -> str:
    if not text:
        return text
    paragraphs = [p.strip() for p in re.split(r"\n\s*\n", text) if p.strip()]
    has_boilerplate = BOILERPLATE_RE.search(text) is not None
    has_instruction = any(_is_instruction_paragraph(p) for p in paragraphs)
    if not has_boilerplate and not has_instruction:
        return text
    text = BOILERPLATE_RE.sub(" ", text)
    paragraphs = [p.strip() for p in re.split(r"\n\s*\n", text) if p.strip()]
    kept = [p for p in paragraphs if not _is_instruction_paragraph(p)]
    return "\n\n".join(kept).strip()


def purge_payload(data: dict) -> bool:
    touched = False
    items = data.get("items") if isinstance(data, dict) else None
    if items is None and isinstance(data, dict) and "script_params" in data:
        items = [data]
    if not isinstance(items, list):
        return False
    for item in items:
        if not isinstance(item, dict):
            continue
        segments = item.get("script_params", {}).get("segments") or []
        for seg in segments:
            before = seg.get("source_text", "")
            after = clean_source_text(before)
            if after != before:
                seg["source_text"] = after
                touched = True
    return touched


def main(paths: list[str]) -> int:
    changed = 0
    for path in paths:
        try:
            with open(path, encoding="utf-8") as fh:
                data = json.load(fh)
        except (json.JSONDecodeError, UnicodeDecodeError):
            continue
        if not purge_payload(data):
            continue
        with open(path, "w", encoding="utf-8") as fh:
            json.dump(data, fh, indent=2, ensure_ascii=False)
            fh.write("\n")
        print("cleaned", path)
        changed += 1
    print("files changed:", changed)
    return 0


if __name__ == "__main__":
    args = sys.argv[1:]
    targets = args or glob.glob("ops/jobs/**/*.json", recursive=True)
    sys.exit(main(targets))
