#!/usr/bin/env python3
"""Canonical builder for clip editorial payloads (`POST /api/clips/process`).

This is the single owner of the editorial -> payload/output transformation.
Job folders keep only data (editorial JSON, transcripts, sources, outputs);
their `build_payloads.py` is a thin wrapper around `main()`.

Ticket 01: the duration limit is enforced AFTER rounding to MM:SS. A segment
that cannot satisfy [MIN_S, limit] formatted fails the build and no payload is
written (fail-closed).

Ticket 04: `--append` reads the existing canonical output, rejects/records
overlapping windows, renumbers IDs from max+1, writes the `-more` block, the
merged canonical output, the `.base.json` backup and the `-more` payload.

Ticket 05: the coverage audit (`audit_coverage`) is a pre-write gate for new
batches. `--allow-low-coverage` overrides it and records the reason in
`output/<stem>.coverage-override.json`.
"""
from __future__ import annotations

import argparse
import json
import math
import pathlib
import re
import sys
import unicodedata
from datetime import date

COPYRIGHT = {"zoom_percent": 5, "mirror": True, "old_tv_audio": True}
LIMITS = {"clips": 40, "hooks": 15, "micro": 15}
MIN_S = 4
SNAP_TOL = 4.0
OVERLAP_TOL_S = 2.0
STOP = set(
    """
di del della dei delle che con per tra fra sul sulla nel nella non una uno gli le lo il
and come piu piu' anche dove quando essere stato stata sono era erano suo sua loro
""".split()
)
# The attribution sentence written by clips_enrich_editorial.py::compose is
# embedding context, not a taxonomy. These tokens leaked into topics/tags of
# the 2026-12-26 batch because _vec_words tokenized vector_description.
BOILERPLATE_TAGS = set(
    "questo questa video canale youtube dedicato segmento parla spiegazione "
    "entita parole chiave descrizione basa trascrizione sorgente titolo clip "
    "presentato sintetizza mantenere retrieval semantico ancorato fonte".split()
)
TERM_RE = re.compile(r"[A-Za-zÀ-ÿ0-9][A-Za-zÀ-ÿ0-9'’\-]*")
SENTENCE_RE = re.compile(r"(?<=[.!?])\s+")

KIND_KEYS = {
    "clips": ("clips", "clip_id"),
    "hooks": ("hooks", "hook_id"),
    "micro": ("micro", "micro_id"),
}
OUTPUT_KIND_KEYS = {
    "clips": ("clips", "clip_id"),
    "hooks": ("hook_clips", "hook_id"),
    "micro": ("micro_clips", "micro_id"),
}


# --------------------------------------------------------------------------
# Pure time helpers
# --------------------------------------------------------------------------
def sec(ts) -> float:
    """Parse SS, SS.s, MM:SS or HH:MM:SS into seconds."""
    if isinstance(ts, (int, float)):
        return float(ts)
    text = str(ts).strip()
    if ":" not in text:
        return float(text)
    parts = [float(p) for p in text.split(":")]
    if len(parts) == 2:
        return parts[0] * 60 + parts[1]
    if len(parts) == 3:
        return parts[0] * 3600 + parts[1] * 60 + parts[2]
    raise ValueError(f"unparseable timestamp: {ts!r}")


def mmss(s: float) -> str:
    total = int(round(s))
    return f"{total // 60:02d}:{total % 60:02d}"


def round_end_down(end_s: float, start_s: float, limit: float) -> float:
    """Force the limit after rounding to whole MM:SS seconds."""
    start_r = int(round(start_s))
    end_r = int(round(end_s))
    if end_r - start_r > limit:
        end_r = start_r + limit
    return float(end_r)


def editorial_limits(max_clip=None) -> dict:
    """Effective per-kind caps. max_clip=N caps clips at N and hooks/micro at min(N, 15)."""
    if max_clip is None:
        return {"clips": LIMITS["clips"], "hooks": LIMITS["hooks"], "micro": LIMITS["micro"]}
    if isinstance(max_clip, bool) or not isinstance(max_clip, int):
        raise ValueError(f"max_clip deve essere un intero >= {MIN_S}s (ricevuto {max_clip!r})")
    if max_clip < MIN_S:
        raise ValueError(f"max_clip {max_clip}s sotto il minimo {MIN_S}s")
    return {"clips": max_clip, "hooks": min(max_clip, LIMITS["hooks"]),
            "micro": min(max_clip, LIMITS["micro"])}


def category_limit(category: str, limits: dict) -> int:
    return {"interview": limits["clips"], "hook": limits["hooks"],
            "micro": limits["micro"]}.get(category, limits["clips"])


def _validate_speakers_field(value, where: str) -> list:
    errs = []
    if value is None:
        return errs
    if not isinstance(value, list) or any(not isinstance(x, str) or not x.strip() for x in value):
        errs.append(f"{where}: speakers deve essere una lista di stringhe non vuote")
    return errs


EOF_MARGIN_LONGGOP_S = 5.0


def safe_eof(duration: float) -> float:
    """Limite oltre il quale nessuna finestra/snapping puo' arrivare.

    RJ-03: la trascrizione spesso e' piu' lunga del video reale; senza
    margine lo snap a keyframe puo' superare l'EOF e il job muore con
    ffprobe duration mismatch. 5s di margine per sorgenti con keyframe radi.
    """
    if not math.isfinite(duration) or duration <= 0:
        return 0.0
    return max(0.0, duration - EOF_MARGIN_LONGGOP_S)


def snap(t: float, starts: list[float], ends: list[float], duration: float,
         safe_end: float | None = None) -> float:
    limit = duration if safe_end is None else safe_end
    if math.isfinite(limit) and limit > 0:
        t = min(max(t, 0.0), limit)
        candidates = [x for x in starts + ends if 0.0 <= x <= limit]
        if not candidates:
            return t
        best = min(candidates, key=lambda x: abs(x - t))
        return best if abs(best - t) <= SNAP_TOL else t
    if not starts:
        return max(t, 0.0)
    t = min(max(t, 0.0), duration)
    best = min(starts + ends, key=lambda x: abs(x - t))
    return best if abs(best - t) <= SNAP_TOL else t


def video_id_from_url(url: str) -> str:
    return url.split("v=")[-1].split("&")[0].split("/")[-1].strip()


def topic_key(topic: str) -> str:
    text = unicodedata.normalize("NFKD", str(topic)).encode("ascii", "ignore").decode()
    return re.sub(r"[^a-z0-9]+", " ", text.lower()).strip()


# --------------------------------------------------------------------------
# Files / transcripts
# --------------------------------------------------------------------------
def find_transcript(job_dir: pathlib.Path, vid: str, group: str | None = None):
    candidates = []
    if group:
        candidates.append(job_dir / "transcripts" / group / f"{vid}.json")
    candidates.extend(sorted((job_dir / "transcripts").glob(f"*/{vid}.json")))
    for c in candidates:
        if c.exists():
            return c
    return None


def load_cues(job_dir: pathlib.Path, group: str, vid: str):
    path = job_dir / "transcripts" / group / f"{vid}.json"
    if not path.exists():
        return [], 0.0
    d = json.loads(path.read_text())
    out = []
    for c in d.get("cues") or []:
        s = (c.get("start_ms") or 0) / 1000.0
        e = (c.get("end_ms") or c.get("start_ms") or 0) / 1000.0
        out.append((s, e))
    return out, (out[-1][1] if out else 0.0)


def duration_from_sources(job_dir: pathlib.Path, vid: str) -> float:
    path = job_dir / "sources.json"
    if not path.exists():
        return 0.0
    try:
        src = json.loads(path.read_text())
    except Exception:
        return 0.0
    for value in src.values():
        if not isinstance(value, dict):
            continue
        for url, dur in zip(value.get("urls") or [], value.get("durations") or []):
            if vid in str(url):
                try:
                    measured = float(dur)
                    return measured if math.isfinite(measured) and measured > 0 else 0.0
                except (TypeError, ValueError):
                    return 0.0
    return 0.0


def video_duration(job_dir: pathlib.Path, ed: dict, vid: str) -> float:
    if ed.get("duration_s"):
        return float(ed["duration_s"])
    group = ed.get("group")
    if group:
        _, dur = load_cues(job_dir, group, vid)
        if dur > 0:
            return dur
    tpath = find_transcript(job_dir, vid, group)
    if tpath is not None:
        try:
            cues = json.loads(tpath.read_text()).get("cues") or []
            if cues:
                return (cues[-1].get("end_ms") or 0) / 1000.0
        except Exception:
            pass
    return duration_from_sources(job_dir, vid)


# --------------------------------------------------------------------------
# Coverage audit (ticket 05)
# --------------------------------------------------------------------------
def coverage_thresholds(duration_s: float) -> dict:
    """Soglie proporzionate alla durata reale.

    RJ fix: la vecchia fascia minutes<=15 pretendeva 4 clip anche su un
    short da 45s (matematicamente impossibile); i longform da 3h+ con
    blocchi non rilevanti non possono coprire gap <=25m.
    """
    if duration_s < 120:
        return {"min_clips": 1, "min_hooks": 0, "min_micro": 0,
                "bucket_min": None, "min_buckets": 0, "max_gap_min": None}
    if duration_s < 300:
        return {"min_clips": 3, "min_hooks": 0, "min_micro": 0,
                "bucket_min": 10, "min_buckets": 2, "max_gap_min": None}
    minutes = duration_s / 60.0
    if minutes <= 15:
        return {"min_clips": 4, "min_hooks": 1, "min_micro": 1,
                "bucket_min": None, "min_buckets": 0, "max_gap_min": None}
    if minutes <= 45:
        return {"min_clips": 8, "min_hooks": 2, "min_micro": 2,
                "bucket_min": 10, "min_buckets": 3, "max_gap_min": None}
    if minutes <= 90:
        return {"min_clips": 20, "min_hooks": 4, "min_micro": 4,
                "bucket_min": 15, "min_buckets": 4, "max_gap_min": 20}
    return {"min_clips": 30, "min_hooks": 5, "min_micro": 5,
            "bucket_min": 20, "min_buckets": 5, "max_gap_min": 25}


def _coverage_entries(ed: dict) -> dict:
    """Normalize editorial or output JSON to {clips, hooks, micro} lists."""
    out = {}
    for kind, (ed_key, _) in KIND_KEYS.items():
        items = ed.get(ed_key)
        if not items:
            out_key = OUTPUT_KIND_KEYS[kind][0]
            items = ed.get(out_key) or []
        out[kind] = items
    return out


def audit_coverage(ed: dict, duration_s: float) -> dict:
    """Return a coverage report for an editorial/output document."""
    entries = _coverage_entries(ed)
    clips = entries["clips"]
    hooks = entries["hooks"]
    micro = entries["micro"]
    thresholds = coverage_thresholds(duration_s)
    starts = sorted(sec(c["start"]) for c in clips if c.get("start"))
    ends = {sec(c["start"]): sec(c["end"]) for c in clips if c.get("start") and c.get("end")}

    buckets_covered: list[int] = []
    missing_buckets: list[str] = []
    bucket_s = thresholds["bucket_min"]
    if bucket_s and duration_s > 0:
        total_buckets = max(1, int((duration_s + bucket_s * 60 - 1) // (bucket_s * 60)))
        covered = {int(s // (bucket_s * 60)) for s in starts}
        buckets_covered = sorted(covered)
        for b in range(total_buckets):
            if b not in covered:
                missing_buckets.append(f"{mmss(b * bucket_s * 60)}-{mmss((b + 1) * bucket_s * 60)}")

    max_gap_min = 0.0
    if starts:
        prev = starts[0]
        max_gap_min = prev / 60.0  # lead-in gap
        for s in starts[1:]:
            max_gap_min = max(max_gap_min, (s - prev) / 60.0)
            prev = s
        if duration_s > 0:
            last_end = max(ends.values()) if ends else starts[-1]
            max_gap_min = max(max_gap_min, max(0.0, (duration_s - last_end) / 60.0))

    # duplicate topics (normalized) across main clips
    seen: dict[str, int] = {}
    duplicate_topics: list[str] = []
    for c in clips:
        key = topic_key(c.get("topic", ""))
        if not key:
            continue
        if key in seen:
            duplicate_topics.append(c.get("topic", ""))
        else:
            seen[key] = 1

    failures = []
    soft_failures = []
    if len(clips) < thresholds["min_clips"]:
        failures.append(f"clips {len(clips)} < {thresholds['min_clips']}")
    if len(hooks) < thresholds["min_hooks"]:
        failures.append(f"hooks {len(hooks)} < {thresholds['min_hooks']}")
    if len(micro) < thresholds["min_micro"]:
        failures.append(f"micro {len(micro)} < {thresholds['min_micro']}")
    if bucket_s and len(buckets_covered) < thresholds["min_buckets"]:
        failures.append(f"buckets {len(buckets_covered)} < {thresholds['min_buckets']}")
    if thresholds["max_gap_min"] and max_gap_min > thresholds["max_gap_min"]:
        gap_msg = f"max_gap {max_gap_min:.1f}m > {thresholds['max_gap_min']}m"
        # Longform: blocchi non rilevanti (intro/sponsor/divagazioni) non sono
        # un difetto della selezione se la densita complessiva e' rispettata.
        if len(clips) >= thresholds["min_clips"] and (
                not thresholds["min_buckets"] or len(buckets_covered) >= thresholds["min_buckets"]):
            soft_failures.append(gap_msg)
        else:
            failures.append(gap_msg)
    if duplicate_topics:
        failures.append(f"duplicate topics: {len(duplicate_topics)}")

    return {
        "video_id": video_id_from_url(ed.get("video_url", "")),
        "duration_s": round(duration_s, 1),
        "clips": len(clips),
        "hooks": len(hooks),
        "micros": len(micro),
        "min_clips": thresholds["min_clips"],
        "min_hooks": thresholds["min_hooks"],
        "min_micro": thresholds["min_micro"],
        "bucket_min": bucket_s,
        "buckets_covered": len(buckets_covered),
        "min_buckets": thresholds["min_buckets"],
        "max_gap_min": round(max_gap_min, 1),
        "missing_buckets": missing_buckets,
        "duplicate_topics": duplicate_topics,
        "failures": failures,
        "soft_failures": soft_failures,
        "status": "OK" if not failures else "COVERAGE_INSUFFICIENT",
    }


# --------------------------------------------------------------------------
# Build
# --------------------------------------------------------------------------
def _clean_term(word: str) -> str:
    return word.strip(".,:;!?«»\"'()[]").strip()


def topic_terms(item: dict, editorial: dict) -> list:
    """Tags/topics from the segment's own content and named entities.

    `vector_description` is deliberately NOT a source: it is an embedding
    string whose first 30 words are a fixed attribution boilerplate.
    """
    sources = [
        item.get("topic", ""),
        item.get("summary", ""),
        " ".join(str(p) for p in (editorial.get("mentioned_people") or []) if p),
        " ".join(str(k) for k in (editorial.get("editorial_topics") or []) if k),
    ]
    seen, out = set(), []
    for raw in TERM_RE.findall(" ".join(sources)):
        word = _clean_term(raw)
        key = word.casefold()
        if len(key) < 4 or key in STOP or key in BOILERPLATE_TAGS:
            continue
        if key.isdigit() or key in seen:
            continue
        seen.add(key)
        out.append(word)
        if len(out) >= 24:
            break
    return out


def full_sentence_topic(topic: str) -> str:
    text = re.sub(r"\s+", " ", str(topic or "")).strip()
    if not text:
        return ""
    sentences = [s for s in SENTENCE_RE.split(text) if s]
    if sentences:
        return sentences[0].strip()
    if len(text) > 160:
        return text[:160].rsplit(" ", 1)[0].rstrip(" ,;") + "…"
    return text


def full_summary(summary: str, max_chars: int = 280) -> str:
    text = re.sub(r"\s+", " ", str(summary or "")).strip()
    sentences = [s for s in SENTENCE_RE.split(text) if s]
    out = " ".join(sentences[:2]).strip()
    if len(out) > max_chars:
        out = out[:max_chars].rsplit(" ", 1)[0].rstrip(" ,;") + "…"
    return out


def validate_segment_metadata(seg: dict) -> list:
    errs = []
    if not seg.get("name"):
        errs.append("segment name is empty")
    bad = sorted(BOILERPLATE_TAGS.intersection(t.casefold() for t in seg.get("tags", [])))
    if bad:
        errs.append("tags contain attribution boilerplate: " + ", ".join(bad))
    if len([t for t in seg.get("topics", []) if len(t) >= 4]) < 2:
        errs.append("topics do not carry at least two informative terms")
    return errs


def _item_id(item: dict, kind: str):
    return item.get("clip_id") or item.get("hook_id") or item.get("micro_id") or kind


def _read_existing_output(path: pathlib.Path):
    if not path.exists():
        return None
    return json.loads(path.read_text())


def _existing_entries(output: dict) -> dict:
    entries = {}
    for kind, (out_key, id_key) in OUTPUT_KIND_KEYS.items():
        entries[kind] = list(output.get(out_key) or [])
    return entries


def _output_doc(ed: dict, built: dict) -> dict:
    """built: {kind: list of (editorial_item, segment, id)}"""
    doc = {
        "video_url": ed["video_url"],
        "title": ed["title"],
        "channel": ed.get("channel", ""),
        "subject": ed["celebrity"],
    }
    for kind, (out_key, id_key) in OUTPUT_KIND_KEYS.items():
        rows = []
        for item, seg, ident in built[kind]:
            row = {id_key: ident, "start": seg["start"], "end": seg["end"],
                   "topic": item["topic"]}
            for k in ("vector_description", "summary"):
                if k in item:
                    row[k] = item[k]
            rows.append(row)
        doc[out_key] = rows
    return doc


def _process_editorial(job_dir: pathlib.Path, path: pathlib.Path, *,
                       append: bool = False, allow_overlap: bool = False):
    ed = json.loads(path.read_text())
    group = ed["group"]
    vid = video_id_from_url(ed["video_url"])
    cue_list, cue_duration = load_cues(job_dir, group, vid)
    try:
        source_duration = float(ed.get("duration_s") or 0)
    except (TypeError, ValueError):
        source_duration = 0.0
    if not math.isfinite(source_duration) or source_duration <= 0:
        source_duration = duration_from_sources(job_dir, vid)
    duration = source_duration if source_duration > 0 else cue_duration
    starts = [c[0] for c in cue_list]
    ends = [c[1] for c in cue_list]
    warnings: list[str] = []
    errors: list[str] = []
    try:
        limits = editorial_limits(ed.get("max_clip"))
    except ValueError as exc:
        errors.append(f"{path.name}: {exc}")
        limits = editorial_limits(None)
    errors.extend(_validate_speakers_field(ed.get("speakers"), path.name))
    built = {"clips": [], "hooks": [], "micro": []}
    segments = []

    # ---- append state ----------------------------------------------------
    canonical_path = job_dir / "output" / f"{group}-{vid}.json"
    existing_output = _read_existing_output(canonical_path) if append else None
    existing_by_kind = _existing_entries(existing_output) if existing_output else {
        "clips": [], "hooks": [], "micro": []}

    new_topic_keys = {kind: {topic_key(x["topic"]) for x in ed.get(kind, []) or []}
                      for kind in KIND_KEYS}
    prior = {"clips": [], "hooks": [], "micro": []}
    already_present_ignored = 0
    for kind in KIND_KEYS:
        for row in existing_by_kind[kind]:
            if topic_key(row.get("topic", "")) in new_topic_keys[kind]:
                already_present_ignored += 1
                continue
            prior[kind].append(row)

    overlaps = []
    duplicate_topics = []
    if append:
        prior_topics = {kind: {topic_key(r.get("topic", "")) for r in rows}
                        for kind, rows in prior.items()}
        existing_topics = {kind: {topic_key(r.get("topic", "")) for r in rows}
                           for kind, rows in existing_by_kind.items()}
        for kind in KIND_KEYS:
            for item in ed.get(kind, []) or []:
                key = topic_key(item.get("topic", ""))
                # Idempotent re-run: the segment is already in the canonical
                # output (merged) from a previous append -> no new overlap.
                if any(key in existing_topics[k] for k in KIND_KEYS):
                    continue
                if any(key in prior_topics[k] for k in KIND_KEYS):
                    duplicate_topics.append(f"{kind}:{item.get('topic', '')}")
                s, e = sec(item["start"]), sec(item["end"])
                for row in prior[kind]:
                    ov = min(e, sec(row["end"])) - max(s, sec(row["start"]))
                    if ov > OVERLAP_TOL_S:
                        overlaps.append({
                            "kind": kind, "topic": item.get("topic", ""),
                            "existing_topic": row.get("topic", ""),
                            "overlap_s": round(ov, 1),
                        })
        if overlaps and not allow_overlap:
            errors.extend(
                f"sovrapposizione {o['overlap_s']}s: {o['topic']!r} vs {o['existing_topic']!r}"
                for o in overlaps
            )
        duplicate_topics = sorted(set(duplicate_topics))
        if duplicate_topics:
            errors.extend(f"topic duplicato: {t}" for t in duplicate_topics)

    next_ids = {}
    for kind, (_, id_key) in OUTPUT_KIND_KEYS.items():
        ids = [int(r.get(id_key) or 0) for r in prior[kind]]
        next_ids[kind] = (max(ids) if ids else 0) + 1

    # ---- build segments --------------------------------------------------
    for kind in ("clips", "hooks", "micro"):
        category = {"clips": "interview", "hooks": "hook", "micro": "micro"}[kind]
        limit = limits[kind]
        for item in ed.get(kind, []) or []:
            ident = _item_id(item, kind)
            if "speakers" in item:
                errors.extend(_validate_speakers_field(
                    item.get("speakers"), f"{path.name} {vid} {kind} {ident}"))
            try:
                raw_start = sec(item["start"])
                raw_end = sec(item["end"])
            except (TypeError, ValueError) as exc:
                errors.append(f"{path.name} {vid} {kind} {ident}: finestra non valida: {exc}")
                continue
            if not math.isfinite(raw_start) or not math.isfinite(raw_end):
                errors.append(f"{path.name} {vid} {kind} {ident}: finestra contiene un timestamp non finito")
                continue
            if not math.isfinite(source_duration) or source_duration <= 0:
                errors.append(
                    f"{path.name} {vid} {kind} {ident}: durata sorgente non disponibile; "
                    "misurare la sorgente prima di generare il payload"
                )
                continue
            if raw_start < 0 or raw_end <= raw_start or raw_end > source_duration:
                errors.append(
                    f"{path.name} {vid} {kind} {ident}: finestra {raw_start:.3f}-{raw_end:.3f}s "
                    f"fuori dalla sorgente 0-{source_duration:.3f}s; correggere l'editoriale"
                )
                continue
            declared = raw_end - raw_start
            if declared > limit:
                errors.append(
                    f"{path.name} {vid} {kind} {ident}: editoriale {declared:g}s oltre il limite {limit}s"
                )
                continue
            eof_limit = safe_eof(duration)
            start = snap(raw_start, starts, ends, duration, eof_limit)
            end = snap(raw_end, starts, ends, duration, eof_limit)
            if duration > 0:
                start = max(0.0, min(start, duration))
                end = max(0.0, min(end, eof_limit))
            else:
                start = max(0.0, start)
                end = max(0.0, end)
            if end - start < MIN_S:
                if duration > 0:
                    end = min(eof_limit, start + MIN_S)
                    if end - start < MIN_S:
                        start = max(0.0, end - MIN_S)
                else:
                    end = start + MIN_S
                warnings.append(
                    f"{ident}: dichiarata {declared:g}s, espansa a {end - start:.0f}s (min {MIN_S}s)"
                )
            trimmed = False
            if end - start > limit:
                start_r = int(round(start))
                cap_r = start_r + limit
                inner = [e for e in ends if start + MIN_S <= e <= cap_r + 1.0]
                end = max(inner) if inner else min(start + limit, float(cap_r))
                trimmed = True
            end = round_end_down(end, start, limit)
            if duration > 0 and sec(mmss(end)) > eof_limit:
                end = eof_limit
            start_fmt, end_fmt = mmss(start), mmss(end)
            dur_r = sec(end_fmt) - sec(start_fmt)
            if sec(end_fmt) > source_duration:
                errors.append(
                    f"{path.name} {vid} {kind} {ident}: finestra arrotondata {start_fmt}-{end_fmt} "
                    f"oltre EOF sorgente ({source_duration:.3f}s); correggere il taglio"
                )
                continue
            if dur_r < MIN_S or dur_r > limit:
                errors.append(
                    f"{path.name} {vid} {kind} {ident}: durata finale {dur_r:.0f}s fuori "
                    f"[{MIN_S},{limit}] ({start_fmt}-{end_fmt})"
                )
                continue
            if trimmed:
                warnings.append(
                    f"{ident}: dichiarata {declared:g}s, tagliata a {start_fmt}-{end_fmt} "
                    f"({dur_r:.0f}s, max {limit}s)"
                )
            elif dur_r != declared:
                warnings.append(
                    f"{ident}: dichiarata {declared:g}s, finale {dur_r:.0f}s ({start_fmt}-{end_fmt})"
                )
            terms = topic_terms(item, ed)
            seg = {
                "start": start_fmt,
                "end": end_fmt,
                "name": full_sentence_topic(item.get("topic", "")),
                "category": category,
                "source_title": ed["title"],
                "source_channel": ed.get("channel", ""),
                "summary": full_summary(item.get("summary", "")),
                "topics": [full_sentence_topic(item.get("topic", ""))] + terms,
                "tags": terms,
                "speakers": (item["speakers"] if "speakers" in item
                             else ed.get("speakers", [])),
                "mentioned_people": ed.get("mentioned_people", []),
            }
            metadata_errors = validate_segment_metadata(seg)
            if metadata_errors:
                errors.append(f"{ident}: " + "; ".join(metadata_errors))
            if not cue_list and not ed.get("blind"):
                raise SystemExit(
                    f"{vid}: nessun cue nel trascritto; imposta \"blind\": true nell'editoriale"
                )
            ident_out = item.get("clip_id") or item.get("hook_id") or item.get("micro_id")
            if append:
                ident_out = next_ids[kind]
                next_ids[kind] += 1
            else:
                ident_out = ident_out or (len(built[kind]) + 1)
            built[kind].append((item, seg, ident_out))
            segments.append(seg)
            # keep the original id for output consistency
            if not append:
                built[kind][-1] = (item, seg, ident_out)

    new_output = _output_doc(ed, built)

    if append:
        merged = {
            "video_url": ed["video_url"],
            "title": ed["title"],
            "channel": ed.get("channel", ""),
            "subject": ed["celebrity"],
        }
        for kind, (out_key, _) in OUTPUT_KIND_KEYS.items():
            merged[out_key] = list(prior[kind]) + list(new_output[out_key])
        canonical_doc = merged
        base_path = job_dir / "output" / f"{group}-{vid}.base.json"
        if not base_path.exists() and existing_output is not None:
            existing_doc = dict(existing_output)
        else:
            existing_doc = None
    else:
        canonical_doc = new_output
        base_path = None
        existing_doc = None

    subfolder_name = ed.get("subfolder_name")
    if not subfolder_name:
        existing_payload_path = job_dir / "payloads" / f"{group}-{vid}.json"
        if existing_payload_path.exists():
            try:
                subfolder_name = (json.loads(existing_payload_path.read_text())
                                  .get("destination") or {}).get("subfolder_name")
            except Exception:
                subfolder_name = None
    if not subfolder_name:
        subfolder_name = f"{date.today():%Y%m%d}-clips-{vid}"

    payload = {
        "url": ed["video_url"],
        "strategy": "verify",
        "concurrency": 4,
        "force_keyframes": True,
        "keep_audio": True,
        "destination": {
            "folder_id": ed["folder_id"],
            "subfolder_name": subfolder_name,
            "create_subfolder": ed.get("create_subfolder", True),
        },
        "copyright": COPYRIGHT,
        "segments": segments,
    }

    batch_name = path.stem
    if not append:
        # keep the canonical legacy name unless the editorial itself is an
        # explicit -more file (which can only be built with --append)
        batch_name = f"{group}-{vid}"

    result = {
        "editorial": str(path),
        "group": group,
        "video_id": vid,
        "batch_name": batch_name,
        "payload": payload,
        "output": new_output if append else canonical_doc,
        "canonical_output": canonical_doc,
        "base_output": existing_doc,
        "payload_path": job_dir / "payloads" / f"{batch_name}.json",
        "output_path": job_dir / "output" / f"{batch_name}.json",
        "canonical_output_path": job_dir / "output" / f"{group}-{vid}.json",
        "base_output_path": base_path,
        "segments": segments,
        "warnings": warnings,
        "errors": errors,
        "overlaps": overlaps,
        "duplicate_topics": duplicate_topics,
        "already_present_ignored": already_present_ignored,
        "append": append,
        "prior_counts": {k: len(v) for k, v in prior.items()} if append else {},
        "new_counts": {k: len(v) for k, v in built.items()},
    }
    return result, ed, duration


def write_result(result: dict):
    for p in (result["payload_path"], result["output_path"], result["canonical_output_path"]):
        p.parent.mkdir(parents=True, exist_ok=True)
    result["payload_path"].write_text(
        json.dumps(result["payload"], indent=1, ensure_ascii=False) + "\n"
    )
    result["output_path"].write_text(
        json.dumps(result["output"], indent=1, ensure_ascii=False) + "\n"
    )
    if result["canonical_output_path"] != result["output_path"]:
        result["canonical_output_path"].write_text(
            json.dumps(result["canonical_output"], indent=1, ensure_ascii=False) + "\n"
        )
    if result["append"] and result["base_output"] is not None and result["base_output_path"]:
        if not result["base_output_path"].exists():
            result["base_output_path"].write_text(
                json.dumps(result["base_output"], indent=1, ensure_ascii=False) + "\n"
            )


def build_files(job_dir: pathlib.Path, files: list[pathlib.Path], *,
                append: bool = False, allow_overlap: bool = False,
                allow_low_coverage: bool = False, override_reason: str = "",
                enforce_coverage: bool = True, dry_run: bool = False):
    """Build all files in memory; validate; only then write (unless dry_run).

    Continue-on-error di default (RJ fix): un file problematico non blocca
    piu' l'intero batch. Ogni run scrive build-summary.json con ok[] e
    skipped[{file, video_id, reason}]. Ritorna (results, skipped).
    """
    results = []
    all_errors = []
    skipped = []
    for f in files:
        try:
            result, ed, duration = _process_editorial(
                job_dir, f, append=append, allow_overlap=allow_overlap)
        except Exception as exc:  # noqa: BLE001 - un file corrotto non blocca il batch
            skipped.append({"file": f.name, "video_id": "",
                            "reason": f"eccezione: {type(exc).__name__}: {exc}"})
            continue
        if result["errors"]:
            skipped.append({"file": f.name, "video_id": result.get("video_id", ""),
                            "reason": "; ".join(result["errors"])})
            continue
        results.append((result, ed, duration))
        all_errors.extend(result["errors"])

        # Coverage gate on the resulting editorial (merged for append).
        if enforce_coverage:
            if result["append"]:
                cov_input = dict(ed)
                for kind, (out_key, _) in OUTPUT_KIND_KEYS.items():
                    rows = []
                    for row in result["canonical_output"][out_key]:
                        rows.append({"start": row["start"], "end": row["end"],
                                     "topic": row.get("topic", "")})
                    cov_input[out_key] = rows
            else:
                cov_input = ed
            report = audit_coverage(cov_input, duration)
            result["coverage"] = report
            if report["status"] != "OK":
                existing_payload = (job_dir / "payloads" / f"{result['batch_name']}.json").exists()
                hard = not (existing_payload and not append)
                if allow_low_coverage:
                    result["coverage_override"] = {
                        "reason": override_reason or "manual override",
                        "date": date.today().isoformat(),
                        "video_id": result["video_id"],
                        "batch": result["batch_name"],
                        "report": report,
                    }
                    result["warnings"].append(
                        "COVERAGE_OVERRIDE: " + (override_reason or "manual override")
                    )
                elif hard:
                    skipped.append({"file": f.name, "video_id": result["video_id"],
                                    "reason": "COVERAGE_INSUFFICIENT ("
                                              + "; ".join(report["failures"]) + ")"})
                    results = [r for r in results if r[0] is not result]
                else:
                    result["warnings"].append(
                        "COVERAGE_INSUFFICIENT su rebuild di batch già consegnato (warning)"
                    )

    if all_errors:
        raise SystemExit("build fallita:\n  " + "\n  ".join(all_errors))

    if not dry_run:
        for result, _, _ in results:
            write_result(result)
            if result.get("coverage_override"):
                override_path = (job_dir / "output"
                                 / f"{result['batch_name']}.coverage-override.json")
                override_path.parent.mkdir(parents=True, exist_ok=True)
                override_path.write_text(json.dumps(
                    result["coverage_override"], indent=1, ensure_ascii=False) + "\n")
    summary = {
        "date": date.today().isoformat(),
        "ok": [r[0]["batch_name"] for r in results],
        "skipped": skipped,
        "segments": sum(len(r[0]["segments"]) for r in results),
    }
    if not dry_run:
        (job_dir / "build-summary.json").write_text(
            json.dumps(summary, indent=1, ensure_ascii=False) + "\n")
    return [r for r, _, _ in results], skipped


def resolve_editorial_paths(job_dir: pathlib.Path, args: list[str]) -> list[pathlib.Path]:
    if args:
        out = []
        for a in args:
            p = pathlib.Path(a)
            if not p.is_absolute() and not p.exists():
                p = job_dir / p
            out.append(p)
        return out
    return sorted((job_dir / "editorial").glob("*.json"))


def _load_editorial_refs(job_dir: pathlib.Path, payload: dict, stem: str):
    """Resolve the editorial that generated a payload.

    Returns (limits_or_None, violations). No editorial for the video -> defaults
    (historical payload). Ambiguous/invalid reference -> violation.
    """
    ed_dir = job_dir / "editorial"
    if not ed_dir.is_dir():
        return None, []
    vid = video_id_from_url(payload.get("url") or "")
    matches = []
    invalid = []
    for f in sorted(ed_dir.glob("*.json")):
        try:
            ed = json.loads(f.read_text())
        except Exception as exc:
            invalid.append(f"{f.name}: JSON non valido: {exc}")
            continue
        if not isinstance(ed, dict):
            invalid.append(f"{f.name}: editoriale non oggetto")
            continue
        ed_vid = video_id_from_url(ed.get("video_url") or "")
        if vid and ed_vid == vid:
            matches.append((f, ed))
    is_append = stem.endswith("-more")
    if is_append:
        kind_matches = [(f, ed) for f, ed in matches if f.stem.endswith("-more")]
    else:
        kind_matches = [(f, ed) for f, ed in matches if not f.stem.endswith("-more")]
    if len(kind_matches) == 0:
        if matches:
            return None, [f"{stem}: editoriale {'append' if is_append else 'base'} "
                           f"non trovato per {vid} (presenti: "
                           f"{', '.join(f.name for f, _ in matches)})"]
        if invalid:
            return None, [f"{stem}: riferimento editoriale non valido ({'; '.join(invalid)})"]
        return None, []
    if len(kind_matches) > 1:
        return None, [f"{stem}: riferimento editoriale ambiguo per {vid}: "
                       f"{', '.join(f.name for f, _ in kind_matches)}"]
    f, ed = kind_matches[0]
    try:
        limits = editorial_limits(ed.get("max_clip"))
    except ValueError as exc:
        return None, [f"{stem}: {f.name}: {exc}"]
    errs = _validate_speakers_field(ed.get("speakers"), f.name)
    return limits, errs


def validate_payloads(job_dir: pathlib.Path, *, max_clip: int | None = None) -> list[str]:
    """Validate existing payloads against the editorial policy; return violations."""
    bad = []
    payload_dir = job_dir / "payloads"
    ed_dir = job_dir / "editorial"
    if ed_dir.is_dir():
        for f in sorted(ed_dir.glob("*.json")):
            try:
                ed = json.loads(f.read_text())
            except Exception as exc:
                bad.append(f"{f.name}: editoriale JSON non valido: {exc}")
                continue
            if not isinstance(ed, dict):
                bad.append(f"{f.name}: editoriale non oggetto")
                continue
            try:
                editorial_limits(ed.get("max_clip"))
            except ValueError as exc:
                bad.append(f"{f.name}: {exc}")
    for p in sorted(payload_dir.glob("*.json")):
        try:
            payload = json.loads(p.read_text())
        except Exception as exc:
            bad.append(f"{p.name}: JSON non valido: {exc}")
            continue
        limits, ref_errors = _load_editorial_refs(job_dir, payload, p.stem)
        if ref_errors:
            bad.extend(ref_errors)
        if limits is None:
            if max_clip is not None:
                try:
                    limits = editorial_limits(max_clip)
                except ValueError as exc:
                    bad.append(f"{p.name}: {exc}")
                    limits = editorial_limits(None)
            else:
                limits = editorial_limits(None)
        for i, seg in enumerate(payload.get("segments") or []):
            category = seg.get("category")
            limit = category_limit(category, limits)
            try:
                dur = sec(seg["end"]) - sec(seg["start"])
            except Exception as exc:
                bad.append(f"{p.name}[{i}]: timestamp non valido: {exc}")
                continue
            if dur < MIN_S or dur > limit:
                bad.append(
                    f"{p.name}[{i}] {seg.get('name', '')[:40]}: "
                    f"{seg['start']}-{seg['end']} = {dur:.0f}s fuori [{MIN_S},{limit}]"
                )
    return bad

def _strip_wrapper_default(argv):
    return argv


def main(argv=None, default_job_dir=None) -> int:
    parser = argparse.ArgumentParser(description="Canonical clips payload builder")
    parser.add_argument("editorials", nargs="*", help="editorial JSON (default: editorial/*.json)")
    parser.add_argument("--job-dir", default=str(default_job_dir or pathlib.Path.cwd()))
    parser.add_argument("--video-id", default="", help="expected video id (safety check)")
    parser.add_argument("--editorial", action="append", default=[],
                        help="editorial JSON file (repeatable)")
    parser.add_argument("--append", action="store_true")
    parser.add_argument("--allow-overlap", action="store_true")
    parser.add_argument("--allow-low-coverage", action="store_true")
    parser.add_argument("--override-reason", default="")
    parser.add_argument("--dry-run", action="store_true")
    parser.add_argument("--validate-job", action="store_true",
                        help="validate existing payloads only (no write)")
    parser.add_argument("--no-coverage-gate", action="store_true")
    args = parser.parse_args(argv)

    job_dir = pathlib.Path(args.job_dir).resolve()
    if args.validate_job:
        bad = validate_payloads(job_dir)
        for b in bad:
            print("BAD", b)
        print(f"validate {job_dir}: {len(bad)} violazioni")
        return 1 if bad else 0

    files = resolve_editorial_paths(job_dir, list(args.editorials) + list(args.editorial))
    if args.video_id:
        files = [f for f in files if args.video_id in video_id_from_url(
            json.loads(f.read_text()).get("video_url", args.video_id))]
    if not files:
        print(f"nessun editoriale in {job_dir}/editorial", file=sys.stderr)
        return 1
    try:
        results, skipped = build_files(
            job_dir, files,
            append=args.append,
            allow_overlap=args.allow_overlap,
            allow_low_coverage=args.allow_low_coverage,
            override_reason=args.override_reason,
            enforce_coverage=not args.no_coverage_gate,
            dry_run=args.dry_run,
        )
    except SystemExit as exc:
        print(str(exc), file=sys.stderr)
        return 1
    for s in skipped:
        print(f"SKIP {s['file']} ({s['video_id'] or '?'}): {s['reason']}")
    if skipped:
        print(f"build-summary: {len(results)} ok, {len(skipped)} skipped "
              f"-> ops/jobs/<batch>/build-summary.json")

    total = 0
    for result in results:
        total += len(result["segments"])
        counts = result["new_counts"]
        prior = result["prior_counts"] if result["append"] else None
        extra = ""
        if prior is not None:
            total_after = (
                sum(prior.values()) + sum(counts.values())
            )
            extra = (f" | append esistenti={sum(prior.values())} "
                     f"nuovi={sum(counts.values())} totale={total_after} "
                     f"gia_presenti_ignorati={result['already_present_ignored']} "
                     f"overlap={len(result['overlaps'])}")
        if result.get("coverage"):
            extra += f" | coverage={result['coverage']['status']}"
        print(f"{result['batch_name']}: {len(result['segments'])} segmenti "
              f"({counts['clips']} clip, {counts['hooks']} hook, {counts['micro']} micro){extra}")
        for w in result["warnings"]:
            print(f"  ATTENZIONE {w}")
        if args.dry_run:
            print(f"  DRY-RUN: nessun file scritto ({result['payload_path'].name})")
    print(f"totale {total} segmenti in {len(results)} payload")
    return 1 if skipped else 0


if __name__ == "__main__":
    sys.exit(main())
