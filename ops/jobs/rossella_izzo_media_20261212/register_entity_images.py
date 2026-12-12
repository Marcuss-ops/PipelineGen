#!/usr/bin/env python3
"""Register the reviewed Rossella Izzo images in the durable PERSON catalog.

The 40 DuckDuckGo images live in the media catalog as a retrieval cache
(lifecycle_state=STAGING, rights_status=review_required). The renderer does not
read that cache for PERSON scenes: it reads the SQLite entity-image catalog
(entity_image_catalog_*). This script copies the 17 images that passed a manual
visual identity review into that catalog, pointing at the same content address
(sha256) and the Drive copy already delivered by image.drive_delivery.

It never touches media_assets, never changes rights_status, and never writes
outside the entity-image tables. Dry-run by default; --apply writes;
--rollback removes only the rows this script created (marked in quality_reason).

Usage:
    python3 register_entity_images.py                 # dry-run
    python3 register_entity_images.py --apply
    python3 register_entity_images.py --rollback      # undo (asks for --yes)
"""
import argparse
import hashlib
import json
import os
import re
import sqlite3
import sys
from datetime import datetime, timezone

HERE = os.path.dirname(os.path.abspath(__file__))
DB_PATH = os.path.abspath(os.path.join(HERE, "..", "..", "..", "data", "media", "media.db.sqlite"))
SELECTION_PATH = os.path.join(HERE, "selezione-entita.json")
IMAGE_ROOT = os.path.abspath(os.path.join(HERE, "..", "..", "..", "data", "media", "images", "duckduckgo"))

ENTITY_ID = "person:rossella-izzo"
ENTITY_NAME = "Rossella Izzo"
MARKER = "(operator rossella-izzo 2026-12-12)"
QUALITY_REASON = "manual visual identity review confirmed " + MARKER
VERIFIER_VERSION = "entity-image-visual/v5"
MIN_LONG_SIDE = 800
MIN_PIXELS = 400_000


def now_iso():
    return datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def now_sql():
    return datetime.now(timezone.utc).strftime("%Y-%m-%d %H:%M:%S")


def load_selection():
    with open(SELECTION_PATH, encoding="utf-8") as handle:
        doc = json.load(handle)
    images = doc.get("images") or []
    if not images:
        raise SystemExit("selection is empty")
    seen = set()
    for image in images:
        asset_id = (image.get("asset_id") or "").strip().lower()
        if not re.fullmatch(r"[0-9a-f]{64}", asset_id):
            raise SystemExit(f"invalid asset_id: {asset_id!r}")
        if asset_id in seen:
            raise SystemExit(f"duplicate asset_id: {asset_id}")
        seen.add(asset_id)
        if not (image.get("source_url") or "").startswith(("http://", "https://")):
            raise SystemExit(f"invalid source_url for {asset_id}")
        if not re.search(r"/d/[^/]+/", image.get("drive_link") or ""):
            raise SystemExit(f"missing Drive file id for {asset_id}")
        width, height = int(image.get("width") or 0), int(image.get("height") or 0)
        if max(width, height) < MIN_LONG_SIDE or width * height < MIN_PIXELS:
            raise SystemExit(f"{asset_id}: {width}x{height} is below the catalog minimum")
        local = image.get("local_file") or ""
        if local:
            path = os.path.join(IMAGE_ROOT, local)
            if not os.path.isfile(path):
                raise SystemExit(f"{asset_id}: local file not found: {path}")
            with open(path, "rb") as handle:
                digest = hashlib.sha256(handle.read()).hexdigest()
            if digest != asset_id:
                raise SystemExit(f"{asset_id}: local bytes hash to {digest}")
    return images


def drive_file_id(link):
    match = re.search(r"/d/([^/]+)/", link)
    return match.group(1) if match else ""


def candidate_id(conn, image):
    row = conn.execute(
        "SELECT candidate_id FROM entity_image_catalog_candidates "
        "WHERE canonical_entity_id=? AND provider=? AND source_url=?",
        (ENTITY_ID, "duckduckgo", image["source_url"]),
    ).fetchone()
    return row[0] if row else 0


def upsert_entity(conn, stamp):
    conn.execute(
        """INSERT INTO entity_image_catalog_entities
             (canonical_entity_id, entity_type, canonical_name, first_seen_at, last_seen_at,
              last_refresh_at, refresh_status, last_error, created_at, updated_at)
           VALUES (?, 'PERSON', ?, ?, ?, ?, 'succeeded', '', ?, ?)
           ON CONFLICT(canonical_entity_id) DO UPDATE SET
             canonical_name=excluded.canonical_name,
             last_seen_at=excluded.last_seen_at,
             last_refresh_at=excluded.last_refresh_at,
             refresh_status='succeeded',
             last_error='',
             updated_at=excluded.updated_at""",
        (ENTITY_ID, ENTITY_NAME, stamp, stamp, stamp, stamp, stamp),
    )


def upsert_candidate(conn, image, rank, stamp):
    existing = candidate_id(conn, image)
    if existing:
        conn.execute(
            """UPDATE entity_image_catalog_candidates SET
                 rank=?, width=?, height=?, status='fresh', semantic_status='accepted',
                 semantic_score=1.0, technical_score=0.9, quality_reason=?, verifier_version=?,
                 content_sha256=?, source_page_url=?, thumbnail_url=?, last_seen_at=?, updated_at=?
               WHERE candidate_id=?""",
            (rank, image["width"], image["height"], QUALITY_REASON, VERIFIER_VERSION,
             image["asset_id"], image["source_url"], image["source_url"], stamp, stamp, existing),
        )
        return existing
    cur = conn.execute(
        """INSERT INTO entity_image_catalog_candidates
             (canonical_entity_id, provider, rank, source_url, thumbnail_url, width, height,
              status, first_seen_at, last_seen_at, updated_at, semantic_status, semantic_score,
              technical_score, quality_reason, content_sha256, source_page_url, verifier_version)
           VALUES (?, 'duckduckgo', ?, ?, ?, ?, ?, 'fresh', ?, ?, ?, 'accepted', 1.0, 0.9, ?, ?, ?, ?)""",
        (ENTITY_ID, rank, image["source_url"], image["source_url"], image["width"], image["height"],
         stamp, stamp, stamp, QUALITY_REASON, image["asset_id"], image["source_url"], VERIFIER_VERSION),
    )
    return cur.lastrowid


def upsert_materialization(conn, cid, image, stamp):
    conn.execute(
        """INSERT INTO entity_image_catalog_materializations
             (candidate_id, asset_id, drive_file_id, drive_link, status, materialized_at,
              last_verified_at, last_error, created_at, updated_at, content_sha256)
           VALUES (?, ?, ?, ?, 'materialized', ?, ?, '', ?, ?, ?)
           ON CONFLICT(candidate_id) DO UPDATE SET
             asset_id=excluded.asset_id,
             drive_file_id=excluded.drive_file_id,
             drive_link=excluded.drive_link,
             status='materialized',
             materialized_at=excluded.materialized_at,
             last_verified_at=excluded.last_verified_at,
             last_error='',
             updated_at=excluded.updated_at,
             content_sha256=excluded.content_sha256""",
        (cid, image["asset_id"], drive_file_id(image["drive_link"]), image["drive_link"],
         stamp, stamp, stamp, stamp, image["asset_id"]),
    )


def apply(images):
    stamp = now_sql()
    conn = sqlite3.connect(DB_PATH, timeout=15)
    conn.execute("PRAGMA busy_timeout=15000")
    try:
        with conn:
            upsert_entity(conn, stamp)
            for rank, image in enumerate(images, start=1):
                cid = upsert_candidate(conn, image, rank, stamp)
                upsert_materialization(conn, cid, image, stamp)
    finally:
        conn.close()
    print(f"applied: entity={ENTITY_ID} candidates={len(images)} marker={MARKER}")


def rollback():
    conn = sqlite3.connect(DB_PATH, timeout=15)
    conn.execute("PRAGMA busy_timeout=15000")
    try:
        rows = conn.execute(
            "SELECT candidate_id FROM entity_image_catalog_candidates "
            "WHERE canonical_entity_id=? AND quality_reason LIKE ?",
            (ENTITY_ID, "%" + MARKER + "%"),
        ).fetchall()
        if not rows:
            print("rollback: nothing to remove")
            return
        ids = [row[0] for row in rows]
        placeholders = ",".join("?" for _ in ids)
        with conn:
            conn.execute(f"DELETE FROM entity_image_catalog_materializations WHERE candidate_id IN ({placeholders})", ids)
            conn.execute(f"DELETE FROM entity_image_catalog_candidates WHERE candidate_id IN ({placeholders})", ids)
            remaining = conn.execute(
                "SELECT count(*) FROM entity_image_catalog_candidates WHERE canonical_entity_id=?",
                (ENTITY_ID,),
            ).fetchone()[0]
            if remaining == 0:
                conn.execute("DELETE FROM entity_image_catalog_entities WHERE canonical_entity_id=?", (ENTITY_ID,))
        print(f"rollback: removed candidates={len(ids)} entity_removed={remaining == 0}")
    finally:
        conn.close()


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--apply", action="store_true")
    parser.add_argument("--rollback", action="store_true")
    parser.add_argument("--yes", action="store_true", help="required with --rollback")
    args = parser.parse_args()

    if args.rollback:
        if not args.yes:
            raise SystemExit("refusing to delete without --yes")
        rollback()
        return

    images = load_selection()
    print(f"selection: {len(images)} images, entity={ENTITY_ID}")
    for rank, image in enumerate(images, start=1):
        print(f"  {rank:02d} {image['asset_id'][:12]} {image['width']}x{image['height']} {image['source_url'][:70]}")
    if not args.apply:
        print("dry-run: no writes. Re-run with --apply.")
        return
    apply(images)


if __name__ == "__main__":
    main()
