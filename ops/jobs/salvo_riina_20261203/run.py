#!/usr/bin/env python3
"""Salvo Riina — Totò Riina "La Sua Verità" (Lo Sperone Podcast EP.17).

Builds and submits ONE POST /api/clips/process job for the 23 segments
(10 hook + 13 clip) supplied by the operator, publishing every clip into the
dedicated Drive folder "Salvo Riina"
(1IkHIBXh5sQIFF1z4SQs1_37-_v23xnCZ, child of "Saggezza").

Contract notes (internal/capabilities/youtube/dto/types.go):
  * destination fields are nested under `destination`; top-level group /
    folder_id / ... are rejected by ExtractRequest.UnmarshalJSON;
  * `destination.folder_id` + `create_subfolder:false` is the flat
    destination: Salvo Riina/<clip file>, no per-video subfolder;
  * segment times accept MM:SS or HH:MM:SS (pkg/textutil.ParseTimestamp);
  * clip ids are deterministic (yt_<videoID>_<startSec>_<endSec>_v1), so a
    re-run UPSERTs instead of duplicating assets.

Usage (token injected by scripts/with-velox-auth):
  scripts/with-velox-auth python3 ops/jobs/salvo_riina_20261203/run.py
  ... --build-only      # write payload.json, no submission
  ... --no-wait         # submit only, exit after ACK
"""

from __future__ import annotations

import argparse
import json
import os
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path

BASE = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000").rstrip("/")
TOKEN = os.environ.get("VELOX_ADMIN_TOKEN", "").strip()
JOB_DIR = Path(__file__).resolve().parent

VIDEO_ID = "M-_6kuwXKZ4"
VIDEO_URL = f"https://www.youtube.com/watch?v={VIDEO_ID}"
VIDEO_TITLE = (
    "Totò Riina, La Sua “Verità”, La Storia Del Capo Dei Capi "
    "con SALVO RIINA | Lo Sperone Podcast EP.17"
)
SOURCE_CHANNEL = "Lo Sperone Podcast"
DESTINATION_FOLDER_ID = "1IkHIBXh5sQIFF1z4SQs1_37-_v23xnCZ"

# (start, end, topic, vector_description, summary)
HOOK_CLIPS = [
    ("00:14", "00:27", "Hook: L'omicidio Di Matteo e i valori paterni",
     "Salvo Riina, Totò Riina, omicidio Giuseppe Di Matteo, valori familiari, rispetto, educazione",
     "Salvo Riina condanna l'uccisione del piccolo Giuseppe Di Matteo e rivendica gli insegnamenti morali ricevuti dal padre."),
    ("05:35", "05:47", "Hook: La bomba che uccise il padre e il fratello di Riina",
     "Totò Riina, 14 anni, orfano, zio Francesco, bomba Seconda Guerra Mondiale, aereo americano, Corleone",
     "A 14 anni Totò Riina resta orfano di padre e perde il fratellino per l'esplosione di un ordigno bellico inesploso."),
    ("10:09", "10:20", "Hook: Il duello a fuoco a 18 anni",
     "Totò Riina, 18 anni, rissa, pistola, sparatoria reciproca, ferimento, primo omicidio",
     "A diciotto anni Totò Riina resta gravemente ferito in uno scontro a fuoco con un coetaneo dopo una lite."),
    ("34:08", "34:20", "Hook: Registrati all'anagrafe col vero cognome durante la latitanza",
     "Latitanza Totò Riina, Palermo, Clinica Noto, registrazione anagrafe, nome cognome reale, figli",
     "Da latitante a Palermo, Totò Riina registra tutti i figli all'anagrafe con il loro vero nome e cognome."),
    ("35:50", "36:05", "Hook: La notizia dell'arresto in sala giochi a 14 anni",
     "Arresto Totò Riina, 15 gennaio 1993, sala giochi, Palermo, 14 anni, Salvo Riina, Giovanni Riina",
     "Salvo Riina rievoca l'istante in cui apprese dell'arresto del padre mentre era in sala giochi con amici ignari."),
    ("41:08", "41:18", "Hook: Ninetta Bagarella come unico vero eroe",
     "Antonina Ninetta Bagarella, madre, eroe, Salvo Riina, Totò Riina, famiglia",
     "Salvo Riina dichiara che il suo unico vero eroe non è mai stato il padre, bensì sua madre Ninetta Bagarella."),
    ("47:58", "48:13", "Hook: L'attacco all'Antimafia moderna",
     "Antimafia, carrozzone politico giudiziario, magistratura, politica, Salvo Riina",
     "Salvo Riina definisce l'antimafia contemporanea un carrozzone politico-giudiziario ormai privo di senso."),
    ("51:26", "51:37", "Hook: L'estraneità del padre al delitto Di Matteo",
     "Omicidio Giuseppe Di Matteo, Giovanni Brusca, Totò Riina, carcere, detenzione, estraneità",
     "Salvo Riina sostiene che il padre, già detenuto da anni, non possa aver ordinato l'uccisione del piccolo Di Matteo."),
    ("67:07", "67:22", "Hook: Il rispetto per Falcone e Borsellino",
     "Giovanni Falcone, Paolo Borsellino, magistrati, antimafia, stragi 1992",
     "Salvo Riina elogia la serietà di Falcone e Borsellino definendoli magistrati dei fatti e non delle passerelle."),
    ("71:58", "72:12", "Hook: La consegna della mafia militare per coprire i colletti bianchi",
     "Totò Riina, mafia militare, colletti bianchi, potere occulto, arresto, stato mafia",
     "Secondo Salvo Riina, l'arresto del padre servì a consegnare un colpevole all'opinione pubblica coprendo i poteri occulti."),
]

CLIPS = [
    ("05:35", "06:29", "La tragedia della bomba inesplosa a Corleone",
     "Totò Riina, 14 anni, padre, zio Francesco, bomba Seconda Guerra Mondiale, aereo americano, ferro, vomere, Corleone",
     "Il nonno di Salvo Riina tentò di aprire con martello e scalpello un ordigno bellico inesploso per ricavarne ferro da aratro, causando la strage familiare."),
    ("10:01", "10:51", "La sparatoria a 18 anni e la prima condanna a 9 anni",
     "Totò Riina, 18 anni, gioco bocce, rissa, pistola, arteria femorale inguine, morte coetaneo, arresto, 9 anni carcere",
     "A 18 anni Totò Riina sopravvive per miracolo a una ferita all'inguine in uno scontro a fuoco dopo una lite, scontando poi quasi nove anni di carcere."),
    ("15:08", "16:07", "La mafia rurale di Corleone che ispirò Il Padrino",
     "Corleone, anni 60, mafia campestre, Mario Puzo, Il Padrino, Vito Corleone, cronaca nera Palermo",
     "Salvo Riina spiega come i quotidiani fatti di sangue nella Corleone degli anni '60 ispirarono a Mario Puzo il nome di Don Vito Corleone."),
    ("24:44", "25:42", "La teoria sull'arresto dei boss quando diventano scomodi",
     "Totò Riina, Bernardo Provenzano, Matteo Messina Denaro, stragi 1992, arresto boss, potere occulto, Cosa Nostra",
     "Secondo Salvo Riina, i capi visibili di Cosa Nostra vengono fatti arrestare dal sistema occulto quando diventano ingestibili o malati."),
    ("33:54", "34:39", "Nati in latitanza e registrati col vero cognome a Palermo",
     "Latitanza Totò Riina, Palermo, Clinica Noto, stato civile, figli Riina, controlli polizia",
     "Durante la latitanza, tutti i figli di Totò Riina nacquero in una nota clinica di Palermo venendo registrati all'anagrafe con le loro vere generalità."),
    ("35:26", "36:15", "Il 15 gennaio 1993: scoprire l'arresto del padre in sala giochi",
     "15 gennaio 1993, arresto Totò Riina, Salvo Riina, Giovanni Riina, sala giochi, Palermo, doppia vita",
     "Salvo Riina racconta la mattina dell'arresto del padre, appreso casualmente in sala giochi accanto a coetanei che ignoravano la sua vera identità."),
    ("41:02", "41:57", "Ninetta Bagarella: 'Il mio unico vero eroe'",
     "Antonina Ninetta Bagarella, madre, liceo classico Corleone, insegnante, devozione, Salvo Riina",
     "Salvo Riina ritrae la madre Ninetta Bagarella come una donna colta, diplomata al liceo classico e autentico pilastro morale della famiglia."),
    ("44:45", "45:36", "La risposta sui segreti e sul presunto tesoro di Totò Riina",
     "Tesoro Totò Riina, giornalisti, 41-bis, isolamento carcere, 14 anni, beni nascosti, Salvo Riina",
     "Salvo Riina replica ai giornalisti che gli chiedono del presunto tesoro nascosto del padre, ricordando che aveva solo 14 anni al momento dell'arresto."),
    ("47:58", "48:58", "L'attacco al 'carrozzone' dell'Antimafia moderna",
     "Antimafia, carrozzone politico giudiziario, scandali, Salvo Riina, mafia",
     "Salvo Riina critica duramente l'antimafia contemporanea, accusandola di essersi trasformata in un sistema autoreferenziale per mantenere visibilità."),
    ("51:26", "52:13", "La difesa del padre sul delitto Di Matteo e il Rapido 904",
     "Giuseppe Di Matteo, Giovanni Brusca, strage Rapido 904, assoluzione Totò Riina, detenzione 1993, mistificazione",
     "Salvo Riina contesta le accuse al padre per l'omicidio Di Matteo, avvenuto anni dopo la sua cattura, e ricorda l'assoluzione per la strage del Rapido 904."),
    ("65:18", "66:16", "I mandanti esterni e l'inchiesta di Falcone sul riciclaggio",
     "Giovanni Falcone, mandanti esterni, stragi 1992, maxiprocesso, riciclaggio denaro, 'segui i soldi'",
     "Secondo Salvo Riina, l'uccisione di Falcone servì a fermare le sue indagini sui flussi finanziari e sui mandanti esterni delle stragi."),
    ("67:07", "67:44", "Il giudizio su Giovanni Falcone e Paolo Borsellino",
     "Giovanni Falcone, Paolo Borsellino, magistratura antimafia, stragi 1992, rigore professionale, Salvo Riina",
     "Salvo Riina esprime stima professionale per Falcone e Borsellino, distinguendoli dai magistrati in cerca di esposizione mediatica."),
    ("71:23", "72:19", "Mafia-appalti, colletti bianchi e la consegna della mafia militare",
     "Mafia-appalti, colletti bianchi, Giovanni Falcone, mafia militare, Totò Riina, patto potere",
     "Salvo Riina sostiene che la mafia militare fu consegnata allo Stato per salvaguardare gli affari occulti dei colletti bianchi e della politica."),
]


def split_vector(vector: str) -> list[str]:
    """Keyword list for the retrieval/embedding vector, deduped in order."""
    seen: set[str] = set()
    out: list[str] = []
    for part in vector.split(","):
        token = part.strip()
        if not token or token.lower() in seen:
            continue
        seen.add(token.lower())
        out.append(token)
    return out


def segment(start: str, end: str, name: str, category: str,
            vector: str, summary: str) -> dict:
    return {
        "start": start,
        "end": end,
        "name": name,
        "category": category,
        "source_title": VIDEO_TITLE,
        "source_channel": SOURCE_CHANNEL,
        "summary": summary,
        "topics": split_vector(vector),
    }


def build_segments() -> list[dict]:
    segments = [
        segment(start, end, topic, "hook", vector, summary)
        for start, end, topic, vector, summary in HOOK_CLIPS
    ]
    segments.extend(
        segment(start, end, topic, "podcast", vector, summary)
        for start, end, topic, vector, summary in CLIPS
    )
    return segments


def build_payload() -> dict:
    return {
        "url": VIDEO_URL,
        "strategy": "verify",
        "concurrency": 3,
        "force_keyframes": True,
        "keep_audio": True,
        "write_summary": True,
        "require_transcript_ready": True,
        "destination": {"folder_id": DESTINATION_FOLDER_ID, "create_subfolder": False},
        "segments": build_segments(),
    }


def http(method: str, path: str, body: dict | None = None,
         headers: dict | None = None, timeout: int = 180) -> dict:
    data = None
    hdrs = {"X-Velox-Admin-Token": TOKEN}
    if body is not None:
        data = json.dumps(body).encode()
        hdrs["Content-Type"] = "application/json"
    hdrs.update(headers or {})
    req = urllib.request.Request(BASE + path, data=data, headers=hdrs, method=method)
    try:
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            raw = resp.read().decode()
    except urllib.error.HTTPError as exc:
        detail = exc.read().decode(errors="ignore")
        raise SystemExit(f"HTTP {exc.code} {method} {path}: {detail}") from None
    return json.loads(raw) if raw.strip() else {}


def load(path: Path) -> dict | None:
    try:
        return json.loads(path.read_text())
    except (OSError, json.JSONDecodeError):
        return None


def save(path: Path, body: object) -> None:
    path.write_text(json.dumps(body, indent=2, ensure_ascii=False) + "\n")


def poll(job_id: str, timeout: int, interval: int) -> dict:
    deadline = time.time() + timeout
    last = None
    log_path = JOB_DIR / "poll.log"
    while time.time() < deadline:
        body = http("GET", f"/api/jobs/{job_id}/full")
        status = body.get("status") or (body.get("job") or {}).get("status") or "UNKNOWN"
        line = (
            f"{time.strftime('%H:%M:%S')} {status} {body.get('progress')} "
            f"{body.get('current_detail', '')}"
        )
        if line != last:
            with log_path.open("a") as fh:
                fh.write(line + "\n")
            last = line
        save(JOB_DIR / "job.latest.json", body)
        if status in {"SUCCEEDED", "INDEX_PENDING", "FAILED", "CANCELLED", "DEAD_LETTER"}:
            return body
        time.sleep(interval)
    return {"status": "TIMEOUT", "job_id": job_id}


def write_results(body: dict) -> dict:
    items = (body.get("result") or {}).get("items") or []
    rows = [
        {
            "asset_id": item.get("id"),
            "name": item.get("name"),
            "start": item.get("start"),
            "end": item.get("end"),
            "duration_seconds": item.get("duration_seconds"),
            "status": item.get("status"),
            "local_path": item.get("local_path"),
            "size_bytes": item.get("size_bytes"),
            "content_sha256": item.get("content_sha256"),
            "drive_file_id": item.get("drive_file_id"),
            "drive_link": item.get("drive_link"),
            "drive_folder_id": item.get("drive_folder_id"),
        }
        for item in items
    ]
    result = {
        "video_id": VIDEO_ID,
        "video_url": VIDEO_URL,
        "title": VIDEO_TITLE,
        "job_id": body.get("id") or (body.get("job") or {}).get("id"),
        "job_status": body.get("status") or (body.get("job") or {}).get("status"),
        "destination_folder_id": DESTINATION_FOLDER_ID,
        "requested": len(build_segments()),
        "processed": sum(1 for r in rows if r["status"] == "processed"),
        "failed": sum(1 for r in rows if r["status"] not in ("processed", "skipped")),
        "with_drive_file": sum(1 for r in rows if r["drive_file_id"]),
        "assets": rows,
    }
    save(JOB_DIR / "results.json", result)
    return result


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--build-only", action="store_true")
    parser.add_argument("--no-wait", action="store_true")
    parser.add_argument("--timeout", type=int, default=7200)
    parser.add_argument("--interval", type=int, default=15)
    args = parser.parse_args()

    payload = build_payload()
    save(JOB_DIR / "payload.json", payload)
    print(
        f"built {VIDEO_ID}: {len(payload['segments'])} segments "
        f"({len(HOOK_CLIPS)} hook + {len(CLIPS)} clip) -> {DESTINATION_FOLDER_ID}"
    )

    if args.build_only:
        return 0

    if not TOKEN:
        print("VELOX_ADMIN_TOKEN missing — run under scripts/with-velox-auth", file=sys.stderr)
        return 2

    submission_path = JOB_DIR / "submission.json"
    submission = load(submission_path) or {}
    job_id = submission.get("job_id")
    if job_id:
        existing = load(JOB_DIR / "job.latest.json") or {}
        if (existing.get("status") or "") in {"SUCCEEDED", "INDEX_PENDING"}:
            print(f"skip: already {existing.get('status')} ({job_id})")
            return 0

    if not job_id:
        ack = http(
            "POST",
            "/api/clips/process",
            payload,
            {"Idempotency-Key": f"salvo-riina-20261203-{VIDEO_ID}-v1"},
        )
        job_id = ack.get("job_id")
        if isinstance(job_id, dict):
            job_id = job_id.get("id")
        if not job_id:
            raise SystemExit(f"no job_id in ACK: {ack}")
        save(
            submission_path,
            {
                "video_id": VIDEO_ID,
                "job_id": job_id,
                "requested": len(payload["segments"]),
                "destination_folder_id": DESTINATION_FOLDER_ID,
                "ack": ack,
            },
        )
        print(f"submitted {VIDEO_ID}: {job_id} ({len(payload['segments'])} clips)")

    if args.no_wait:
        return 0

    body = poll(job_id, args.timeout, args.interval)
    status = body.get("status") or (body.get("job") or {}).get("status")
    print(f"{VIDEO_ID}: {status} ({job_id})")
    result = write_results(body)
    print(json.dumps({k: result[k] for k in (
        "requested", "processed", "failed", "with_drive_file")}, indent=2))
    return 0 if result["failed"] == 0 else 1


if __name__ == "__main__":
    raise SystemExit(main())
