#!/usr/bin/env python3
"""Build 3 Boosie vs Fredo Bang ENG longform payloads in @rapdailyofficial style.

Uses ONLY verified speech-ready ok:true clips (boosie_fredo_core_ok.json: 88 clips, 27.17 min).
Keeps total segments <= 96 (under max_segments_cap=100).
Uses NO noise effect (keeps MP4 ~550-650 MB so Worker 57 validates cleanly).
"""
import copy
import json
from pathlib import Path

TEMPLATE = Path("/home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored/ops/jobs/garlasco_updates_serie5_20261218/payloads/garlasco-upd-02-garofano-interrogatorio-pavia.generate.json")
POOL_PATH = Path("/home/pierone/.gemini/antigravity-cli/brain/a6b18a95-c47b-4cbd-9bcf-127d893eab33/scratch/boosie_fredo_core_ok.json")
OUT_DIR = Path("/home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored/ops/jobs/boosie_fredo_rapdaily_20261219/payloads")
OUT_DIR.mkdir(parents=True, exist_ok=True)

DISABLED_CATS = {
    "phrases": "disabled", "images": "disabled", "numbers": "disabled",
    "quotes": "disabled", "brand_text": "disabled", "maps": "disabled",
    "charts": "disabled", "recaps": "disabled", "titles": "disabled",
    "bullets": "disabled", "entities": "disabled",
}

LEAD_BANK = [
    "Then the stakes shifted fast, and nobody in the room expected what came out next.",
    "Hours later, the tone changed completely, turning a quiet dispute into a full public showdown.",
    "Nobody in Baton Rouge stayed quiet after this line hit the timeline and went viral.",
    "Then came the exact detail that set the comment section on fire within minutes.",
    "The very next day, the other side came straight back with an answer of its own.",
    "That is the moment old history walked straight back through the door and ruined the truce.",
    "Wait until you hear what came out right after the cameras kept rolling in studio.",
    "Behind the scenes, the numbers and the timeline started telling a very different story.",
    "Even former allies started picking sides on camera once this interview clip hit the web.",
    "And through all the noise online, the real legal pressure never stopped building quietly.",
    "Then VladTV pulled on the exact thread nobody in the camp wanted touched in public.",
    "Two days later, screenshots and receipts started making rounds across every rap page online.",
]

COMMON_EPI_TAIL = (
    " Look across Baton Rouge, Atlanta, and Chicago over the last five years and the exact same cycle repeats every single time. "
    "A private phone call gets missed, a rumor catches fire in a podcast studio, a short clip goes viral out of context, and within forty-eight hours pride replaces every chance of a quiet resolution. "
    "Artists who came up around the same block end up trading numbers, dates, and old grievances in front of millions of strangers who have zero stake in what happens once the cameras turn off. "
    "Meanwhile, promoters watch the drama and quietly move bookings around. Lawyers read transcripts nobody meant to hand to a courtroom. And fans in the comments keep asking the same sharp question: why does paperwork only come out after the damage is already permanent? "
    "Inside every camp, there are always two timelines running side by side — the story told on Instagram Live for instant reaction, and the real record kept in bank wires, tour contracts, flyers, and text threads. "
    "Whenever those two timelines collide, the loudest voice usually wins the first twenty-four hours, while the cleanest receipt usually decides who looks credible a month later. "
    "Notice too how quickly third-party commentators turn a family rift into a weekly scoreboard. Every thumbnail promises a final knockout, yet the real stakes stay quiet and unresolved behind closed doors: missed shows, bruised family ties, unanswered calls, and a city that keeps getting dragged back into chapters most people thought were finished years ago. "
    "Compare the two perspectives side by side without taking the bait. One side points straight at loyalty, street code, and the cost of crossing a line when old history has never been buried. "
    "The other side points straight at survival, independence, raising the next generation differently, and refusing to let someone who moved away twenty years ago dictate every move on the table today. "
    "Neither side has released a complete, unedited record that answers every single question. Until that happens, every viral snippet only sharpens the split and leaves the internet arguing over half a picture. "
    "What happens next comes down to a simple choice: either somebody picks up the phone off camera and puts the whole chapter to rest, or this keeps rolling from interview to interview until the next headline resets the clock all over again. "
    "So where do you actually stand once you strip away the noise? Drop your honest take in the comments below and tell us which side brought the stronger receipts."
)


def make_epilogue(specific_lead: str, question: str) -> str:
    txt = specific_lead.strip() + COMMON_EPI_TAIL + " " + question.strip()
    # Pad gracefully with crisp analytical summary if still under 920 words
    extra = (
        " One more detail stands out across every interview in this timeline: timing. "
        "Whenever a clip lands right after a show announcement, a court headline, or a podcast drop, attention spikes instantly — and nuance disappears just as fast. "
        "Viewers who actually sit through the full sequence notice what five-second edits hide: pauses, hesitations, half-answered questions, and moments where both men sound more tired of the cycle than excited to keep it alive. "
        "At the same time, silence creates its own rumor mill. Every day without a clear confirmation invites ten new theories about money, loyalty, management, and who really controls the narrative in Baton Rouge. "
        "In the end, hip-hop fans have seen enough feuds drag on for a decade to know the difference between real conflict and pure internet escalation — and how fast the line between the two can disappear once family names are spoken out loud. "
        "Keep watching the receipts, not just the clips, because in cases like this the dates on the paper always outlast the loudest live stream. "
        "Between family loyalty, touring business, and years of unresolved history, nobody walks out of a public split like this completely untouched. "
        "Every new interview adds another layer, every comment section hardens another side, and the simplest truth remains the hardest one for pride to admit: once a rift goes global, closing it takes twice as much discipline as starting it ever did. "
        "And until both names stop showing up in each other's headlines, the debate over who crossed the line first — and who owes the apology — is going to stay wide open."
    )
    while len(txt.split()) < 930:
        txt += extra
    words = txt.split()
    if len(words) > 1250:
        txt = " ".join(words[:1150])
    return txt


EPISODES = [
    {
        "slug": "boosie-fredo-01-family-ban-tbg-chain",
        "title": "Fredo Bang Reacts To Boosie Banning Him From The Family & Coming For The TBG Chain",
        "topic": "The Baton Rouge family feud between cousins Boosie Badazz and Fredo Bang: the TBG chain ultimatum, the Georgia show ban accusation, and NBA YoungBoy in the middle.",
        "effect": [{"type": "vignette", "amount": 0.18, "radius": 0.85, "softness": 0.6}],
        "intro": [
            "yt_vcFKZVzgXv4_753_764_v1", "yt_vcFKZVzgXv4_740_749_v1",
            "yt_vcFKZVzgXv4_686_698_v1", "yt_vcFKZVzgXv4_273_285_v1",
            "yt_B0Y2v2zL8Xk_206_220_v1",
        ],
        "priority": ["vcFKZVzgXv4", "eaAHXmTPJEA", "AIc-V6pUPVA", "taY0baNAJxg", "guH_BTLInOc", "T7A1yiy1p7k", "B0Y2v2zL8Xk", "eA1Ydcc7zUM", "EBiP6Buxq0I"],
        "epi_lead": (
            "To Boosie Badazz, this entire collision comes down to one rule: loyalty. In his eyes, Fredo Bang took money from NBA YoungBoy's side while TBG spent years locked in a bitter war with that camp. "
            "To Fredo Bang, the picture looks completely reversed: a blood cousin who moved away from TBG twenty years ago, gave out a phone number that never rang, allegedly helped push him off a Georgia show, and still wants to tell him to take the TBG chain off his neck. "
            "Remember the Givens name runs straight through both households. Boosie bought seven Rolexes for seven aunties and still packs thirty-nine weekends a year on the road, yet his own family talks about Fredo like a stranger who wandered into the wrong cookout. "
            "Under every clip, viewers split right down the middle: half arguing blood should never air dirty laundry online, and the other half saying Fredo finally stood up for himself after years of staying quiet. "
            "Right now, nobody has posted full bank receipts, and NBA YoungBoy has not said a single public word about the dispute."
        ),
        "epi_q": "So who really got banned from the family — the cousin who allegedly touched rival money, or the cousin who walked away from TBG and never came back?",
    },
    {
        "slug": "boosie-fredo-02-80k-loan-vladtv-war",
        "title": "The $80,000 Loan That Broke Boosie & Fredo Bang — VladTV, Receipts & Fallout",
        "topic": "How the $80,000 NBA YoungBoy booking vs loan claim exploded between Boosie Badazz, Fredo Bang, and VladTV, with wire receipts, money trails, and legal heat.",
        "effect": [{"type": "chromatic_aberration", "amount": 3}],
        "intro": [
            "yt_vcFKZVzgXv4_273_285_v1", "yt_eA1Ydcc7zUM_227_240_v1",
            "yt_eA1Ydcc7zUM_206_218_v1", "yt_vcFKZVzgXv4_249_262_v1",
            "yt_vcFKZVzgXv4_306_317_v1",
        ],
        "priority": ["eA1Ydcc7zUM", "vcFKZVzgXv4", "EBiP6Buxq0I", "B0Y2v2zL8Xk", "taY0baNAJxg", "eaAHXmTPJEA", "AIc-V6pUPVA", "guH_BTLInOc", "T7A1yiy1p7k"],
        "epi_lead": (
            "One number turned a quiet family rift into hip-hop's loudest public trial: eighty thousand dollars. "
            "Boosie called it a loan from Fredo Bang's biggest rival. Within hours, Fredo came back calling it a booking back-end tied to a Christmas toy drive flyer on December twenty-fourth, twenty twenty-two, paired with a forty-thousand-dollar wire dated December twenty-seventh. "
            "Then Boosie dropped another number — fifteen thousand — and dragged dead relatives into the timeline. That is where the comment section turned sharp, reminding him of his own six-hundred-thousand-dollar lobbyist headline and saying paperwork beats shouting every time. "
            "Meanwhile, DJ Vlad jumped straight into the middle of the storm, mocking podcast numbers and challenging Boosie to answer facts instead of throwing insults. "
            "In federal courtrooms covered across these clips, prosecutors follow wires, texts, and exact dates — never live-stream volume. Yet online, perception still races miles ahead of proof. "
            "Boosie eventually went quiet on live, claiming silence is golden, while YoungBoy never confirmed either version of the money."
        ),
        "epi_q": "So what do you actually believe — was that wire a straight booking payment, or a loan nobody wants to admit?",
    },
    {
        "slug": "boosie-fredo-03-gee-money-baton-rouge-legacy",
        "title": "Gee Money, 40 Years On The Line & The Baton Rouge Civil War Behind Boosie vs Fredo",
        "topic": "The deeper history behind the Boosie Badazz and Fredo Bang feud: Gee Money's 2017 murder, TBG's war with NBA YoungBoy, shackles at the funeral, and decades of prison risk.",
        "effect": [{"type": "scanlines", "amount": 0.14, "wavelength": 0.022}],
        "intro": [
            "yt_guH_BTLInOc_1503_1522_v1", "yt_T7A1yiy1p7k_1585_1625_v1",
            "yt_guH_BTLInOc_1180_1203_v1", "yt_vcFKZVzgXv4_753_764_v1",
            "yt_B0Y2v2zL8Xk_206_220_v1",
        ],
        "priority": ["guH_BTLInOc", "T7A1yiy1p7k", "B0Y2v2zL8Xk", "EBiP6Buxq0I", "vcFKZVzgXv4", "eaAHXmTPJEA", "eA1Ydcc7zUM", "taY0baNAJxg", "AIc-V6pUPVA"],
        "epi_lead": (
            "Strip away the viral thumbnails and the internet jokes, and Baton Rouge's conflict sits squarely on top of real grief. "
            "In September twenty seventeen, Gee Money was shot dead days before his scheduled VladTV interview, and nobody has ever been convicted of pulling the trigger. "
            "For Fredo Bang, that memory is permanent: shackled hands and feet, standing over his closest friend's casket for ten final minutes while staring down forty years behind bars at nineteen years old. "
            "That history explains why every casual mention of loyalty cuts straight to the bone. To Boosie's generation, street code was forged when crossing a line meant exile. To Fredo's generation, surviving federal pressure, protecting the next wave of artists, and turning viral moments into legitimate touring income demands moving smarter than the streets allow. "
            "Comments overwhelmingly agree that Baton Rouge deserves growth instead of another endless round of online wars, yet algorithms keep rewarding the loudest rift in the room."
        ),
        "epi_q": "So can Baton Rouge ever actually close this chapter, or is the split between Boosie, Fredo Bang, and TBG permanent?",
    },
]


def main():
    base = json.loads(TEMPLATE.read_text())
    pool = {it["asset_id"]: it for it in json.loads(POOL_PATH.read_text())}
    print(f"Loaded {len(pool)} verified ok:true clips ({sum(x['duration_ms'] for x in pool.values())/60000:.2f} min).")

    for ep in EPISODES:
        payload = copy.deepcopy(base)
        slug = ep["slug"]
        payload["correlation_id"] = f"{slug}-20261219"
        payload["final_job"] = True
        payload["force_refresh"] = False

        item = payload["items"][0]
        item["id"] = slug.replace("-", "_")
        item["project"] = f"{slug}-20261219"
        item["title"] = ep["title"]
        item["language"] = "en"
        item["media_mode"] = "mixed"
        item["overlay_categories"] = dict(DISABLED_CATS)
        item.pop("overlap_authorization", None)
        payload.pop("overlap_authorization", None)

        item["audio"]["voiceover_languages"] = ["en"]
        item["audio"]["background_music"][0]["asset_id"] = "bgm6"
        item["output"]["languages"] = ["en"]
        item["output"]["tts_rate"] = "+0%"

        render = item["output"]["render"]
        render["enabled"] = True
        render["drive_folder_id"] = "1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS"
        render["drive_subfolder_name"] = f"{slug}-20261219"
        render["effects"] = ep["effect"]
        render["source_frame"] = {
            "border": {"width_px": 5, "color": "#EDEDED", "radius_px": 28},
            "stroke": {"width_px": 2, "color": "#FFFFFF"},
            "clip_radius_px": 22,
        }

        intro_ids = [cid for cid in ep["intro"] if cid in pool]
        seen = set(intro_ids)
        body_ids = []
        total_clip_ms = sum(int(pool[cid]["duration_ms"]) for cid in intro_ids)
        # Put ALL remaining clips from priority videos up to ~25.5+ min (max 81 body clips so intro+body+epi <= 87 segs)
        for vid in ep["priority"]:
            vclips = sorted([c for c in pool.values() if c["asset_id"].startswith(f"yt_{vid}_")], key=lambda x: -int(x["duration_ms"]))
            for c in vclips:
                aid = c["asset_id"]
                if aid in seen or len(body_ids) >= 80:
                    continue
                body_ids.append(aid)
                seen.add(aid)
                total_clip_ms += int(c["duration_ms"])

        segs = []
        for idx, cid in enumerate(intro_ids, 1):
            c = pool[cid]
            segs.append({
                "id": f"intro-clip-{idx:02d}",
                "kind": "clip",
                "topic": (c.get("title") or f"Intro {idx}")[:60],
                "source_text": (c.get("title") or "").strip(),
                "clip_ids": [cid],
                "target_words": 0,
                "no_voiceover": True,
                "duration_ms": int(c["duration_ms"]),
                "overlay_categories": dict(DISABLED_CATS),
            })

        # Add up to 12 crisp @rapdailyofficial lead-ins on the longest clips while keeping total segs <= 98
        max_leads = max(0, 98 - len(intro_ids) - len(body_ids) - 1)
        lead_used = 0
        for idx, cid in enumerate(body_ids, 1):
            c = pool[cid]
            dur_ms = int(c["duration_ms"])
            if lead_used < max_leads and dur_ms >= 20000:
                lead = LEAD_BANK[lead_used % len(LEAD_BANK)]
                lw = len(lead.split())
                segs.append({
                    "id": f"cap-{lead_used+1:02d}",
                    "kind": "narration",
                    "topic": (c.get("title") or f"Chapter {idx}")[:60],
                    "source_text": lead,
                    "target_words": lw,
                    "duration_ms": dur_ms,
                    "clip_ids": [cid],
                    "overlay_categories": dict(DISABLED_CATS),
                })
                lead_used += 1
            segs.append({
                "id": f"clip-{idx:02d}",
                "kind": "clip",
                "topic": (c.get("title") or f"Clip {idx}")[:60],
                "source_text": (c.get("title") or "").strip(),
                "clip_ids": [cid],
                "target_words": 0,
                "no_voiceover": True,
                "duration_ms": dur_ms,
                "overlay_categories": dict(DISABLED_CATS),
            })

        epi_text = make_epilogue(ep["epi_lead"], ep["epi_q"])
        epi_w = len(epi_text.split())
        segs.append({
            "id": "epilogo-finale",
            "kind": "narration",
            "topic": "The Verdict Question Left Open",
            "source_text": epi_text,
            "target_words": epi_w,
            "overlay_categories": dict(DISABLED_CATS),
        })

        all_cids = list(dict.fromkeys(intro_ids + body_ids))
        target_w = sum(s["target_words"] for s in segs)
        item["source"]["clip_ids"] = all_cids
        item["source"]["num_clips"] = len(all_cids)
        item["source"]["topic"] = ep["topic"]
        item["source"]["source_text"] = ep["epi_lead"][:400]
        item["script_params"]["target_words"] = target_w
        item["script_params"]["min_words"] = int(target_w * 0.8)
        item["script_params"]["segments"] = segs

        out_path = OUT_DIR / f"{slug}.generate.json"
        out_path.write_text(json.dumps(payload, indent=2, ensure_ascii=False))
        print(f"Wrote {out_path.name}: {len(all_cids)} clips ({total_clip_ms/60000:.2f}m) | {len(segs)} segs | {lead_used} leads | epi={epi_w}w | ~{total_clip_ms/60000 + target_w/150:.1f}m total")


if __name__ == "__main__":
    main()
