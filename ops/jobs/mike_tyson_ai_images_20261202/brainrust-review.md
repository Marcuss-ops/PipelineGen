# BrainRust review — Mike Tyson, five scenes

Input: the five English scene texts supplied in chat on 2026-12-02 (2,812 words). Analyzed directly with the repository BrainRust `semantic-engine` binary via `analyze_script`; output schema `semantic_manifest.v3`, status `complete`, zero rejected scenes. The older database job `tyson-long-en-density-r14` is a different 15-scene script and was not used for this image plan.

BrainRust returns grounded entity spans, event/fact candidates, phrase spans, and visual proposals. It does not generate images. Here, a “phrase candidate” is a ranked sentence/span from the semantic output, not a validated caption or a final editorial image instruction. The full response is in `brainrust-result.json`; the deduplicated, ranked extraction is in `brainrust-summary.json`.

## Scene-level review

### 1. The Boy Who Became a Champion

- Strong entities: Mike Tyson, Cus D’Amato, Trevor Berbick, Brooklyn, WBC, WBA, IBF.
- High-ranked grounded spans: “In November 1986, Tyson defeated Trevor Berbick to win the WBC heavyweight championship.” (0.86); “Mike Tyson was born in Brooklyn, New York, in 1966.” (0.76); “Tyson turned professional in 1985, at only eighteen.” (0.68).
- Image anchor: first-person view from Tyson in the 1986 title fight, with ring and opponent visible; it represents the documented championship moment rather than inventing a childhood incident.

### 2. Fame, Fortune, and Excess

- Strong entities: Mike Tyson, Buster Douglas, Evander Holyfield, The Guardian, `$300 million` (reported estimate).
- High-ranked spans: 1997 Holyfield rematch and disqualification (0.68); The Guardian’s reported career-earnings estimate (0.68); 1990 loss and 1992 conviction (0.58).
- Image anchor: an editorial reenactment of Tyson in a lavish 1990s setting, with press attention and symbols of high spending. The conviction is not visualized.

### 3. Bankruptcy

- Strong entities/facts: Mike Tyson, United States, Chapter 11, 2003, reported `$23 million` debt, Kevin McBride, 2005.
- High-ranked spans: the 2003 Chapter 11 filing (0.86); the reported debt contrast (0.68); the 2005 McBride loss and end of professional competition (0.76).
- Image anchor: first-person desk view with unbranded financial papers and boxing gloves. Papers will have no fabricated legible text or court seals.

### 4. Rebuilding a Life After Boxing

- Strong entities: Mike Tyson, Spike Lee, Jake Paul, Hotboxin’ with Mike Tyson, Tyson 2.0, Tyson Pro, Texas.
- High-ranked spans: *Mike Tyson: Undisputed Truth* directed by Spike Lee (0.84); Tyson 58 and the 2024 Jake Paul bout (0.76); Tyson 2.0 (0.76); Hotboxin’ launched in 2019 (0.58).
- Image anchor: Tyson speaking on a small theater/podcast stage; no invented brand logos or readable signage.

### 5. Mike Tyson Today

- Strong entities: Mike Tyson, Jake Paul, Seminole Hard Rock, Tyson 2.0, Tyson Pro; event anchors 2024 and 2025.
- High-ranked spans: the 2024 Jake Paul fight (1.00); the 2025 Return of the Mike tour announcement (0.94); the 2003 bankruptcy reference (0.86).
- Image anchor: first-person viewpoint from a 58-year-old Tyson in a 2024 exhibition ring, facing a younger opponent under special-event lighting.

## Extraction quality notes

- All five scenes passed, but raw output is noisy: 557 sliding-window important-segment candidates and 275 visual proposals total. These are candidate sets, not 832 separate image requests.
- Examples of noisy labels include `train` as OBJECT, `lasting appeal` as COURT_CASE, and `1997 rematch` as NUMBER. Repeated `Tyson` mentions also appear separately from the canonical name.
- The raw visual proposals are `entity_search` requests marked `requires_semantic_validation`; they are not accepted/generated assets. We use the grounded event spans above and manually cap the image plan at one image per scene.
- The script includes serious legal claims and uncertain earnings estimates. The generated scenes avoid illustrating the sexual offense and use no exact dollar text; the image index will mark each file as AI-generated reenactment, not documentary evidence.
