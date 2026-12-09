#!/usr/bin/env python3
"""Spec editoriali del batch 2026-12-08 (Fabio D'Amato + Storie Oltre le Stories).

Tre livelli, come richiesto:
  - clip  : momenti principali, max 60 s
  - hook  : aperture max 15 s, topic che inizia con "Hook" (build_payload.py
            le mappa su category=hook)
  - micro : 1-5 frasi, topic che inizia con "Microclip"

Uso: python3 make_specs_20261208.py
"""
import json
import os

FOLDER = "1RdI5-zd9KDVsGaiKPfKBRwDAVPAqML0q"
OUT = os.path.dirname(os.path.abspath(__file__))

FABIO = {
    "video_id": "86bZE_HwGn8",
    "source_title": (
        "Fabio Damato: la favola Ferragni ha chiesto il conto - "
        "PARTE 1: prima del Pandoro Gate"
    ),
    "source_channel": "Vale tutto di Selvaggia Lucarelli",
    "duration_seconds": 7500,
    "folder_id": FOLDER,
    "clips": [
        # --- clip principali -------------------------------------------------
        (0, 18, "Il mistero della letterina di Sanremo",
         "Chiara Ferragni letterina Piccola Chiara Sanremo autrice testo autori esibizione",
         "Selvaggia apre chiedendo chi ha scritto la letterina «Piccola Chiara»: Fabio conferma che è di Chiara, poi rivista con gli autori."),
        (208, 236, "C'è chi mi ha offerto del denaro",
         "Fabio D'Amato denaro offerte interviste domande concordate Lucarelli responsabilità reputazione",
         "Racconta di aver rifiutato soldi e interviste con domande concordate, rivendicando la responsabilità di ciò che ha fatto."),
        (332, 379, "Vengo in pace",
         "Fabio D'Amato messaggio Selvaggia Lucarelli incontro chiusura cerchio pietismo suicidi",
         "Legge il messaggio con cui ha chiesto a Selvaggia di incontrarla: nessuna rivelazione shock, solo la voglia di chiudere un cerchio."),
        (1460, 1503, "Tutti dicevano che era una cazzata",
         "Fabio D'Amato Chiara Ferragni lasciato lavoro ostilità pregiudizio PR moda sei mesi pentirai",
         "Quando ha lasciato il lavoro per Chiara Ferragni, colleghi e una potente PR della moda gli dicevano che stava facendo una cazzata."),
        (1659, 1708, "Chiara era un cecchino",
         "Chiara Ferragni determinazione meeting bilancio cecchino dipendenti cosa seria amici",
         "Nel primo meeting sul bilancio resta colpito dalla determinazione di Chiara, che ai collaboratori dice che le cose sono diventate serie."),
        (2032, 2084, "Chiara ha lottato per stare con Federico",
         "Chiara Ferragni Federico Fedez PR marchi moda nazionalpopolare Ferragnez posizionamento",
         "Alcune PR e marchi chic non la volevano perché la storia con Fedez la rendeva nazionalpopolare: lei se n'è fregata e ha scelto lui."),
        (2701, 2739, "Privato e pubblico si mescolano",
         "Fabio D'Amato privacy esposizione mediatica caso Ferragni errore on",
         "Per anni ha tenuto il caso Ferragni fuori dalla sfera pubblica, ma ammette che quando sei sempre «on» privato e pubblico finiscono per mescolarsi."),
        (3149, 3196, "La riunione finta dei Ferragnez",
         "De Ferragnez riunione fittizia set ricostruito telecamere dipendenti Chiara Ferragni",
         "I dipendenti raccontano che la riunione era già avvenuta e che il set è stato ricostruito per le telecamere: lui risponde che è stata rifatta sotto i riflettori."),
        (3273, 3311, "Il capro espiatorio",
         "Pandoro Gate capro espiatorio Chiara Ferragni ufficio amministratore delegato assente",
         "Selvaggia gli chiede se si sta difendendo per scaricare Chiara: lui insiste che in ufficio c'era lui, ma che lei c'era come amministratore delegato."),
        (3810, 3863, "L'intuizione: da influencer a testimonial",
         "influencer testimonial marchi moda posizionamento Dior Kate Moss internazionalizzazione beauty",
         "Ha capito prima degli altri che le influencer potevano diventare testimonial credibili dei grandi marchi, non semplici rivenditrici di prodotti."),
        (3929, 3984, "Lancôme e il salto di livello",
         "Lancôme fondotinta Zendaya Lupita Nyong'o mascara Isabella Rossellini Penelope Cruz Chiara Ferragni",
         "La campagna Lancôme con Zendaya, Lupita Nyong'o, Isabella Rossellini e Penelope Cruz è l'esempio della scelta di posizionamento fatta per Chiara."),
        (4150, 4208, "Non ero d'accordo nel fare i Ferragnez",
         "The Ferragnez Amazon Prime video discussione Fabio D'Amato doppione Instagram storytelling",
         "Confessa di non essere stato d'accordo con il progetto The Ferragnez: lo considerava un doppione delle Instagram Stories e non ne condivideva la narrazione."),
        (4503, 4552, "Il discorso di Chiara a Valentina prima di Dior",
         "Chiara Ferragni Valentina Ferragni sfilata Dior posizionamento insicurezza gratitudine sorelle",
         "Racconta il discorso con cui Chiara, prima di una sfilata Dior, ha detto a Valentina di essere grata e di non confrontarsi con chi è più ricco."),
        (4993, 5042, "Fedez: «Viveva della luce riflessa di mia moglie»",
         "Fedez libro ballerino flamenco Fabio D'Amato luce riflessa moglie onnipotente pezze da piedi",
         "Legge il passaggio del libro di Fedez che lo accusa di vivere della luce riflessa di Chiara: lui risponde che è una proiezione e ironizza sui tacchi."),
        (5334, 5390, "La canotta di Sanremo e il fisico",
         "Fedez canotta Sanremo fisico palestra cardio carboidrati screenshottare foto personal trainer",
         "Fedez gli aveva commentato la magrezza e la canotta di Sanremo: scopre che aveva mandato una sua foto al personal trainer per diventare come lui."),
        (5991, 6046, "L'esibizione del privilegio",
         "privilegio attico Chiara Ferragni Carraffitti Milano invidia sociale Sanremo spartiacque",
         "Selvaggia gli chiede perché non è intervenuto sull'ostentazione del privilegio: dice di averlo fatto con più forza dopo Sanremo, vero spartiacque."),
        (6399, 6451, "Sanremo: il momento giusto",
         "Sanremo Chiara Ferragni Amadeus progetto set lago di Como decisione management",
         "Racconta la genesi di Sanremo: Chiara gli disse che Amadeus l'aveva contattata e insieme hanno valutato se fosse il momento giusto."),
        (6910, 6968, "La stola «Pensati Libera»",
         "Pensati Libera stola Maria Grazia Chiuri Dior collettivo artisti meme scala Sanremo",
         "La stola e lo slogan «Pensati Libera» sono un'idea di Maria Grazia Chiuri: speravano diventasse virale e ammette che messaggio e commerciale si sono mescolati."),
        (7220, 7277, "Fedez si prese la luce di Sanremo",
         "Sanremo Fedez Chiara Ferragni luce riflessa camerino screzi giornali televisione",
         "A Sanremo ci furono screzi con il marito: Fedez si prese la luce che in quel momento doveva essere di Chiara, togliendole spazio sui media."),
        (7452, 7498, "Arriviamo al Pandoro Gate",
         "Pandoro Gate dicembre 2022 inchiesta Domani multa Antitrust reazioni domande",
         "Selvaggia arriva al Pandoro Gate: ricorda l'inchiesta del dicembre 2022 e la multa Antitrust arrivata un anno dopo, tra le prime reazioni."),
        # --- hook (<= 15 s) ------------------------------------------------
        (0, 8, "Hook — La letterina di Chiara",
         "letterina Piccola Chiara mistero autrice Sanremo",
         "Cold open: chi ha scritto la letterina di Sanremo?"),
        (208, 220, "Hook — Mi hanno offerto del denaro",
         "denaro offerto rifiutato interviste concordate",
         "«C'è chi mi ha offerto del denaro, ma non mi interessa»."),
        (358, 370, "Hook — Vengo in pace",
         "messaggio Lucarelli vengo in pace chiusura cerchio",
         "Il passaggio del messaggio a Selvaggia: «Vengo in pace»."),
        (1460, 1473, "Hook — Ma è una cazzata",
         "lasciato lavoro Chiara Ferragni cazzata pregiudizio",
         "Le reazioni quando annunciò di andare a lavorare con Chiara Ferragni."),
        (1659, 1673, "Hook — Chiara era un cecchino",
         "Chiara Ferragni cecchino meeting bilancio determinazione",
         "La determinazione di Chiara al primo meeting sul bilancio."),
        (2032, 2045, "Hook — Ha lottato per Federico",
         "Chiara Ferragni Fedez PR marchi lottato nazionalpopolare",
         "I marchi non la volevano con Fedez, lei se n'è fregata."),
        (3291, 3304, "Hook — Chiara Ferragni non c'era",
         "Chiara Ferragni ufficio assente Pandoro capro espiatorio",
         "«In ufficio c'era lui, Chiara Ferragni non c'era»."),
        (4150, 4164, "Hook — Non ero d'accordo sui Ferragnez",
         "The Ferragnez Amazon Prime non d'accordo doppione",
         "Il dissenso sul progetto The Ferragnez."),
        (5390, 5404, "Hook — Fedez voleva diventare te",
         "Fedez voleva diventare Fabio D'Amato fisico personal trainer",
         "La rivelazione sul commento di Fedez al suo fisico."),
        (4993, 5008, "Hook — Ballerino di flamenco",
         "Fedez libro ballerino flamenco Fabio D'Amato",
         "La definizione di Fedez nel suo libro."),
        (7452, 7466, "Hook — Arriviamo al Pandoro Gate",
         "Pandoro Gate inchiesta Domani dicembre 2022",
         "L'ultima domanda apre il Pandoro Gate."),
        # --- microclip (1-5 frasi) ----------------------------------------
        (433, 452, "Microclip — Due ore di flusso di coscienza",
         "due ore flusso di coscienza psicologo chiacchierata",
         "Due ore di chiacchierata no stop, come una seduta dallo psicologo."),
        (3149, 3168, "Microclip — La riunione rifatta sotto le telecamere",
         "riunione già avvenuta set ricostruito De Ferragnez telecamere",
         "La riunione sarebbe già avvenuta e sarebbe stata ricostruita per le telecamere."),
        (3180, 3196, "Microclip — Se era già stata, l'abbiamo rifatta",
         "riunione finale passaggio consegne rifatta telecamere Chiara Ferragni",
         "«Se fosse stata già fatta, probabilmente sì: l'avevamo rifatta sotto le telecamere»."),
        (5511, 5524, "Microclip — Essere il marito di una donna di successo",
         "marito donna successo complicato invidia maschile psicologa",
         "La riflessione sul perché essere il marito di una donna di successo sia complicatissimo."),
        (5014, 5028, "Microclip — Viveva della luce riflessa",
         "Fedez libro luce riflessa moglie onnipotente pezze da piedi",
         "Le parole di Fedez su di lui, tra luce riflessa e onnipotenza."),
        (5220, 5225, "Microclip — Sarei andato altrove",
         "voci management Fedez sarei andato altrove",
         "Sulle voci di un management imposto da Fedez: «Sarei andato altrove»."),
        (7373, 7388, "Microclip — Non era più affidabile",
         "Chiara Ferragni agitazione personale lavoro affidabile complicato",
         "Chiara era agitata sul piano personale e questo impattava sul lavoro, ma restava affidabile."),
        (7399, 7410, "Microclip — Quattro o cinque del mattino",
         "Sanremo notte fine ritorno casa quattro cinque carico emotivo",
         "La notte della fine di Sanremo è tornato a casa alle 4-5, sfiancato dal carico emotivo."),
        (5078, 5097, "Microclip — Vuoi rispondere al marito del tuo capo?",
         "marito capo Fedez rispondere battuta Fabio D'Amato sciampi",
         "«Io non ho mai litigato con Fedez. Vuoi rispondere al marito del tuo capo?»."),
    ],
}

STORIE = {
    "video_id": "ZOn-lIJ9Dic",
    "source_title": (
        "(S1:EP3) Chiara Ferragni e Francesca Ferragni: essere fragili è ok! | "
        "Storie Oltre Le Stories"
    ),
    "source_channel": "Valentina Ferragni",
    "duration_seconds": 3263,
    "folder_id": FOLDER,
    "clips": [
        # --- clip principali -------------------------------------------------
        (22, 57, "Perché parlare di fragilità",
         "Valentina Ferragni fragilità podcast Storie Oltre le Stories Chiara Francesca sorelle Olsen",
         "Valentina apre la puntata sulle fragilità con Chiara e Francesca, presentandole come le sorelle Olsen di casa."),
        (260, 318, "Sentirsi outsider e rifugiarsi nei social",
         "Chiara Ferragni adolescenza Cremona outsider gruppo amici social identità",
         "Chiara racconta di essersi sentita un'outsider nell'adolescenza, senza un gruppo, e di quanto questo l'abbia spinta verso i social."),
        (597, 632, "Genitori severi ma zero competizione",
         "genitori Ferragni severi permissivi mamma papà zero competizione rivalità figlie preferite",
         "Le tre sorelle sono cresciute con regole severe ma senza favoritismi: zero competizione e la certezza di essere amate allo stesso modo."),
        (699, 751, "Il lavaggio del cervello della mamma",
         "mamma Ferragni canzone nanna lavaggio del cervello sicurezza grandi cose premio Nobel",
         "La mamma ripeteva ogni giorno che avrebbero potuto fare qualsiasi cosa: un «lavaggio del cervello» che ha dato sicurezza ma anche paranoia."),
        (785, 824, "I traumi prima dei cinque anni",
         "traumi infantili cinque anni terapista infanzia serena sicurezza bambini",
         "Il terapista le ha spiegato che i traumi peggiori sono quelli vissuti prima dei 5 anni: un'infanzia serena rende più facile affrontare il resto."),
        (991, 1037, "Figlia di, sorella di, moglie di",
         "Chiara Ferragni figlia di sorella di moglie di oneri onori vantaggi difficoltà",
         "Essere «figlia di, sorella di, moglie di» porta vantaggi ma anche oneri: Chiara lo definisce oneri e onori."),
        (1051, 1103, "Le sorelle maggiori",
         "Chiara Ferragni anno difficoltà sorelle maggiori forza famiglia supporto",
         "Nel periodo di difficoltà Chiara dice che Francesca e Valentina sono diventate le sorelle maggiori, dandole la forza per rialzarsi."),
        (2204, 2261, "Le donne forti spaventano gli uomini",
         "donne forti indipendenti uomini ego minacciati renderti più piccola relazioni",
         "Tutte si considerano donne forti: secondo loro gli uomini le vogliono indipendenti, ma poi pochissimi non si sentono minacciati e cercano di renderle più piccole."),
        (2261, 2309, "Relazioni tossiche e uomini sicuri",
         "relazioni tossiche uomini sicuri rispetto successo fidanzata gelosia",
         "Ammettendo di aver accettato relazioni tossiche, Chiara racconta di aver scelto un uomo non intimorito dalla sua forza."),
        (2375, 2427, "Pochissimi uomini reggono il successo",
         "partner gelosi successo fidanzata coppie amiche donne carriera uomini razionale",
         "Molti uomini capiscono razionalmente il successo delle partner, ma pochissimi riescono a viverlo bene."),
        (2606, 2643, "Siete la mia più grande ispirazione",
         "sorelle ispirazione cuore aperto piangere cuore di ghiaccio Elsa",
         "Nel momento di cuore aperto Chiara dice alle sorelle che sono la sua più grande ispirazione, tra lacrime e ironia."),
        (2653, 2710, "L'anno più merda, la famiglia come faro",
         "anno difficile famiglia mamma supporto faro luce speranza ripartenza",
         "Racconta l'anno più difficile: senza la mamma e le sorelle non sarebbe riuscita a uscirne, sono state il suo faro."),
        (2739, 2771, "Vi ho dato per scontato",
         "Francesca Ferragni rapporto sorelle supporto dato per scontato crescita",
         "Francesca ammette di aver dato per scontato il rapporto con le sorelle e il loro supporto, capendolo solo crescendo."),
        (2984, 3035, "Boys don't cry",
         "boys don't cry piangere emozioni mascolinità debolezza sexy uomini",
         "Secondo loro gli uomini dovrebbero piangere di più: mostrare le emozioni non è debolezza, è la cosa più sexy."),
        (3174, 3222, "Non bisogna essere Wonder Woman",
         "Wonder Woman perfezionismo mamma sopravvivere giorni no accettazione",
         "Chiara sta imparando che non bisogna essere sempre Wonder Woman: ci sono giorni no, e l'importante è sopravvivere."),
        # --- hook (<= 15 s) ------------------------------------------------
        (22, 37, "Hook — Parliamo di fragilità",
         "fragilità podcast Storie Oltre le Stories",
         "«Voglio affrontare il tema delle fragilità»."),
        (282, 296, "Hook — Mi sentivo un'outsider",
         "adolescenza outsider gruppo social",
         "L'adolescenza da outsider e la spinta verso i social."),
        (619, 632, "Hook — Zero competizione",
         "sorelle competizione rivalità genitori",
         "«Fra di noi zero competizione, zero rivalità»."),
        (715, 729, "Hook — Mi ha fatto sentire capace",
         "mamma sicurezza capace qualsiasi cosa",
         "La mamma le ha fatto sentire di poter fare qualsiasi cosa."),
        (955, 970, "Hook — Il desiderio di essere vista",
         "desiderio essere vista identità adolescenza",
         "«Avevo tantissimo questo desiderio di essere vista»."),
        (991, 1006, "Hook — Oneri e onori",
         "figlia di sorella di moglie di oneri onori",
         "Essere la figlia, la sorella, la moglie di qualcuno: oneri e onori."),
        (2204, 2218, "Hook — Le donne forti spaventano",
         "donne forti spaventano uomini",
         "«Questa cosa spaventa gli uomini?»."),
        (2223, 2238, "Hook — Pochi uomini non si sentono minacciati",
         "uomini minacciati ego renderti più piccola",
         "Pochi uomini non si sentono minacciati da una donna forte."),
        (2606, 2621, "Hook — La mia più grande ispirazione",
         "sorelle ispirazione cuore aperto",
         "Chiara alle sorelle: «Siete la mia più grande ispirazione»."),
        (2659, 2673, "Hook — La merda più merda assoluta",
         "anno difficile merda supporto famiglia",
         "L'anno più duro e il supporto della famiglia."),
        (2984, 2998, "Hook — Boys don't cry",
         "boys don't cry piangere emozioni",
         "Gli uomini dovrebbero piangere di più."),
        (3174, 3189, "Hook — Wonder Woman",
         "Wonder Woman perfezionismo non sempre al massimo",
         "Non bisogna essere sempre Wonder Woman."),
        # --- microclip (1-5 frasi) ----------------------------------------
        (318, 340, "Microclip — Le cose che ti fanno soffrire",
         "soffrire crescita cose necessarie consapevolezza",
         "«Le cose che ti servono più nella vita sono quelle che ti fanno soffrire»."),
        (595, 619, "Microclip — La mamma super severa",
         "mamma severa insegnamenti importanti figlia",
         "La mamma era severissima, ma le ha insegnato le cose più importanti."),
        (983, 991, "Microclip — Se fossimo nati da genitori differenti",
         "genitori differenti destino identità",
         "«Chissà se sarebbe mai successa se fossimo nati da genitori differenti»."),
        (2284, 2293, "Microclip — Non era intimorita dalla forza",
         "uomo non intimorito forza successo",
         "Ha scelto un uomo che non era intimorito dalla sua forza."),
        (2643, 2653, "Microclip — Cuore di ghiaccio",
         "cuore ghiaccio Elsa ironia sorelle",
         "«Io ho il cuore di ghiaccio. Elsa»."),
        (2730, 2739, "Microclip — La t-shirt rubata",
         "t-shirt rubata orologio 2009 sorelle",
         "«Vi ho rubato quella t-shirt. Nel 2009. E quell'orologio che non trovi»."),
        (3047, 3057, "Microclip — A volte non piacersi è ok",
         "non piacersi accettazione",
         "«A volte non piacersi è ok»."),
        (3180, 3194, "Microclip — Non tutti i giorni al massimo",
         "non tutti i giorni massimo sopravvivere",
         "«Non si può essere tutti i giorni al massimo: bisogna sopravvivere»."),
        (756, 776, "Microclip — Tu farai grandi cose",
         "mamma grandi cose premio Nobel paranoia aspettative",
         "«Tu farai grandi cose quando sarai grande»: uno stimolo che però generava anche paranoia."),
    ],
}


def to_seconds(stamp):
    parts = [int(p) for p in stamp.split(":")]
    if len(parts) == 3:
        h, m, s = parts
    else:
        h, (m, s) = 0, parts
    return h * 3600 + m * 60 + s


def stamp(sec):
    if sec >= 3600:
        return f"{sec // 3600}:{(sec % 3600) // 60:02d}:{sec % 60:02d}"
    return f"{sec // 60}:{sec % 60:02d}"


def build(spec):
    clips = []
    for start, end, topic, vector, summary in spec["clips"]:
        dur = end - start
        if topic.startswith("Hook"):
            limit = 15
        elif topic.startswith("Microclip"):
            limit = 30
        else:
            limit = 60
        assert 0 < dur <= limit, f"{spec['video_id']} {topic}: {dur}s > {limit}s"
        assert end <= spec["duration_seconds"], f"{spec['video_id']} {topic}: end oltre durata"
        clips.append({
            "start": stamp(start),
            "end": stamp(end),
            "topic": topic,
            "vector": vector,
            "summary": summary,
        })
    out = {
        "video_id": spec["video_id"],
        "source_title": spec["source_title"],
        "source_channel": spec["source_channel"],
        "duration_seconds": spec["duration_seconds"],
        "folder_id": spec["folder_id"],
        "clips": clips,
    }
    return out


def main():
    for spec in (FABIO, STORIE):
        data = build(spec)
        path = os.path.join(OUT, f"spec.{spec['video_id']}.json")
        with open(path, "w") as fh:
            json.dump(data, fh, ensure_ascii=False, indent=2)
        kinds = {"clip": 0, "hook": 0, "micro": 0}
        for c in data["clips"]:
            kinds["hook" if c["topic"].startswith("Hook") else
                  "micro" if c["topic"].startswith("Microclip") else "clip"] += 1
        print(f"{path}: {len(data['clips'])} segmenti "
              f"({kinds['clip']} clip, {kinds['hook']} hook, {kinds['micro']} micro)")


if __name__ == "__main__":
    main()
