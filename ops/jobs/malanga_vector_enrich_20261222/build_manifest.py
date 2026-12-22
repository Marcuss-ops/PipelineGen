#!/usr/bin/env python3
"""Build the Corrado Malanga clip enrichment manifest.

For each indexed clip (analysis-snapshot.json) it composes a dense
vector_description (>= 30 words, always >= 45 in practice) that:
  * states the exact source (YouTube channel + source video title),
  * says what the clip talks about (topic + restored/provided summary),
  * quotes real sentences from the clip transcript,
  * lists semantic topics, keywords and named people for retrieval.

It also cleans the noisy keyword lists into semantic `topics` + lowercase
`tags`, restores missing source_title/source_channel/summary/people from the
original job payloads, and writes:
  enrichment-manifest.json  (input for cmd/enrichclips)
  enrichment-dryrun-stats.json
"""
from __future__ import annotations

import html
import json
import pathlib
import re
import unicodedata
from collections import Counter

HERE = pathlib.Path(__file__).resolve().parent

STOP = set("""
a ad al alla alle allo anche avere aveva avevano che chi ci con come cosa
da dal dalla dalle dallo dei del della delle dello di dove essere era erano
gli ha hanno i il in io la le lei lo loro ma me mi ne nei nel nella nelle nello
no noi non o od ogni per perche piu quale quali quando quello questa questo
se sei si sia siamo siete sono su sul sulla sulle suo sua tra fra tu un una
uno vi voi e ed ai al alle allo ma pero quindi allora ecco direi dice detto
fatto fare fa essere stato stata stati state viene vengono cioe beh
quindi perche dell nell all sull
questo questa questi queste quello quella quelli quelle molto poco tanto
tutto tutti tutte senza ancora gia sempre mai forse quasi dopo prima durante
contro verso oltre sotto sopra dentro fuori qui qua li la dove come quando
perché perché cioè così però già più può sono essere avere fare dire
questo questi questa queste quel quella quelli quelle
essere stato essere stata stato stata
mia miei mie mio tua tue tuo suoi sue suo sua nostri vostro
uno due tre quattro cinque sei sette otto nove dieci
anni anno oggi ora volte volta modo parte parti cosa cose fatto
ehm mh ah oh eh mm hm
""".split())

# Concepts that are generic filler in Malanga transcripts.
GENERIC = set("""
parlare parla dice dire detto fare fatto vedere vediamo ecco allora quindi
perche perche' quando dove come cosa cose chiaro esattamente
assolutamente probabilmente semplicemente praticamente naturalmente
capire capito capisce esempio punto punti parte volta volte
persona persone uomo uomini donna donne mondo vita morte
livello tipo tipi genere forma maniera risultato risultati
problema problemi domanda domande risposta risposte
storia storie ricerca ricerche studio studi
numero numeri queste questi questa questo quello quella
significa significato senso parole parola
magari forse davvero veramente proprio
professor professore dottor dottore signor signora
intervista interviste video canale youtube puntata argomento
avrei avrebbe avrebbero avremo avrete abbiamo avete abbiamo
siamo siete essere stato stata stati state faccio fai facciamo fate fanno
faceva facevano dicevo diceva diciamo dicono detta detti dette
posso puoi possiamo potete possono voglio vuoi vuole vogliamo volete vogliono
devo devi deve dobbiamo dovete devono sappiamo sapete sanno
vedo vedi vede vediamo vedete vedono sento senti sente sentiamo
andato andata andati andate venire vengo viene vengono portare portato
portata portare mettere messo messa prendere preso presa lasciare lasciato
trovare trovato parlare parlando parlato pensare pensato pensi pensa penso
credere credo crede capire capito chiamare chiamato usare usato
farebbe potrebbe dovrebbe sarebbe eccetera
negli ultimi settimana voglia prefazione moda tornato scritto
degli delle dello della dei del alle allo alla agli sugli sulla sulle sullo
sull nell dall all dell'
solo tale soprattutto alcuni alcune ogni senza quel quei
malanga corrado
sapevo sapeva sapevano vado vai andiamo andate vanno
sarei saresti sarebbe saremmo sareste sarebbero
fosse fossi fossero avrei avresti avrebbe avremmo avreste avrebbero
potrei potresti potrebbe potremmo potreste potrebbero
dovrei dovresti dovrebbe dovremmo dovreste dovrebbero
voleva volevano poteva potevano diceva dicevano parlava parlavano
faceva facevano andava andavano veniva venivano stava stavano
aveva avevano erano saremo sarete saranno siamo siete
alto bassa basso destra sinistra sopra sotto dentro fuori
nato nata nati nate stato stata stati state
grazie prego salve buongiorno buonasera ciao infatto infatti vero falso esatto
capito chiaro bene male adesso ieri domani sempre mai spesso qualche chiunque
comunque mentre poiche affinche nonostante sebbene tuttavia dunque pertanto
ovvero ossia magari probabilmente sicuramente certamente realmente totalmente
completamente fondamentalmente generalmente solitamente normalmente
applicato definisce vieta legislatura espressione opinione
pensi puoi venitemi portate aranci estensivo
avrebbero dovuto potuto voluto andare vengono veniva venivano
proprio stessa stesso stesse stessi loro loro altre altri altra altro
grande grandi piccolo piccoli bello bella buono buona nuovo nuova vecchio vecchia
primo prima secondo seconda terzo terza ultimo ultima
qui qua li la dove ovunque comunque qualcosa qualcuno niente nulla tutto
tutti tutte ognuno ciascuno stesso stessa
""".split())

# Curated Malanga domain concepts (normalized phrase -> display label).
CONCEPTS: list[tuple[str, str]] = [
    ("ipnosi regressiva", "ipnosi regressiva"),
    ("ipnosi", "ipnosi"),
    ("color test", "color test"),
    ("tct", "TCT"),
    ("triade", "triade"),
    ("coscienza", "coscienza"),
    ("consapevolezza", "consapevolezza"),
    ("inconscio", "inconscio"),
    ("subconscio", "subconscio"),
    ("anima", "anima"),
    ("anime", "anime"),
    ("spirito", "spirito"),
    ("spiritualita", "spiritualità"),
    ("mente", "mente"),
    ("corpo", "corpo"),
    ("memoria", "memoria"),
    ("alieni", "alieni"),
    ("alieno", "alieno"),
    ("aliene", "aliene"),
    ("extraterrestri", "extraterrestri"),
    ("abduction", "abduction"),
    ("rapimenti alieni", "rapimenti alieni"),
    ("rapimento", "rapimento"),
    ("ufo", "UFO"),
    ("disclosure", "disclosure"),
    ("razze aliene", "razze aliene"),
    ("rettiliani", "rettiliani"),
    ("grigi", "grigi"),
    ("piramidi", "piramidi"),
    ("piramide", "piramide"),
    ("egitto", "Egitto"),
    ("egiziani", "egiziani"),
    ("faraoni", "faraoni"),
    ("geometria sacra", "geometria sacra"),
    ("simbolismo", "simbolismo"),
    ("simboli", "simboli"),
    ("dio denaro", "dio denaro"),
    ("denaro", "denaro"),
    ("dio", "Dio"),
    ("religione", "religione"),
    ("chiesa", "Chiesa"),
    ("bibbia", "Bibbia"),
    ("gesu", "Gesù"),
    ("cristianesimo", "cristianesimo"),
    ("cattolicesimo", "cattolicesimo"),
    ("preghiera", "preghiera"),
    ("fede", "fede"),
    ("demoni", "demoni"),
    ("demone", "demone"),
    ("angeli", "angeli"),
    ("diavolo", "diavolo"),
    ("aldila", "aldilà"),
    ("vita eterna", "vita eterna"),
    ("immortalita", "immortalità"),
    ("reincarnazione", "reincarnazione"),
    ("matrix", "Matrix"),
    ("matrice", "matrice"),
    ("realtà virtuale", "realtà virtuale"),
    ("realtà", "realtà"),
    ("ologramma", "ologramma"),
    ("universo olografico", "universo olografico"),
    ("simulazione", "simulazione"),
    ("interferenza", "interferenza"),
    ("dualismo", "dualismo"),
    ("fisica quantistica", "fisica quantistica"),
    ("quantistica", "fisica quantistica"),
    ("entropia", "entropia"),
    ("numeri primi", "numeri primi"),
    ("tempo", "tempo"),
    ("spazio", "spazio"),
    ("dimensioni", "dimensioni"),
    ("multiverso", "multiverso"),
    ("universo", "universo"),
    ("energia", "energia"),
    ("vibrazione", "vibrazione"),
    ("frequenza", "frequenza"),
    ("potere", "potere"),
    ("governi", "governi"),
    ("governo", "governo"),
    ("politica", "politica"),
    ("democrazia", "democrazia"),
    ("elezioni", "elezioni"),
    ("sistema", "sistema"),
    ("massoneria", "massoneria"),
    ("servizi segreti", "servizi segreti"),
    ("militari", "militari"),
    ("guerra", "guerra"),
    ("povertà", "povertà"),
    ("controllo mentale", "controllo mentale"),
    ("manipolazione", "manipolazione"),
    ("propaganda", "propaganda"),
    ("censura", "censura"),
    ("libertà di espressione", "libertà di espressione"),
    ("libertà", "libertà"),
    ("reato d opinione", "reato d'opinione"),
    ("informazione", "informazione"),
    ("disinformazione", "disinformazione"),
    ("verità", "verità"),
    ("scienza", "scienza"),
    ("scienziati", "scienziati"),
    ("bugie della scienza", "bugie della scienza"),
    ("medicina", "medicina"),
    ("fisica", "fisica"),
    ("biologia", "biologia"),
    ("evoluzione", "evoluzione"),
    ("darwin", "Darwin"),
    ("accademia", "accademia"),
    ("intelligenza artificiale", "intelligenza artificiale"),
    ("robot", "robot"),
    ("transumanesimo", "transumanesimo"),
    ("tecnologia", "tecnologia"),
    ("sogni", "sogni"),
    ("sogno", "sogno"),
    ("sonno", "sonno"),
    ("amore", "amore"),
    ("paura", "paura"),
    ("paure", "paure"),
    ("trauma", "trauma"),
    ("emozioni", "emozioni"),
    ("sofferenza", "sofferenza"),
    ("libero arbitrio", "libero arbitrio"),
    ("karma", "karma"),
    ("anime gemelle", "anime gemelle"),
    ("atlantide", "Atlantide"),
    ("lemuria", "Lemuria"),
    ("civiltà perdute", "civiltà perdute"),
    ("archeologia", "archeologia"),
    ("misteri", "misteri"),
    ("fenomeni paranormali", "fenomeni paranormali"),
    ("paranormale", "paranormale"),
    ("medianità", "medianità"),
    ("trump", "Trump"),
    ("putin", "Putin"),
    ("usa", "USA"),
    ("russia", "Russia"),
    ("cina", "Cina"),
    ("italia", "Italia"),
    ("europa", "Europa"),
    ("rai", "Rai"),
    ("mediaset", "Mediaset"),
    ("le iene", "Le Iene"),
    ("far west", "Far West"),
    ("italia 1", "Italia 1"),
    ("televisione", "televisione"),
    ("mass media", "mass media"),
    ("youtube", "YouTube"),
    ("social", "social"),
    ("eugenio miccoli", "Eugenio Miccoli"),
    ("red ronnie", "Red Ronnie"),
    ("nicole ciccolo", "Nicole Ciccolo"),
    ("massimo mazzucco", "Massimo Mazzucco"),
    ("antonietta gatti", "Antonietta Gatti"),
    ("ottavio bosco", "Ottavio Bosco"),
    ("clonazione", "clonazione"),
    ("esperimenti", "esperimenti"),
    ("laboratorio", "laboratorio"),
    ("entità", "entità"),
    ("programmazione", "programmazione"),
    ("verita", "verità"),
    ("libro", "libro"),
    ("carcere", "carcere"),
    ("galera", "carcere"),
    ("pericolo", "pericolo"),
    ("legge", "legge"),
    ("parlamento", "Parlamento"),
    ("costituzione", "Costituzione"),
    ("magistratura", "magistratura"),
    ("tribunale", "tribunale"),
    ("processo", "processo"),
    ("giudice", "giudice"),
    ("avvocato", "avvocato"),
    ("politici", "politici"),
    ("politico", "politico"),
    ("partiti", "partiti"),
    ("partito", "partito"),
    ("istituzioni", "istituzioni"),
    ("scuola", "scuola"),
    ("famiglia", "famiglia"),
    ("lavoro", "lavoro"),
    ("soldi", "soldi"),
    ("banche", "banche"),
    ("crisi", "crisi"),
    ("vaccini", "vaccini"),
    ("pandemia", "pandemia"),
    ("5g", "5G"),
    ("scie chimiche", "scie chimiche"),
    ("luna", "Luna"),
    ("marte", "Marte"),
    ("sistema solare", "sistema solare"),
    ("dna", "DNA"),
    ("base militare", "base militare"),
    ("area 51", "Area 51"),
    ("roswell", "Roswell"),
    ("contatto", "contatto"),
    ("messaggi", "messaggi"),
    ("spirito guida", "spirito guida"),
    ("medium", "medium"),
    ("sedute", "sedute"),
    ("paziente", "paziente"),
    ("terapia", "terapia"),
    ("psicologia", "psicologia"),
    ("psichiatria", "psichiatria"),
    ("farmaci", "farmaci"),
    ("depressione", "depressione"),
    ("ansia", "ansia"),
    ("infanzia", "infanzia"),
    ("genitori", "genitori"),
    ("figli", "figli"),
    ("sessualità", "sessualità"),
    ("coppia", "coppia"),
    ("immigrazione", "immigrazione"),
    ("materia", "materia"),
    ("atomo", "atomo"),
    ("particelle", "particelle"),
    ("gravità", "gravità"),
    ("luce", "luce"),
    ("suono", "suono"),
    ("acqua", "acqua"),
    ("campi", "campi"),
    ("magnetismo", "magnetismo"),
    ("elettromagnetismo", "elettromagnetismo"),
    ("radiazioni", "radiazioni"),
    ("fotoni", "fotoni"),
    ("osservatore", "osservatore"),
    ("esperimento", "esperimento"),
    ("doppia fenditura", "doppia fenditura"),
    ("entanglement", "entanglement"),
    ("coerenza", "coerenza"),
    ("inconscio collettivo", "inconscio collettivo"),
    ("archetipi", "archetipi"),
    ("jung", "Jung"),
    ("freud", "Freud"),
    ("torri gemelle", "torri gemelle"),
    ("11 settembre", "11 settembre"),
    ("scrittura", "scrittura"),
    ("papiro", "papiro"),
    ("geroglifici", "geroglifici"),
    ("geroglifico", "geroglifico"),
    ("manoscritti", "manoscritti"),
    ("vangelo", "Vangelo"),
    ("apocalisse", "Apocalisse"),
    ("messia", "Messia"),
    ("profeti", "profeti"),
    ("sacerdoti", "sacerdoti"),
    ("faraone", "faraone"),
    ("tomba", "tomba"),
    ("mummia", "mummia"),
    ("sarcofago", "sarcofago"),
    ("rituale", "rituale"),
    ("rituali", "rituali"),
    ("magia", "magia"),
    ("esoterismo", "esoterismo"),
    ("occulto", "occulto"),
    ("energia libera", "energia libera"),
    ("punto zero", "punto zero"),
    ("antimateria", "antimateria"),
    ("buco nero", "buco nero"),
    ("wormhole", "wormhole"),
    ("viaggio nel tempo", "viaggio nel tempo"),
    ("teletrasporto", "teletrasporto"),
    ("telepatia", "telepatia"),
    ("precognizione", "precognizione"),
    ("chiaroveggenza", "chiaroveggenza"),
    ("sincronicità", "sincronicità"),
    ("destino", "destino"),
    ("probabilità", "probabilità"),
    ("statistica", "statistica"),
    ("matematica", "matematica"),
    ("filosofia", "filosofia"),
    ("plato", "Platone"),
    ("platone", "Platone"),
    ("sant agostino", "Sant'Agostino"),
    ("agostino", "Sant'Agostino"),
    ("cartesio", "Cartesio"),
    ("kant", "Kant"),
    ("einstein", "Einstein"),
    ("newton", "Newton"),
    ("galileo", "Galileo"),
    ("tesla", "Tesla"),
    ("quantum", "quantum"),
    ("olografica", "olografico"),
    ("frequenze", "frequenze"),
    ("dimensionale", "dimensionale"),
    ("iperdimensionale", "iperdimensionale"),
    ("interdimensionale", "interdimensionale"),
    ("matrix", "Matrix"),
    ("meccanica quantistica", "meccanica quantistica"),
    ("principio di indeterminazione", "principio di indeterminazione"),
    ("esperimento di miller", "esperimento di Miller"),
    ("miller", "Miller"),
]

PEOPLE = [
    "Corrado Malanga", "Eugenio Miccoli", "Red Ronnie", "Nicole Ciccolo",
    "Massimo Mazzucco", "Antonietta Gatti", "Ottavio Bosco", "Emanuela Fancelli",
    "Mario Lorenzini", "Salvo Sottile",
]


def norm(text: str) -> str:
    text = (text or "").lower()
    text = unicodedata.normalize("NFKD", text)
    text = "".join(ch for ch in text if not unicodedata.combining(ch))
    text = re.sub(r"[/'’`]", " ", text)
    text = re.sub(r"[^a-z0-9 ]+", " ", text)
    return re.sub(r"\s+", " ", text).strip()


CONCEPT_NORM = [(norm(k), label) for k, label in CONCEPTS]


def clean_text(text: str) -> str:
    text = html.unescape(text or "")
    text = re.sub(r"<[^>]+>", " ", text)
    text = re.sub(r"[\[\(](?:musica|applausi|risate|musica di sottofondo)[\]\)]", " ", text, flags=re.I)
    text = text.replace(">>", " ").replace("»", " ").replace("«", " ").replace("#", " ")
    text = re.sub(r"\s+", " ", text).strip(" -–—,;")
    return text


def sentences(text: str) -> list[str]:
    out = []
    for chunk in re.split(r"(?<=[.!?])\s+", clean_text(text)):
        chunk = chunk.strip(" .,;:—-")
        if len(chunk.split()) >= 2:
            out.append(chunk)
    return out


def word_count(text: str) -> int:
    return len(re.findall(r"[A-Za-zÀ-ÿ0-9']+", text or ""))


APOSTROPHE_FIX = re.compile(r"\b(d|l|dell|nell|all|sull|dall) ([aeiouàèéìòù])", re.I)


def fix_apostrophes(text: str) -> str:
    return APOSTROPHE_FIX.sub(lambda m: m.group(1) + "'" + m.group(2), text or "")


def capitalize(text: str) -> str:
    text = (text or "").strip()
    if not text:
        return text
    return text[0].upper() + text[1:]


def match_concepts(corpus_norm: str) -> list[str]:
    found: list[tuple[int, str]] = []
    for key, label in CONCEPT_NORM:
        if not key:
            continue
        if re.search(r"\b" + re.escape(key) + r"\b", corpus_norm):
            found.append((len(key.split()), label))
    # multi-word first, then alphabetical-stable by first occurrence in corpus
    found.sort(key=lambda x: (-x[0], corpus_norm.find(norm(x[1])) if norm(x[1]) in corpus_norm else 9999, x[1]))
    seen, out = set(), []
    for _, label in found:
        if label.lower() in seen:
            continue
        seen.add(label.lower())
        out.append(label)
    return out


VERB_SUFFIXES = (
    "are", "ere", "ire", "ato", "ata", "ati", "ate", "uto", "uta", "ando", "endo",
    "isco", "isce", "iscono", "avo", "evi", "eva", "evano", "sse", "ssero", "ssi",
    "rei", "remmo", "reste", "ranno", "eremo", "erete", "erono", "iate", "iamo",
    "ono", "ano", "iva", "ivo", "ivi", "ive",
)


def looks_verb(word: str) -> bool:
    if word in ("stato", "dato", "fatto", "detto", "modo", "mondo", "potere", "dovere", "sapere", "avere", "essere"):
        return False
    return any(word.endswith(sfx) for sfx in VERB_SUFFIXES)


def top_words(corpus: str, limit: int = 12, exclude: set[str] | None = None) -> list[str]:
    exclude = exclude or set()
    words = re.findall(r"[A-Za-zÀ-ÿ0-9]{4,}", corpus or "")
    counts: Counter[str] = Counter()
    surface: dict[str, str] = {}
    for w in words:
        lw = w.lower()
        nw = norm(lw)
        if not re.fullmatch(r"[a-z]{4,}", nw):
            continue
        if nw.isdigit() or nw in STOP or nw in GENERIC or nw in exclude or looks_verb(nw):
            continue
        if len(nw) > 16:
            continue
        counts[nw] += 1
        surface.setdefault(nw, lw)
    return [surface[k] for k, _ in counts.most_common(limit)]


def pick_quote(transcript: str, concepts: list[str]) -> str:
    sents = [s for s in sentences(transcript) if word_count(s) >= 4]
    if not sents:
        return ""
    concept_norm = [norm(c) for c in concepts]

    def score(s: str) -> tuple[float, int]:
        ns = norm(s)
        hits = sum(1 for c in concept_norm if c and re.search(r"\b" + re.escape(c) + r"\b", ns))
        wc = word_count(s)
        length_bonus = 1.0 if 8 <= wc <= 40 else 0.2
        return (hits * 2.0 + length_bonus, -abs(wc - 22))

    best = max(sents, key=score)
    best_idx = sents.index(best)
    quote = best
    # append the next sentence when it stays inside a compact quote budget
    if best_idx + 1 < len(sents) and word_count(quote) + word_count(sents[best_idx + 1]) <= 42:
        quote = quote + " " + sents[best_idx + 1]
    return quote.strip(" .\"")


def choose_summary(current: str, payload_summary: str, transcript: str) -> str:
    cur = clean_text(current)
    ps = clean_text(payload_summary)
    if word_count(ps) >= 8:
        cand = ps
    elif word_count(cur) >= 6:
        cand = cur
    else:
        sents = sentences(transcript)
        cand = " ".join(sents[:2]) if sents else cur
    cand = capitalize(cand)
    if cand and not cand.endswith(("…", ".", "!", "?")):
        cand += "…" if len(cand) > 60 else "."
    return cand


def main() -> None:
    snapshot = json.loads((HERE / "analysis-snapshot.json").read_text())
    details = {d["id"]: d for d in json.loads((HERE / "asset_details.json").read_text())}
    payload_meta = json.loads((HERE / "payload_meta.json").read_text())
    video_meta = json.loads((HERE / "video_meta.json").read_text())
    videos = json.loads((HERE / "malanga_videos.json").read_text())["videos"]

    video_of = {}
    for v in videos:
        video_of[v["id"]] = v["id"]

    rows = []
    stats = {"total": 0, "min_words": 10**9, "max_words": 0, "sum_words": 0,
             "under_30": 0, "under_45": 0, "changed_keys": Counter(), "warnings": []}

    for snap in snapshot:
        aid = snap["id"]
        det = details.get(aid) or {}
        meta = det.get("metadata") or {}
        pm = payload_meta.get(aid) or {}
        vid = next((v for v in video_of if aid.startswith(f"yt_{v}_")), "")
        vm = video_meta.get(vid) or {}

        channel = (snap.get("source_channel") or meta.get("source_channel")
                   or pm.get("source_channel") or vm.get("source_channel") or "").strip()
        source_title = (snap.get("source_title") or meta.get("source_title")
                        or pm.get("source_title") or vm.get("source_title") or "").strip()
        title = (snap.get("title") or meta.get("title") or pm.get("name") or "").strip()

        # clip transcript (original READY track, else any READY transcript)
        tracks = [t for t in det.get("text_tracks") or []
                  if t.get("text_kind") == "transcript" and t.get("status") == "READY"]
        tracks.sort(key=lambda t: (not t.get("is_original"), t.get("language_code") or ""))
        transcript = clean_text(tracks[0]["text"] if tracks else "")

        summary = choose_summary(snap.get("summary") or meta.get("summary") or "",
                                 pm.get("summary") or "", transcript)
        topic = title

        corpus = " ".join([topic, summary, pm.get("summary") or "", transcript,
                           " ".join(pm.get("topics") or [])])
        corpus_norm = norm(corpus)
        concepts = match_concepts(corpus_norm)
        concept_members = set()
        for c in concepts:
            for tok in norm(c).split():
                concept_members.add(tok)
        keywords = top_words(corpus, 10, exclude=concept_members)

        # semantic topics: domain concepts first, then content keywords
        topics_out: list[str] = []
        for c in concepts:
            if c.lower() not in [t.lower() for t in topics_out]:
                topics_out.append(c)
        for kw in keywords:
            if len(topics_out) >= 7:
                break
            if kw.lower() not in [t.lower() for t in topics_out] and kw.lower() not in GENERIC:
                topics_out.append(kw)
        topics_out = topics_out[:7]
        if not topics_out:
            topics_out = [topic.lower()] if topic else ["corrado malanga"]

        tags_out: list[str] = []
        for c in concepts[:8]:
            if c.lower() not in tags_out:
                tags_out.append(c.lower())
        for kw in keywords:
            if len(tags_out) >= 14:
                break
            if kw.lower() not in tags_out and kw.lower() not in GENERIC:
                tags_out.append(kw.lower())
        tags_out = tags_out[:14]
        if not tags_out:
            tags_out = ["corrado malanga"]

        # named people that the clip text actually mentions (plus the subject)
        clip_norm = norm(" ".join([topic, summary, transcript]))
        people: list[str] = ["Corrado Malanga"]
        for p in list(pm.get("mentioned_people") or []) + list(meta.get("mentioned_people") or []) + PEOPLE:
            if p and p not in people and norm(p) and norm(p) in clip_norm:
                people.append(p)
        people = people[:6]

        quote = pick_quote(transcript, topics_out)
        if not quote:
            quote = summary.rstrip("…") if summary else topic

        # ── compose the dense vector_description ───────────────────────────
        focus = ", ".join(topics_out[:3]) if topics_out else "coscienza e i suoi studi"
        attribution = (
            f'In questo video del canale YouTube {channel} («{source_title}»), dedicato a Corrado Malanga, si parla di {focus}.'
            if source_title and channel else
            (f'Clip dal video YouTube «{source_title}», dedicato a Corrado Malanga: si parla di {focus}.' if source_title else
             (f'Clip dal canale YouTube {channel}: si parla di {focus}.' if channel else f'Clip pubblicata su YouTube su Corrado Malanga: si parla di {focus}.'))
        )
        summary = fix_apostrophes(summary)
        quote = fix_apostrophes(quote)
        other_people = [p for p in people if p != "Corrado Malanga"]
        summary_part = summary if summary else ""
        quote_part = f"Nel segmento si dice: «{quote}»." if quote else ""
        keyword_part = f"Temi e parole chiave: {', '.join(tags_out)}." if tags_out else ""
        people_part = "Soggetto: Corrado Malanga." + (
            f" Persone nominate: {', '.join(other_people)}." if other_people else "")

        parts = [attribution, summary_part, quote_part, keyword_part, people_part]
        desc = " ".join(p for p in parts if p)
        desc = re.sub(r"\s+", " ", desc).strip()

        context = ("La clip è tratta da un intervento pubblico di Corrado Malanga, ricercatore e "
                    "divulgatore italiano noto per gli studi su coscienza, ipnosi regressiva e "
                    "presunti rapimenti alieni.")
        if word_count(desc) < 32:
            desc = desc + " " + context
        while word_count(desc) < 30:
            desc = desc + " " + context
        # keep the description inside the canonical 1000-char description budget
        if len(desc) > 950 and summary_part:
            short = " ".join(summary_part.split()[:16]).rstrip(".:,)…") + "…"
            desc = desc.replace(summary_part, short)
        if len(desc) > 950 and quote_part:
            short_q = " ".join(quote.split()[:24]).rstrip(".:,)…") + "…"
            desc = desc.replace(quote_part, f"Nel segmento si dice: «{short_q}».")
        if len(desc) > 950 and keyword_part:
            desc = desc.replace(keyword_part, f"Temi e parole chiave: {', '.join(tags_out[:8])}.")
        if len(desc) > 1000:
            desc = desc[:995].rsplit(" ", 1)[0].rstrip(" ,;:") + "…"
        wc = word_count(desc)
        if wc < 30:
            desc = desc + " " + context
            wc = word_count(desc)

        patch_meta = {
            "description": desc,
            "vector_description": desc,
            "topics": topics_out,
            "tags": tags_out,
            "summary": summary,
            "source_title": source_title,
            "source_channel": channel,
        }
        if people:
            patch_meta["mentioned_people"] = people
        cur_speakers = meta.get("speakers") or pm.get("speakers") or []
        if cur_speakers:
            patch_meta["speakers"] = cur_speakers

        rows.append({"asset_id": aid, "metadata": patch_meta, "tags": tags_out})
        stats["total"] += 1
        stats["min_words"] = min(stats["min_words"], wc)
        stats["max_words"] = max(stats["max_words"], wc)
        stats["sum_words"] += wc
        if wc < 30:
            stats["under_30"] += 1
        if wc < 45:
            stats["under_45"] += 1
        for k in patch_meta:
            stats["changed_keys"][k] += 1
        if not transcript:
            stats["warnings"].append({"asset_id": aid, "warning": "no_transcript"})
        if not channel:
            stats["warnings"].append({"asset_id": aid, "warning": "no_channel"})

    manifest = {"schema_version": 1, "job": "malanga_vector_enrich_20261222", "rows": rows}
    (HERE / "enrichment-manifest.json").write_text(json.dumps(manifest, ensure_ascii=False) + "\n")
    stats["avg_words"] = round(stats["sum_words"] / max(1, stats["total"]), 1)
    stats["changed_keys"] = dict(stats["changed_keys"])
    (HERE / "enrichment-dryrun-stats.json").write_text(json.dumps(stats, ensure_ascii=False, indent=1))
    print(json.dumps({k: v for k, v in stats.items() if k not in ("warnings",)}, indent=1))
    print("warnings:", len(stats["warnings"]))
    for r in rows[:3]:
        print("\n---", r["asset_id"])
        print(r["metadata"]["vector_description"])
        print("topics:", r["metadata"]["topics"])
        print("tags:", r["metadata"]["tags"])


if __name__ == "__main__":
    main()
