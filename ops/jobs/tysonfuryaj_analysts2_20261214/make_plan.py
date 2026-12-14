#!/usr/bin/env python3
"""Genera plan.analysts.json per il secondo batch di analisti Fury vs Joshua.

Le finestre vengono dai cue reali delle trascrizioni (tx/<videoId>.json):
start = inizio cue, end = fine cue. Clip 14-40 s, hook 5-10 s, micro 4-8 s.
"""
import json
import pathlib

DEST = "1Vyr9l8m8CZYPsV9FR8GQK3HP3UWRVAiy"

V = []


def fmt(sec: float) -> str:
    s = int(round(sec))
    return f"{s // 60:02d}:{s % 60:02d}"


# ---------------------------------------------------------------- talkSPORT
V.append(dict(
    video_url="https://www.youtube.com/watch?v=he5WCMd21SY",
    title='"NEVER JUDGE AGAIN!" Adam & Gareth On Joshua\'s CLEAR-CUT Win Over Fury, Despite This Scorecard...',
    channel="talkSPORT Boxing",
    subs=326000,
    clips=[
        (406.6, 429, "Joshua-Fury: il pronostico si è ribaltato",
         "Adam Catterall Gareth A Davies talkSPORT Fight Night Anthony Joshua Tyson Fury pronostico ribaltato blocco distanza jab Cardiff",
         "Catterall ammette che nessuno avrebbe previsto Fury bloccato e dominato dalla distanza: il pronostico della vigilia si è ribaltato."),
        (429, 455.6, "Fury ha scelto di perdere ai punti",
         "Tyson Fury decisione consapevole perdere ai punti round otto nove rischio knockout Joshua Cardiff",
         "Catterall: dal round otto Fury sapeva di essere indietro, ma ha scelto di non rischiare e di accettare la sconfitta ai cartellini."),
        (482, 514.7, "Gareth: Fury timoroso dopo i primi destri",
         "Gareth A Davies Fury timoroso destri Joshua sfiorati guscio presa anticipata clinch analisi tecnica",
         "Gareth A Davies non è d'accordo: i destri di Joshua hanno sfiorato Fury nei primi scambi e lo hanno chiuso nel guscio, facendogli anticipare le prese."),
        (581.5, 612.8, "Foster non toglie punti, il pareggio resta ingiusto",
         "Howard Foster arbitro nessun richiamo abbracci Joshua Fury pareggio ingiusto Michael Alexander cartellino",
         "Gareth: Howard Foster non ha tolto punti per gli abbracci, e senza i richiami si è arrivati al pareggio di un giudice, comunque ingiusto."),
        (612.8, 640, "La prestazione più intelligente della carriera di AJ",
         "Anthony Joshua prestazione tattica intelligente carriera secondo match Usyk Ruiz jab Cardiff Gareth A Davies",
         "Gareth considera il piano di Cardiff la prestazione tattica più intelligente della carriera di Joshua, al pari dei primi nove round del secondo match con Usyk."),
        (668.6, 692, "La squadra dietro il piano: Davison, Wylie, Smith",
         "Ben Davison Lee Wylie Barry Smith Shaun Murphy angolo Anthony Joshua piano tecnico preparazione fisica Cardiff Netflix",
         "Gareth elenca la squadra dietro il piano di Joshua: Ben Davison, Lee Wylie, Barry Smith e il preparatore Shaun Murphy. Per Joshua contava superare Fury, non i 75 milioni."),
        (719, 741.9, "Fury ha rischiato solo quando non aveva più energie",
         "Tyson Fury ultimi round rischio energie esaurite punto detrazione Howard Foster 114 114 Gareth A Davies",
         "Per Gareth Fury ha provato a rischiare solo alla fine, senza energie. Un punto tolto per le prese avrebbe dato un finale più netto."),
        (750.6, 771, "Abbiamo sottovalutato le doti di boxe di AJ",
         "Anthony Joshua doti pugilistiche sottovalutate oro olimpico Cammarelle Fraser Clarke Rob McCracken Istituto dello Sport Sheffield",
         "Gareth: il curriculum dilettantistico di Joshua, da Cammarella all'oro olimpico, spiega perché la sua boxe è stata sottovalutata. Fraser Clarke racconta i progressi rapidi a Sheffield."),
        (1598.4, 1629, "Il piano era attaccare il corpo, non la testa",
         "Anthony Joshua attacco al corpo Tyson Fury torso lungo jab telescopico Barry Smith Fraser Clarke piano gara Cardiff",
         "Gareth: il piano condiviso con Fraser Clarke e Barry Smith era colpire il corpo del gigante Fury per togliergli ritmo e spazio al jab."),
        (1970, 2009.4, "Il 114-114 toglie valore alla prestazione",
         "Michael Alexander cartellino 114 114 pareggio sei round Fury Anthony Joshua 118 110 lezione di boxe",
         "Gareth: un cartellino di parità toglie valore alla prestazione di Joshua, che secondo lui è stata una lezione di boxe da 118-110."),
        (2157, 2177.7, "Arbitri e giudici sono due mestieri diversi",
         "British Boxing Board of Control giudici arbitri formazione cartellini boxe britannica Michael Alexander Steve Gray John Latham",
         "Gareth chiede giudici formati solo per giudicare, separati dagli arbitri: il problema britannico sono i cartellini, non il lavoro sul ring."),
        (2417.4, 2432.9, "Foster doveva togliere punti per le prese",
         "Howard Foster arbitro prese Tyson Fury detrazione punti incontro Joshua Cardiff richiami clinch",
         "Gareth: Foster è stato troppo permissivo. Con una detrazione a Fury, che iniziava le prese, il match sarebbe stato diverso."),
    ],
    hooks=[
        (133.2, 139.9, "Hook: non è stato uno spettacolo entusiasmante",
         "talkSPORT Fury Joshua non spettacolo fischi quinto round Cardiff",
         "Il giudizio di Gareth: match non all'altezza, fischi dal quinto round."),
        (442.3, 449.3, "Hook: Fury ha deciso di non diventare un meme",
         "Tyson Fury meme round otto nove decisione perdere ai punti",
         "Catterall: Fury ha scelto la sconfitta ai punti invece del rischio."),
        (752.4, 757.7, "Hook: abbiamo sottovalutato la boxe di Joshua",
         "Anthony Joshua boxe sottovalutata Gareth A Davies ammissione",
         "Gareth ammette di aver sottovalutato le doti di boxe di Joshua."),
        (618.2, 625.3, "Hook: è stato un piano brillante",
         "piano brillante Anthony Joshua Ben Davison prestazione più intelligente",
         "Il piano di Joshua definito brillante e il più intelligente della carriera."),
    ],
    micros=[
        (2004.2, 2009.4, "MicroClip: è stata una lezione di boxe",
         "lezione di boxe Anthony Joshua Fury 118 110 Gareth A Davies",
         "Gareth definisce la prestazione di Joshua una lezione di boxe."),
        (2035.2, 2040.3, "MicroClip: quel giudice non deve più arbitrare",
         "Michael Alexander giudice non deve arbitrare boxe professionistica cartellino",
         "Gareth: Michael Alexander non dovrebbe più dirigere un match professionistico."),
        (2051.6, 2055.7, "MicroClip: Fury non supera AJ in nessun round",
         "statistiche colpi Fury Joshua nessun round vinto 12 round",
         "Nessun round in cui Fury supera Joshua secondo le statistiche dei colpi."),
        (741.9, 747.0, "MicroClip: 114-114 fa rabbrividire",
         "114 114 cartellino Gareth A Davies rabbrividire pareggio Fury Joshua",
         "Gareth: ogni volta che sente 114-114 rabbrividisce."),
    ],
))

# ------------------------------------------------------------------ Helwani
V.append(dict(
    video_url="https://www.youtube.com/watch?v=xLjTBNoJFeM",
    title="Anthony Joshua DOMINATES Tyson Fury; Did Fight Live Up to Hype? What's Next? Ariel Helwani Reaction",
    channel="The Ariel Helwani Show",
    subs=478000,
    clips=[
        (3, 30, "Helwani: il match non ha rispettato le attese",
         "Ariel Helwani Anthony Joshua Tyson Fury Cardiff Principality Netflix attese blockbuster eta carriere",
         "Helwani apre: come molti blockbuster il match non ha rispettato le attese, ma la domanda su chi fosse il migliore ha avuto risposta."),
        (52.8, 84, "116-112 giusto, il pareggio incomprensibile",
         "Ariel Helwani cartellini 116 112 114 114 majority decision Anthony Joshua Tyson Fury Cardiff",
         "Helwani accetta il 116-112 e anche un punteggio più largo: non capisce come un giudice abbia dato il pareggio."),
        (84, 107, "Fury non ha vinto sei round",
         "Tyson Fury sei round Helwani analisi ingresso ring Netflix pacchetti John Fury Anthony Joshua",
         "Helwani: dare sei round a Fury è impossibile. Racconta ingressi, pacchetti video e la tensione prima del match."),
        (133.8, 158.8, "AJ ha superato Fury nella boxe",
         "Anthony Joshua jab corpo movimento Tyson Fury Helwani chi se lo aspettava boxe tecnica",
         "Helwani: nessuno avrebbe detto che Joshua avrebbe superato Fury nel jab, nel lavoro al corpo e nel movimento."),
        (158.8, 188, "Le critiche per gli abbracci e il piano di Joshua",
         "Anthony Joshua abbracci critiche clinch frustrare Tyson Fury piano gara Helwani Max Kellerman",
         "Helwani: gli abbracci erano il piano per soffocare Fury. Non è un classico, ma è il match che Joshua doveva fare."),
        (223.5, 242.3, "AJ dopo l'incidente e il knockdown con Prenga",
         "Anthony Joshua Christian Prenga knockdown incidente auto amici Nigeria Ben Davison ritorno Helwani",
         "Helwani ricorda il knockdown subito da Prenga e l'incidente d'auto: il ritorno di Joshua ha un valore particolare."),
        (268.1, 288, "I segnali da Fury: non gliene frega niente",
         "Tyson Fury Netflix spogliatoio non gliene frega niente avvisaglie settimana Cardiff Helwani",
         "Helwani aveva visto avvisaglie: nel video Netflix Fury dice agli uomini del suo angolo che non gliene importa nulla."),
        (295.8, 315, "Fury contento di incassare l'assegno",
         "Tyson Fury assegno stipendio Helwani impressione Anthony Joshua intensita dopo il match",
         "Helwani: l'impressione è che Fury fosse felice di presentarsi e incassare, mentre per Joshua contava molto di più."),
        (367.7, 394, "Niente rivincita ai prezzi attuali",
         "rivincita Fury Joshua Helwani cachet Principality Stadium pubblico silenzioso Cardiff",
         "Helwani non crede alla rivincita ai cachet richiesti. Il Principality era pieno ma a tratti sembrava vuoto."),
        (921.9, 948, "Dieci anni di trattative e un solo match",
         "Fury Joshua dieci anni trattative Klitschko 2017 sparring sedici anni fa Helwani storia rivalita",
         "Helwani ripercorre dieci anni di trattative, dal 2017 con Klitschko allo sparring di sedici anni prima."),
        (979, 1010, "Tre volte campione: e ora?",
         "Anthony Joshua tre volte campione WBA ritiro Gassiev Helwani Tyson Fury futuro",
         "Joshua è tre volte campione dei massimi. Helwani si chiede cosa resta: Gassiev, i campioni o il ritiro."),
        (1268, 1294, "Statistiche: 158 colpi a 90",
         "statistiche colpi Anthony Joshua 158 Tyson Fury 90 jab 71 32 potenti 87 58 Helwani",
         "I numeri ufficiali del match: 158 colpi di Joshua contro 90 di Fury, 71 jab contro 32."),
    ],
    hooks=[
        (17.4, 22.6, "Hook: non ha rispettato le attese",
         "Helwani Fury Joshua attese disattese blockbuster",
         "Helwani: il match non è stato all'altezza delle attese."),
        (77.0, 82.4, "Hook: come si fa a dare il pareggio",
         "Helwani pareggio 114 114 incredulita cartellino Fury Joshua",
         "Helwani non capisce il cartellino di parità."),
        (133.8, 141.2, "Hook: chi se lo aspettava",
         "Anthony Joshua superare Tyson Fury boxe chi se lo aspettava Helwani",
         "Nessuno prevedeva che Joshua superasse Fury nella boxe."),
        (288.5, 295.8, "Hook: ha detto che non gliene frega niente",
         "Tyson Fury non gliene frega niente video Netflix spogliatoio Helwani",
         "La frase di Fury nel video Netflix prima del match."),
    ],
    micros=[
        (1247.1, 1252.4, "MicroClip: è assurdo",
         "Helwani 114 114 assurdo cartellino pareggio Fury Joshua",
         "Helwani: il 114-114 è assurdo."),
        (1268.0, 1273.0, "MicroClip: 158 colpi contro 90",
         "statistiche colpi Joshua 158 Fury 90 Helwani numeri ufficiali",
         "Il dato dei colpi totali del match."),
        (492.0, 496.6, "MicroClip: un incubo per Van Houten",
         "Damazian Van Houten Michael Asombo incubo sottocarda Netflix Cardiff Helwani",
         "Helwani: la sconfitta di Van Houten nella prima sfida della card è stata un incubo."),
        (557.8, 561.8, "MicroClip: l'arbitro ha attutito la caduta di Wilder",
         "Deontay Wilder Martin Bakole knockout arbitro caduta sottocarda Cardiff",
         "Nel knockout di Bakole su Wilder l'arbitro si è lanciato per attutire la caduta."),
    ],
))

# ---------------------------------------------------------------- BBC Sport
V.append(dict(
    video_url="https://www.youtube.com/watch?v=vRHFfpKgPtg",
    title="Was Fury v AJ a 'WASTE OF MONEY'? | Reaction To British Superfight",
    channel="BBC Sport",
    subs=982000,
    clips=[
        (3, 21.6, "AJ ha trovato forma e disciplina",
         "BBC Sport Fury Joshua reazione forma fisica disciplina Anthony Joshua migliore Cardiff",
         "La squadra BBC: nessuno dei due era al picco, ma Joshua ha trovato forma, disciplina e superiorità."),
        (21.6, 45, "Il match non è finito con un abbraccio",
         "Fury Joshua tocco dei guanti rifiutato fronte contro fronte parole scambio fine match BBC Sport",
         "Fury ha cercato il tocco dei guanti, Joshua non ha risposto: fronte contro fronte e parole dopo la campana."),
        (46.8, 62.8, "Fury era lì per l'assegno",
         "Tyson Fury assegno borse più alte storia boxe britannica 150 milioni payday BBC Sport reazione",
         "Per i commentatori Fury era lì per incassare: le due borse più alte della storia della boxe britannica."),
        (69.6, 88.5, "Nessun appetito per la rivincita",
         "rivincita Fury Joshua nessun appetito Gypsy King non esiste più BBC Sport Cardiff",
         "Nessuna voglia di rivincita: per la BBC il Gypsy King non esiste più come pugile di alto livello."),
        (109, 131, "Le scorecard e il primo sorriso da tifoso AJ",
         "scorecard majority decision Anthony Joshua cartellino pareggio reazione tifosi BBC Sport studio",
         "Si passa ai cartellini: majority decision, e il primo sorriso dei tifosi di Joshua nello studio."),
        (172, 194, "Niente terzo Usyk: meglio le unificazioni",
         "Usyk terzo match unificazione Dubois Hrgovic Germania Anthony Joshua prossimi avversari BBC Sport",
         "Nessun interesse per un terzo match con Usyk: meglio le unificazioni, la rivincita con Dubois o Hrgovic."),
        (215, 235, "Buncey: era un 8-4",
         "Steve Bunce Buncey 8-4 116 112 cartellino 114 114 Michael Alexander BBC Sport analisi",
         "Steve Bunce dà 8-4 per Joshua e critica il 114-114 di Michael Alexander come troppo generoso."),
        (277.7, 299, "Il piano semplice: non prendere colpi, lavorare il corpo",
         "Anthony Joshua piano semplice non prendere colpi lavoro al corpo Fury clinch BBC Sport Bunce",
         "Bunce: Joshua ha seguito un piano semplice, evitare i colpi e lavorare il corpo, e ha vinto senza rischi."),
        (299, 322, "Fury sembrava avere tutti i suoi 38 anni",
         "Tyson Fury 38 anni declino eta lentezza BBC Sport analisi Joshua vittoria Cardiff",
         "Fury è apparso lento e vecchio: la sua parabola era già in calo, non solo quella di Joshua."),
        (619.2, 639, "Tra 25 anni lo ricorderanno come una ciofeca",
         "Fury Joshua ricordo futuro match deludente troppe poche emozioni BBC Sport 25 anni",
         "La previsione: fra 25 anni il match sarà ricordato come una ciofeca, troppo tardi per entrambi."),
    ],
    hooks=[
        (21.6, 27.1, "Hook: non è finita con un abbraccio",
         "Fury Joshua guanti rifiutati fine match tensione BBC Sport",
         "Fine match senza abbraccio, con fronte contro fronte."),
        (46.8, 52.8, "Hook: era lì per l'assegno",
         "Tyson Fury assegno non aveva più nulla payday BBC Sport",
         "Per i commentatori Fury sapeva di non avere più nulla e pensava all'assegno."),
        (62.8, 69.6, "Hook: che spreco di soldi",
         "spreco di soldi 150 milioni Fury Joshua BBC Sport reazione",
         "Il giudizio sulle borse record: uno spreco di soldi."),
        (81.6, 88.5, "Hook: il Gypsy King non esiste più",
         "Gypsy King non esiste più Fury declino rivincita BBC Sport",
         "La frase che chiude il discorso rivincita."),
    ],
    micros=[
        (243.3, 248.4, "MicroClip: qualcuno ha dato il pareggio",
         "pareggio 114 114 Michael Alexander giudice BBC Sport sorpresa",
         "Lo stupore per il cartellino di parità."),
        (256.7, 261.0, "MicroClip: è una farsa",
         "farsa cartellino pareggio Fury Joshua BBC Sport commento",
         "Il commento secco sul cartellino di parità."),
        (596.7, 602.1, "MicroClip: la celebrazione è stata spenta",
         "celebrazione spenta Eddie Hearn Anthony Joshua vittoria BBC Sport atterraggio",
         "Anche la celebrazione di Hearn è apparsa spenta: vittoria senza festa."),
        (626.7, 631.0, "MicroClip: troppo tardi per entrambi",
         "troppo tardi Fury Joshua eta match tardivo BBC Sport",
         "Il match è arrivato troppo tardi per entrambi."),
    ],
))

# ------------------------------------------------------------ Rummy's Corner
V.append(dict(
    video_url="https://www.youtube.com/watch?v=96f2X79xp-g",
    title="Anthony Joshua DEFEATS Tyson Fury — 2nd Best of the Era! | Post Fight Review",
    channel="Rummy's Corner",
    subs=258000,
    clips=[
        (1, 25, "Rummy: la maledizione è reale, ho sbagliato due volte",
         "Rummy's Corner previsioni sbagliate maledizione Cardiff Fury Joshua analisi storica pesi massimi",
         "Rummy apre ammettendo due pronostici sbagliati e parte dall'era Klitschko per leggere il risultato di Cardiff."),
        (25, 52, "Klitschko e la svolta con Emanuel Steward",
         "Wladimir Klitschko Emanuel Steward 18 difese titolo Joe Louis Larry Holmes pesi massimi era",
         "Diciotto difese del titolo e la trasformazione di Klitschko con Emanuel Steward: la base dell'era successiva."),
        (74, 96, "Steward scelse Fury prima di Chisora",
         "Emanuel Steward Tyson Fury Derek Chisora 2011 predizione futuro campione Lennox Lewis Klitschko",
         "Nel 2011 Steward indicò Fury come futuro campione dei massimi, quando era ancora considerato un numero da circo."),
        (121, 146, "Le due vittorie su Klitschko e la nascita dell'era",
         "Anthony Joshua Wladimir Klitschko Wembley 2017 knockout round 11 Tyson Fury Germania 2015 era post Klitschko",
         "Fury demolì Klitschko in Germania e Joshua lo fermò a Wembley: da lì è nata la rivalità."),
        (146, 171, "Punteggi ridicoli, AJ ha dominato",
         "Anthony Joshua majority decision Tyson Fury punteggi ufficiali ridicoli 12 round Cardiff disciplina",
         "Joshua ha vinto ai punti con un dominio netto: per Rummy i punteggi ufficiali sono stati ridicoli."),
        (171, 196, "AJ secondo migliore dell'era post-Klitschko",
         "Anthony Joshua secondo migliore era post Klitschko storia pesi massimi Usyk Fury Cardiff",
         "Il risultato di Cardiff mette Joshua al secondo posto dell'era post-Klitschko, dietro Usyk."),
        (245, 270, "Il curriculum di Fury contro quello di Joshua",
         "Tyson Fury curriculum Klitschko Wilder Usyk Anthony Joshua Andy Ruiz Daniel Dubois sconfitte confronto",
         "Sulla carta Fury aveva il curriculum migliore, ma le sconfitte di Joshua con Ruiz e Dubois pesavano."),
        (290, 317, "Wilder demolito da Bakole nella sottocarda",
         "Deontay Wilder Martin Bakole knockout Cardiff sottocarda due atterramenti ritiro carriera",
         "Nella sottocarda Bakole ha atterrato due volte e fermato Wilder: un'altra previsione sbagliata di Rummy."),
        (317, 341, "AJ ha vinto quando contava",
         "Anthony Joshua vittoria rivalità domestica Fury Usyk re lineare pesi massimi Cardiff classifica",
         "Joshua ha vinto il confronto diretto e il suo posto dietro Usyk, l'unico re lineare della divisione."),
        (473, 500, "Niente rivincita: gli avversari possibili",
         "rivincita Fury Joshua Kabayel Dubois Parker Hrgovic IBF campione pesi massimi prospettive",
         "Per Rummy la rivincita non serve: meglio Kabayel, il vincente di Dubois-Parker o Hrgovic."),
        (522, 542, "L'era post-Klitschko ha la sua conclusione",
         "Klitschko metro di misura pesi massimi decennio Cardiff chiusura era Fury Joshua capitolo finale",
         "Dopo dieci anni i due che hanno abbattuto Klitschko si sono chiusi il cerchio a Cardiff."),
    ],
    hooks=[
        (9.0, 18.1, "Hook: la maledizione è reale",
         "Rummy maledizione previsioni sbagliate Fury Joshua breaking news",
         "Rummy ammette di aver sbagliato i pronostici."),
        (158.9, 164.9, "Hook: i punteggi ufficiali erano ridicoli",
         "punteggi ufficiali ridicoli majority decision Fury Joshua Rummy",
         "Il commento sui cartellini ufficiali."),
        (184.6, 190.3, "Hook: non dimostra assolutamente nulla",
         "prospettiva storica Fury Joshua cinque sei anni fa prime Rummy",
         "Il match non dice nulla su come sarebbe finito ai tempi d'oro."),
        (341.8, 350.5, "Hook: Usyk solo in cima alla montagna",
         "Usyk re lineare pesi massimi cima montagna Rummy",
         "Usyk resta l'unico campione lineare dei massimi."),
    ],
    micros=[
        (257.4, 264.9, "MicroClip: le sconfitte contano",
         "sconfitte contano boxe Andy Ruiz Dubois Joshua Rummy analisi",
         "Le sconfitte pesano nel confronto tra i due curriculum."),
        (480.2, 486.6, "MicroClip: non serve una rivincita",
         "nessuna rivincita Fury Joshua mismatch Rummy Cardiff",
         "Dopo un mismatch noioso la rivincita non ha senso."),
        (176.9, 184.6, "MicroClip: secondo migliore dell'era",
         "secondo migliore era post Klitschko AJ Rummy classifica storica",
         "Joshua si è preso il secondo posto dell'era."),
        (18.1, 25.2, "MicroClip: non capisco niente di boxe",
         "Rummy ironia non capisco boxe previsioni sbagliate",
         "L'ironia con cui Rummy apre il video."),
    ],
))

# ------------------------------------------------------------------- Cloister
V.append(dict(
    video_url="https://www.youtube.com/watch?v=Pv--19bZJpQ",
    title="The HARSH Reality of Tyson Fury vs Anthony Joshua",
    channel="Cloister",
    subs=38600,
    clips=[
        (2, 23, "La risposta che ha diviso la boxe britannica",
         "Cloister Fury Joshua Cardiff risposta attesa dieci anni boxe britannica confronto pesi massimi",
         "Dopo anni di trattative il match ha dato una risposta alla domanda che ha diviso la boxe britannica."),
        (23, 40.9, "Tre volte campione: come ha vinto AJ",
         "Anthony Joshua tre volte campione mondiale pesi massimi Fury come ha vinto analisi Cloister",
         "Joshua è tre volte campione dei massimi. Il video spiega come ha vinto e cosa è successo a Fury."),
        (50.7, 70.7, "Fury parte con i feints, AJ non si fa dettare i tempi",
         "Tyson Fury feints jab distanza Anthony Joshua risposta ritmo Cardiff analisi Cloister",
         "Fury ha usato feints e jab come previsto, ma Joshua ha risposto subito e non si è fatto dettare i tempi."),
        (70.7, 108.4, "Il jab di AJ e il match che diventa sporco",
         "Anthony Joshua jab testa corpo combinazioni Fury disagio lamentele match sporco clinch Cloister",
         "Con il passare dei round il jab di Joshua è diventato un problema costante, Fury ha iniziato a lamentarsi e il match si è riempito di clinch."),
        (108.4, 127, "Troppi clinch, l'arbitro interviene, il pubblico fischia",
         "clinch match sporco arbitro richiami fischi pubblico Cardiff Fury Joshua Cloister",
         "Il match è diventato sporco: troppe prese, richiami dell'arbitro e fischi dal pubblico."),
        (127, 143.3, "AJ ha retto i colpi: il mento non è un problema",
         "Anthony Joshua mento solido colpi di Fury Dubois Ngannou Cloister analisi difesa",
         "Joshua ha assorbito i colpi di Fury senza panico: dopo Dubois e Ngannou è un segnale importante."),
        (143.3, 169, "Il lavoro al corpo paga nel nono e decimo",
         "Anthony Joshua lavoro al corpo nono decimo round Fury dolore controllo match Cloister",
         "Nel nono e decimo round il lavoro al corpo di Joshua ha fatto male a Fury e ha deciso il match."),
        (169, 192, "116-112 e il 114-114 è un errore",
         "cartellini 116 112 114 114 majority decision giudice Fury Joshua Cloister analisi",
         "Due giudici hanno dato 116-112 per Joshua, uno il pareggio: per Cloister è un errore che squalifica il risultato."),
        (212, 234, "Fury non era finito, ma non ha fatto abbastanza",
         "Tyson Fury prestazione deludente prese testa attacchi qualità Cloister analisi Cardiff",
         "Fury non era incapace di vincere, ma ha passato il match a prendere e legare invece di attaccare."),
        (254, 275, "Da Dubois a Fury: il ritorno di Joshua",
         "Anthony Joshua Daniel Dubois sconfitta ritorno vertice pesi massimi vittoria Fury Cloister",
         "Dopo la sconfitta con Dubois molti dubitavano del ritorno di Joshua. La vittoria su Fury cambia la sua carriera."),
        (359, 380, "Cosa resta a Fury",
         "Tyson Fury futuro ritiro Usyk terzo match Dubois Kabayel carriera Cloister analisi",
         "Per Fury la situazione è più complicata: il tempo passa e non è chiaro cosa gli resti da fare."),
        (421, 441, "Wilder deve smettere",
         "Deontay Wilder Martin Bakole knockout sottocarda ritiro carriera Cloister",
         "Wilder è stato demolito da Bakole: per Cloister la sua carriera deve chiudersi qui."),
    ],
    hooks=[
        (11.6, 17.4, "Hook: non è stato il classico dei massimi",
         "Cloister Fury Joshua non classico massimi attese Cardiff",
         "Il match non è stato il classico che tutti aspettavano."),
        (63.0, 70.7, "Hook: Joshua non voleva stare a guardare",
         "Anthony Joshua non stare a guardare Fury dettare tempi Cloister",
         "Joshua ha risposto subito invece di subire il ritmo di Fury."),
        (101.4, 108.4, "Hook: il match è diventato sporco",
         "match sporco clinch Fury Joshua arbitro Cloister",
         "Troppi clinch: il match è diventato sporco."),
        (137.5, 143.3, "Hook: AJ ha ancora un mento solido",
         "Anthony Joshua mento solido colpi Fury Cloister dubbi",
         "Joshua ha dimostrato di reggere i colpi dei massimi."),
    ],
    micros=[
        (189.2, 194.9, "MicroClip: che match guardava quel giudice",
         "giudice cartellino 114 114 Fury Joshua Cloister critica",
         "Cloister non capisce il cartellino di parità."),
        (208.6, 212.9, "MicroClip: ha smentito tutti",
         "Anthony Joshua smentire critici sfavorito vittoria Fury Cloister",
         "Joshua era sfavorito e ha smentito tutti."),
        (427.4, 432.1, "MicroClip: la carriera di Wilder finisce qui",
         "Deontay Wilder fine carriera Bakole knockout Cloister",
         "Per Cloister Wilder deve ritirarsi."),
        (268.4, 275.3, "MicroClip: conta anche come ha vinto",
         "Anthony Joshua modo di vincere disciplina jab corpo Cloister analisi",
         "Non conta solo la vittoria, ma il modo: jab, corpo e disciplina."),
    ],
))

# ------------------------------------------------------------ Every Clean Shot
V.append(dict(
    video_url="https://www.youtube.com/watch?v=R8V0tTB57tw",
    title="The Cuddle of Cardiff: Joshua vs Fury Post-Fight Breakdown",
    channel="Every Clean Shot",
    subs=70700,
    clips=[
        (53.3, 71, "AJ ha seguito i consigli di Usyk e Davison",
         "Anthony Joshua Usyk Ben Davison jab corpo presa distanza Fury primi due round Cardiff analisi",
         "Joshua ha seguito le indicazioni di Usyk e Ben Davison: jab, lavoro al corpo e presa a ogni ingresso di Fury."),
        (91, 112, "Fury non voleva essere lì",
         "Tyson Fury espressione interesse livello Cardiff analisi Scott Patrick Farrell post fight",
         "Scott Patrick Farrell: l'espressione di Fury all'uscita diceva tutto. Non sembrava interessato al match."),
        (115.1, 132.7, "Niente doppio jab, niente destro, niente footwork",
         "Tyson Fury doppio jab destro footwork assenti analisi tecnica Joshua Cardiff",
         "Del repertorio di Fury non si è visto nulla: né doppio jab, né destro dritto, né gioco di gambe."),
        (130.7, 156, "Il mento di AJ non è mai stato testato",
         "Anthony Joshua mento mai testato Fury colpi analisi Cardiff conclusione",
         "Per Farrell Fury non ha mai messo alla prova il mento di Joshua: solo un paio di jab."),
        (156, 178, "L'arbitro: la folla vi sta fischiando",
         "arbitro Howard Foster folla fischi valzer abbracci cuscino battuta analisi Fury Joshua",
         "L'arbitro li ha richiamati perché il pubblico fischiava: hanno ripreso a ballare il valzer degli abbracci."),
        (178, 198, "Dieci anni di attesa per un giorno libero",
         "dieci anni attesa pesi massimi delusione giorno libero analisi Fury Joshua Cardiff",
         "Dieci anni di attesa per un match senza contenuti: Farrell lo definisce un giorno libero."),
        (198, 221, "Ben Davison conosceva Fury da anni",
         "Ben Davison allenatore Fury Wilder angolo Joshua conoscenza analisi Cardiff",
         "Davison, ex allenatore di Fury per il primo match con Wilder, ha passato l'informazione all'angolo di Joshua."),
        (221, 242, "L'ordine nell'angolo: continua ad abbracciarlo",
         "Ben Davison angolo istruzione abbracciare stancare Fury Joshua stava vincendo analisi",
         "La frase captata nell'angolo: ignorare l'arbitro, continuare ad abbracciarlo, perché stanca Fury."),
        (242, 263, "Il giudice del pareggio non dovrebbe arbitrare",
         "majority decision giudice 114 114 cartellino analisi Farrell Fury Joshua criticare boxe",
         "Joshua ha vinto per majority decision, ma un giudice ha dato il pareggio: per Farrell quel giudice non è credibile."),
        (263, 283, "Fury e i problemi mentali",
         "Tyson Fury salute mentale At Home with the Furys alti bassi carriera analisi Farrell",
         "Farrell collega la prestazione ai problemi mentali di cui Fury ha parlato pubblicamente."),
    ],
    hooks=[
        (98.7, 106.5, "Hook: non voleva essere lì",
         "Tyson Fury non voleva essere lì espressione analisi post fight Cardiff",
         "Fury sembrava assente dal match."),
        (112.6, 119.3, "Hook: niente doppio jab, niente footwork",
         "Tyson Fury doppio jab footwork assenti analisi tecnica",
         "Il repertorio di Fury non si è visto."),
        (190.1, 196.0, "Hook: abbiamo avuto un giorno libero",
         "giorno libero delusione Fury Joshua dieci anni attesa analisi",
         "La battuta che riassume il match."),
        (235.3, 241.7, "Hook: continua ad abbracciarlo, lo stanca",
         "angolo Ben Davison istruzione abbracciare stancare Fury Joshua",
         "L'ordine dell'angolo di Joshua captato dalla regia."),
    ],
    micros=[
        (86.6, 91.4, "MicroClip: è stato deludente",
         "match deludente Fury Joshua analisi post fight Farrell",
         "Il giudizio immediato sul match."),
        (103.5, 108.5, "MicroClip: qualcosa non andava",
         "Fury qualcosa non andava livello usuale analisi Cardiff",
         "Fury non era al suo livello."),
        (251.5, 256.7, "MicroClip: non dovrebbe più stare nella boxe",
         "giudice non dovrebbe arbitrare boxe cartellino 114 114 analisi",
         "Il commento sul giudice del pareggio."),
        (259.7, 264.8, "MicroClip: Fury non ha fatto nulla",
         "Tyson Fury non ha fatto nulla Joshua vittoria chiara analisi",
         "Il verdetto: Joshua ha vinto chiaro, Fury non ha fatto nulla."),
    ],
))


def main() -> None:
    here = pathlib.Path(__file__).resolve().parent
    out = {"videos": []}
    for v in V:
        item = {
            "video_url": v["video_url"],
            "title": v["title"],
            "channel": v["channel"],
            "subscribers": v["subs"],
            "clips": [],
            "hook_clips": [],
            "micro_clips": [],
        }
        for key, src in (("clips", "clips"), ("hook_clips", "hooks"), ("micro_clips", "micros")):
            for i, (a, b, topic, vec, summ) in enumerate(v[src], start=1):
                if key == "clips":
                    lo, hi = 14, 40
                elif key == "hook_clips":
                    lo, hi = 5, 10
                else:
                    lo, hi = 4, 8
                d = b - a
                assert lo - 0.6 <= d <= hi + 0.6, (v["video_url"], topic, d)
                item[key].append({
                    "clip_id": i,
                    "start": fmt(a),
                    "end": fmt(b),
                    "topic": topic,
                    "vector_description": vec,
                    "summary": summ,
                })
        out["videos"].append(item)

    # nessuna finestra identica dentro lo stesso video
    for item in out["videos"]:
        seen = set()
        for key in ("clips", "hook_clips", "micro_clips"):
            for s in item[key]:
                pair = (s["start"], s["end"])
                assert pair not in seen, (item["video_url"], pair)
                seen.add(pair)

    path = here / "plan.analysts.json"
    path.write_text(json.dumps(out, ensure_ascii=False, indent=2) + "\n")
    for item in out["videos"]:
        print(f'{item["video_url"].split("v=")[1]}: '
              f'{len(item["clips"])} clip, {len(item["hook_clips"])} hook, '
              f'{len(item["micro_clips"])} micro')
    print("totale segmenti:", sum(len(i["clips"]) + len(i["hook_clips"]) + len(i["micro_clips"]) for i in out["videos"]))


if __name__ == "__main__":
    main()
