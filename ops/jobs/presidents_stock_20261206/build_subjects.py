#!/usr/bin/env python3
"""Build subjects.json for every Stock/Presidents folder (presidents + family)."""
import json
import os
import re
import unicodedata

HERE = os.path.dirname(os.path.abspath(__file__))
IDS = os.path.join(HERE, "..", "presidents_family_20261206", "ids.tsv")

PRESIDENT_NAMES = {
    "Trump": "Donald Trump",
    "Biden": "Joe Biden",
    "Obama": "Barack Obama",
    "Bush": "George W Bush",
    "Clinton": "Bill Clinton",
    "Bush Sr": "George H W Bush",
    "Reagan": "Ronald Reagan",
    "Carter": "Jimmy Carter",
    "Ford": "Gerald Ford",
    "Nixon": "Richard Nixon",
    "Johnson": "Lyndon B Johnson",
    "Kennedy": "John F Kennedy",
    "Eisenhower": "Dwight D Eisenhower",
    "Truman": "Harry S Truman",
    "Roosevelt": "Franklin D Roosevelt",
}
ORDER = ["Trump", "Biden", "Obama", "Bush", "Clinton", "Bush Sr", "Reagan",
         "Carter", "Ford", "Nixon", "Johnson", "Kennedy", "Eisenhower",
         "Truman", "Roosevelt"]

# Wikimedia Commons titles that differ from the folder label.
QUERY_OVERRIDE = {
    ("Bush", "Barbara Bush"): "Barbara Pierce Bush",
    ("Kennedy", "Jacqueline Kennedy Onassis"): "Jacqueline Kennedy Onassis",
    ("Johnson", "Lynda Bird Johnson Robb"): "Lynda Bird Johnson Robb",
    ("Nixon", "Tricia Nixon Cox"): "Tricia Nixon Cox",
    ("Ford", "Susan Ford Bales"): "Susan Ford Bales",
}
# Presidents whose Commons titles routinely include the son ("Jr").
EXCLUDE_EXTRA = {"Donald Trump": [" jr"], "John F Kennedy": [" jr"],
                 "Franklin D Roosevelt": [" jr", "theodore"]}

BASE_EXCLUDES = ["statue", "grave", "tomb", "stamp", "coin", "signature",
                 "autograph", "cartoon", "caricature", "logo", "seal",
                 "memorial", "monument"]


def slug(text):
    text = unicodedata.normalize("NFKD", text)
    text = "".join(c for c in text if not unicodedata.combining(c))
    return re.sub(r"[^a-z0-9]+", "_", text.lower()).strip("_")


def main():
    rows = []
    with open(IDS) as fh:
        next(fh)
        for line in fh:
            root, president, member, folder_id, status = line.rstrip("\n").split("\t")
            if root != "Stock" or president == "Presidents":
                continue
            rows.append((president, member, folder_id))

    president_folder = {}
    members = []
    for president, member, folder_id in rows:
        if member == "-":
            president_folder[president] = folder_id
        else:
            members.append((president, member, folder_id))

    subjects = []
    for president in ORDER:
        full = PRESIDENT_NAMES[president]
        subjects.append({
            "key": slug(full),
            "name": full,
            "president": president,
            "relation": "president",
            "folder_id": president_folder[president],
            "query": full,
            "excludes": BASE_EXCLUDES + EXCLUDE_EXTRA.get(full, []),
        })
        for p, member, folder_id in sorted(members):
            if p != president:
                continue
            subjects.append({
                "key": f"{slug(president)}__{slug(member)}",
                "name": member,
                "president": president,
                "relation": "family",
                "folder_id": folder_id,
                "query": QUERY_OVERRIDE.get((president, member), member),
                "excludes": BASE_EXCLUDES,
            })

    with open(os.path.join(HERE, "subjects.json"), "w") as fh:
        json.dump(subjects, fh, indent=2, ensure_ascii=False)
    print(f"{len(subjects)} subjects written")


if __name__ == "__main__":
    main()
