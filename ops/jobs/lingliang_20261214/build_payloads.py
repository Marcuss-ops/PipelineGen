#!/usr/bin/env python3
"""Build the POST /api/clips/process payloads for the Ling Liang job.

Destination: Clip/Crime/LingLiang (1Sw7tgS5hMwqPo5G6ukwBclHddCQ_-qUR), flat.
Wire shape: internal/capabilities/youtube/dto/types.go::ExtractRequest.
Every segment keeps the caller's topic as `name`, so hooks and micro clips
stay recognisable by their "Hook:" / "MicroClip:" prefix.
"""
import json
import pathlib

DESTINATION = "1Sw7tgS5hMwqPo5G6ukwBclHddCQ_-qUR"
CATEGORY = "crime"

VIDEOS = [
    {
        "video_id": "Ze2BUew3bH4",
        "title": "Jacky Liang family attorney calls for 'FULL ACCOUNTABILITY' in subway killing",
        "clips": [
            ("00:00:10", "00:00:34", "Arrivo del figlio negli USA e silenzio sulla tragedia",
             "L'avvocato Jenny Wu spiega che il figlio undicenne di Jacky Liang è appena arrivato negli Stati Uniti, ma la famiglia attende di riunirsi completamente prima di comunicargli la morte del padre."),
            ("00:00:59", "00:01:39", "Chiarimento legale sulla sospettata quindicenne",
             "Il legale chiarisce che l'ordinanza del giudice riguarda solo il rinvio dell'udienza istruttoria presso il tribunale per i minorenni e non rappresenta un verdetto definitivo di assoluzione per la quindicenne."),
            ("00:01:45", "00:02:16", "Reazione al video virale della madre dell'indagata",
             "Di fronte al video virale in cui la madre della quindicenne insulta i cronisti, Jenny Wu ribadisce la necessità di piena responsabilità penale per un omicidio definito brutale."),
            ("00:02:30", "00:03:09", "Accuse di omicidio contro il sospettato dodicenne",
             "Viene evidenziato il parallelo tra l'età del figlio della vittima (11 anni) e quella del sospettato (12 anni all'epoca dei fatti), accusato di omicidio di secondo grado per aver calpestato il collo di Liang."),
            ("00:03:44", "00:04:10", "Limite di pena di 18 mesi e scarto di otto giorni",
             "A causa della legge minorile di New York, il dodicenne rischia al massimo 18 mesi di detenzione; se l'attacco fosse avvenuto otto giorni dopo, avrebbe rischiato da nove anni all'ergastolo."),
            ("00:04:16", "00:04:49", "Fallimento del sistema e appello contro l'odio",
             "La famiglia ritiene che il sistema abbia fallito nel garantire la sicurezza pubblica, chiedendo riforme legislative e giustizia senza alimentare odio."),
            ("00:05:09", "00:05:43", "Scontro politico sull'invio della Guardia Nazionale",
             "Il sindaco di New York respinge l'offerta federale di inviare la Guardia Nazionale, puntando invece sul rafforzamento degli agenti NYPD e della Guardia Nazionale statale."),
            ("00:06:06", "00:06:24", "Impatto della presenza della polizia sulla banchina",
             "Secondo l'avvocato, la famiglia è convinta che una maggiore presenza di forze dell'ordine sulla banchina quella notte avrebbe salvato la vita a Jacky Liang."),
        ],
        "hooks": [
            ("00:01:54", "00:02:09", "Hook: Insulti della madre della sospettata ai giornalisti",
             "La reazione dell'avvocato al filmato virale della madre della quindicenne che urla ai reporter fuori dal tribunale."),
            ("00:03:52", "00:04:04", "Hook: Il cavillo degli otto giorni che evita l'ergastolo",
             "Per soli otto giorni d'età, il sospettato dodicenne passa da una potenziale condanna all'ergastolo a un massimo di 18 mesi."),
            ("00:06:12", "00:06:24", "Hook: L'omicidio si poteva evitare con più polizia",
             "La convinzione netta della famiglia che una pattuglia sulla banchina avrebbe impedito l'aggressione mortale."),
        ],
        "micro": [
            ("00:00:22", "00:00:34", "MicroClip: Il figlio non sa ancora che il padre è morto",
             "Il figlio di Liang è arrivato negli USA da un giorno ma non gli è ancora stato detto che suo padre è stato ucciso."),
            ("00:03:14", "00:03:27", "MicroClip: Aggressione a terra e indignazione per l'impunità",
             "Lo shock nel vedere un dodicenne infierire su un uomo immobile a terra rischiando una sanzione minima."),
            ("00:04:39", "00:04:49", "MicroClip: Giustizia e cambiamento, non odio",
             "Il messaggio sintetico dei cartelli al corteo: la famiglia chiede giustizia e riforme, respingendo ogni forma di odio."),
        ],
    },
    {
        "video_id": "FVopVXj7ZNw",
        "title": "Jacky Liang subway death case: Juvenile court hearings continue",
        "clips": [
            ("00:00:00", "00:00:31", "Rinvio dell'udienza minorile per raccolta nuove prove",
             "L'udienza per i due sospettati più giovani accusati del pestaggio mortale di Jacky Liang è stata rinviata su richiesta dell'accusa per raccogliere nuove prove."),
            ("00:00:31", "00:01:03", "Differenza di pene tra rito minorile e rito per adulti",
             "Secondo la legge di New York, il tredicenne (12 anni al momento dell'attacco) rischia circa 18 mesi in riformatorio anziché l'ergastolo, mentre la quindicenne rischia circa 12 mesi."),
            ("00:01:03", "00:01:37", "Richiesta di riforma legislativa e linea difensiva della 15enne",
             "La famiglia Liang chiede di modificare le rigide soglie d'età della legge minorile, mentre il legale della quindicenne sostiene che la ragazza non sia mai scesa dal treno né abbia istigato l'attacco."),
            ("00:01:44", "00:02:08", "Processo da adulto per il 17enne e commento di Trump",
             "Il terzo sospettato, 17 anni, sarà processato come adulto per omicidio di secondo grado, mentre il caso attira l'attenzione nazionale con dure dichiarazioni del Presidente Trump sul dodicenne."),
            ("00:02:08", "00:02:24", "Precedenti aperti del 13enne e assenza in aula",
             "Fox rivela che il tredicenne ha altri due procedimenti aperti come aggressore ed è stato esonerato dal presenziare all'udienza odierna, mentre il diciassettenne comparirà lunedì."),
        ],
        "hooks": [
            ("00:00:36", "00:00:48", "Hook: Dall'ergastolo a soli 18 mesi per la legge minorile",
             "Il contrasto netto tra la pena prevista per un adulto e i soli 18 mesi previsti per un dodicenne a New York."),
            ("00:01:51", "00:02:03", "Hook: Le parole durissime di Trump sul sospettato",
             "L'intervento diretto di Donald Trump che definisce irrecuperabile l'autore dodicenne dell'aggressione."),
            ("00:02:08", "00:02:19", "Hook: Altri due casi di aggressione a carico del 13enne",
             "Emerge che il tredicenne ha già altri due fascicoli aperti come aggressore e non sarà nemmeno presente in aula."),
        ],
        "micro": [
            ("00:01:10", "00:01:17", "MicroClip: Impossibile ottenere piena giustizia con le leggi attuali",
             "Sotto l'attuale schema normativo minorile, è giuridicamente impossibile ottenere piena giustizia per la vittima."),
            ("00:01:31", "00:01:37", "MicroClip: La difesa nega che la ragazza sia scesa dal treno",
             "La difesa della quindicenne ribalta la ricostruzione dell'accusa sostenendo che non abbia mai lasciato il vagone."),
            ("00:01:51", "00:02:03", "MicroClip: Frase lapidaria sull'età e sull'impossibilità di cambiare",
             "Una dichiarazione tagliente sul fatto che l'età anagrafica non cambia l'indole violenta di chi compie certi atti."),
        ],
    },
    {
        "video_id": "PSSEGppab7o",
        "title": "Jacky Liang subway beating: Judge may release 15-year-old suspect, pushes case back a week",
        "clips": [
            ("00:00:00", "00:00:29", "Possibile rilascio della sospettata quindicenne",
             "Una giudice di New York ipotizza il rilascio della quindicenne sotto la custodia della madre in Connecticut, ritenendo che non abbia commesso un reato direttamente causale della morte, e rinvia il caso di una settimana."),
            ("00:00:29", "00:01:07", "Il murale commemorativo a SoHo",
             "In Lafayette Street a SoHo, un murale realizzato dall'artista del Bronx Andre Trenier rende omaggio a Jacky Liang, attirando un flusso continuo di cittadini e alimentando il dibattito pubblico."),
            ("00:01:07", "00:01:44", "Giornata Nazionale Jacky Liang e mobilitazione USA",
             "United Chinese Americans indice la Giornata Nazionale Jacky Liang con raduni in decine di città americane per ricordare il cuoco quarantaduenne e chiedere giustizia e responsabilità."),
            ("00:02:14", "00:02:54", "Testimonianza di una sopravvissuta ad aggressione in metro",
             "Un visitatore asiatico-americano racconta di essere stato aggredito in metropolitana durante la pandemia di COVID-19, sottolineando quanto la storia di Liang sia personale e richieda solidarietà collettiva."),
            ("00:03:09", "00:03:32", "Raccolta fondi GoFundMe a 12 milioni e creazione del murale",
             "La raccolta fondi su GoFundMe per la famiglia di Liang sfiora i 12 milioni di dollari, mentre si scopre che l'artista ha dipinto il murale di SoHo in soli due giorni."),
        ],
        "hooks": [
            ("00:00:00", "00:00:10", "Hook: Una giudice potrebbe presto rilasciare la 15enne indagata",
             "La notizia dell'apertura della giudice al rilascio della quindicenne coinvolta nell'aggressione mortale."),
            ("00:02:35", "00:02:48", "Hook: Sopravvissuto a un'aggressione in metro parla davanti al murale",
             "Il racconto diretto di chi ha subito un'aggressione simile in metropolitana durante il picco dell'odio anti-asiatico."),
            ("00:03:09", "00:03:21", "Hook: Quasi 12 milioni di dollari raccolti su GoFundMe",
             "L'enorme ondata di solidarietà globale porta la raccolta fondi per la famiglia a sfiorare i 12 milioni di dollari."),
        ],
        "micro": [
            ("00:01:44", "00:01:58", "MicroClip: La comunità asiatica non deve più soffrire in solitudine",
             "Una riflessione sul senso di isolamento storico della comunità asiatica e sull'importanza di unirsi contro la violenza."),
            ("00:02:28", "00:02:35", "MicroClip: Prendere la metro un giorno e lasciare sola la propria famiglia il giorno dopo",
             "L'angoscia quotidiana di entrare in metropolitana e non fare più ritorno a casa dalla propria famiglia."),
            ("00:02:56", "00:03:09", "MicroClip: Era un newyorkese qualunque, poteva succedere a chiunque",
             "Il pensiero condiviso tra i cittadini: Jacky era una persona comune e la tragedia avrebbe potuto colpire chiunque."),
        ],
    },
    {
        "video_id": "Ed7oBaMNu2w",
        "title": "Jacky Liang's Family LAWYER REVEALS SHOCKING New Details In BRUTAL SUBWAY MURDER Case!!",
        "clips": [
            ("00:03:16", "00:03:47", "Il vero nome cinese di Jacky Liang: Yang Jai",
             "L'avvocato Jennifer Wu precisa che il vero nome della vittima era Yang Jai (con il cognome Yang anteposto secondo l'uso cinese), poi storpiato e americanizzato dai media in Jacky Liang."),
            ("00:04:13", "00:04:37", "Il figlio undicenne Kevin ignora ancora la morte del padre",
             "Mentre i familiari arrivano negli Stati Uniti per la veglia a Fort Hamilton, il figlio undicenne Kevin non sa ancora che il padre è stato ucciso."),
            ("00:06:26", "00:07:00", "La madre anziana in Cina tenuta all'oscuro per proteggerla",
             "Anche l'anziana madre settantacinquenne di Liang, malata e residente in Cina, non è stata informata dell'omicidio perché la famiglia teme che il dolore le spezzi letteralmente il cuore."),
            ("00:08:53", "00:09:28", "Il sogno americano di Jacky e l'attività di street food",
             "Cuoco apprezzato a Sunset Park per i suoi involtini di riso su prenotazione, Jacky aveva già acquistato l'attrezzatura per aprire un food truck e sponsorizzare il visto del figlio."),
            ("00:10:13", "00:10:53", "Il percorso migratorio dalla Cina al Venezuela fino a New York",
             "Nato a Meiping in Cina, Jacky era emigrato prima in Venezuela per cercare lavoro e infine negli Stati Uniti nel 2022, convinto che con il duro lavoro avrebbe realizzato il suo futuro."),
            ("00:12:26", "00:13:02", "Sei arresti in un anno per il sospettato tredicenne",
             "Emerge che il tredicenne aveva accumulato almeno sei arresti nell'ultimo anno, tra cui la frattura del naso a una compagna di classe e un'aggressione a Coney Island che ha causato un'emorragia cerebrale a un senzatetto."),
            ("00:13:32", "00:14:08", "Precedenti minorili secretati svelati solo in udienza",
             "I precedenti penali del minore erano secretati e sono emersi in aula solo quando i procuratori del Corporation Counsel hanno chiesto il trasferimento in una struttura detentiva sicura."),
            ("00:15:46", "00:16:21", "Pochi giorni prima del tredicesimo compleanno: evitati 9 anni di carcere",
             "L'aggressore aveva 12 anni per una manciata di giorni prima di compierne 13, evitando così una pena minima di nove anni di detenzione nonostante i precedenti percorsi di recupero falliti."),
            ("00:17:29", "00:18:09", "I precedenti del diciassettenne e l'assenza di controllo genitoriale",
             "Anche il diciassettenne aveva precedenti per rapina, possesso d'armi e aggressione a un anziano, ma era libero alle 6:30 del mattino del Giorno del Ringraziamento insieme a un dodicenne e una quindicenne."),
            ("00:20:48", "00:21:21", "La dottrina giuridica dell'eggshell plaintiff per la 15enne",
             "Jennifer Wu richiama il principio legale dell'eggshell plaintiff per spiegare perché anche la quindicenne, pur non accusata di omicidio, debba rispondere penalmente delle conseguenze letali della sua aggressione."),
            ("00:22:45", "00:23:17", "Il cugino veterano US Army scambiato per un soldato cinese",
             "Jimmy, cugino e socio di Jacky nonché veterano dell'esercito americano da 17 anni, durante un'intervista televisiva è stato erroneamente chiesto da un cameraman se avesse servito nell'esercito cinese."),
            ("00:27:05", "00:27:43", "Differenza tra crimine d'odio legale e 'crimine pieno d'odio'",
             "Pur riconoscendo che mancano ancora prove nei telefoni per contestare formalmente l'aggravante dell'odio razziale, l'avvocato lo definisce un 'crimine pieno d'odio' e invoca unità tra tutte le comunità."),
            ("00:28:51", "00:29:15", "Cosa significa giustizia per la famiglia Liang",
             "Per la famiglia, giustizia significa massimo rigore da parte dell'accusa e una modifica della legge di New York affinché anche i dodicenni autori di crimini efferati possano essere giudicati come adulti."),
        ],
        "hooks": [
            ("00:04:26", "00:04:37", "Hook: Il figlio di 11 anni non sa ancora che suo padre è stato ucciso",
             "La rivelazione straziante che il figlio undicenne di Jacky non è ancora stato informato dell'omicidio."),
            ("00:06:38", "00:06:51", "Hook: Perché la madre 75enne in Cina non è stata avvisata",
             "La famiglia teme che una telefonata per annunciare la morte del figlio possa uccidere dal dolore la madre malata."),
            ("00:12:26", "00:12:41", "Hook: Sei arresti in un solo anno per il sospettato 13enne",
             "La scoperta in tribunale della scia di sei arresti violenti accumulati dal tredicenne nell'ultimo anno."),
            ("00:15:46", "00:16:01", "Hook: A pochi giorni dai 13 anni evita 9 anni di carcere",
             "Per una questione di giorni prima del tredicesimo compleanno, l'indagato sfugge a una condanna minima di nove anni."),
            ("00:23:03", "00:23:17", "Hook: Veterano dell'esercito USA scambiato per soldato cinese",
             "L'episodio emblematico del cameraman che chiede a un veterano dell'esercito americano se abbia servito in Cina."),
        ],
        "micro": [
            ("00:03:16", "00:03:26", "MicroClip: Il suo vero nome era Yang Jai",
             "L'avvocato ristabilisce la verità sull'identità della vittima: il suo vero nome era Yang Jai."),
            ("00:07:15", "00:07:26", "MicroClip: A 75 anni preferirei non sapere",
             "La confessione personale dell'avvocato al marito: se avesse 75 anni, preferirebbe non ricevere mai una notizia simile."),
            ("00:16:16", "00:16:27", "MicroClip: Qualunque aiuto abbia ricevuto, non ha funzionato",
             "Un giudizio netto sul fallimento del sistema: qualsiasi percorso di recupero sia stato applicato al minore è fallito."),
            ("00:17:56", "00:18:09", "MicroClip: Alle 6:30 del mattino del Ringraziamento, dov'erano i genitori?",
             "L'interrogativo inquietante su tre minorenni fuori controllo alle 6:30 del mattino nel giorno del Ringraziamento."),
            ("00:27:05", "00:27:17", "MicroClip: Forse non è un 'hate crime', ma è un 'hateful crime'",
             "Una distinzione sottile e potente: anche senza l'aggravante tecnica di crimine d'odio, l'atto resta intriso di odio puro."),
            ("00:27:48", "00:27:55", "MicroClip: L'unico antidoto all'odio è l'amore",
             "La frase simbolo pronunciata dalla famiglia durante la veglia: l'antidoto all'odio è l'amore reciproco."),
        ],
    },
]


def to_seconds(value: str) -> int:
    parts = [int(p) for p in value.split(":")]
    seconds = 0
    for p in parts:
        seconds = seconds * 60 + p
    return seconds


def build(video: dict) -> dict:
    segments = []
    groups = (("clips", ""), ("hooks", ""), ("micro", ""))
    for key, _ in groups:
        for start, end, name, summary in video[key]:
            assert to_seconds(end) - to_seconds(start) >= 4, (video["video_id"], name)
            segments.append({
                "start": start,
                "end": end,
                "name": name,
                "category": CATEGORY,
                "source_title": video["title"],
                "summary": summary,
                "topics": [name],
            })
    return {
        "url": f"https://www.youtube.com/watch?v={video['video_id']}",
        "segments": segments,
        "force_keyframes": True,
        "concurrency": 4,
        "destination": {"folder_id": DESTINATION},
    }


def main() -> None:
    out = pathlib.Path(__file__).resolve().parent
    for video in VIDEOS:
        payload = build(video)
        path = out / f"payload.{video['video_id']}.json"
        path.write_text(json.dumps(payload, ensure_ascii=False, indent=2) + "\n")
        print(f"{path.name}: {len(payload['segments'])} segments")


if __name__ == "__main__":
    main()
