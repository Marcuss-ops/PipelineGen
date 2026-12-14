#!/usr/bin/env python3
"""Copy the 2026-12-11 celebrity stock payloads into fresh dated destinations.

The 2026-12-11 runs published into the group folders (or into
`20261211-stock` / `20261211-retry`). On 2026-12-13 the audit found those
folders EMPTY: the stock clips are gone, only the metadata JSONs and empty
subfolders survive. Each group is rebuilt into a new `20261213-stock`
subfolder so a stock-shaped reconcile can never touch pre-existing clips.

Source payloads are read, never modified; only `drive_folder_id` changes.
"""
import json
import pathlib

HERE = pathlib.Path(__file__).resolve().parent
JOBS = HERE.parent

GROUPS = [
    ("fedez", "fedez_ferragni_stock_20261211/fedez.stock-run.json", "1Cu_IFaMtY6IyUSb4LB4Epq0ezCEiBrPI"),
    ("briatore", "briatore_gregoraci_stock_20261211/briatore-gregoraci.stock-run.json", "1nvlxzOp5ZSi41tFu585rnpiwLG-QcE2u"),
    ("bonolis", "bonolis_bruganelli_stock_20261211/bonolis-bruganelli.stock-run.json", "1P9xGw7CffzJ7MbwZwVKm7tvGxTVoD1j3"),
    ("costanzo", "costanzo_de_filippi_stock_20261211/costanzo-de-filippi.stock-run.json", "1YjLG-01dvTxNtrFY8G8giKSvAEh-86V9"),
    ("berlusconi", "berlusconi_stock_20261211/berlusconi.stock-run.json", "1IhbZCs_OXEYH2f4XBN3JWmhZHP8HSNwI"),
]


def main():
    for name, src, folder in GROUPS:
        payload = json.loads((JOBS / src).read_text(encoding="utf-8"))
        payload["drive_folder_id"] = folder
        out = HERE / f"{name}.stock-run.json"
        out.write_text(json.dumps(payload, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
        clips = payload["clips_per_source"] * len(payload["direct_urls"])
        print(f"{out.name}: {len(payload['direct_urls'])} sorgenti × "
              f"{payload['clips_per_source']} × {payload['clip_duration_seconds']}s = {clips} clip → {folder}")


if __name__ == "__main__":
    main()
