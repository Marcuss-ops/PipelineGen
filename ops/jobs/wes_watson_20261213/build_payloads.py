#!/usr/bin/env python3
"""Build clips/process payloads for the Wes Watson batch (2026-12-13).

Destination: Clip/PierTv/WesWatson (1Ox8UA8yveAtXOaZLd89zASQGRsJ9264a), flat.
Wire shape: internal/capabilities/youtube/dto/types.go (ExtractRequest/Segment).
"""
import json
import os

HERE = os.path.dirname(os.path.abspath(__file__))
FOLDER = "1Ox8UA8yveAtXOaZLd89zASQGRsJ9264a"
CHANNEL = "Jon Bravo Films"
PEOPLE = ["Wes Watson", "Jon Bravo"]

VIDEOS = [
    {
        "file": "process_l4ps-im9dfc.json",
        "id": "L4PS-Im9Dfc",
        "title": "NEW LEAKED FOOTAGE OF WES WATSON GOING INSANE ON GIRLFRIEND!",
        "clips": [
            ("01:36", "04:15", "La situazione legale di Wes Watson e le liti in diretta con l'ex Angie",
             "Situazione legale di Wes Watson e precedenti liti in diretta con l'ex Angie",
             "Jon Bravo riassume i guai giudiziari di Wes Watson in carcere a Broward County e mostra vecchie dirette in cui Wes e l'ex compagna Angie litigavano furiosamente per la mancanza di attenzioni."),
            ("06:30", "08:53", "Il filmato trapelato: la lite sull'anello e lo sfratto con i sacchi",
             "Inizio del filmato trapelato: la lite sull'anello e lo sfratto con i sacchi della spazzatura",
             "Nel video registrato dal telefono di Angie, Wes la accusa di avergli rubato un anello e un orologio, mentre lei lo inchioda per averla cacciata di casa con le sue figlie e i vestiti nei sacchi dell'immondizia."),
            ("09:04", "10:48", "Il cambio di versione davanti alla telecamera e la lite sulla borsa",
             "Il cambio di versione davanti alla telecamera e la lite sulla borsa regalata",
             "Accorgendosi di essere ripreso, Wes cambia tono sostenendo di non averle mai cacciate, mentre Angie ribatte che le ha persino ripreso una borsa che le aveva regalato."),
            ("10:54", "12:51", "Il colpo al telefono, gli insulti alla bambina e l'ultimatum",
             "Il tentativo di colpire il telefono, gli insulti ai bambini e l'ultimatum finale",
             "Mentre carica i sacchi in auto, Wes sembra tentare di farle cadere il telefono e zittisce bruscamente una delle bambine, scatenando la reazione furiosa di Angie."),
        ],
        "hooks": [
            ("00:00", "00:12", "Mi hai cacciata di casa quando la mia bambina non ha nemmeno dormito, e ora dici che ho rubato un anello che non ho mai preso!",
             "Hook: mi hai cacciata di casa"),
            ("02:34", "02:48", "Non riesci nemmeno a darmi un bacio o salutarmi quando entro: devo chiudermi a chiave in camera altrimenti cerca di sfondare la porta.",
             "Hook: mi chiudo a chiave in camera"),
            ("07:14", "07:28", "Mi hai cacciata fuori con le mie figlie accusandomi di averti derubato: sto letteralmente andando via con i sacchi della spazzatura.",
             "Hook: via con i sacchi della spazzatura"),
            ("11:13", "11:27", "Wes zittisce la bambina in auto e Angie esplode: smettila di parlare cosi a mia figlia, l'hai gia mancata di rispetto troppe volte!",
             "Hook: smettila di parlare cosi a mia figlia"),
        ],
        "micros": [
            ("03:49", "03:54", "Digli che lo ami subito! Ti amo, Wes. Guarda con che tono lo hai detto, sembrava sarcastico."),
            ("08:27", "08:35", "Hai appena detto che chiamerai un'altra ragazza tra 20 minuti, e ora che riprendo non vuoi piu dire niente?"),
            ("10:15", "10:28", "Mi hai regalato una borsa, me l'hai ripresa, mi hai cacciata con i miei figli di venerdi sera e ora fai finta di pregarmi in ginocchio."),
            ("12:36", "12:48", "Devo essere accolto in un certo modo, altrimenti lo cerchero da altre donne: o me lo dai tu, o me lo dara qualcun'altra."),
        ],
    },
    {
        "file": "process_md4n_zwt5mi.json",
        "id": "Md4N_ZWT5mI",
        "title": "Wes Watson BREAKS DOWN in COURT after Being CONVICTED!",
        "clips": [
            ("00:00", "01:05", "Le accuse e l'impatto del patteggiamento sulla causa civile",
             "Riepilogo delle accuse e impatto del patteggiamento sulla causa civile",
             "Il servizio ricostruisce l'aggressione avvenuta a dicembre in una palestra di Miami-Dade, dove Wes Watson ha colpito un uomo con la cintura da sollevamento pesi, e anticipa l'effetto sulla causa civile."),
            ("02:18", "03:33", "I dettagli dell'accordo: 21 mesi di carcere e 7 anni di libertà vigilata",
             "I dettagli dell'accordo: 21 mesi di carcere e 7 anni di liberta vigilata",
             "In aula a Miami-Dade, Watson si dichiara colpevole accettando 21 mesi di carcere (incluso il tempo gia scontato), 7 anni di liberta vigilata e un percorso di salute mentale, evitando una pena di 3-5 anni."),
            ("03:34", "05:16", "La difesa sull'agguato in palestra e i procedimenti a Broward County",
             "La difesa sull'agguato in palestra e gli altri procedimenti penali a Broward County",
             "L'avvocato difensore sostiene che la vittima sia arrivata dal New Jersey per provocare Watson, mentre emergono gli altri capi d'accusa pendenti a Broward County, inclusa la violenza domestica contro l'ex Megan."),
        ],
        "hooks": [
            ("00:13", "00:25", "I documenti riferiscono che Watson e stato ripreso dalle telecamere mentre colpiva la vittima con la sua cintura da sollevamento pesi.",
             "Hook: colpito con la cintura da palestra"),
            ("02:49", "03:03", "Come parte dell'accordo, i procuratori hanno offerto a Watson 21 mesi di carcere seguiti da 7 anni di liberta vigilata e cure psichiatriche.",
             "Hook: 21 mesi e 7 anni di liberta vigilata"),
            ("03:46", "04:00", "La difesa in aula: questo ragazzo ha comprato un biglietto aereo dal New Jersey ed e arrivato in palestra al solo scopo di affrontare il signor Watson.",
             "Hook: il biglietto aereo dal New Jersey"),
        ],
        "micros": [
            ("01:56", "02:09", "La scorsa settimana lo hanno beccato al telefono del carcere mentre si auto-incriminava di nuovo: ha capito di essere nei guai e ha patteggiato."),
            ("04:01", "04:15", "Watson e gia un pregiudicato e affronta altre accuse gravi a Broward County, tra cui manomissione di testimoni e violenza domestica."),
            ("04:58", "05:06", "La vittima gli ha fatto causa civile, e quando ti dichiari colpevole nel penale, questo travolge direttamente anche il processo civile."),
        ],
    },
    {
        "file": "process_8njaw8xzyve.json",
        "id": "8njAW8xzyVE",
        "title": "Wes Watson ACCUSES Me IN COURT Of Putting Him In JAIL...",
        "clips": [
            ("01:40", "03:33", "L'accusa di complotto dal carcere e la spiegazione dei 20 mesi",
             "L'accusa di complotto dal carcere e la spiegazione di Wes sui 20 mesi",
             "Jon Bravo rivela che Wes Watson, dal carcere, lo accusa di aver orchestrato l'arrivo della vittima (Hakeem) in palestra; segue un audio in cui Wes spiega di aver firmato per 20 mesi per evitare 20 anni."),
            ("04:34", "06:38", "La richiesta legale nella causa civile e la deposizione della vittima",
             "La richiesta legale nella causa civile e la deposizione della vittima",
             "Nella causa civile, gli avvocati di Watson depositano un'istanza per ottenere tutti i messaggi tra Jon Bravo e Hakeem dal 2024 al 2026, dopo che Hakeem ha confermato in deposizione di avergli inviato il video."),
            ("07:45", "10:33", "Jon Bravo mostra il primo messaggio del gennaio 2025 per scagionarsi",
             "Jon Bravo mostra il primo messaggio inviato a gennaio 2025 per scagionarsi",
             "Dopo essere stato contattato su Instagram dai legali di Watson, Jon Bravo invia lo screenshot del primo contatto con Hakeem (1 gennaio 2025, dopo la rissa) per dimostrare la propria estraneita."),
            ("10:36", "12:15", "La strategia difensiva dietro la richiesta dei messaggi",
             "La strategia difensiva dietro la richiesta dei messaggi",
             "Viene analizzato l'obiettivo degli avvocati di Watson: cercare contraddizioni nelle dichiarazioni di Hakeem per sostenere che abbia viaggiato a Miami con l'intento di provocare lo scontro fisico."),
        ],
        "hooks": [
            ("01:36", "01:49", "Sta cercando di dare la colpa a me per averlo mandato in galera: vogliono sapere se ho convinto io Hakeem ad andare a Miami.",
             "Hook: la colpa e mia se e in galera"),
            ("03:07", "03:21", "Wes dal carcere: il mio avvocato mi ha detto puoi vincere o perdere, vuoi rischiare 20 anni o firmare per 20 mesi? E ho firmato per 20 mesi.",
             "Hook: 20 anni o 20 mesi"),
            ("04:42", "04:55", "Nella causa civile i suoi avvocati hanno appena depositato una richiesta per ottenere tutte le comunicazioni tra me e il gigante di due metri.",
             "Hook: vogliono i miei messaggi"),
            ("08:30", "08:43", "Ho mostrato loro i messaggi per provare che l'unica volta che ho contattato quel ragazzo e stato dopo l'accaduto: prima non sapevo nemmeno chi fosse.",
             "Hook: l'ho contattato solo dopo"),
        ],
        "micros": [
            ("00:00", "00:13", "Johnny Boy, finirai in galera, non so che dirti. Ma cosa intende con finiro in galera? Sta inventando tutto per scaricare su di me i suoi guai."),
            ("06:14", "06:24", "Dalla deposizione: chi e Johnny Bravo? Un personaggio dei media online. Hai condiviso il video con lui? Si, signore."),
            ("11:04", "11:18", "Se i messaggi dimostrassero che hanno pianificato uno scontro fisico, la difesa potrebbe sostenere che non era una vittima ignara."),
        ],
    },
    {
        "file": "process_esfwvokhvls.json",
        "id": "EsfwvoKhVls",
        "title": "I Investigated How Wes Watson REALLY Made His MILLIONS & I Can't Believe What I Found...",
        "clips": [
            ("04:20", "08:37", "Registrazioni trapelate delle call di coaching: insulti e cancellazioni",
             "Registrazioni trapelate delle chiamate di coaching: insulti e cancellazioni",
             "Jon Bravo mostra registrazioni inedite delle call private di coaching in cui Watson insulta pesantemente i clienti paganti (tra cui un uomo di 48 anni) e li espelle dal programma."),
            ("08:45", "11:57", "Il sistema degli abbonamenti da 47 dollari e i rinnovi forzati",
             "Il sistema degli abbonamenti da 47 dollari e i rinnovi forzati senza consenso",
             "Analizzando le testimonianze di ex collaboratori e clienti, emerge come gran parte degli incassi derivasse da abbonamenti ricorrenti mai disdetti su richiesta degli utenti e addebitati per mesi."),
            ("12:00", "14:43", "Gli addebiti su vecchie carte e la modifica dei descrittori bancari",
             "L'accusa di addebiti su vecchie carte e la modifica dei descrittori bancari",
             "Fonti interne sostengono che Watson abbia addebitato somme su carte di ex clienti mascherando il nome dell'esercente come Macy's, Costco o Walmart per evitare contestazioni e raccogliere contanti."),
        ],
        "hooks": [
            ("00:00", "00:14", "Gli avevo detto: se non la smetti di darmi fastidio, indaghero su come hai fatto davvero tutti quei soldi. Non si e fermato, e cio che ho scoperto non gli piacera.",
             "Hook: indaghero su come hai fatto i soldi"),
            ("07:08", "07:22", "Wes Watson in call a un cliente: hai 48 anni, risolvitelo da solo o levati dai piedi dal mio programma!",
             "Hook: hai 48 anni, levati dai piedi"),
            ("11:15", "11:29", "Testimonianza di un cliente: ero sul piano trimestrale ma continuava a rinnovarlo senza permesso, mi ha spillato 1.500 dollari in totale.",
             "Hook: 1.500 dollari di rinnovi forzati"),
            ("13:02", "13:17", "Nel campo descrittore del pagamento, invece di far uscire Wes Watson Fit, lo modificava facendolo apparire come Macy's, Costco o Walmart.",
             "Hook: addebiti mascherati da Macy's e Walmart"),
        ],
        "micros": [
            ("06:04", "06:16", "Ci hai messo tutto questo tempo per dire che vuoi fare soldi online? La prossima volta dillo subito, idiota."),
            ("09:57", "10:11", "Il motivo per cui i numeri dei suoi iscritti erano cosi alti e che tantissime persone non si accorgevano di continuare a essere addebitate."),
            ("14:22", "14:38", "Voleva prelevare e spendere piu contanti possibili perche sapeva che tra l'ex e le cause in corso stavano arrivando tutti a prendergli i soldi."),
        ],
    },
]


def segment(start, end, name, category, video, summary):
    return {
        "start": start,
        "end": end,
        "name": name,
        "category": category,
        "source_title": video["title"],
        "source_channel": CHANNEL,
        "summary": summary,
        "topics": [summary],
        "tags": ["Wes Watson", "Jon Bravo", "Wes Watson Fit", category],
        "speakers": PEOPLE,
        "mentioned_people": PEOPLE,
        "hook": summary,
        "texts": [
            {
                "language_code": "it",
                "title": name,
                "summary": summary,
                "description": summary,
            }
        ],
    }


def build(video):
    segs = []
    for start, end, name, _topic, summary in video["clips"]:
        segs.append(segment(start, end, name, "news_clip", video, summary))
    for start, end, quote, name in video["hooks"]:
        segs.append(segment(start, end, name, "news_hook", video, quote))
    for start, end, quote in video["micros"]:
        name = "Micro: " + quote[:60].rstrip()
        segs.append(segment(start, end, name, "news_micro", video, quote))
    return {
        "url": "https://www.youtube.com/watch?v=" + video["id"],
        "strategy": "verify",
        "concurrency": 3,
        "force_keyframes": True,
        "keep_audio": True,
        "destination": {"folder_id": FOLDER, "create_subfolder": False},
        "segments": segs,
    }


def to_seconds(value):
    parts = [int(p) for p in value.split(":")]
    while len(parts) < 3:
        parts.insert(0, 0)
    return parts[0] * 3600 + parts[1] * 60 + parts[2]


for video in VIDEOS:
    payload = build(video)
    for seg in payload["segments"]:
        dur = to_seconds(seg["end"]) - to_seconds(seg["start"])
        assert 4 <= dur <= 600, (video["id"], seg["name"], dur)
    out = os.path.join(HERE, video["file"])
    with open(out, "w", encoding="utf-8") as fh:
        json.dump(payload, fh, indent=2, ensure_ascii=False)
        fh.write("\n")
    print(video["file"], len(payload["segments"]), "segments")
