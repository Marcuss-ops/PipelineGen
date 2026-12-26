# QS-03 — La narrazione annuncia la clip, non aggiunge contesto o posta

**Stato:** CHIUSO — atti/bridge/prompt/gate verdi; pilota Mafia ep01 rigenerato con TTR 0,440 e rep4 0,054 sul `source_text` (target ≥0,40 / ≤0,10). Malanga ep01: 0,399 / 0,091. La causa residua era la chiamata `act_beat(facts, "", "", quote)` e le rotelle di anchor con lo stesso `tag`, non il gate.
**Priorità:** P0 (è il motivo per cui 40 minuti di video sembrano «riempiti», anche con audio e clip buoni).
**Area:** `ops/jobs/mafia_magistrati_pentiti_5ep_20261225/build_payloads.py`, `ops/jobs/malanga_5ep_20261225/build_payloads.py`, `ops/jobs/king_azoulay_downfall_20261225/build_payloads.py` (riferimento positivo), `ops/scripts/longform_text_contract.py`, `internal/capabilities/scripts/usecase/gencore/engine_prompt.go`.

## Sintomo

Ogni blocco body ha la forma:

> `[titolo del clip] + [parafrasi del sommario/trascritto]. «citazione». Lo racconta <canale>.`

Non c'è una tesi per blocco, nessun conflitto tra due fonti, nessuna conseguenza per lo spettatore, nessun raccordo tra una clip e la successiva. Se si mescolassero le clip, il testo resterebbe quasi invariato.

## Evidenza

**Evidenza:** payload rigenerati e job consegnati; metodo in [VERIFICA.md](VERIFICA.md).

- `lo_racconta`: **190/240** segmenti Mafia (79,2%) e **189/230** segmenti Malanga (82,2%) finiscono con `Lo racconta <canale>.` — è la/regola di chiusura di `beat_text()` in `longform_text_contract.py:115`.
- Struttura piatta: 38 capitoli + 4 intro per episodio, 79–87 scene totali, nessun campo `act`, `stakes` o `turn` nei segmenti (`script_params.segments[*]` ha solo `id/kind/topic/overlay_categories/source_text/target_words/clip_ids`).
- Confronto positivo: `king_azoulay_downfall_20261225/build_payloads.py` ha una tabella `CHAPTERS` con 20 voci scritte a mano (`CHAPTERS` r.49, usate in `source_text` r.138): ogni voce contiene un evento, una conseguenza e un giudizio; TTR 0,444 e rep4 0,2% contro 0,30–0,36 e 20% delle serie IT.
- Tutti i job hanno `overlay_categories` 100% `disabled` (vedi [QS-05](QS-05-overlay-disabilitati.md)): anche quando il testo contiene una data, non viene mostrata.

## Causa radice

1. I builder IT optimizzano per **durata**: `target_chapters=38`, `max_words = max(52, dur*3-8)` (mafia r.300) e `needed_s = ceil(words/3)+6` (r.327). La lunghezza è ottenuta aumentando il numero di annunci, non costruendo un arco.
2. `beat_text()` del contratto condiviso produce `facts + quote + attribution`: è una ricetta di descrizione, non di narrazione. Non esiste un campo per `turn` (la svolta) né per `stakes` (la posta).
3. Il modello riceve ogni segmento come unità isolata (`buildSegmentBody`, `engine_prompt.go:262`): vede la clip corrente ma non il perché della successiva, quindi non può creare raccordi.
4. La wave QT-REG ha vietato i connettivi, ma un connettivo «buono» (per esempio «Il punto decisivo è che…») non è sostituito da una struttura: il builder ora apre con il titolo del clip e chiude con `Lo racconta…`.

## Soluzione completa

Vedi [SOLUZIONI-STRUTTURALI.md — §QS-03](SOLUZIONI-STRUTTURALI.md#qs-03--dallannuncio-alla-struttura-in-atti). Sintesi: tabella `ACTS` per episodio (3–5 atti con tesi/conflitto/posta), `act_beat()` nel contratto che produce `CONTESTO → CONFLITTO → CONSEGUENZA` in 45–80 parole, al massimo 1 attribuzione ogni 6 segmenti, bridge 12–25 parole, campo `act` nei segmenti e prompt con contesto dell'atto precedente/successivo.

## Acceptance

- Ogni episodio generato ha 3–5 atti, con `act` presente in tutti i segmenti narration; nessun atto ha più di 12 clip.
- `lo_racconta` ≤ 1 ogni 6 segmenti; zero frasi che iniziano con «Ascoltiamo ora», «Nel capitolo», «Passiamo a» (già coperto dal gate QT-REG).
- Almeno 1 numero/data verificabile per atto e almeno 1 frase di raccordo esplicita tra atto N e N+1.
- Un episodio pilota (Mafia ep01) rigenerato e ascoltato: la VO regge il confronto con King Azoulay su TTR e rep4 (target TTR ≥0,40, rep4 ≤0,10).
- Test Python `test_act_structure.py` e test Go `test_act_context_in_prompt` verdi.
