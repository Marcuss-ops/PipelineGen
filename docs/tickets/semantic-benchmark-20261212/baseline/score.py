#!/usr/bin/env python3
"""Throwaway gold scorer for the 12-case benchmark (evidence only)."""
import json, glob, os, sys, unicodedata, re

HERE = os.path.dirname(os.path.abspath(__file__))
KIT = os.environ.get("BENCH_CORPUS", os.path.join(os.path.dirname(HERE), "corpus"))
RES = os.environ.get("BENCH_RESULTS", os.path.join(os.path.dirname(HERE), "results", "brainrust"))

def norm(s):
    s = unicodedata.normalize("NFKD", s or "")
    s = "".join(c for c in s if not unicodedata.combining(c))
    s = s.replace("\u2019", "'").replace("\u2018", "'").lower()
    s = re.sub(r"[^a-z0-9' ]+", " ", s)
    return " ".join(s.split())

rows = []
for gold_path in sorted(glob.glob(os.path.join(KIT, "gold", "*.json"))):
    case = os.path.basename(gold_path)[:-5]
    gold = json.load(open(gold_path))
    man = json.load(open(os.path.join(RES, case + ".json")))["manifest"]
    scenes = man["scenes"]

    idents = {}
    ents = []
    for sc in scenes:
        for e in sc.get("entities", []):
            ents.append((sc["scene_id"], e))
        for it in sc.get("identities", []):
            cur = idents.setdefault(it["canonical_id"], {
                "surface": it.get("canonical_surface", ""),
                "type": it.get("type", ""),
                "mentions": [],
            })
            cur["mentions"].extend(it.get("mentions", []))

    person_idents = {cid: v for cid, v in idents.items() if v["type"] == "PERSON"}
    persons_ok, persons_miss, alias_ok, alias_miss = [], [], [], []
    for p in gold.get("primary_persons") or []:
        target = norm(p["canonical"])
        hit = None
        for cid, v in person_idents.items():
            if norm(v["surface"]) == target or target in norm(v["surface"]) or norm(v["surface"]) in target:
                hit = (cid, v)
                break
        if hit:
            persons_ok.append(p["canonical"])
        else:
            persons_miss.append(p["canonical"])
        for sid, mentions in (p.get("mentions_by_scene") or {}).items():
            for m in mentions:
                found = False
                if hit:
                    for ment in hit[1]["mentions"]:
                        if ment.get("scene_id") == sid and norm(ment.get("surface")) == norm(m):
                            found = True
                # any entity with the surface in that scene
                if not found:
                    for scene_ents in [ents]:
                        pass
                alias_ok.append((p["canonical"], sid, m, found)) if found else alias_miss.append((p["canonical"], sid, m, hit[0] if hit else None))

    gold_names = {norm(p["canonical"]) for p in gold.get("primary_persons") or []}
    gold_others = {norm(o) for o in gold.get("other_entities_to_review") or []}
    false_persons = []
    for sid, e in ents:
        if e.get("type") != "PERSON":
            continue
        t = norm(e.get("text"))
        if any(t == g or t in g or g in t for g in gold_names):
            continue
        if t in gold_others:
            continue
        false_persons.append((sid, e.get("text")))

    others = []
    for o in gold.get("other_entities_to_review") or []:
        hit = None
        for sid, e in ents:
            if norm(e.get("text")) == norm(o):
                hit = (sid, e.get("type"))
                break
        others.append((o, hit[1] if hit else "MISSING"))

    total_mentions = len(alias_ok) + len(alias_miss)
    rows.append({
        "case": case,
        "persons": f"{len(persons_ok)}/{len(persons_ok)+len(persons_miss)}",
        "persons_miss": persons_miss,
        "alias": f"{len(alias_ok)}/{total_mentions}",
        "alias_miss": alias_miss,
        "false_persons": false_persons,
        "others": others,
        "expect_no_person": gold.get("expect_no_person"),
        "person_count": sum(1 for _, e in ents if e.get("type") == "PERSON"),
    })

for r in rows:
    print(f"\n== {r['case']}  persons {r['persons']}  alias-mentions {r['alias']}  PERSON_entities {r['person_count']}  expect_no_person={r['expect_no_person']}")
    if r["persons_miss"]:
        print("   MISSING persons:", r["persons_miss"])
    if r["alias_miss"]:
        print("   UNLINKED mentions:", r["alias_miss"])
    if r["false_persons"]:
        print("   FALSE PERSON:", r["false_persons"])
    if r["others"]:
        print("   others:", r["others"])

# totals
tot_ok = sum(int(r["persons"].split("/")[0]) for r in rows)
tot = sum(int(r["persons"].split("/")[1]) for r in rows)
a_ok = sum(int(r["alias"].split("/")[0]) for r in rows)
a_tot = sum(int(r["alias"].split("/")[1]) for r in rows)
fp = sum(len(r["false_persons"]) for r in rows)
print(f"\nTOTAL persons {tot_ok}/{tot}  alias mentions {a_ok}/{a_tot}  false PERSON {fp}")

if len(sys.argv) > 1:
    json.dump({"cases": rows, "totals": {"persons_ok": tot_ok, "persons": tot, "alias_ok": a_ok, "alias": a_tot, "false_person": fp}}, open(sys.argv[1], "w"), indent=2, ensure_ascii=False)
