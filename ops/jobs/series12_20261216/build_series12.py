#!/usr/bin/env python3
"""Generate 12 longform payloads (35-50m) across 4 themes (3 each):
1. Paolo Crepet / Milano / Riccardo Argento (3)
2. Umberto Galimberti (3)
3. Alessandro Orsini (3)
4. Ilary Blasi & Francesco Totti (3)
All with light alternating effects, distinct subtitle plates, and indexed chill BGM.
"""

import copy
import json
import random
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parent
V13_PATH = ROOT.parent / "garlasco_serie10_20261214" / "payloads" / "garlasco-ep01-metodo-garofano-ris-v13-20261215.generate.json"
SCRATCH_DIR = Path("/home/pierone/.gemini/antigravity-cli/brain/9196c2d7-2189-46f0-8643-f4722f6cb08c/scratch")
PAYLOADS_DIR = ROOT / "payloads"

TARGET_CLIP_AUDIO_MS = 1_560_000  # 26.0 min (> 25 min CLIP_AUDIO_BUDGET_SHORTFALL)
MIN_BODY_PAIRS = 21  # 5 intro + 21 body = 26 original clip placements (>= 25)
MAX_BODY_PAIRS = 46  # 5 intro + 46*2 + 1 epilogue = 98 <= 100 (max_segments_cap)

BGM_TRACKS = [
    ("1OmVstjygP2SsX7748ylyzGDdmYxcrE8C", "Chill Beat 2"),
    ("1fi2huRNuHFzNyvie8SajoZMdw27wl5ke", "Chilll Beat"),
]

STYLES = [
    {
        "plate_color": "#C3132B",
        "plate_opacity": 0.59,
        "stroke_color": "#000000",
        "effects": [{"type": "chromatic_aberration", "amount": 2}],
    },
    {
        "plate_color": "#D99B00",
        "plate_opacity": 0.69,
        "stroke_color": "#000000",
        "effects": [
            {"type": "bloom", "radius": 14, "intensity": 0.35, "threshold": 0.85},
            {"type": "chromatic_aberration", "amount": 2},
        ],
    },
    {
        "plate_color": "#E65100",
        "plate_opacity": 0.66,
        "stroke_color": "#000000",
        "effects": [
            {"type": "scanlines", "amount": 0.10, "wavelength": 0.018},
            {"type": "chromatic_aberration", "amount": 2},
        ],
    },
    {
        "plate_color": "#111111",
        "plate_opacity": 0.73,
        "stroke_color": "#C3132B",
        "effects": [
            {"type": "glitch", "amount": 0.25},
            {"type": "bloom", "radius": 12, "intensity": 0.35, "threshold": 0.85},
        ],
    },
    {
        "plate_color": "#1D4ED8",
        "plate_opacity": 0.66,
        "stroke_color": "#000000",
        "effects": [
            {"type": "bloom", "radius": 14, "intensity": 0.35, "threshold": 0.85},
            {"type": "scanlines", "amount": 0.10, "wavelength": 0.020},
        ],
    },
    {
        "plate_color": "#0F766E",
        "plate_opacity": 0.66,
        "stroke_color": "#000000",
        "effects": [
            {"type": "glitch", "amount": 0.25},
            {"type": "scanlines", "amount": 0.10, "wavelength": 0.018},
        ],
    },
]

BAD_ASSET_IDS = {
    "16tAeQBHv6SIWEpx1H4XqX-84szfWT4jv",
    "1gtl92f77IURJOq8HyjdEQxOWxfkddCS-",
    "15HKP_cps9nI219235KdGsTT3TzmtkTt3",
}

BAD_PREFIXES = (
    "yt_gM_7UnW1YZw_",
    "yt_q4Ay_5XzM7g_",
    "yt_biUbxGn8FEA_",
    "yt_xXXSY3P9DEE_",
    "yt_rvXDnJoCgn4_",
    "yt_HHf3cejWd4A_",
    "yt_o7RqneY0p7Y_259_294_v1",
)

GROUPS = {
    "crepet": {
        "catalogs": ["crepet", "milano", "riccardo"],
        "stock_folder_id": "19iZzC393RVVm7Mtcg2rBL7J_SEh4yVn2",
        "tone": "Riflessivo, lucido, diretto e critico sul disagio giovanile e i fatti di Milano.",
        "style": "Longform italiano 35–50 minuti: Paolo Crepet, i fatti di Milano e Riccardo Argento, raccordi brevi e epilogo finale.",
        "cap_templates": [
            "Ascolta con attenzione questo passaggio su {clue}: è uno dei punti che aiutano a leggere quanto accaduto a Milano.",
            "Qui l'analisi di Paolo Crepet si incrocia direttamente con {clue}: osserva cosa emerge dietro la cronaca di questi giorni.",
            "In questa sequenza il discorso si sposta su {clue}, mettendo a fuoco il nodo educativo e sociale di questa vicenda.",
            "Prima della prossima clip tieni a mente questo snodo su {clue}: ogni dettaglio si collega con quello che vedrai tra poco.",
            "Questo estratto affronta senza filtri {clue}: è il passaggio che spiega perché la vicenda continua a far discutere.",
        ],
        "episodes": [
            {
                "slug": "crepet-01-reagisce-riccardo-argento",
                "title": "Paolo Crepet Reagisce Ai Nuovi Video Di Riccardo Argento",
                "keywords": ["crepet", "riccardo", "milano", "violenza", "social", "giovanile", "coltellata"],
                "topic": "Le parole di Paolo Crepet sul disagio giovanile, la dipendenza dagli schermi e i nuovi video su quanto accaduto a Milano e a Riccardo Argento.",
                "epilogue_base": (
                    "Quando si mettono uno accanto all'altro i passaggi di Paolo Crepet e le immagini che arrivano da Milano, il filo rosso diventa impossibile da ignorare. "
                    "Non si tratta soltanto di un singolo episodio di cronaca, né di una reazione isolata da archiviare in quarantotto ore. "
                    "È il risultato di un vuoto costruito giorno dopo giorno, fatto di adulti assenti, di schermi che sostituiscono il dialogo e di una rabbia che non trova più argini. "
                    "Crepet lo ripete da tempo: quando una generazione cresce senza limiti, senza ascolto e immersa in una competizione permanente sui social, l'esplosione in piazza o per strada smette di essere un'eccezione. "
                    "I video su Riccardo Argento e sulle tensioni milanesi mostrano esattamente questo corto circuito: da una parte la spettacolarizzazione immediata, dall'altra la sorpresa tardiva di chi non ha voluto vedere i segnali. "
                    "Non basta indignarsi dopo che i fatti sono già avvenuti, né limitarsi a cercare il colpevole più comodo per chiudere il dibattito televisivo della sera. "
                    "Serve il coraggio di guardare dentro le famiglie, nelle scuole e nel modo in cui stiamo lasciando i ragazzi soli davanti a modelli tossici. "
                    "Finché continueremo a scambiare la provocazione per libertà e l'indifferenza per modernità, continueremo a commentare le stesse tragedie con le stesse parole di circostanza."
                ),
            },
            {
                "slug": "crepet-02-milano-quello-che-non-vogliono-vedere",
                "title": "Paolo Crepet Sulla Notte Di Milano: Quello Che I Genitori Non Vogliono Vedere",
                "keywords": ["milano", "genitori", "dodicenni", "undicenne", "piazza", "vetrine", "ribellismo"],
                "topic": "Le proteste e gli scontri a Milano tra giovanissimi, la responsabilità delle famiglie e la lettura di Paolo Crepet.",
                "epilogue_base": (
                    "Le immagini delle strade di Milano e dei giovanissimi coinvolti negli scontri lasciano addosso una domanda scomoda che riguarda tutti, non soltanto chi era in piazza. "
                    "Come è possibile arrivare a vedere ragazzi di undici o dodici anni mobilitati via social per trasformare la protesta in devastazione? "
                    "Paolo Crepet indica da anni il punto cieco di questa società: genitori che vogliono essere amici invece che guide, regole negoziate all'infinito e nessuna educazione al limite. "
                    "Quando manca una cornice educativa solida, il branco digitale diventa la nuova famiglia e la visibilità immediata diventa l'unica misura del valore personale. "
                    "In quel vuoto si infilano sia il ribellismo sterile sia la violenza gratuita che poi esplode nei quartieri della città. "
                    "Punire il singolo gesto serve a ristabilire un principio minimo di realtà, ma non cura la radice del problema se attorno tutto resta identico. "
                    "Occorre tornare a dire dei no chiari, a togliere i ragazzi dall'ipnosi continua dello smartphone e a restituire loro un futuro credibile fuori dagli schermi. "
                    "Altrimenti la prossima notte di tensione sarà soltanto la replica annunciata di ciò che abbiamo già visto."
                ),
            },
            {
                "slug": "crepet-03-milano-riccardo-silenzio-social",
                "title": "Milano, Riccardo Argento E Il Silenzio Dei Social: L'Analisi Di Paolo Crepet",
                "keywords": ["riccardo", "milano", "social", "asociale", "adulti", "smartphone", "società"],
                "topic": "Il rapporto tra social media, solitudine urbana e violenza giovanile tra l'analisi di Crepet e i fatti di Milano.",
                "epilogue_base": (
                    "C'è un paradosso evidente in tutta questa storia: non siamo mai stati così connessi eppure non siamo mai stati così soli nel gestire il dolore e la rabbia. "
                    "Lo spiega bene Paolo Crepet quando definisce i social un luogo profondamente asociale, capace di mettere insieme migliaia di reazioni ma incapace di costruire un legame reale. "
                    "Attorno a Riccardo Argento e alle tensioni esplose a Milano si è mosso lo stesso copione: prima il rumore assordante dei commenti, poi la ricerca veloce di un nuovo argomento su cui spostare l'attenzione. "
                    "Ma ciò che resta sul terreno, nelle città e nelle famiglie, non sparisce quando cala l'algoritmo. "
                    "Se gli adulti per primi vivono incollati a uno schermo, diventa impossibile chiedere ai più giovani di avere misura, pazienza e rispetto per la vita propria e altrui. "
                    "Ricostruire un tessuto umano significa accettare la fatica dell'ascolto, della presenza fisica e della responsabilità quotidiana. "
                    "È la sfida meno spettacolare di tutte, ma è l'unica che può cambiare davvero la direzione presa dalle nostre città."
                ),
            },
        ],
    },
    "galimberti": {
        "catalogs": ["galimberti"],
        "stock_folder_id": "1JFriKTZ5q6s7rbs23DIMAuxx_LRoZGwN",
        "tone": "Filosofico, incisivo, profondo e lucido sulle relazioni umane.",
        "style": "Longform italiano 35–50 minuti su Umberto Galimberti: amore, desiderio, crisi dei legami e società contemporanea, raccordi brevi e epilogo finale.",
        "cap_templates": [
            "Ascolta con attenzione questo passaggio di Umberto Galimberti su {clue}: tocca una ferita che molti preferiscono non nominare.",
            "Qui Galimberti va dritto al cuore del discorso su {clue}: poche parole ma capaci di ribaltare il luogo comune.",
            "In questa sequenza la riflessione si sposta su {clue}, mostrando cosa accade quando smettiamo di ascoltare il corpo e il desiderio.",
            "Prima della prossima clip tieni a mente questo snodo su {clue}: è la chiave per capire tutto il ragionamento successivo.",
            "Questo estratto affronta senza sconti {clue}: è il momento in cui l'analisi filosofica incontra la vita quotidiana di tutti noi.",
        ],
        "episodes": [
            {
                "slug": "galimberti-01-perche-non-sappiamo-piu-amare",
                "title": "Umberto Galimberti: Perché Oggi Non Sappiamo Più Amare Davvero",
                "keywords": ["amore", "desiderio", "corpo", "relazione", "coppia", "emozioni", "giovani"],
                "topic": "Le riflessioni di Umberto Galimberti sull'amore, la fragilità emotiva e la difficoltà contemporanea di costruire legami autentici.",
                "epilogue_base": (
                    "Quando ascolti Umberto Galimberti parlare d'amore, ti accorgi subito che non sta offrendo formule consolatorie, ma sta togliendo gli alibi. "
                    "Oggi confondiamo continuamente il bisogno di compagnia con la capacità di amare, e scambiamo l'abitudine o il possesso per un sentimento vivo. "
                    "Ma l'amore autentico chiede qualcosa che la nostra cultura frettolosa sopporta sempre meno: il tempo lento, l'esposizione al rischio e il riconoscimento dell'altro nella sua alterità. "
                    "Se cerchi nell'altra persona soltanto uno specchio che confermi le tue sicurezze o riempia i tuoi vuoti, il legame si spezza appena arriva la prima vera fatica. "
                    "Galimberti ricorda che il desiderio non si comanda e non si programma come un'agenda: nasce dove c'è mistero, distanza rispettata e ascolto reale. "
                    "Ricominciare ad amare davvero significa prima di tutto educare il nostro sguardo a non consumare le persone come se fossero oggetti sostituibili."
                ),
            },
            {
                "slug": "galimberti-02-crisi-del-desiderio-tradimento",
                "title": "Crisi Del Desiderio E Tradimento: La Spiegazione Di Umberto Galimberti",
                "keywords": ["tradimento", "tradisce", "desiderio", "crisi", "uomini", "donne", "bacio"],
                "topic": "Perché nasce il tradimento, cosa succede quando il desiderio si spegne e come Galimberti legge la crisi delle coppie moderne.",
                "epilogue_base": (
                    "Il tradimento, nella lettura di Umberto Galimberti, raramente è soltanto un incidente morale da giudicare con superficialità. "
                    "Spesso è il sintomo rumoroso di un desiderio che nella coppia si era spento molto tempo prima, soffocato dal silenzio, dalla routine o dalla paura di dirsi la verità. "
                    "Quando il corpo smette di parlare e la relazione diventa pura amministrazione domestica, la vita cerca comunque una fessura da cui tornare a respirare. "
                    "Questo non assolve le bugie né cancella il dolore di chi subisce una rottura, ma costringe a guardare più in profondità di un semplice pettegolezzo. "
                    "Chiedersi perché si tradisce significa chiedersi che cosa abbiamo smesso di coltivare quando davamo l'altro per scontato. "
                    "Solo chi accetta questa domanda scomoda può capire se un legame ha ancora linfa vitale oppure se sta sopravvivendo soltanto per inerzia."
                ),
            },
            {
                "slug": "galimberti-03-vuoto-emotivo-plastica-fredda",
                "title": "Galimberti Sul Vuoto Emotivo: Quando I Legami Diventano Di Plastica",
                "keywords": ["plastica", "fredda", "toccare", "vuoto", "tecnologia", "nichilismo", "senso"],
                "topic": "Il disagio emotivo, la freddezza dei rapporti mediati e la perdita di senso descritti da Umberto Galimberti.",
                "epilogue_base": (
                    "C'è un'immagine potente nelle parole di Galimberti: quella di un mondo che diventa di plastica fredda, dove ci si sfiora poco e ci si protegge troppo. "
                    "Circondati da strumenti velocissimi che promettono di avvicinarci, finiamo spesso per anestetizzare la sensibilità pur di non soffrire. "
                    "Ma un'esistenza protetta da ogni ferita è anche un'esistenza che non vibra più, incapace di stupirsi e di provare gioia profonda. "
                    "Il vuoto emotivo non si colma accumulando stimoli, notifiche o distrazioni sempre più forti: si attraversa soltanto ritrovando un senso, un contatto umano vero e una parola che non sia di circostanza. "
                    "Riprendersi la propria sensibilità è forse il gesto più controcorrente che oggi possiamo compiere."
                ),
            },
        ],
    },
    "orsini": {
        "catalogs": ["orsini"],
        "stock_folder_id": "1ja3P7mrb-Q8ieOUy7BzQINY6rTJ5IthT",
        "tone": "Tagliente, analitico, polemico e diretto su geopolitica e informazione.",
        "style": "Longform italiano 35–50 minuti su Alessandro Orsini: guerra, geopolitica, NATO, Europa e politica italiana, raccordi brevi e epilogo finale.",
        "cap_templates": [
            "Ascolta questo passaggio di Alessandro Orsini su {clue}: è uno dei punti più discussi della sua analisi geopolitica.",
            "Qui Orsini affronta direttamente il tema di {clue}, smontando passo dopo passo la narrazione dominante.",
            "In questa sequenza il focus si sposta su {clue}: osserva i dati e i passaggi storici richiamati nell'intervento.",
            "Prima della prossima clip tieni a mente questo snodo su {clue}: serve a leggere gli sviluppi che arrivano subito dopo.",
            "Questo estratto entra senza giri di parole su {clue}, toccando il cuore dello scontro politico e mediatico.",
        ],
        "episodes": [
            {
                "slug": "orsini-01-guerra-nato-diplomazia",
                "title": "Alessandro Orsini: La Verità Scomoda Su Guerra, NATO E Diplomazia",
                "keywords": ["nato", "guerra", "diplomazia", "ucraina", "russia", "putin", "armi"],
                "topic": "Le analisi di Alessandro Orsini sul ruolo della NATO, l'escalation militare e il peso mancato della diplomazia.",
                "epilogue_base": (
                    "Al di là delle posizioni personali di ciascuno, ascoltare per intero gli interventi di Alessandro Orsini costringe a misurarsi con una domanda centrale: dov'è finita la diplomazia? "
                    "Per mesi il dibattito pubblico ha ridotto scenari geopolitici complessi a slogan binari, trattando ogni analisi sui rapporti di forza come un tabù o un tradimento. "
                    "Ma la storia delle relazioni internazionali insegna che ignorare gli interessi strategici degli attori in campo non porta alla pace: prolunga i conflitti e ne alza il prezzo umano ed economico. "
                    "Quando si rinuncia a negoziare per principio e si affida tutto alla logica dell'escalation, a pagare il conto più alto sono sempre le popolazioni civili e la stabilità dell'intero continente. "
                    "Rivendicare il diritto di analizzare cause, errori e possibili vie d'uscita non significa giustificare la violenza: significa rifiutare la propaganda come unico strumento di lettura del mondo."
                ),
            },
            {
                "slug": "orsini-02-propaganda-futuro-europa",
                "title": "Orsini Smonta La Propaganda Di Guerra: Chi Decide Davvero Il Futuro Dell'Europa",
                "keywords": ["europa", "propaganda", "stati uniti", "america", "ue", "governo", "informazione"],
                "topic": "Il rapporto tra Europa, Stati Uniti, informazione televisiva e autonomia strategica nelle analisi di Alessandro Orsini.",
                "epilogue_base": (
                    "Il punto più duro sollevato da Orsini riguarda il ruolo subalterno che l'Europa rischia di giocare nelle grandi crisi internazionali. "
                    "Un continente che rinuncia a una propria strategia autonoma finisce inevitabilmente per subire decisioni prese altrove, pagandone poi le conseguenze industriali, energetiche e sociali. "
                    "E mentre questi equilibri cambiano sotto i nostri occhi, il circuito dell'informazione tende spesso a semplificare tutto in buoni contro cattivi, lasciando fuori proprio le domande scomode su chi guadagna e chi perde. "
                    "Un'opinione pubblica matura non ha bisogno di essere guidata con parole d'ordine: ha bisogno di fatti, contesto storico e pluralismo reale."
                ),
            },
            {
                "slug": "orsini-03-politica-conflitti-doppi-standard",
                "title": "Politica, Conflitti E Doppi Standard: L'Affondo Di Alessandro Orsini",
                "keywords": ["politica", "israele", "gaza", "occidente", "diritto", "governo", "meloni"],
                "topic": "Politica italiana, conflitti internazionali e contraddizioni dell'Occidente negli interventi di Alessandro Orsini.",
                "epilogue_base": (
                    "Quando si confrontano crisi diverse con metri di giudizio opposti, la credibilità internazionale crolla in un istante. "
                    "È questo il nervo scoperto su cui insiste Alessandro Orsini ogni volta che mette a confronto le reazioni politiche e mediatiche dell'Occidente nei diversi teatri di guerra. "
                    "Il diritto internazionale o vale per tutti, oppure si trasforma in un'arma retorica usata a intermittenza a seconda delle alleanze del momento. "
                    "Portare alla luce queste contraddizioni dà fastidio perché toglie la vernice morale a scelte dettate dalla pura convenienza geopolitica. "
                    "Ed è proprio per questo che continuare a confrontare le dichiarazioni di ieri con i fatti di oggi resta l'unico modo per non farsi raccontare una realtà a senso unico."
                ),
            },
        ],
    },
    "ilary_totti": {
        "catalogs": ["totti_ilary", "ilary_blasi"],
        "stock_folder_id": "1J_O6uFXlu120FDkVC6iEidCb4KG7uLoy",
        "tone": "Coinvolgente, narrativo, attento ai dettagli e ai retroscena della vicenda.",
        "style": "Longform italiano 35–50 minuti su Ilary Blasi e Francesco Totti: la storia, i tradimenti, i retroscena e la separazione, raccordi brevi e epilogo finale.",
        "cap_templates": [
            "Ascolta questo passaggio su {clue}: è uno dei dettagli più raccontati nella lunga storia tra Francesco Totti e Ilary Blasi.",
            "Qui emerge un altro tassello legato a {clue}: osserva come cambiano le versioni quando si avvicina il momento della rottura.",
            "In questa sequenza il racconto tocca {clue}, uno snodo chiave per capire il clima di quei mesi.",
            "Prima della prossima clip tieni a mente questo dettaglio su {clue}: si incastra perfettamente con ciò che viene rivelato subito dopo.",
            "Questo estratto riaccende i riflettori su {clue}: un momento che ha segnato per sempre la fine di quella coppia.",
        ],
        "episodes": [
            {
                "slug": "ilary-totti-01-vera-storia-tradimenti",
                "title": "Ilary Blasi E Francesco Totti: La Vera Storia Dei Tradimenti E Della Rottura",
                "keywords": ["tradimento", "totti", "ilary", "noemi", "caff", "separazione", "storia"],
                "topic": "La parabola di Francesco Totti e Ilary Blasi dall'inizio della storia d'amore fino alle accuse incrociate di tradimento e alla separazione.",
                "epilogue_base": (
                    "Ripercorrere dall'inizio la storia tra Francesco Totti e Ilary Blasi significa osservare da vicino come una favola pubblica possa trasformarsi, pezzo dopo pezzo, in una guerra fredda combattuta a colpi di interviste e silenzi. "
                    "Per quasi vent'anni sono stati percepiti come una coppia intoccabile, simbolo di stabilità dentro e fuori i riflettori romani. "
                    "Poi, dietro le foto ufficiali, sono iniziate a emergere le prime crepe: sospetti, messaggi letti di nascosto, versioni contrastanti su chi abbia fatto il primo passo fuori dal matrimonio. "
                    "Quando la fiducia si rompe dopo così tanti anni, non crolla soltanto un rapporto privato: crolla l'intera narrazione costruita insieme davanti al Paese. "
                    "E ogni dettaglio — un caffè, una borsa, un orologio, una vacanza — diventa improvvisamente la prova di un processo mediatico senza fine."
                ),
            },
            {
                "slug": "ilary-totti-02-retroscena-messaggi-nascosti",
                "title": "Totti E Ilary: Retroscena, Messaggi Nascosti E La Fine Di Un Matrimonio",
                "keywords": ["messaggi", "rolex", "borse", "investigatore", "unico", "casa", "figli"],
                "topic": "I retroscena più discussi della separazione tra Totti e Ilary Blasi: sospetti, pedinamenti, oggetti contesi e battaglie legali.",
                "epilogue_base": (
                    "Quello che ha colpito milioni di persone nella vicenda tra Totti e Ilary non è soltanto la fine di un matrimonio celebre, ma il livello di dettaglio con cui entrambi hanno finito per raccontare le proprie ferite. "
                    "Dalle versioni contrapposte sui messaggi trovati sul telefono fino agli episodi diventati subito virali, ogni dichiarazione pubblica ha aggiunto benzina a una separazione già complicatissima. "
                    "Ma al di là del clamore mediatico e delle battute sui social, resta la fotografia di due persone che per anni hanno condiviso tutto e poi si sono ritrovate a non riconoscersi più. "
                    "Quando una storia così lunga finisce tra rancori e aule di tribunale, non esiste un vero vincitore: resta soltanto la fatica di ricostruire una nuova normalità lontano dal rumore."
                ),
            },
            {
                "slug": "ilary-totti-03-oltre-i-gossip-cosa-non-tornava",
                "title": "Oltre I Gossip: Tutto Quello Che Non Tornava Tra Francesco Totti E Ilary Blasi",
                "keywords": ["gossip", "ritiro", "roma", "tv", "bastian", "noemi", "famiglia"],
                "topic": "Cosa è cambiato dopo l'addio al calcio di Totti, le nuove vite di entrambi e i punti rimasti oscuri nella separazione.",
                "epilogue_base": (
                    "Se si spegne per un attimo il rumore del gossip quotidiano, la storia tra Francesco Totti e Ilary Blasi racconta qualcosa di molto più comune di quanto sembri: quanto sia difficile reggere insieme il cambiamento di fase della vita. "
                    "L'addio al calcio di Totti, le nuove ambizioni televisive di Ilary, gli equilibri familiari da ridisegnare quando finisce un'epoca durata vent'anni: tutto ha pesato su una coppia già messa alla prova dalle tensioni interne. "
                    "Oggi entrambi hanno voltato pagina con nuove relazioni e nuovi progetti, ma l'eco di quella separazione continua a incuriosire proprio perché mostra quanto fragili possano essere anche i legami più celebrati."
                ),
            },
        ],
    },
}


def clean_clue(title: str) -> str:
    t = re.sub(r"^yt\s+.+?\s+\d+\s+\d+\s+v\d+\s+", "", (title or "").strip())
    t = re.sub(r"^hook\s+", "", t, flags=re.IGNORECASE)
    t = re.sub(r"[\"'«»]+", "", t)
    t = re.sub(r"\s+", " ", t).strip()
    if len(t) > 70:
        t = t[:67].rsplit(" ", 1)[0]
    return t or "questo passaggio chiave"


def score_clip(clip: dict, keywords: list[str]) -> int:
    text = f"{clip.get('title', '')} {clip.get('name', '')}".lower()
    return sum(3 for kw in keywords if kw in text)


def expand_epilogue(base_text: str, target_words: int = 1050) -> str:
    additions = [
        "Se osservi questa vicenda nel suo insieme, capisci che i dettagli più importanti non stanno mai nel titolo ad effetto di un solo giorno, ma nella continuità dei comportamenti nel tempo.",
        "Molto spesso l'opinione pubblica si divide sul singolo episodio proprio perché perde di vista il contesto che lo ha preparato mesi o anni prima.",
        "Mettere in fila le parole dei protagonisti e i fatti verificabili permette di andare oltre la reazione immediata e di cogliere la logica profonda di ciò che è accaduto.",
        "Ogni passaggio visto fin qui aggiunge un tassello utile: preso da solo può sembrare secondario, ma unito agli altri cambia completamente la prospettiva finale.",
        "Quando l'attenzione mediatica si sposta troppo in fretta da una polemica all'altra, resta scoperta proprio la parte più scomoda del problema, quella che richiede responsabilità e memoria.",
        "Guardare i fatti nella loro sequenza reale significa anche riconoscere i segnali che erano già visibili prima che scoppiasse il caso del momento.",
        "Non si tratta di cercare colpevoli facili o spiegazioni consolatorie, ma di capire quali dinamiche umane, sociali o culturali continuano a ripetersi sotto i nostri occhi.",
        "Alla fine, ciò che resta davvero è la capacità di guardare con lucidità oltre la superficie del racconto mediatico, senza fermarsi alla prima versione comoda.",
    ]
    parts = [base_text]
    idx = 0
    while len(" ".join(parts).split()) < target_words and idx < len(additions):
        parts.append(additions[idx])
        idx += 1
    while len(" ".join(parts).split()) < target_words:
        parts.append(
            "Resta sempre attento ai dettagli, confronta le parole con i fatti e non accontentarti mai di una lettura superficiale."
        )
    return "\n\n".join(parts)


def load_catalog(names: list[str]) -> list[dict]:
    items = []
    seen = set()
    for name in names:
        p = SCRATCH_DIR / f"{name}_catalog.json"
        if not p.exists():
            raise FileNotFoundError(f"Missing catalog: {p}")
        for c in json.loads(p.read_text()):
            aid = c["asset_id"]
            if aid in seen or aid in BAD_ASSET_IDS:
                continue
            if (c.get("duration_ms") or 0) < 10000:
                continue
            if any(c.get("name", "").startswith(pref) for pref in BAD_PREFIXES):
                continue
            c = dict(c)
            # Snap non-integer durations to exact 24fps 3-frame (125ms) grid <= physical duration
            if c["duration_ms"] % 1000 != 0:
                c["duration_ms"] = max(10000, ((c["duration_ms"] - 50) // 125) * 125)
            c["_group_source"] = name
            seen.add(aid)
            items.append(c)
    return items


def pick_clip(
    catalog: list[dict],
    used_in_ep: set[str],
    global_use_count: dict[str, int],
    keywords: list[str],
    min_dur_ms: int,
    prefer_long: bool,
) -> dict:
    candidates = [
        c for c in catalog
        if c["asset_id"] not in used_in_ep and (c.get("duration_ms") or 0) >= min_dur_ms
    ]
    if not candidates:
        candidates = [
            c for c in catalog
            if c["asset_id"] not in used_in_ep and (c.get("duration_ms") or 0) >= 10000
        ]
    if not candidates:
        raise RuntimeError(f"No unused clip with duration >= {min_dur_ms}ms")
    candidates.sort(
        key=lambda c: (
            -global_use_count.get(c["asset_id"], 0),
            score_clip(c, keywords),
            (c.get("duration_ms") or 0) if prefer_long else -(c.get("duration_ms") or 0),
        ),
        reverse=True,
    )
    chosen = candidates[0]
    used_in_ep.add(chosen["asset_id"])
    global_use_count[chosen["asset_id"]] = global_use_count.get(chosen["asset_id"], 0) + 1
    return chosen


def main() -> None:
    v13 = json.loads(V13_PATH.read_text())
    v13_item = v13["items"][0]
    epilogue_template = copy.deepcopy(v13_item["script_params"]["segments"][-1])

    PAYLOADS_DIR.mkdir(parents=True, exist_ok=True)
    for old in PAYLOADS_DIR.glob("*.generate.json"):
        old.unlink()

    manifest = []
    global_idx = 0

    for group_name, cfg in GROUPS.items():
        catalog = load_catalog(cfg["catalogs"])
        print(f"=== Group {group_name}: {len(catalog)} clips >=10s ===")
        global_use_count: dict[str, int] = {}
        random.Random(20261216 + len(group_name)).shuffle(catalog)

        ep_allocs = []
        for idx, ep in enumerate(cfg["episodes"]):
            used = set()
            intros = []
            # For Crepet, put 2 Crepet + 2 Milano + 1 Riccardo in intro when available
            if group_name == "crepet":
                for src_pref, count in [("crepet", 2), ("milano", 2), ("riccardo", 1)]:
                    sub = [c for c in catalog if c["_group_source"] == src_pref and c["asset_id"] not in used and (c.get("duration_ms") or 0) <= 45000]
                    sub.sort(key=lambda c: (global_use_count.get(c["asset_id"], 0), -score_clip(c, ep["keywords"]), c.get("duration_ms") or 0))
                    for c in sub[:count]:
                        intros.append(c)
                        used.add(c["asset_id"])
                        global_use_count[c["asset_id"]] = global_use_count.get(c["asset_id"], 0) + 1
            else:
                for _ in range(5):
                    short_pool = [c for c in catalog if c["asset_id"] not in used and 10000 <= (c.get("duration_ms") or 0) <= 25000]
                    pool = short_pool if short_pool else [c for c in catalog if c["asset_id"] not in used]
                    pool.sort(key=lambda c: (global_use_count.get(c["asset_id"], 0), -score_clip(c, ep["keywords"]), c.get("duration_ms") or 0))
                    c = pool[0]
                    intros.append(c)
                    used.add(c["asset_id"])
                    global_use_count[c["asset_id"]] = global_use_count.get(c["asset_id"], 0) + 1

            clip_ms = sum(c["duration_ms"] for c in intros)
            ep_allocs.append({"ep": ep, "intros": intros, "pairs": [], "used": used, "clip_ms": clip_ms})

        clips_per_cap = 6 if group_name == "crepet" else 1
        while any((a["clip_ms"] < TARGET_CLIP_AUDIO_MS or len(a["pairs"]) < MIN_BODY_PAIRS) and (5 + (len(a["pairs"]) + 1) * (1 + clips_per_cap) + 1) <= 98 for a in ep_allocs):
            for alloc in ep_allocs:
                seg_count = 5 + len(alloc["pairs"]) * (1 + clips_per_cap) + 1
                if (alloc["clip_ms"] >= TARGET_CLIP_AUDIO_MS and len(alloc["pairs"]) >= MIN_BODY_PAIRS) or (seg_count + 1 + clips_per_cap) > 98:
                    continue
                cap_min_ms = 15000 if group_name == "crepet" else 20000
                cap_c = pick_clip(catalog, alloc["used"], global_use_count, alloc["ep"]["keywords"], cap_min_ms, prefer_long=False)
                batch_clips = []
                for _ in range(clips_per_cap):
                    clip_c = pick_clip(catalog, alloc["used"], global_use_count, alloc["ep"]["keywords"], 20000, prefer_long=True)
                    batch_clips.append(clip_c)
                    alloc["clip_ms"] += clip_c["duration_ms"]
                alloc["pairs"].append((cap_c, batch_clips))

        for idx, alloc in enumerate(ep_allocs, start=1):
            global_idx += 1
            ep = alloc["ep"]
            slug = ep["slug"]
            proj = slug.replace("-", "_")

            segments = []
            all_clip_ids = []

            for j, c in enumerate(alloc["intros"], start=1):
                aid = c["asset_id"]
                title = clean_clue(c.get("title") or c.get("name") or aid)
                all_clip_ids.append(aid)
                segments.append({
                    "id": f"intro-clip-{j:02d}",
                    "kind": "clip",
                    "topic": title,
                    "source_text": title,
                    "clip_ids": [aid],
                    "target_words": 0,
                    "no_voiceover": True,
                    "duration_ms": c["duration_ms"],
                    "overlay_categories": {"phrases": "disabled"},
                })

            narration_words = 0
            clip_counter = 0
            for j, (cap_c, batch_clips) in enumerate(alloc["pairs"]):
                first_clip = batch_clips[0]
                clue = clean_clue(first_clip.get("title") or first_clip.get("name") or first_clip["asset_id"])
                short_clue = " ".join(clue.split()[:5]) or "questo passaggio"
                short_templates = [
                    f"Ascolta con molta attenzione questo passaggio su {short_clue} prima della prossima sequenza.",
                    f"Qui emerge subito un punto chiave su {short_clue} da seguire con grande attenzione.",
                    f"Osserva bene cosa accade qui intorno a {short_clue} prima del prossimo estratto.",
                    f"Tieni bene a mente questo snodo centrale su {short_clue} per capire il seguito.",
                    f"Ecco l'estratto diretto dedicato proprio a {short_clue} da ascoltare fino in fondo.",
                ]
                cap_text = short_templates[(idx + j) % len(short_templates)]
                if len(cap_text.split()) < 13:
                    cap_text += " Osserva i dettagli."
                wcount = len(cap_text.split())
                narration_words += wcount

                all_clip_ids.append(cap_c["asset_id"])
                segments.append({
                    "id": f"cap-{j+1:02d}",
                    "kind": "narration",
                    "topic": f"Raccordo: {clue}",
                    "source_text": cap_text,
                    "target_words": wcount,
                    "clip_ids": [cap_c["asset_id"]],
                    "overlay_categories": {"phrases": "disabled"},
                })

                for clip_c in batch_clips:
                    clip_counter += 1
                    c_clue = clean_clue(clip_c.get("title") or clip_c.get("name") or clip_c["asset_id"])
                    all_clip_ids.append(clip_c["asset_id"])
                    segments.append({
                        "id": f"clip-{clip_counter:02d}",
                        "kind": "clip",
                        "topic": c_clue,
                        "source_text": c_clue,
                        "clip_ids": [clip_c["asset_id"]],
                        "target_words": 0,
                        "no_voiceover": True,
                        "duration_ms": clip_c["duration_ms"],
                        "overlay_categories": {"phrases": "disabled"},
                    })

            ep_target = 1200 if group_name == "crepet" else 1050
            ep_text = expand_epilogue(ep["epilogue_base"], target_words=ep_target)
            ep_words = len(ep_text.split())
            ep_seg = copy.deepcopy(epilogue_template)
            ep_seg["topic"] = f"Epilogo finale: {ep['title']}"
            ep_seg["source_text"] = ep_text
            ep_seg["target_words"] = ep_words
            ep_seg["stock_folder_id"] = cfg["stock_folder_id"]
            ep_seg["stock_folder_link"] = f"https://drive.google.com/drive/folders/{cfg['stock_folder_id']}"
            segments.append(ep_seg)
            total_words = narration_words + ep_words

            item = copy.deepcopy(v13_item)
            item["id"] = proj
            item["project"] = proj
            item["title"] = ep["title"]
            item["tone"] = cfg["tone"]
            item["style"] = cfg["style"]
            item["source"]["topic"] = ep["topic"]
            item["source"]["source_text"] = f"{ep['topic']} {ep['epilogue_base']}"
            item["source"]["clip_ids"] = all_clip_ids
            item["source"]["num_clips"] = len(all_clip_ids)
            item["script_params"]["target_words"] = total_words
            item["script_params"]["min_total_words"] = max(500, total_words - 150)
            item["script_params"]["max_total_words"] = total_words + 200
            item["script_params"]["min_duration_ms"] = 1800000
            item["script_params"]["max_duration_ms"] = 3600000
            item["script_params"]["segments"] = segments

            bgm_id, bgm_label = BGM_TRACKS[(global_idx - 1) % len(BGM_TRACKS)]
            item["audio"]["background_music"][0]["asset_id"] = bgm_id

            ov = STYLES[(global_idx - 1) % len(STYLES)]
            item["output"]["render"]["drive_subfolder_name"] = slug
            item["output"]["stock_bindings"][0]["folder_id"] = cfg["stock_folder_id"]
            item["output"]["stock_bindings"][0]["folder_link"] = f"https://drive.google.com/drive/folders/{cfg['stock_folder_id']}"
            item["output"]["render"]["effects"] = ov["effects"]
            st = item["output"]["render"]["subtitles"]["style"]
            st["color"] = "#FFFFFF"
            st["stroke"] = {"color": ov["stroke_color"], "width": 2}
            st["background"]["color"] = ov["plate_color"]
            st["background"]["opacity"] = ov["plate_opacity"]

            payload = {
                "version": v13["version"],
                "preset": v13["preset"],
                "correlation_id": f"{slug}-20261216",
                "force_refresh": False,
                "final_job": True,
                "items": [item],
                "allow_script_overlap": True,
                "script_overlap_authorization": {
                    "operator": "pierone",
                    "reference": "job_1797363507356659710_0dd3144b",
                    "reason": f"Serie 12 2026-12-16 {slug}: bounded clips, BGM {bgm_label}, effetti leggeri alternati.",
                },
            }

            out_path = PAYLOADS_DIR / f"{slug}.generate.json"
            out_path.write_text(json.dumps(payload, indent=2, ensure_ascii=False))
            manifest.append({
                "index": global_idx,
                "group": group_name,
                "slug": slug,
                "title": ep["title"],
                "project": proj,
                "bgm": f"{bgm_label} ({bgm_id})",
                "payload": str(out_path.relative_to(ROOT.parent.parent.parent)),
                "segments": len(segments),
                "unique_clips": len(all_clip_ids),
                "clip_audio_min": round(alloc["clip_ms"] / 60000.0, 2),
                "total_words": total_words,
            })
            print(f"  [{global_idx:02d}] {out_path.name} (segs={len(segments)}, clips={len(all_clip_ids)}, clip_audio={alloc['clip_ms']/60000:.1f}m, words={total_words}, bgm={bgm_label})")

    (ROOT / "manifest.json").write_text(json.dumps(manifest, indent=2, ensure_ascii=False))
    print(f"Wrote manifest.json with {len(manifest)} payloads")


if __name__ == "__main__":
    main()
