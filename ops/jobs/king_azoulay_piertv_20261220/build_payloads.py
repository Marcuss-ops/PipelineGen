#!/usr/bin/env python3
"""Build clips/process payloads for the King Azoulay PierTv batch (2026-12-20).

Same wire shape as ../king_azoulay_20261213/build_payloads.py (source of truth:
internal/capabilities/youtube/dto/types.go, ExtractRequest / Segment, strict
decode). Editorial texts in ITALIAN; source videos and transcripts in English.
"""
import json
import os

HERE = os.path.dirname(os.path.abspath(__file__))
FOLDER = "1RQRsDSOjyn1s1z5g8hTFBy1FOsgCOP38"  # Clip/PierTv/King Azoulay

VIDEOS = [
    {
        "file": "process_Eey2rIj_OcA.json",
        "id": "Eey2rIj_OcA",
        "title": "King Azoulay RUSHED To HOSPITAL After Getting DESTROYED By Natan Marcon",
        "channel": "Jon Bravo Films",
        "people": ["King Azoulay", "Natan Marcon", "Jon Bravo"],
        "clips": [
            ("00:03", "01:00", "Jon Bravo: Azoulay sputato, smascherato e picchiato da Marcon",
             "Jon Bravo apertura Azoulay sputato smascherato picchiato naso rotto Marcon",
             "Jon Bravo apre con il resoconto dell'incontro: Natan Marcon ha sputato su Azoulay, l'ha smascherato davanti alla famiglia e l'ha ridotto con il naso fracassato nell'angolo del ring."),
            ("02:02", "03:51", "Il match: combo sul naso, falli sporchi e il fratello Dylan sul ring",
             "match combo uno due naso rotto falli sporchi occhiata gomitate timeout fratello Dylan ring",
             "Al primo round Azoulay incassa la combo che gli frattura il naso, poi prova le vie sporche: gomitate, dita negli occhi e un timeout illegale; anche il fratello Dylan prova a intervenire senza successo."),
            ("03:53", "05:26", "Le ultime 24 ore: regole cambiate ogni ora per paura del record di Marcon",
             "ultime 24 ore cambio regole ogni ora contratto record 20 combattimenti paura disdetta organizzazione",
             "Prima dell'incontro Azoulay renegotia di continuo: scoperto che Marcon ha 20 combattimenti e non uno, prova a cambiare le regole ogni ora sperando che l'avversario si ritiri; Marcon accetta tutto e persino restituisce parte del pagamento."),
            ("06:36", "07:56", "Dopo il KO: es soci, vittime e donne festeggiano ma temono la sua reazione",
             "dopo KO telefono es soci vittime donne messaggi minacce preoccupazione reazione impazzire",
             "Jon Bravo racconta che dopo il match il suo telefono è esploso: ex soci e vittime di Azoulay festeggiano, ma scrivono tutti la stessa cosa — conoscono quella faccia e temono che ora possa fare qualcosa di estremo."),
            ("08:34", "09:38", "Notte in ospedale per il naso rotto: fine della carriera da pugile?",
             "ospedale notte naso rotto frattura rinoplastica fine carriera pugile fonti",
             "Secondo le fonti di Jon Bravo, Azoulay ha passato la notte in ospedale per il naso gravemente fratturato: avendo già subìto una rinoplastica, l'infortunio potrebbe chiudere la sua carriera pugilistica."),
        ],
        "hooks": [
            ("04:27", "04:42", "Marcon: ha firmato il contratto, poi ha scoperto che nel mio record non c'è 1 combattimento ma 20, e cambia le regole ogni ora."),
            ("05:58", "06:12", "Marcon: non mi interessano regole o soldi, è una persona cattiva che ha ferito tanta gente buona, voglio solo picchiarlo."),
            ("07:46", "07:56", "Un'ex socia di Azoulay avverte: quella faccia l'ho già vista, ora impazzirà, sono preoccupata."),
            ("09:57", "10:07", "Il padre David promette: domani lo picchia, lo manda all'inferno e sarà l'ultima volta che combatte."),
        ],
        "micros": [
            ("07:57", "08:12", "Dentro di me ci sono due persone: il Ben gentile e il demone. Quando esce, non mi riconosco più."),
            ("08:40", "08:52", "Azoulay è stato in ospedale tutta la notte a cercare di sistemare un naso male rotto."),
            ("00:52", "01:00", "Bendover ha bannato le mie parole, bannato tutto: non posso parlarne, ma ho una sorpresa per Bendover."),
            ("01:49", "01:59", "Lui non è nessuno: torna da Rachel, torna dalla mamma, sei una persona cattiva."),
        ],
    },
    {
        "file": "process_0iV86_sHiX4.json",
        "id": "0iV86_sHiX4",
        "title": "King Azoulay ATTACKED ME & NOW It's TIME for REVENGE!",
        "channel": "Jon Bravo Films",
        "people": ["King Azoulay", "Jon Bravo"],
        "clips": [
            ("02:47", "04:15", "La live col ragazzino: la chat nomina Jon Bravo e Azoulay vede un fantasma",
             "live ragazzino chat impazzisce nomina Jon Bravo fantasma avversario Mark ammo ossessione",
             "Azoulay va in live con un ragazzino innocente: basta che la chat nomini Jon Bravo, l'opponente di Marcon, e lui si altera visibilmente, accusando Bravo di voler fornire munizioni al suo avversario."),
            ("05:52", "07:04", "Il monologo dell'ascensione: odiato che un ebreo israeliano sia così potente",
             "monologo ascensione ebreo israeliano potente sharmuta continuo a salire dio fantasia",
             "Nella live Azoulay sostiene che Jon Bravo lo insulti perché non sopporta che un ebreo israeliano sia potente: qualunque cosa faccia, lui continua a salire, fino al monologo in cui si proclama un dio."),
            ("08:58", "12:58", "La bugia della casa bruciata a Calabasas smontata articolo per articolo",
             "bugia casa bruciata Calabasas 2019 incendi skater artist demolizione trattore valore 2 milioni 12 milioni 80 case",
             "Jon Bravo dimostra con annunci e articoli che la casa bruciata negli incendi di Calabasas del 2019 apparteneva a un noto artista skater: Azoulay si è solo fatto fotografare al demolimento col trattore, e la villa vale 2-2,4 milioni, non i 12 milioni vantati."),
            ("12:59", "14:19", "Chi è davvero ossessionato: 10 video in un anno e mezzo, quasi tutti demonetizzati",
             "ossessione inversione 10 video anno e mezzo demonetizzati visualizzazioni peggiori non dorme la notte prospera",
             "Jon Bravo ribalta l'accusa di ossessione: in un anno e mezzo ha pubblicato 10 video su Azoulay, per lo più demonetizzati e tra i peggiori della sua pagina; è Azoulay che, al solo nominare Bravo, esplode per 30 minuti in diretta."),
        ],
        "hooks": [
            ("06:32", "06:47", "Qualsiasi hit piece su di me mi rende solo più potente: mi fa sentire come un dio."),
            ("08:37", "08:52", "Un uomo senza soldi è un uomo senza voce: quando la mia casa è bruciata l'ho ricostruita. Cash."),
            ("12:43", "12:58", "Valgo oltre 100 milioni di dollari, ho 80 case e una villa da 12 milioni: che diavolo stai dicendo?"),
            ("13:58", "14:13", "John Bravo non dorme la notte perché King Azoulay sta prosperando."),
        ],
        "micros": [
            ("06:47", "07:02", "Sono il dio di Zulai, un dio fra questi umani: loro sono nullità, spazio sprecato."),
            ("14:21", "14:36", "Gesù migliore di me? No. Non bevo, non fumo, non faccio male a nessuno: siamo uguali."),
            ("01:58", "02:10", "Questo tizio, io sono la sua vita: lo nutro io, nutro i suoi figli futuri. È il più grande perdente del mondo."),
            ("04:48", "04:57", "Ha cambiato nome perché odia il suo vero nome: si chiama Jonathan Brody ma voleva farsi chiamare John Bravo."),
        ],
    },
    {
        "file": "process_qHb2Oeo_g6A.json",
        "id": "qHb2Oeo_g6A",
        "title": "King Azoulay Gets BRUTALLY DESTROYED at His Own Fight Press Conference",
        "channel": "daddywelz",
        "people": ["King Azoulay", "Natan Marcon", "daddywelz"],
        "clips": [
            ("00:43", "02:17", "La conferenza inizia con il doppio rage quit e la promessa mancata",
             "conferenza stampa doppio rage quit promessa primo round gioco col cibo secondo round mangio donne violenza statistica",
             "Alla conferenza stampa Azoulay, che aveva promesso di giocare col cibo nel primo round e di mangiarlo nel secondo, esce di scena due volte per la rabbia e arriva anche la gaffe: secondo lui le donne sono statisticamente più violente degli uomini."),
            ("02:28", "03:55", "Banconote in mano alla platea e la frecciata di Marcon: la mamma ti ha dato soldi per il cibo",
             "banconote 20 dollari 100 dollari taglio capelli charity mamma soldi cibo peoples champ",
             "Azoulay distribuisce banconote da 20 e persino da 100 dollari alla platea, finché Natan Marcon lo frena in diretta: smettila di dare soldi, la tua mamma ti ha dato i soldi per il cibo."),
            ("04:18", "06:05", "Natan al microfono: Bendover ha bannato le mie parole, io ho una sorpresa per lui",
             "microfono banned my words sorpresa maglietta Queen Azule grape juice free speech ipocrisia silenzio critici",
             "Marcon rivela al microfono che Azoulay lo ha vincolato a non parlare: ha cambiato atteggiamento da nemico ad amico e annuncia una sorpresa, la maglietta Queen Azule grape juice, mentre l'autore nota l'ipocrisia di chi si proclama difensore della free speech ma silenzia i critici."),
            ("06:25", "08:20", "Face to face: la battuta del bacio, Rachel e David, e Azoulay esce di scena",
             "face to face paura bacio madre Rachel padre David esplosione rage quit sicurezza",
             "Al face to face Azoulay dice di temere un bacio, ma Marcon cita la madre Rachel e il padre David: Azoulay esplode, va in bestia trattenuto dalla sicurezza ed esce di scena per la prima volta."),
            ("10:23", "11:36", "Lo sputo in faccia e la seconda uscita: un pestaggio verbale prima del match",
             "sputo faccia confronto altezza seconda uscita di scena pestaggio verbale prison Rachel",
             "Marcon promette che dopo avergli spaccato la faccia sarà anche il suo pugile preferito, poi sputa in faccia ad Azoulay: ne segue la seconda uscita di scena, un vero pestaggio verbale prima dell'incontro."),
        ],
        "hooks": [
            ("01:18", "01:30", "Azoulay: primo round gioco col cibo, secondo round lo mangio, alla fine sarà ko."),
            ("08:28", "08:40", "Marcon: puoi bannarmi ma non banni le mie parole, tutti conoscono la verità su di te."),
            ("10:11", "10:23", "Marcon: dopo che ti avrò spaccato la faccia, sarò anche il tuo pugile preferito."),
            ("09:26", "09:36", "Azoulay: nessuno al mondo è ossessionato da me come John Bravo, al punto che fa paura."),
        ],
        "micros": [
            ("05:09", "05:18", "A me piace il succo d'arancia, sinceramente. Il tuo succo è quello d'uva."),
            ("03:41", "03:47", "Ben, smettila di dare soldi: la mamma ti ha dato soldi per il cibo."),
            ("02:11", "02:17", "Lo sapete che statisticamente le donne sono più violente degli uomini?"),
            ("12:41", "12:49", "Io il succo d'arancia lo adoro, lui preferisce il succo d'uva giovane, sinceramente."),
        ],
    },
]
VIDEOS += [
    {
        "file": "process_YbnvhkBfnGE.json",
        "id": "YbnvhkBfnGE",
        "title": "King Azoulay Got Absolutely HUMILIATED",
        "channel": "JD Delay",
        "people": ["King Azoulay", "Natan Marcon", "JD Delay"],
        "clips": [
            ("00:02", "00:48", "Apertura: lo sputo, le reazioni e il re che si proclama dio",
             "apertura sputo reazione madre padre bad person jail dio di Zulai re",
             "JD Delay apre con i momenti chiave: lo sputo di Marcon, la reazione su Instagram di Azoulay contro madre e padre dell'avversario, e il clip in cui si proclama re e a volte dio di Zulai."),
            ("02:53", "03:45", "Chi e King Azuli: le accuse sulla ragazza 15enne e la prima umiliazione con Gypsy Crusader",
             "passato accuse ragazza 15 anni fratello cugino Gypsy Crusader primo incontro umiliazione tappeto",
             "JD Delay ricostruisce il passato di Azoulay secondo le accuse pubbliche: la vicenda della ragazza di 15 anni con il fratello e il cugino, e la prima sconfitta con Gypsy Crusader che lo perseguì come uno straccio per tutto l'incontro."),
            ("04:08", "05:33", "I documenti sul passato e il divieto di parlarne alla conferenza",
             "documenti passato Epstein di internet lettera conferenza stampa divieto record penale 15enne organizzatori",
             "Secondo JD Delay, sul passato di Azoulay esistono documenti che gli avversari portano agli incontri: lo definisce l'Epstein di internet e denuncia che gli organizzatori vietano di leggere in conferenza il fascicolo sulla ragazza 15enne."),
            ("07:47", "08:47", "Rachel: la mamma che lo sostiene, la casa di lei e i mille dollari al mese",
             "madre Rachel sostegno casa mille dollari al mese indennita face to face minaccia bacio",
             "Marcon tocca il punto dolente citando la madre Rachel: sostiene che la madre lo ha sempre appoggiato anche durante i 30 giorni di detenzione, che vive ancora a casa sua e che riceve mille dollari al mese dalla mamma."),
            ("09:54", "11:26", "Lo sputo e la vendetta promessa: cattiva persona, vai in prigione, voglio l'MMA",
             "sputo faccia promessa cattiva persona prigione vendetta reazione Instagram MMA walking dead organizzazione disdetta",
             "Dopo lo sputo Marcon gli urla che è una cattiva persona e che deve andare in prigione per tutte le persone che ha ferito; Azoulay su Instagram chiede all'organizzazione un incontro MMA per fargliela pagare, definendolo walking dead."),
        ],
        "hooks": [
            ("09:54", "10:05", "Aveva promesso di non toccarlo, ma non aveva detto nulla sullo sputare in quella faccia."),
            ("10:44", "10:59", "Mi ha sputato in faccia, ha parlato di mia madre e di mio padre: e il morto che cammina."),
            ("13:27", "13:42", "La tua vittima aveva solo 15 anni e non lascero che internet lo dimentichi."),
            ("11:03", "11:17", "Ho chiesto all'organizzazione un incontro MMA: mi deve pagare e paghera."),
        ],
        "micros": [
            ("00:39", "00:48", "Sono il dio di Zulai, sono un dio: fra queste persone sono nessuno, uno spreco di spazio."),
            ("08:03", "08:13", "Per 30 giorni e stato in prigione, vive ancora a casa della mamma e riceve mille dollari al mese."),
            ("12:37", "12:51", "Perche queste compagnie proteggono questo uomo impedendo agli avversari di parlare di cosa e stato condannato?"),
            ("10:26", "10:38", "Sei una cattiva persona, vai in prigione: questo per tutte le persone che hai ferito."),
        ],
    },
    {
        "file": "process_pVyHaNQSPPQ.json",
        "id": "pVyHaNQSPPQ",
        "title": "NATAN MARCON ON FIGHTING KING AZOULAY",
        "channel": "Fred Talks Fighting",
        "people": ["Natan Marcon", "Fred Beck"],
        "clips": [
            ("00:02", "01:06", "Perche lo sputo: non sputo sulla gente normale, guardate i video",
             "sputo faccia motivo disrespect video John Bravo silenzio contratto bannato",
             "Marcon spiega a Fred Beck il motivo dello sputo: non sputare sulla gente normale, solo su di lui, ma dice di non poter raccontare il perche per i vincoli contrattuali e rimanda ai video di inchiesta su Azoulay."),
            ("01:06", "02:14", "Vuole disdire l'incontro: cerca attenzione, non il fight, e ha paura del mio record",
             "disdetta attenzione conferenza stampa clown Eminem views record 20 combattimenti paura",
             "Marcon accusa Azoulay di voler disdire l'incontro per fare visual: vuole le conferenze stampa e il clamore, non il ring; firma il contratto, studia il suo record, scopre i 20 combattimenti e inizia a spaventarsi."),
            ("02:14", "03:10", "Cambia le regole ogni ora: niente guanti, poi MMA, poi il peso",
             "cambio regole ogni ora guanti MMA peso meno 25 chili bilanciamento codardo",
             "Marcon elenca i ricatti regola per regola: prima senza guanti, poi vuole l'MMA, poi chiede che Marcon perda altri 25 chili dopo il weigh-in, e conclude: e un codardo che cerca qualsiasi scusa per non combattere."),
            ("03:30", "04:16", "Se il fight salta non e colpa mia: cercano avversari per lui, non per me",
             "disdetta colpa organizzazione avversari ricerca promessa pubblico",
             "Marcon garantisce al pubblico che un'eventuale disdetta non sarebbe sua colpa: lui vuole combattere e promuovere Misfits, ma l'organizzazione sta cercando un avversario sostitutivo per Azoulay, non per lui."),
        ],
        "hooks": [
            ("01:27", "01:42", "E un codardo: vuole l'attenzione, non il combattimento, vuole fare il clown come Eminem."),
            ("02:02", "02:14", "Ha fatto ricerche su di me e visto che nel mio record non c'e 0-1, ci sono 20 combattimenti."),
            ("05:34", "05:43", "Posso anche incontrarlo per strada e combattere li: non mi servono soldi."),
        ],
        "micros": [
            ("04:36", "04:45", "Sono a prova di proiettile: non puo farmi del male e non vuole, in fondo gli piaccio."),
            ("04:51", "05:02", "Non ho mai visto un pugile piu bello di Chase DeMoor: il mio sogno e fare una foto con lui."),
            ("02:24", "02:36", "Vuole niente guanti? Sono d'accordo. Vuole l'MMA? Sono d'accordo. Poi cambia tutto di nuovo."),
        ],
    },
    {
        "file": "process_gsiA5RTUfDc.json",
        "id": "gsiA5RTUfDc",
        "title": "KING AZOULAY ON FIGHTING NATAN MARCON",
        "channel": "Fred Talks Fighting",
        "people": ["King Azoulay", "Fred Beck", "David Azoulay"],
        "clips": [
            ("00:11", "01:09", "Lo sputo: al mio tempo prendevi una pietra in faccia e non uscivi camminando",
             "sputo faccia pietra morto disrespect promessa precedente organizzazione",
             "Azoulay racconta l'offesa: chi sputava in faccia a lui e ai suoi finiva col prendere una pietra e non usciva piu camminando; afferma che Marcon aveva promesso all'organizzazione di non farlo."),
            ("01:09", "03:11", "Il demone: dentro di me due persone, so uccidere e temo cosa potrei fare",
             "demone due persone kind Ben demon non riconosco uccidere paura famiglia esplosione mondo",
             "Il monologo piu inquietante: Azoulay dichiara di avere dentro il Ben gentile e un demone che non riconosce piu, che non sa limitarsi a picchiare perche sente di voler uccidere, e che teme quello che potrebbe fare dopo l'incontro."),
            ("03:15", "04:41", "Bare knuckle rifiutato, MMA rifiutata: due notti prima non si cambia disciplina",
             "bare knuckle rifiutato MMA rifiutata licenze permessi assicurazioni cambio disciplina due notti predatore preda",
             "Azoulay dice di aver accettato tutto per fargliela pagare: bare knuckle e MMA, ma Marcon ha rifiutato entrambe; due notti prima di un match non si cambia disciplina senza licenze, permessi e assicurazioni separate."),
            ("05:47", "09:07", "Mafie, gangster e la promessa: in meno di 30 secondi lo mando a terra",
             "mafia russa armena israeliana gangster status parola predatore preda lezione figliastro previsione 30 secondi Shabbat Shalom",
             "Azoulay si presenta come gangster cresciuto tra mafie russa, armena e israeliana, dice che il gangster vero mantiene la parola senza contratti, tratta Marcon come un figliastro da educare e promette: in meno di 30 secondi sara a terra, o ko o addormentato."),
        ],
        "hooks": [
            ("01:46", "02:00", "Non so solo picchiare: so uccidere. Dentro di me sento che voglio ucciderlo."),
            ("08:45", "08:59", "In meno di 30 secondi sara a terra: o lo faccio uscire di senno o lo addormento."),
            ("06:57", "07:12", "E come un figliastro che nessuno voleva: adesso tocca a me dargli la lezione che il padre non gli ha dato."),
            ("05:59", "06:10", "Giravo con la mafia russa, con quella armena e con quella israeliana."),
        ],
        "micros": [
            ("09:01", "09:07", "Domani gli faremo Shabbat Shalom."),
            ("04:27", "04:40", "Quando entro in una stanza senti l'energia: si vede chi e il predatore e chi e la preda."),
            ("06:20", "06:26", "Sono un gangster: nato gangster, moriro gangster."),
            ("08:11", "08:19", "Se tiri il primo colpo preparati: uno dei due stanotte non torna a casa."),
        ],
    },
]


def segment(start, end, name, category, video, summary, texts):
    topics = [summary]
    return {
        "start": start,
        "end": end,
        "name": name,
        "category": category,
        "source_title": video["title"],
        "source_channel": video["channel"],
        "summary": summary,
        "topics": topics,
        "tags": ["King Azoulay", "Natan Marcon", "Misfits Boxing", category],
        "speakers": video["people"],
        "mentioned_people": video["people"],
        "hook": summary,
        "texts": [
            {
                "language_code": "it",
                "title": texts[0],
                "summary": summary,
                "description": summary,
            }
        ],
    }


def build(video):
    segs = []
    for start, end, name, topic, summary in video["clips"]:
        segs.append(segment(start, end, name, "news_clip", video, summary, (topic,)))
    for hook in video["hooks"]:
        start, end, quote = hook[0], hook[1], hook[2]
        name = hook[3] if len(hook) > 3 else "Hook: " + quote[:48].rstrip(" ,;:-.")
        segs.append(segment(start, end, name, "news_hook", video, quote, (name,)))
    for start, end, quote in video["micros"]:
        name = "Micro: " + quote[:60].rstrip()
        segs.append(segment(start, end, name, "news_micro", video, quote, (name,)))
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
    cats = {}
    for seg in payload["segments"]:
        cats[seg["category"]] = cats.get(seg["category"], 0) + 1
    print(video["file"], len(payload["segments"]), "segments", cats)
