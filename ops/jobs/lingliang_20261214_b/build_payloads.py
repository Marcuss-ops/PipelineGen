#!/usr/bin/env python3
"""Build batch 2 of the Ling Liang POST /api/clips/process payloads.

Destination: Clip/Crime/LingLiang (1Sw7tgS5hMwqPo5G6ukwBclHddCQ_-qUR), flat.
Wire shape: internal/capabilities/youtube/dto/types.go::ExtractRequest.
"""
import json
import pathlib

DESTINATION = "1Sw7tgS5hMwqPo5G6ukwBclHddCQ_-qUR"
CATEGORY = "crime"

VIDEOS = [
    {
        "video_id": "FvKQIMLX_Fg",
        "title": "What Justice Are You Asking For? Jacky Liang, Anti-Blackness & Selective Outrage",
        "clips": [
            ("00:01:47", "00:02:26", "Che giustizia si chiede se gli arresti sono già avvenuti?",
             "L'autrice interroga chi manifesta sul ponte di Brooklyn chiedendo quale ulteriore giustizia pretenda, dato che tutti e tre i minori sono già stati arrestati e incriminati."),
            ("00:04:21", "00:05:01", "Il parallelo con il caso dei Central Park Five",
             "Viene tracciato un parallelo con i Central Park Five del 1989 per mettere in guardia contro il giustizialismo mediatico e politico verso adolescenti neri prima del processo."),
            ("00:06:52", "00:07:31", "La campagna del 1989 per la pena di morte",
             "Si ricorda come nel maggio 1989 furono spesi 85.000 dollari in inserzioni sui giornali di New York per invocare la pena di morte contro cinque ragazzi poi risultati innocenti."),
            ("00:09:31", "00:10:03", "Critica al linguaggio disumanizzante contro un dodicenne",
             "Viene criticata duramente la scelta di definire 'animale' un bambino di dodici anni e invocare ritorsioni prima ancora che un tribunale si pronunci."),
            ("00:11:36", "00:12:14", "Distrazione politica e gestione dei fondi federali",
             "Secondo il commento, l'isteria razziale viene sfruttata per distrarre l'opinione pubblica dallo spostamento di fondi federali verso opere monumentali a Washington DC."),
            ("00:16:30", "00:17:03", "La retorica da linciaggio e la perdita di umanità",
             "Definire gli esseri umani 'animali' o 'mostri' richiama la mentalità dei linciaggi storici e serve a giustificare la sospensione delle garanzie legali per i minori."),
            ("00:18:51", "00:19:26", "Contrarietà ai processi da adulti per gli under 15",
             "L'autrice ribadisce che i minori sotto i 15 anni non dovrebbero mai essere processati come adulti, pur dovendo rispondere delle proprie azioni in sede minorile."),
            ("00:23:20", "00:23:57", "Contro la colpevolizzazione collettiva degli afroamericani",
             "Viene respinta l'idea che l'intera comunità nera debba rispondere collettivamente delle azioni criminali commesse da tre singoli adolescenti."),
            ("00:26:10", "00:26:48", "Il precedente di Latasha Harlins nel 1991",
             "Si rievoca l'omicidio della quindicenne Latasha Harlins nel 1991 a Los Angeles, la cui assassina fu condannata senza scontare nemmeno un giorno di carcere."),
            ("00:28:39", "00:29:10", "Il caso di Cyrus Carmack-Belton e l'assoluzione del 2026",
             "Viene citato il caso del quattordicenne Cyrus Carmack-Belton, ucciso alla schiena in South Carolina, per il quale l'imputato è stato assolto nel giugno 2026 senza analoga indignazione nazionale."),
            ("00:32:30", "00:33:05", "La morte dell'autista Uber Mohamed Yusuf in Minnesota",
             "Si sottolinea l'assenza di copertura mediatica nazionale per Mohamed Yusuf, autista immigrato ucciso in Minnesota il cui presunto aggressore è stato rilasciato su cauzione."),
            ("00:34:34", "00:35:14", "Statistiche sulla criminalità violenta a New York",
             "I dati cittadini mostrano oltre 61.000 vittime nere di crimini violenti contro circa 18.400 vittime asiatiche, dimostrando che anche i cittadini neri subiscono l'insicurezza urbana."),
            ("00:39:39", "00:40:19", "Stop AAPI Hate condanna la retorica anti-nera",
             "Anche organizzazioni asiatico-americane come Stop AAPI Hate hanno condannato i messaggi razzisti anti-neri emersi attorno al caso Liang."),
            ("00:42:18", "00:42:55", "L'operato del sindaco Zohran Mamdani",
             "Vengono elencate le azioni già compiute dal sindaco Mamdani: visita alla famiglia, condanna pubblica e intervento federale per accelerare i visti dei parenti dalla Cina."),
            ("00:45:16", "00:45:54", "La consigliera Susan Zhuang e la giustizia riparativa",
             "Si evidenzia come la consigliera Susan Zhuang, tra le principali promotrici delle proteste, abbia ottenuto l'archiviazione di un'accusa di aggressione a un capo NYPD tramite un programma di giustizia riparativa."),
            ("00:51:45", "00:52:24", "Giustizia contro vendetta: il valore del giusto processo",
             "La giustizia richiede prove e giusto processo basato sulla legge, non la vendetta dettata dall'emotività o dalla pressione dell'opinione pubblica."),
        ],
        "hooks": [
            ("00:01:47", "00:01:56", "Hook: Che giustizia state chiedendo esattamente?",
             "La domanda centrale del video: quale giustizia viene chiesta in piazza se i tre sospettati sono già stati arrestati?"),
            ("00:09:31", "00:09:38", "Hook: Un bambino di 12 anni definito 'animale'",
             "La denuncia dell'uso del termine 'animale' riferito all'indagato dodicenne."),
            ("00:14:58", "00:15:13", "Hook: La presunzione di innocenza ha un colore",
             "La provocazione sul fatto che il principio di innocenza fino a prova contraria sembri non applicarsi agli imputati neri."),
            ("00:26:38", "00:26:48", "Hook: Condannata per aver ucciso una quindicenne, zero giorni di carcere",
             "Il ricordo della condanna senza reclusione per l'uccisione della quindicenne Latasha Harlins."),
            ("00:45:27", "00:45:35", "Hook: Accuse archiviate grazie alla giustizia riparativa",
             "Il paradosso politico di chi chiede pene esemplari dopo aver beneficiato in prima persona della giustizia riparativa."),
        ],
        "micro": [
            ("00:04:12", "00:04:21", "MicroClip: Non abbiamo imparato nulla dai Central Park Five?",
             "Un richiamo secco alla memoria storica sugli errori giudiziari alimentati dal panico mediatico."),
            ("00:14:22", "00:14:37", "MicroClip: Responsabilità per un dodicenne, ma chi controlla Washington?",
             "Il contrasto tra il rigore invocato contro un dodicenne e l'assenza di controllo verso chi detiene il potere politico."),
            ("00:16:37", "00:16:52", "MicroClip: Questa retorica ha il sapore dei linciaggi",
             "L'avvertimento crudo sulla pericolosità di un linguaggio che richiama le folle da linciaggio."),
            ("00:22:21", "00:22:34", "MicroClip: I bambini restano bambini anche davanti a fatti orribili",
             "La sintesi del principio secondo cui responsabilità e riabilitazione minorile non si escludono a vicenda."),
            ("00:50:44", "00:50:51", "MicroClip: Chiedetevi sempre: chi ci guadagna?",
             "La domanda chiave per decifrare le tensioni razziali amplificate sui social media: chi ne trae vantaggio?"),
            ("00:51:45", "00:51:59", "MicroClip: Quella che chiamate giustizia è solo vendetta",
             "La distinzione netta tra la giustizia basata sulle prove e il desiderio emotivo di vendetta."),
        ],
    },
    {
        "video_id": "6MmR_cxZFUM",
        "title": "Jacky Liang's family attends vigil at Brooklyn subway station",
        "clips": [
            ("00:00:00", "00:00:34", "Veglia a lume di candela alla stazione di Fort Hamilton Parkway",
             "Centinaia di persone si uniscono alla famiglia di Jacky Liang fuori dalla stazione della metropolitana di Fort Hamilton Parkway a Brooklyn per una veglia in sua memoria."),
            ("00:00:53", "00:01:27", "National Jacky Liang Day e cerimonia sulla banchina",
             "Nel giorno proclamato National Jacky Liang Day, i familiari arrivati con visti accelerati svolgono un rito tradizionale sulla banchina dove è avvenuta l'aggressione."),
            ("00:01:33", "00:02:06", "La metafora delle bacchette del cugino per invocare unità",
             "Il cugino di Jacky, ricordando la sua professione di cuoco, usa l'immagine delle bacchette — facili da spezzare da sole ma indistruttibili insieme — per chiedere unità."),
            ("00:02:53", "00:03:28", "Proposta di legge dell'onorevole Lester Chang per aggravare le pene",
             "Il deputato statale Lester Chang annuncia di voler intitolare a Jacky Liang una proposta di legge che inasprisce le pene per i crimini violenti commessi sui mezzi pubblici, anche da minorenni."),
        ],
        "hooks": [
            ("00:00:16", "00:00:24", "Hook: Un nuovo piano per inasprire le pene nella metropolitana",
             "L'annuncio di una proposta legislativa dedicata a Liang per aumentare le condanne per chi aggredisce nei trasporti."),
            ("00:01:00", "00:01:11", "Hook: Ci sentiamo invisibili come asiatici in questa comunità",
             "Lo sfogo emotivo di una partecipante alla veglia sul senso di invisibilità vissuto dalla comunità asiatica."),
            ("00:01:40", "00:01:50", "Hook: Una bacchetta si spezza subito, venti insieme non si spezzano",
             "La metafora delle bacchette pronunciata dal cugino per trasformare il lutto in coesione sociale."),
        ],
        "micro": [
            ("00:00:53", "00:01:05", "MicroClip: Piangevo per la rabbia e per sentirci così invisibili",
             "La testimonianza diretta della frustrazione provata dai manifestanti durante la veglia."),
            ("00:01:40", "00:01:50", "MicroClip: La forza delle bacchette unite",
             "Il messaggio simbolo della veglia: solo restando uniti si diventa impossibili da spezzare."),
            ("00:02:37", "00:02:53", "MicroClip: Spero che la prossima tendenza mondiale sia l'empatia",
             "Il messaggio scritto su uno dei cartelli lasciati al memoriale fuori dalla stazione."),
        ],
    },
    {
        "video_id": "xVHjV3YFEPs",
        "title": "Zohran Mamdani Reacts To People Who Criticized His Response To Jacky Liang's Death",
        "clips": [
            ("00:00:39", "00:01:14", "Condanna di una nuova aggressione in metro e sicurezza urbana",
             "Il sindaco Zohran Mamdani condanna una nuova aggressione avvenuta sulla banchina di Elmhurst ai danni di un ventitreenne, ribadendo l'impegno a garantire viaggi sicuri a tutti i newyorkesi."),
            ("00:01:14", "00:01:52", "Senso di appartenenza e tutela dei newyorkesi asiatici",
             "Mamdani riconosce che l'omicidio di Liang ha spinto molti cinesi e asiatico-americani a denunciare molestie e a chiedersi se appartengano davvero alla città, promettendo risposte concrete."),
            ("00:01:52", "00:02:30", "La telefonata al Presidente per i visti dei familiari dalla Cina",
             "Il sindaco racconta di aver chiamato il Presidente dopo l'incontro con il cugino Jimmy, ottenendo l'approvazione rapida dei visti sia per i parenti di Liang sia per le vittime del crollo di Flatbush."),
            ("00:02:35", "00:03:11", "Arrivo dei familiari a NYC e scuse ai leader AAPI",
             "Mamdani annuncia che tutti i familiari di Liang sono arrivati dalla Cina e rivela di essersi scusato con oltre 30 leader AAPI per il ritardo nella sua prima dichiarazione ufficiale, istituendo incontri trimestrali."),
        ],
        "hooks": [
            ("00:00:06", "00:00:19", "Hook: Un altro giovane aggredito da un gruppo di teenager in metro",
             "La domanda dei cronisti al sindaco su un nuovo pestaggio da parte di adolescenti avvenuto il giorno prima in metropolitana."),
            ("00:02:18", "00:02:30", "Hook: Ho chiamato il Presidente per far arrivare la famiglia dalla Cina",
             "Il retroscena istituzionale sulla chiamata tra il sindaco di New York e il Presidente per sbloccare i visti."),
            ("00:02:52", "00:03:04", "Hook: Ho iniziato l'incontro chiedendo scusa per il mio ritardo",
             "L'ammissione pubblica del sindaco di essersi scusato con i rappresentanti della comunità asiatica."),
        ],
        "micro": [
            ("00:01:31", "00:01:41", "MicroClip: Chi ha costruito questa città si chiede se ne faccia parte",
             "La riflessione del sindaco sul disagio dei cittadini asiatici che hanno contribuito a costruire New York ma oggi non si sentono al sicuro."),
            ("00:02:41", "00:02:52", "MicroClip: Tutta la famiglia di Jacky è ora a New York",
             "La conferma ufficiale che tutti i parenti provenienti dalla Cina sono finalmente giunti a New York."),
            ("00:03:00", "00:03:17", "MicroClip: Scuse per il ritardo e impegni concreti ogni tre mesi",
             "La sintesi della risposta alle critiche: scuse per la lentezza iniziale e tavoli permanenti ogni trimestre."),
        ],
    },
]


def to_seconds(value: str) -> int:
    seconds = 0
    for part in value.split(":"):
        seconds = seconds * 60 + int(part)
    return seconds


def build(video: dict) -> dict:
    segments = []
    for key in ("clips", "hooks", "micro"):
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
