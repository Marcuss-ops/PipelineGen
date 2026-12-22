#!/usr/bin/env python3
"""Build the Garlasco / Chiara Poggi clip enrichment manifest.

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

GENERIC |= set("""
subito nostro nostra nostri vostro vostra davanti trova solito riferimento quant convince
bentornati bentornato diretta signori amici cari ascoltatori spettatori
poi dopo prima adesso oggi ieri domani qui qua dove come quando
perche perche' quindi allora ecco beh praticamente
""".split())

# Curated Garlasco / Chiara Poggi domain concepts (normalized phrase -> display label).
CONCEPTS: list[tuple[str, str]] = [
    ("garlasco", "Garlasco"),
    ("chiara poggi", "Chiara Poggi"),
    ("alberto stasi", "Alberto Stasi"),
    ("andrea sempio", "Andrea Sempio"),
    ("marco poggi", "Marco Poggi"),
    ("giuseppe poggi", "Giuseppe Poggi"),
    ("stasi", "Stasi"),
    ("sempio", "Sempio"),
    ("poggi", "Poggi"),
    ("via pascoli", "via Pascoli"),
    ("delitto di garlasco", "delitto di Garlasco"),
    ("omicidio di garlasco", "omicidio di Garlasco"),
    ("caso garlasco", "caso Garlasco"),
    ("inchiesta garlasco", "inchiesta Garlasco"),
    ("delitto", "delitto"),
    ("omicidio", "omicidio"),
    ("assassinio", "assassinio"),
    ("vittima", "vittima"),
    ("cadavere", "cadavere"),
    ("morte di chiara", "morte di Chiara"),
    ("indagine", "indagine"),
    ("indagini", "indagini"),
    ("inchiesta", "inchiesta"),
    ("inchieste", "inchieste"),
    ("procura", "Procura"),
    ("procura di pavia", "Procura di Pavia"),
    ("procura di milano", "Procura di Milano"),
    ("pubblico ministero", "pubblico ministero"),
    ("pm", "PM"),
    ("magistrato", "magistrato"),
    ("magistratura", "magistratura"),
    ("gip", "GIP"),
    ("gup", "GUP"),
    ("giudice", "giudice"),
    ("corte d assise", "Corte d'Assise"),
    ("corte d appello", "Corte d'appello"),
    ("corte di cassazione", "Corte di Cassazione"),
    ("cassazione", "Cassazione"),
    ("tribunale", "tribunale"),
    ("tribunale di vigevano", "Tribunale di Vigevano"),
    ("tribunale di pavia", "Tribunale di Pavia"),
    ("processo", "processo"),
    ("dibattimento", "dibattimento"),
    ("udienza", "udienza"),
    ("sentenza", "sentenza"),
    ("condanna", "condanna"),
    ("ergastolo", "ergastolo"),
    ("assoluzione", "assoluzione"),
    ("appello", "appello"),
    ("revisione", "revisione"),
    ("ricorso", "ricorso"),
    ("archiviazione", "archiviazione"),
    ("prescrizione", "prescrizione"),
    ("presunzione di innocenza", "presunzione di innocenza"),
    ("indagato", "indagato"),
    ("indagati", "indagati"),
    ("imputato", "imputato"),
    ("imputati", "imputati"),
    ("testimone", "testimone"),
    ("testimoni", "testimoni"),
    ("testimonianza", "testimonianza"),
    ("deposizione", "deposizione"),
    ("interrogatorio", "interrogatorio"),
    ("verbale", "verbale"),
    ("verbali", "verbali"),
    ("alibi", "alibi"),
    ("movente", "movente"),
    ("depistaggio", "depistaggio"),
    ("false piste", "false piste"),
    ("pista", "pista"),
    ("sospetto", "sospetto"),
    ("sospetti", "sospetti"),
    ("accusa", "accusa"),
    ("accuse", "accuse"),
    ("difesa", "difesa"),
    ("avvocato", "avvocato"),
    ("avvocati", "avvocati"),
    ("legale", "legale"),
    ("perizia", "perizia"),
    ("perito", "perito"),
    ("periti", "periti"),
    ("consulenza", "consulenza"),
    ("consulente", "consulente"),
    ("consulente tecnico", "consulente tecnico"),
    ("ctp", "CTP"),
    ("ris", "RIS"),
    ("carabinieri", "Carabinieri"),
    ("polizia", "polizia"),
    ("polizia scientifica", "polizia scientifica"),
    ("sopralluogo", "sopralluogo"),
    ("scena del crimine", "scena del crimine"),
    ("autopsia", "autopsia"),
    ("medico legale", "medico legale"),
    ("prova", "prova"),
    ("prove", "prove"),
    ("reato", "reato"),
    ("reati", "reati"),
    ("dna", "DNA"),
    ("impronte digitali", "impronte digitali"),
    ("impronta digitale", "impronta digitale"),
    ("impronte", "impronte"),
    ("impronta", "impronta"),
    ("impronta di scarpa", "impronta di scarpa"),
    ("scarpa", "scarpa"),
    ("scarpe", "scarpe"),
    ("calco", "calco"),
    ("orma", "orma"),
    ("tracce", "tracce"),
    ("traccia", "traccia"),
    ("repertamento", "repertamento"),
    ("reperti", "reperti"),
    ("reperto", "reperto"),
    ("laboratorio", "laboratorio"),
    ("analisi", "analisi"),
    ("comparazione", "comparazione"),
    ("campionamento", "campionamento"),
    ("genetica", "genetica"),
    ("genetico", "genetico"),
    ("biologico", "biologico"),
    ("impronta genetica", "impronta genetica"),
    ("profilo genetico", "profilo genetico"),
    ("esame", "esame"),
    ("esami", "esami"),
    ("esperto", "esperto"),
    ("esperti", "esperti"),
    ("porta a soffietto", "porta a soffietto"),
    ("luminol", "Luminol"),
    ("luce forense", "luce forense"),
    ("intercettazioni", "intercettazioni"),
    ("intercettazione", "intercettazione"),
    ("telefonata", "telefonata"),
    ("telefonate", "telefonate"),
    ("chiamata", "chiamata"),
    ("chiamate", "chiamate"),
    ("cellulare", "cellulare"),
    ("telefono", "telefono"),
    ("telefoni", "telefoni"),
    ("messaggi", "messaggi"),
    ("sms", "SMS"),
    ("whatsapp", "WhatsApp"),
    ("chat", "chat"),
    ("telecamera", "telecamera"),
    ("telecamere", "telecamere"),
    ("videosorveglianza", "videosorveglianza"),
    ("bugie", "bugie"),
    ("menzogne", "menzogne"),
    ("manipolazione", "manipolazione"),
    ("manipolazioni", "manipolazioni"),
    ("mass media", "mass media"),
    ("televisione", "televisione"),
    ("tv", "TV"),
    ("giornalismo", "giornalismo"),
    ("giornalista", "giornalista"),
    ("giornalisti", "giornalisti"),
    ("cronaca", "cronaca"),
    ("cronaca nera", "cronaca nera"),
    ("true crime", "true crime"),
    ("podcast", "podcast"),
    ("documentario", "documentario"),
    ("inchiesta giornalistica", "inchiesta giornalistica"),
    ("social", "social"),
    ("youtube", "YouTube"),
    ("diretta", "diretta"),
    ("registrazione", "registrazione"),
    ("registrazioni", "registrazioni"),
    ("audio", "audio"),
    ("fuori onda", "fuori onda"),
    ("filmato", "filmato"),
    ("filmati", "filmati"),
    ("immagini", "immagini"),
    ("intervista", "intervista"),
    ("interviste", "interviste"),
    ("dichiarazione", "dichiarazione"),
    ("dichiarazioni", "dichiarazioni"),
    ("scoop", "scoop"),
    ("rivelazione", "rivelazione"),
    ("rivelazioni", "rivelazioni"),
    ("verita", "verità"),
    ("giustizia", "giustizia"),
    ("processo mediatico", "processo mediatico"),
    ("processo di piazza", "processo di piazza"),
    ("opinione pubblica", "opinione pubblica"),
    ("pregiudizio", "pregiudizio"),
    ("colpevole", "colpevole"),
    ("colpevolezza", "colpevolezza"),
    ("innocente", "innocente"),
    ("innocenza", "innocenza"),
    ("errore giudiziario", "errore giudiziario"),
    ("risarcimento", "risarcimento"),
    ("libertà", "libertà"),
    ("carcere", "carcere"),
    ("detenzione", "detenzione"),
    ("domiciliari", "domiciliari"),
    ("arresto", "arresto"),
    ("arresti", "arresti"),
    ("misura cautelare", "misura cautelare"),
    ("custodia cautelare", "custodia cautelare"),
    ("pavia", "Pavia"),
    ("vigevano", "Vigevano"),
    ("milano", "Milano"),
    ("lombardia", "Lombardia"),
    ("roma", "Roma"),
    ("brescia", "Brescia"),
    ("bocconi", "Bocconi"),
    ("luciano garofano", "Luciano Garofano"),
    ("garofano", "Garofano"),
    ("marzio capra", "Marzio Capra"),
    ("fabrizio corona", "Fabrizio Corona"),
    ("paola cappa", "Paola Cappa"),
    ("marco muschitta", "Marco Muschitta"),
    ("roberto lovati", "Roberto Lovati"),
    ("lovati", "Lovati"),
    ("saviano", "Saviano"),
    ("roberta bruzzone", "Roberta Bruzzone"),
    ("marco travaglio", "Marco Travaglio"),
    ("travaglio", "Travaglio"),
    ("hoara borselli", "Hoara Borselli"),
    ("nicola porro", "Nicola Porro"),
    ("andrea corda", "Andrea Corda"),
    ("de stefano", "De Stefano"),
    ("falsissimo", "FALSISSIMO"),
    ("bugalalla", "Bugalalla"),
    ("salotto giallo", "Salotto Giallo"),
    ("le iene", "Le Iene"),
    ("storie italiane", "Storie Italiane"),
    ("ore 14", "Ore 14"),
    ("lo stato delle cose", "Lo stato delle cose"),
    ("la zia in giallo", "La Zia in Giallo"),
    ("rai", "Rai"),
    ("mediaset", "Mediaset"),
    ("la7", "La7"),
    ("nove", "NOVE"),
    ("tag24", "Tag24"),
    ("fanpage", "Fanpage.it"),
    ("il fatto quotidiano", "Il Fatto Quotidiano"),
    ("il mattino", "Il Mattino"),
    ("la repubblica", "la Repubblica"),
    ("la stampa", "La Stampa"),
]

PEOPLE = [
    "Chiara Poggi", "Alberto Stasi", "Andrea Sempio", "Marco Poggi", "Giuseppe Poggi",
    "Luciano Garofano", "Marzio Capra", "Fabrizio Corona", "Paola Cappa",
    "Marco Muschitta", "Roberto Lovati", "Roberta Bruzzone", "Marco Travaglio",
    "Hoara Borselli", "Nicola Porro", "Andrea Corda", "De Stefano",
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


def _informative_score(s: str) -> float:
    words = re.findall(r"[A-Za-zÀ-ÿ0-9']+", s)
    content = 0
    for w in words:
        nw = norm(w)
        if len(nw) < 4 or nw in STOP or nw in GENERIC or looks_verb(nw):
            continue
        content += 1
    wc = len(words)
    length_bonus = 2.0 if 8 <= wc <= 35 else (0.5 if wc < 8 else 0.0)
    return content + length_bonus


BAD_START = re.compile(
    r"^(bentornat\w*|buongiorn\w*|buonasera|benvenut\w*|ciao|salve|allora|ecco|s[iì]|no|ok|va bene|perfetto|"
    r"grazie|prego)\b", re.I)


def strip_greeting(text: str) -> str:
    parts = sentences(text)
    if not parts:
        return text
    while parts and BAD_START.match(parts[0]):
        parts.pop(0)
    return " ".join(parts) if parts else text


def choose_summary(current: str, payload_summary: str, transcript: str) -> str:
    cur = clean_text(current)
    ps = clean_text(payload_summary)
    cur = strip_greeting(cur) if cur else cur
    ps = strip_greeting(ps) if ps else ps
    if word_count(ps) >= 8:
        cand = ps
    elif word_count(cur) >= 6:
        cand = cur
    else:
        sents = [x for x in sentences(transcript) if word_count(x) >= 4]
        good = [x for x in sents if not BAD_START.match(x)] or sents
        if not good:
            cand = cur or transcript[:180]
        else:
            best = max(good, key=_informative_score)
            bi = good.index(best)
            cand = best
            if bi + 1 < len(good) and word_count(cand) + word_count(good[bi + 1]) <= 42:
                cand = cand + " " + good[bi + 1]
    cand = capitalize(cand)
    if cand and not cand.endswith(("…", ".", "!", "?")):
        cand += "…" if len(cand) > 60 else "."
    return cand


def main() -> None:
    snapshot = json.loads((HERE / "analysis-snapshot.json").read_text())
    details = {d["id"]: d for d in json.loads((HERE / "asset_details.json").read_text())}
    payload_meta = json.loads((HERE / "payload_meta.json").read_text())
    video_meta = json.loads((HERE / "video_meta.json").read_text())
    videos = json.loads((HERE / "garlasco_videos.json").read_text())["videos"]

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
            topics_out = [topic.lower()] if topic else ["garlasco"]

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
            tags_out = ["garlasco"]

        # named people that the clip text actually mentions (plus the subject)
        clip_norm = norm(" ".join([topic, summary, transcript]))
        people: list[str] = ["Chiara Poggi"]
        for p in list(pm.get("mentioned_people") or []) + list(meta.get("mentioned_people") or []) + PEOPLE:
            if p and p not in people and norm(p) and norm(p) in clip_norm:
                people.append(p)
        people = people[:6]

        quote = pick_quote(transcript, topics_out)

        # ── compose the dense vector_description ───────────────────────────
        focus = ", ".join(topics_out[:3]) if topics_out else "il delitto di Garlasco e il caso di Chiara Poggi"
        broadcaster = ""
        ch_low = channel.lower()
        if any(k in ch_low for k in ("rai", "tg1", "rainews")):
            broadcaster = "Rai"
        elif "la7" in ch_low:
            broadcaster = "La7"
        elif any(k in ch_low for k in ("mediaset", "tgcom24", "canale 5", "italia 1", "rete 4")):
            broadcaster = "Mediaset"
        elif "nove" in ch_low or ch_low == "nove":
            broadcaster = "NOVE"
        def _attribution() -> str:
            if broadcaster and channel and source_title:
                return (f"In questo video dell'emittente televisiva {broadcaster} (canale YouTube {channel}, "
                        f"«{source_title}»), dedicato al caso Garlasco e all'omicidio di Chiara Poggi, "
                        f"si parla di {focus}.")
            if channel and source_title:
                return (f"In questo video del canale YouTube {channel} («{source_title}»), "
                        f"dedicato al caso Garlasco e all'omicidio di Chiara Poggi, si parla di {focus}.")
            if channel:
                return (f"In questo video del canale YouTube {channel}, "
                        f"dedicato al caso Garlasco e all'omicidio di Chiara Poggi, si parla di {focus}.")
            if source_title:
                return (f"Clip dal video YouTube «{source_title}», dedicata al caso Garlasco e "
                        f"all'omicidio di Chiara Poggi: si parla di {focus}.")
            return ("Clip tratta da un video pubblicato su YouTube e oggi non più disponibile, "
                    f"dedicata al caso Garlasco e all'omicidio di Chiara Poggi: si parla di {focus}.")
        attribution = _attribution()
        summary = fix_apostrophes(summary)
        quote = fix_apostrophes(quote)
        other_people = [p for p in people if p != "Corrado Malanga"]
        summary_part = summary if summary else ""
        # Never present a title/summary as a spoken quote: without a transcript
        # the description says explicitly that the title is the only cue.
        quote_part = (f"Nel segmento si dice: «{quote}»." if quote else
                      f"Il segmento è presentato con il titolo «{topic}», che sintetizza il contenuto della clip.")
        keyword_part = f"Temi e parole chiave: {', '.join(tags_out)}." if tags_out else ""
        people_part = "Soggetto: delitto di Garlasco, omicidio di Chiara Poggi." + (
            f" Persone nominate: {', '.join(other_people)}." if other_people else "")

        parts = [attribution, summary_part, quote_part, keyword_part, people_part]
        desc = " ".join(p for p in parts if p)
        desc = re.sub(r"\s+", " ", desc).strip()

        context = ("La clip è tratta da un contenuto giornalistico o televisivo dedicato al caso di "
                    "Chiara Poggi, il delitto di Garlasco avvenuto nel 2007 in provincia di Pavia.")
        if word_count(desc) < 32:
            desc = desc + " " + context
        while word_count(desc) < 30:
            desc = desc + " " + context
        # keep the description inside the canonical 1000-char description budget
        if len(desc) > 950 and summary_part:
            short = " ".join(summary_part.split()[:16]).rstrip(".:,)…") + "…"
            desc = desc.replace(summary_part, short)
        if len(desc) > 950 and quote and quote_part:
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

    manifest = {"schema_version": 1, "job": "bugalalla_garlasco_latest2_enrich_20261222", "rows": rows}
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
