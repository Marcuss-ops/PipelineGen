#!/usr/bin/env python3
"""Build truly long-form, topic-specific Boosie/Fredo generation payloads."""
from copy import deepcopy
import glob, json
from pathlib import Path

ROOT = Path(__file__).resolve().parent
SRC_DIR = ROOT / "payloads-corrected-20261220"
OUT_DIR = ROOT / "payloads-longform-20261220"
OUT_DIR.mkdir(exist_ok=True)

EPISODES = {
"boosie-fredo-01-family-ban-tbg-chain": {
 "title": "Fredo Bang Reacts To Boosie Banning Him From The Family & Coming For The TBG Chain",
 "description": "A family dispute between Boosie Badazz and Fredo Bang turns into a public fight over loyalty, a Georgia show, and the TBG chain. We lay out what each side has said, where the timeline is clear, and what remains unverified.",
 "brief": "A careful, source-led account of the public dispute between Boosie Badazz and Fredo Bang. Cover the family connection, the disagreement over Fredo's ties to NBA YoungBoy's camp, the alleged Georgia show ban, the TBG chain, the interviews and online responses, and what each man has said. Keep each claim attributed. The source material does not establish every private conversation or motive. Do not invent dates, private calls, receipts, legal findings, or direct quotes.",
 "beats": [
  ("Cold open: the ultimatum", "Open on the TBG chain as the flashpoint. Present the family ban and the chain demand as claims from public statements, then pose the central question: when does family loyalty become a public test?"),
  ("Why this is a family story", "Explain the reported family relationship between Boosie and Fredo. Distinguish kinship from closeness and avoid assuming they shared the same upbringing or private history."),
  ("Baton Rouge context", "Give restrained context for the Baton Rouge rap scene and the public tension involving TBG and NBA YoungBoy's camp. Explain that association and public conflict do not prove individual conduct."),
  ("Fredo's path into rap", "Introduce Fredo Bang's career and the role of his early collaborators, using only details in the supplied source material. Connect the music history to why the dispute resonates with fans."),
  ("Boosie's view of loyalty", "Set out Boosie's publicly stated concern about Fredo's alleged ties to a rival camp. Attribute the view to Boosie and do not treat it as a proven business or street fact."),
  ("Fredo's counterview", "Explain Fredo's public account of being distant from TBG and feeling that family ties did not translate into support. Keep this as his perspective and note where the source record is incomplete."),
  ("The Georgia show allegation", "Walk through the allegation that Fredo was pushed off a Georgia show. Say who made the claim if the source text identifies them. Do not invent promoter records, dates, or a confirmed cancellation reason."),
  ("How a show dispute becomes a feud", "Explain how booking decisions can become symbols of respect and exclusion in a family dispute. Clearly label this as analysis, not a factual finding about the specific booking."),
  ("The chain enters the argument", "Describe the TBG chain as a visible symbol in the public exchange. Explain why the demand to remove it became a test of allegiance, without asserting ownership or private intent beyond the sources."),
  ("The online exchange", "Reconstruct only the public sequence present in the source material: posts, interviews, or responses. Attribute statements and avoid fabricated timestamps or exact quotations."),
  ("NBA YoungBoy in the middle", "Explain why the dispute repeatedly references NBA YoungBoy's camp. Make clear what the sources show and do not claim that YoungBoy personally directed the conflict unless an attributable source says so."),
  ("What the interviews reveal", "Compare how the interview format shapes each man's account. Separate direct answers, jokes, and commentary by interviewers from independently verified facts."),
  ("Family versus business", "Explore the tension between family expectations and independent career decisions. Present both sides' strongest stated reasoning without declaring a winner."),
  ("The internet's role", "Describe how clipped interviews, reaction channels, and fan pages can compress a complicated dispute into a simple scorecard. Do not attribute online rumors to either artist."),
  ("What is established", "Summarize the public statements and events that the source material directly supports. State plainly that private motives and the full booking record are not established here."),
  ("What remains disputed", "List the major unresolved points in prose: the show decision, the meaning of the chain demand, and how each side interprets family support. Use cautious attribution."),
  ("Career stakes", "Discuss the possible professional costs of a public feud—collaborations, bookings, and audience perception—as general analysis, not as confirmed losses for either artist."),
  ("Can a public feud cool down?", "Consider what a real resolution would require: direct communication, a clear account of disputed events, and a willingness to stop escalating online. Do not claim either man has agreed to this."),
  ("Timeline recap", "Recap the progression from family tension to public claims about loyalty, the Georgia show, and the TBG chain. Keep the chronology limited to what the supplied sources support."),
  ("Closing question", "Close with the unresolved question of whether family ties should determine an artist's alliances and choices. Invite viewers to weigh the evidence rather than repeat unverified claims."),
 ]
},
"boosie-fredo-02-80k-loan-vladtv-war": {
 "title": "The $80,000 Loan That Broke Boosie & Fredo Bang — VladTV, Receipts & Fallout",
 "description": "Boosie called the $80,000 a loan; Fredo Bang described a different money story tied to a booking. Here is the timeline, the competing explanations, and what the public record still does not settle.",
 "brief": "A source-led breakdown of the public dispute over an alleged $80,000 payment involving Boosie Badazz, Fredo Bang, and NBA YoungBoy's camp. The accounts differ: one side described a loan, while Fredo described booking-related money and pointed to a separate $40,000 wire and a Christmas toy-drive flyer. Treat all disputed claims as claims. Do not invent bank records, contracts, court findings, or the other party's confirmation. Explain what a wire transfer can and cannot establish by itself.",
 "beats": [
  ("Cold open: one number", "Open with the disputed $80,000 figure. Set up the contrast between a loan allegation and Fredo Bang's booking-related explanation, without deciding which account is true."),
  ("How the argument became public", "Introduce the public exchange among Boosie, Fredo, and VladTV. Use the supplied timeline only and avoid making up a precise release order if the sources do not establish it."),
  ("The loan version", "Carefully explain the claim that money was lent. Attribute it to the speaker who made it and distinguish the claim from proof of a loan agreement."),
  ("The booking version", "Explain Fredo's account that the money was tied to a booking or back-end arrangement and the toy-drive flyer. Attribute the account and do not infer the terms of a contract."),
  ("The December dates", "Lay out the reported December 24, 2022 flyer and December 27 $40,000 wire. Clarify that a date and amount alone do not reveal the transfer's purpose."),
  ("Why the amounts matter", "Compare the $80,000 and $40,000 figures only as presented in the source material. Do not add amounts, recipients, or destinations absent from the record."),
  ("What a wire can show", "Explain in accessible terms what a bank transfer record might establish—date, amount, sender, recipient—and what it cannot establish alone, such as the parties' agreement or purpose."),
  ("The missing paperwork question", "Examine the public demand for receipts or documentation. Say whether the sources provide complete paperwork; do not claim documents exist or are missing unless the sources show that."),
  ("VladTV enters the story", "Describe VladTV's role in amplifying and questioning the competing accounts. Separate Vlad's commentary from evidence about the payment."),
  ("Boosie's response and framing", "Present Boosie's public framing of the money dispute and his criticisms. Attribute each view; avoid repeating insults as narration."),
  ("Fredo's response and framing", "Present Fredo's explanation and his criticism of how the dispute was discussed. Keep the account attributed and note any unanswered questions."),
  ("The rival-camp angle", "Explain why NBA YoungBoy's name became part of the story and how that changed the meaning of the payment for the audience. Do not imply YoungBoy confirmed the transaction."),
  ("From money to loyalty", "Show how the dispute widened from accounting into questions of family, allegiance, and respect. Mark interpretation as analysis, not proof of motive."),
  ("The six-hundred-thousand comparison", "If the supplied materials mention Boosie's separate $600,000 lobbyist headline, explain that it is a separate matter and do not conflate it with this payment or imply legal equivalence."),
  ("Online reactions", "Describe how commentary channels and fans turned the disagreement into a public trial. Do not present audience claims as evidence."),
  ("What can be checked", "Summarize which dates, statements, and figures are directly present in the source material and what independent records would be needed to settle the purpose of the payment."),
  ("What remains unresolved", "Lay out the competing explanations and the missing context. State clearly that the supplied sources do not establish a final adjudication of the $80,000 dispute."),
  ("The cost of public accounting", "Discuss the broader effects when artists litigate financial disagreements online: reputations, family ties, and business relationships. Keep these as general consequences, not confirmed outcomes."),
  ("Timeline recap", "Recap the flyer, the reported wire, the competing descriptions, and the media exchange in chronological order where supported."),
  ("Closing question", "End by asking what evidence would actually settle whether the money was a loan or booking payment. Invite viewers to judge the documentation, not the loudest clip."),
 ]
},
"boosie-fredo-03-gee-money-baton-rouge-legacy": {
 "title": "Gee Money, 40 Years On The Line & The Baton Rouge Civil War Behind Boosie vs Fredo",
 "description": "The Boosie and Fredo Bang dispute reaches back through Baton Rouge's music scene and the loss of Gee Money. We separate documented events, Fredo's memories, and claims that remain unresolved.",
 "brief": "A careful documentary about Gee Money's 2017 killing, Fredo Bang's friendship and grief, the public history around TBG and rival camps, and the later Boosie/Fredo dispute. The supplied sources say no one has been convicted of Gee Money's killing. Attribute memories and allegations; do not name a killer or imply guilt. Treat reported prison exposure and funeral details as source-attributed, not as a current sentence or independent court finding. Do not turn grief into spectacle.",
 "beats": [
  ("Cold open: the loss beneath the feud", "Open with the human cost of Gee Money's 2017 killing and how that loss appears in Fredo Bang's account. Do not use graphic detail or speculate about the killer."),
  ("Who Gee Money was", "Introduce Gee Money through the career and friendship details present in the source material. Avoid filling biographical gaps with unsupported claims."),
  ("Fredo and Gee Money", "Describe how Fredo says they met and began making music together, attributing the story to Fredo's interview. Keep personal memories separate from independently verified history."),
  ("Baton Rouge's music scene", "Explain the local music landscape and why alliances carried meaning. Do not equate music affiliation with criminal responsibility."),
  ("September 2017", "Set out the reported timing of Gee Money's death and the planned VladTV interview if supported by the supplied sources. Note that nobody has been convicted of the killing."),
  ("The unanswered investigation", "Explain what is and is not known about the case from the supplied material. Do not identify suspects, assert motives, or imply a case outcome not documented there."),
  ("Grief and public memory", "Explore how friends and collaborators carry loss into interviews and music. Use Fredo's own account and avoid speaking for Gee Money's family."),
  ("The funeral account", "Describe the reported shackles at the funeral only as Fredo's recollection if the source supports it. Explain why the memory became central to his story without embellishing it."),
  ("The years after the killing", "Trace the continuing public references to Gee Money and the conflict around Baton Rouge camps, using only sourced chronology and careful attribution."),
  ("What TBG represents", "Explain TBG as an identity and affiliation in the public narrative. Make clear that a label alone does not prove any person's actions."),
  ("NBA YoungBoy and the wider conflict", "Place NBA YoungBoy's camp in the public story where the sources do so. Avoid assigning him responsibility for events without direct evidence."),
  ("Fredo's legal-risk recollections", "Cover Fredo's own recollections about arrest and possible years at risk, if supported. Do not call a threatened or possible term a sentence; verify dates and outcomes are not supplied."),
  ("Boosie's place in the history", "Explain how Boosie's public comments intersect with this older history. Distinguish his statements from conclusions about Gee Money's death."),
  ("When history becomes an argument", "Show how older grief and affiliations became part of a newer family dispute. Make clear when the connection is rhetorical rather than a proven causal link."),
  ("What the interviews can tell us", "Compare the interview accounts as primary statements, with limits: memory, perspective, editing, and the absence of a complete public record."),
  ("Respect versus spectacle", "Discuss how online coverage can turn grief into a feud hook. Keep the narration respectful and do not reproduce jokes or taunts about death."),
  ("The human and community cost", "Reflect on the lasting impact of an unsolved killing on friends, family, and a local scene, while avoiding unsupported claims about specific people."),
  ("What remains unproven", "State plainly what the supplied sources do not establish: the identity of Gee Money's killer, motive, and any definitive connection between that case and each later dispute."),
  ("Timeline recap", "Recap Gee Money's reported 2017 death, Fredo's memories, the later public conflict, and the limits of what can be concluded."),
  ("Closing question", "Close on how a community can remember an artist without allowing grief to be reduced to online scorekeeping. Invite respectful discussion focused on verified facts."),
 ]
}
}

STYLE = ("Original long-form hip-hop news documentary with an energetic cold open, clear chronology, "
         "frequent concise resets, competing perspectives, evidence checks, and a restrained close. "
         "Use Rap Daily only as a high-level pacing and format reference; write original wording. "
         "Do not fabricate quotes, dates, receipts, motives, legal conclusions, or private conversations. "
         "Attribute allegations and recollections to the person or source that made them. Keep narration in English.")
SCENE_GUIDANCE = ("Write one substantial, spoken documentary chapter that develops this beat with a clear opening, "
 "useful context, a chronological or analytical progression, and a clean handoff to the next chapter. "
 "Use only the supplied source material for factual claims. Clearly attribute disputed accounts and memories; "
 "distinguish confirmed public events from interpretation. If the source does not establish a detail, say so "
 "or leave it out. Do not invent dialogue, dates, receipts, motives, legal outcomes, private conversations, "
 "or reactions. Avoid repeating earlier chapters, generic filler, sensational claims, and claims about "
 "criminal responsibility that the sources do not prove. Make the narration engaging through clear stakes, "
 "specific explanation, contrast between perspectives, and short transitions. Keep the wording original and "
 "natural for voiceover. Build depth through the people, timing, context, and stakes already named. "
 "Explain what evidence supports each statement, contrast perspectives fairly, and make the chapter "
 "understandable on its own before moving the timeline forward. Balance momentum with explanation. "
 "Do not copy exact phrasing from source materials. Do not use lists or headings in the spoken text.")

for slug, spec in EPISODES.items():
    match = next(Path(p) for p in glob.glob(str(SRC_DIR / "*.json")) if slug in Path(p).name)
    payload = json.loads(match.read_text())
    item = payload["items"][0]
    item["id"] = slug.replace("-", "_") + "_longform_20261220"
    item["project"] = slug + "-longform-20261220"
    item["title"] = spec["title"]
    item["style"] = STYLE
    item["source"]["type"] = "text"
    item["source"]["topic"] = spec["brief"]
    item["source"]["source_text"] = spec["brief"]
    sp = item["script_params"]
    sp["target_words"] = 6400
    sp["segment_words"] = 270
    sp["min_total_words"] = 5900
    sp["max_total_words"] = 6800
    sp["min_duration_ms"] = 1500000
    sp["max_duration_ms"] = 2400000
    sp["source_text_verbatim"] = False
    sp["auto_beats"] = True
    sp.pop("min_words", None)
    sp["segments"] = []
    for n, (topic, prompt) in enumerate(spec["beats"], 1):
        sp["segments"].append({
            "id": f"cap-{n:02d}", "kind": "narration", "topic": topic,
            "source_text": SCENE_GUIDANCE + "\nChapter focus: " + prompt,
            "target_words": 270,
            "duration_ms": 84000,
            "overlay_categories": {k: "disabled" for k in ["phrases", "images", "numbers", "quotes", "brand_text", "maps", "charts", "recaps", "titles", "bullets", "entities"]}
        })
    sp["segments"].append({
        "id": "epilogo-finale", "kind": "narration", "topic": "Closing perspective and the unresolved question",
        "source_text": (SCENE_GUIDANCE + "\nDeliver the final chapter as one coherent epilogue. "
                        "Recap the central evidence, separate established facts from unresolved claims, "
                        "and end with a thoughtful question for the audience. Do not add new facts, "
                        "repeat earlier paragraphs, or use a generic call to action."),
        "target_words": 1000, "duration_ms": 400000,
        "overlay_categories": {k: "disabled" for k in ["phrases", "images", "numbers", "quotes", "brand_text", "maps", "charts", "recaps", "titles", "bullets", "entities"]}
    })
    item["output"]["render"]["subtitles"]["enabled"] = False
    item["video_metadata"] = {"language": "en", "title": spec["title"], "description": spec["description"],
                              "tags": ["Boosie", "Fredo Bang", "Rap News", "Baton Rouge", "Hip Hop"]}
    folder_id = item["output"]["stock_bindings"][0]["folder_id"]
    item["output"]["stock_enabled"] = "enabled"
    item["output"]["stock_bindings"] = [
        {"scene_id": f"cap-{n:02d}", "segment_id": f"cap-{n:02d}",
         "source": "drive", "folder_id": folder_id,
         "folder_link": "https://drive.google.com/drive/folders/" + folder_id,
         "start_ms": 0, "end_ms": 5000, "fallback": False}
        for n in range(1, 21)
    ] + [
        {"scene_id": "epilogo-finale", "segment_id": "epilogo-finale",
         "source": "drive", "folder_id": folder_id,
         "folder_link": "https://drive.google.com/drive/folders/" + folder_id,
         "start_ms": 0, "end_ms": 5000, "fallback": False}
    ]
    item["output"]["render"]["drive_subfolder_name"] += "-longform-v2-20261220"
    payload["correlation_id"] = item["id"]
    payload["force_refresh"] = True
    payload["script_overlap_authorization"] = {
        "operator": "pierone",
        "reference": "boosie-fredo longform duration correction 2026-12-20",
        "reason": "Rifacimento editoriale dei tre video Boosie/Fredo: script più lungo, fonti attribuite, stock folder tematico invariato; i precedenti output erano sotto la durata richiesta.",
    }
    out = OUT_DIR / (slug + ".longform.generate.json")
    out.write_text(json.dumps(payload, ensure_ascii=False, indent=2) + "\n")
    print(f"{out}: {len(sp['segments'])} scenes, {sp['target_words']} target words, min {sp['min_total_words']}, folder ids {[b.get('folder_id') for b in item['output'].get('stock_bindings', [])[:2]]}")
