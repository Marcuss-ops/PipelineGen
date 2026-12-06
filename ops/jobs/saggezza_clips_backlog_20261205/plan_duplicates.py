#!/usr/bin/env python3
"""Plan the Drive de-duplication of the backlog batch.

The same localized Gratteri renders were dropped into three compilation
folders. Keep one copy per unique file (the one inside
`de_gennaro_esperti_reagiscono_20261128/it`, the folder whose source video
`Jt2DzyqVTw0` dominates) and list every other copy for Drive trash.

Outputs:
  duplicates.tsv       every duplicated file with all its paths
  trash-duplicates.tsv the copies to remove (drive_file_id, asset_id, path, kept_path)
"""

from __future__ import annotations

import csv
import json
from collections import defaultdict
from pathlib import Path

HERE = Path(__file__).resolve().parent
INDEX = HERE / "manifest-index.json"
KEEP_HINT = "de_gennaro_esperti_reagiscono_20261128"


def main() -> None:
    index = json.loads(INDEX.read_text())
    groups: dict[tuple[str, int], list[dict]] = defaultdict(list)
    for row in index["clips"]:
        key = (row["path"].rsplit("/", 1)[-1], int(row["bytes"]))
        groups[key].append(row)

    all_rows = []
    trash_rows = []
    for (name, size), rows in sorted(groups.items()):
        if len(rows) < 2:
            continue
        keep = next((r for r in rows if KEEP_HINT in r["path"]), rows[0])
        for row in rows:
            all_rows.append(
                {
                    "filename": name,
                    "bytes": size,
                    "drive_file_id": row["drive_file_id"],
                    "path": row["path"],
                    "role": "keep" if row is keep else "trash",
                }
            )
            if row is not keep:
                trash_rows.append(
                    {
                        "drive_file_id": row["drive_file_id"],
                        "asset_id": row["drive_file_id"],
                        "path": row["path"],
                        "kept_path": keep["path"],
                    }
                )

    with (HERE / "duplicates.tsv").open("w", newline="") as handle:
        writer = csv.DictWriter(handle, fieldnames=list(all_rows[0]), delimiter="\t")
        writer.writeheader()
        writer.writerows(all_rows)
    with (HERE / "trash-duplicates.tsv").open("w", newline="") as handle:
        writer = csv.DictWriter(handle, fieldnames=list(trash_rows[0]), delimiter="\t")
        writer.writeheader()
        writer.writerows(trash_rows)
    print(f"duplicated files={len({(r['filename'], r['bytes']) for r in all_rows})} "
          f"copies={len(all_rows)} trash={len(trash_rows)}")


if __name__ == "__main__":
    main()
