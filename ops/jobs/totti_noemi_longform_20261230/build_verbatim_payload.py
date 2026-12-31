#!/usr/bin/env python3
"""Build an authored, verbatim longform Totti/Noemi render payload."""
from __future__ import annotations

import copy
import json
import re
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
JOB = Path(__file__).resolve().parent
TEMPLATE = ROOT / "ops/jobs/garlasco_garofano_serie10_20261215/payloads/garlasco-garofano-06-stasi-revisione-brescia.generate.json"

# Each scene is narrated exactly as written, followed by one reviewed catalog clip.
SCENES = [
("cold_open", "Il bacio e la frase che riaprono tutta la storia", "Il 7 dicembre 2026 Francesco Totti raggiunge Noemi Bocchi in uno studio televisivo. C'è un bacio, una sorpresa e una frase breve: «Sono innamorato». Quel bacio raccoglie anni di fotografie, titoli e domande. Chi guarda riconosce Totti prima ancora di sentire le parole: il capitano della Roma, l'uomo che per molto tempo sembrava appartenere alla città intera. Accanto a lui c'è Noemi, impegnata a costruire una presenza televisiva anche attraverso il proprio lavoro. Per capire la forza di quel momento bisogna tornare agli anni in cui la vita privata di due persone famose è diventata materia quotidiana per giornali e programmi.", "yt_0V5zWwNjOd0_974_1012_v1"),
("context", "Prima di ogni titolo, Roma", "Francesco Totti esordisce in Serie A nel 1993, quando ha sedici anni, e la sua carriera si svolge quasi tutta con la Roma. Arrivano il ruolo di capitano, lo scudetto del 2001, i record e una lunga relazione con una città che lo considera uno dei suoi simboli. Quando Totti racconta la propria vita, il calcio torna spesso come misura del tempo: l'inizio, gli anni migliori, il giorno in cui smettere. È una figura che il pubblico pensa di conoscere perché l'ha vista crescere in campo. Ma la visibilità sportiva non consegna automaticamente la chiave della sua casa. Questa differenza diventerà importante quando anche la famiglia e le relazioni entreranno nella stessa vetrina.", "yt_J7GpwFrGsiU_99_138_v1"),
("context", "La fedeltà alla maglia come identità", "La carriera di Totti non offre soltanto immagini di gol. Offre una trama già pronta: un ragazzo romano, una maglia, una città, la scelta di restare. Nel 2001 arriva lo scudetto, e negli anni successivi il capitano diventa per molti tifosi una parte della memoria personale. Il pubblico vede il campione crescere, vincere e invecchiare in campo; da questa familiarità nasce l'impressione di conoscerlo anche fuori. Ma il volto pubblico e la vita privata non sono la stessa cosa. Quando Totti appare con Noemi, l'attenzione nasce anche dalla figura pubblica che lui ha costruito in campo. Ciò che accade lontano dalle telecamere resta loro.", "yt_J7GpwFrGsiU_1275_1315_v1"),
 ("context", "Il giorno in cui finisce la carriera", "Nel 2017 Totti gioca la sua ultima partita e saluta il calcio davanti allo stadio. La fine della carriera segna una soglia: per milioni di persone si chiude un'abitudine costruita partita dopo partita, mentre per lui comincia una vita diversa da quella del giocatore che era stato. Anni dopo, Totti ricorderà il ritiro insieme ad altri cambiamenti profondi: la morte del padre, la separazione e la necessità di immaginare un futuro lontano dal campo.", "yt_J7GpwFrGsiU_4406_4443_v1"),
("context", "Una coppia che il pubblico crede di conoscere", "Nel giugno del 2005 Francesco Totti sposa Ilary Blasi, conduttrice televisiva. La loro coppia unisce due mondi molto riconoscibili: il calcio e lo spettacolo. Hanno tre figli e per anni condividono con il pubblico alcuni momenti di famiglia, feste e interviste. Da quelle immagini nasce una familiarità particolare: gli spettatori vedono abbastanza da sentirsi vicini, ma non abbastanza da conoscere la vita quotidiana. La differenza conta. Una fotografia racconta un istante scelto o catturato; non è una finestra su ogni giornata. Ricordare questo evita di trasformare i figli in personaggi e aiuta a parlare del matrimonio come di una storia reale, lunga e molto visibile, senza pretendere di sapere che cosa succedeva dietro le porte chiuse.", "yt_X2i_b_gQYLg_2570_2605_v1"),
("escalation", "All'inizio del 2022 arrivano le voci", "Nei primi mesi del 2022 le notizie sulla crisi matrimoniale si moltiplicano. Alcuni articoli parlano di una nuova relazione di Totti con Noemi Bocchi; fotografie e indiscrezioni diventano materiale per trasmissioni e siti. In quella fase una voce ripetuta non equivale a un fatto dimostrato. I protagonisti non raccontano ancora la stessa storia e il pubblico riceve frammenti senza accesso alle conversazioni private. Il gossip lavora proprio su questo spazio: suggerisce un disegno completo partendo da indizi parziali. In quei mesi i protagonisti non offrono una ricostruzione comune; i giornali riempiono le pause con fotografie e ipotesi. La domanda non è soltanto chi fosse accanto a chi in una determinata sera; è come una crisi diventa spettacolo prima che le persone coinvolte abbiano scelto di parlare.", "yt_KngK1EkVVhA_20_58_v1"),
("escalation", "L'11 luglio la separazione viene annunciata", "L'11 luglio 2022 Francesco Totti annuncia all'ANSA la separazione da Ilary Blasi. Dice di avere tentato di superare la crisi e definisce la scelta «dolorosa» e «non evitabile». Nella stessa dichiarazione chiede rispetto per la privacy e richiama la serenità dei tre figli. Ilary pubblica una comunicazione distinta. È un passaggio netto: per la prima volta la fine del matrimonio è un fatto dichiarato dai diretti interessati, non soltanto una voce di corridoio. Eppure l'annuncio non spiega ogni causa né stabilisce una versione unica. Rende pubblico il cambiamento, ma lascia privato il percorso che lo ha prodotto. Da quel giorno ogni uscita, intervista o gesto verrà letto dentro una domanda che nessuna nota stampa può chiudere da sola.", "yt_t5m6hgzVInU_2321_2374_v1"),
("escalation", "Totti racconta la propria versione", "Nel settembre 2022 Totti rilascia una lunga intervista al Corriere della Sera. Racconta il momento della crisi, respinge l'idea di essere stato lui a tradire per primo e spiega che conosceva Noemi come amica nel gruppo del padel. Sono parole di Totti, pronunciate in una fase dolorosa e molto esposta. Totti presenta la sua versione; Ilary ne racconterà una diversa. Dopo settimane di titoli, il protagonista parla direttamente della crisi. La stampa confronta le date, mentre ciascuno dei due conserva una memoria diversa di quegli anni.", "yt_J7GpwFrGsiU_3782_3820_v1"),
("escalation", "Ilary racconta una prospettiva diversa", "Anche Ilary Blasi, in seguito, racconta la propria prospettiva nel documentario Unica e nel libro Che stupida. Le sue parole non coincidono con quelle di Totti. Due persone che hanno condiviso molti anni descrivono una crisi attraverso ricordi, sospetti e ferite differenti. I titoli mettono spesso le due versioni una contro l'altra, come se una separazione avesse bisogno di un vincitore. Totti parla nel 2022; Ilary risponde con Unica e con Che stupida. Le loro versioni restano distinte e non descrivono la rottura nello stesso modo.", "yt_rLccejx00HA_0_59_v1"),
("context", "Noemi, da nome nei titoli a persona in scena", "Per mesi Noemi Bocchi compare nelle cronache soprattutto attraverso la relazione attribuita a Totti. La formula «la nuova compagna» è rapida, riconoscibile e utile per un titolo; è anche una descrizione incompleta. Prima di diventare un volto televisivo, Noemi ha una vita propria, una famiglia e un lavoro. Le biografie pubblicate la descrivono come romana e professionista nel settore floreale. La relazione domina i titoli, mentre le informazioni sul suo lavoro e sulla sua vita restano sullo sfondo. Con il passare del tempo Noemi comincia a parlare direttamente, e il pubblico può ascoltare non solo il modo in cui viene presentata, ma il modo in cui sceglie di presentarsi.", "yt_cwE2vWLwLlo_202_242_v1"),
("turn", "Una relazione mostrata, non soltanto fotografata", "Nell'autunno del 2022 Totti pubblica sui propri canali un video in cui compare con Noemi. La relazione, fino ad allora raccontata soprattutto da osservatori esterni, viene mostrata con una scelta diretta. Non significa che la coppia decida di rendere pubblica tutta la propria vita. Significa che almeno quel momento non è più una fotografia rubata o un'indiscrezione da confermare: è una scena condivisa da chi vi appare. La differenza è piccola sullo schermo e grande nel modo di raccontare. Da qui in avanti i due possono comparire insieme in occasioni pubbliche, ma il pubblico continua a cercare spiegazioni sul passato. Il presente della coppia convive così con una cronaca che torna sempre alla separazione e alla domanda su quando sia cominciata la nuova relazione.", "yt_oq9ibO9G370_54_92_v1"),
("context", "Noemi racconta l'inizio con parole proprie", "In una trasmissione del dicembre 2026 Noemi racconta come ha vissuto l'inizio del rapporto. Dice che non pensava di incontrare una persona come Francesco e descrive l'incontro come un dono dopo un periodo difficile. È una memoria personale, pronunciata anni dopo i primi titoli e dentro un contesto televisivo. Non cancella le date discusse dai giornali, né pretende di risolvere le versioni diverse sulla fine del matrimonio. Offre però un elemento che prima mancava: Noemi racconta il significato che attribuisce alla relazione. Quando una persona è stata nominata a lungo dagli altri, ascoltarla in prima persona cambia la prospettiva anche senza produrre una cronologia definitiva. Il suo racconto riguarda un'esperienza affettiva, non un verdetto sulla storia precedente.", "yt_oq9ibO9G370_121_144_v1"),
("context", "Il primo bacio secondo il libro Oltre", "Nel settembre 2026 Rai parla del libro Oltre, in cui Totti racconta la relazione con Noemi e ricorda il loro primo bacio vicino a Piazza del Popolo. Un luogo preciso entra così nella storia pubblica: Roma non è soltanto la città della carriera calcistica, ma anche lo spazio in cui Totti colloca un ricordo intimo. Il libro è una testimonianza autobiografica e va presentato come tale. Le memorie personali hanno valore perché mostrano come una persona rilegge la propria vita; non diventano automaticamente una cronologia accettata da tutti. Qui il racconto si sposta dall'indiscrezione alla memoria: Totti sceglie parole e immagini per descrivere una relazione che per anni era stata raccontata soprattutto da titoli, fotografie e commentatori.", "yt_oq9ibO9G370_134_144_v1"),
("context", "Il dopo-calcio e una vita che cambia", "Nell'intervista del 2026 con Walter Veltroni, ripresa anche da Rai, Totti parla di più svolte della propria vita: il ritiro, la morte del padre durante la pandemia, un periodo di sofferenza e la separazione. Racconta anche la nuova vita con Noemi e una famiglia allargata. La vicenda affettiva acquista spessore quando non viene isolata dal resto: il campione non è soltanto un uomo coinvolto in una separazione, ma una persona che attraversa lutti, cambiamenti di ruolo e nuove relazioni. Le parole sul dolore appartengono a lui e vanno attribuite con precisione. Non servono diagnosi né interpretazioni aggiunte. Totti cerca parole per descrivere ciò che succede quando finiscono una carriera e una vita costruita per molti anni cambia forma.", "yt_J7GpwFrGsiU_3907_3946_v1"),
("escalation", "La nuova vita diventa una sequenza di immagini", "Negli anni successivi i media pubblicano immagini di Totti e Noemi insieme in vacanza, a eventi e in momenti di vita quotidiana. Una clip televisiva può mostrare una passeggiata o un gesto; un titolo aggiunge spesso una spiegazione. Le due cose non sono la stessa cosa. La coppia sceglie alcune apparizioni e ne lascia altre fuori dalla vista. Il pubblico, intanto, usa ogni frammento per capire se il rapporto è stabile, se ci sono nozze o se è cambiato qualcosa. Nessuna singola fotografia può rispondere a tutte queste domande. Qui la storia racconta anche il linguaggio della celebrità: il privato non scompare, ma viene filtrato attraverso immagini brevi, commenti e aspettative. Le immagini offrono frammenti, mentre il significato completo della loro vita resta fuori dall’inquadratura.", "yt_ZmlaMktxfws_91_104_v1"),
("escalation", "Nel 2026 Noemi sale sul palco di Ballando", "Nell'autunno del 2026 Noemi partecipa a Ballando con le stelle. Per il pubblico è un cambio di scena: non è più soltanto la donna di cui si parla accanto a Totti, ma una concorrente che si allena, balla e viene giudicata. Il debutto porta l'emozione di una prova nuova davanti alle telecamere. Il programma misura ogni esibizione con voti e commenti, trasformando il lavoro in un appuntamento settimanale. Noemi entra in un formato che non le concede di restare sullo sfondo. La curiosità sulla coppia rimane, ma ora viene intrecciata a una domanda diversa: che cosa sa fare lei, come reagisce alle critiche e che tipo di presenza televisiva può costruire quando l'attenzione è rivolta a lei?", "yt_ZmlaMktxfws_104_118_v1"),
("escalation", "Una prova dopo l'altra cambia l'immagine", "La gara non è una trasformazione istantanea. Si costruisce prova dopo prova: passi imparati, errori, miglioramenti e giudizi pronunciati in diretta. I servizi Rai seguono l'impegno di Noemi e mostrano come il pubblico reagisce a una persona che molti conoscevano solo attraverso la cronaca sentimentale. Alcuni commenti sono favorevoli, altri la confrontano con il suo partner di ballo o con le aspettative che circondano il programma. La danza offre un terreno diverso dal gossip perché chiede un risultato visibile: una coreografia si può rivedere, un percorso si può confrontare da una settimana all'altra. Non cancella la storia con Totti, ma le affianca un racconto fatto di lavoro e prestazione, con Noemi responsabile di ciò che porta sul palco.", "yt_cwE2vWLwLlo_722_762_v1"),
("turn", "«Non sono più solo la fidanzata di Totti»", "A novembre 2026 Noemi dice in televisione di non essere più soltanto la fidanzata di Totti. La frase non annuncia una rottura e non sminuisce la relazione. Chiede spazio per un'identità che non venga definita da un'altra persona. È una richiesta semplice, ma in una storia famosa ha un peso particolare: il nome di Totti è conosciuto da decenni, mentre quello di Noemi è arrivato al pubblico attraverso la coppia. Ballando diventa il luogo in cui può mostrare una parte di sé e rispondere direttamente a chi la guarda. Il pubblico può continuare a essere curioso della relazione; allo stesso tempo può riconoscere che una persona non coincide con il titolo che l'ha introdotta.", "yt_qtF0BOGwjc4_5_41_v1"),
("escalation", "Il confronto con i giudici fa parte del percorso", "In alcune puntate il confronto con i giudici diventa acceso. Noemi risponde a commenti sul modo di ballare e sul ruolo del suo partner; la televisione monta lo scambio in una scena che si presta a diventare titolo. La risposta non è soltanto un momento di polemica: è un'occasione in cui una concorrente decide come parlare di sé davanti a tutti. La differenza tra un giudizio tecnico e un'etichetta personale può diventare sfumata, soprattutto quando la persona è già nota per una vicenda sentimentale. I servizi Rai mostrano il botta e risposta e le reazioni in studio. Guardarlo nel contesto aiuta a non gonfiare una frase in un conflitto permanente: è un episodio di un programma settimanale, dentro un percorso più lungo.", "yt_cwE2vWLwLlo_590_630_v1"),
("context", "Il sostegno di Totti senza rubarle la scena", "Durante il percorso televisivo di Noemi, Totti compare tra gli spettatori e la sostiene con gesti e messaggi raccontati dai programmi. È una presenza affettuosa e riconoscibile, ma il risultato della gara resta il lavoro della concorrente e del suo partner. Il montaggio può mostrare entrambi i momenti: il sostegno di chi le è vicino e la performance che Noemi costruisce in prima persona. Così la relazione rimane parte della storia senza diventare il solo motore della scena. La vita di coppia può sostenere un percorso individuale; non deve per forza sostituirlo. In televisione, però, i due piani si sovrappongono facilmente, perché il volto più famoso attira l'attenzione. Tornare alla danza consente di rimettere il fuoco su ciò che Noemi ha scelto di fare.", "yt_VP0PNnmaYJ8_118_132_v1"),
("escalation", "L'anello e la differenza tra regalo e promessa", "A fine novembre Noemi racconta di avere ricevuto un anello da Francesco. I programmi si chiedono subito se sia una proposta di matrimonio, ma lei spiega di non averlo interpretato così. Un regalo è un fatto; il significato attribuito a quel regalo è un'altra cosa. I titoli corrono più delle parole dei protagonisti: un oggetto diventa una domanda e la domanda rischia di sembrare un annuncio. Restare fedeli alle parole dei protagonisti evita di trasformare un dettaglio privato in una certezza. L'anello rimane un gesto di affetto nel racconto di Noemi. In quell'occasione la coppia non annuncia nozze. Il punto è il modo in cui una relazione famosa viene continuamente spinta verso il prossimo capitolo.", "yt_dKt-CfRqahk_41_53_v1"),
("escalation", "Il bacio di dicembre diventa un momento condiviso", "A dicembre il gesto di Totti in studio riporta la coppia al centro del programma. Lui sorprende Noemi, la bacia e dice di essere innamorato. Tra luci, conduttrice e spettatori, Totti sorprende Noemi durante una puntata dedicata al suo percorso. Non c'è bisogno di scegliere tra spontaneità e spettacolo; le due cose possono convivere. La frase resta una dichiarazione pronunciata da Totti quel giorno, non una promessa su ciò che accadrà dopo. Per Noemi il gesto arriva durante un percorso che l'ha portata sul palco con il proprio nome. Il gesto unisce la relazione alla nuova visibilità di Noemi, che continua a costruire il proprio percorso sul palco.", "yt_oq9ibO9G370_85_92_v1"),
("escalation", "Il post dei cinque anni riapre la cronologia", "Nel settembre 2026 un post della coppia celebra «Cinque anni di noi». Repubblica nota che quella formula riapre la discussione sulla data d'inizio della relazione. Totti aveva raccontato nel 2022 di aver conosciuto Noemi prima come amica e di collocare la relazione vera e propria dopo Capodanno; il post viene letto da alcuni come un riferimento a un momento precedente. Un messaggio celebrativo non è un calendario verificato e non permette da solo di stabilire responsabilità o tradimenti. Il dato importante è che la cronologia continua a interessare il pubblico anche mentre la coppia parla del presente. La divergenza resta visibile senza trasformarla in un'accusa: una data social, un ricordo e un titolo hanno pesi diversi.", "yt_l3ns4yQE6zQ_3_43_v1"),
("context", "La famiglia allargata resta fuori dal campo stretto", "Nel racconto pubblico del 2026 Totti parla di una nuova vita con Noemi e di una famiglia allargata. È un tema delicato perché coinvolge figli che non hanno scelto di diventare personaggi di una storia mediatica. Le dichiarazioni degli adulti possono essere raccontate; la vita quotidiana dei minori non ha bisogno di essere mostrata per spiegare il rapporto. Anche nel 2022 Totti aveva chiesto rispetto per la serenità dei figli. La serenità dei figli resta una priorità dichiarata dagli adulti; la loro quotidianità non serve a spiegare la relazione. La coppia è visibile, la famiglia esiste, ma non tutto ciò che esiste deve diventare contenuto. La privacy non è un vuoto da riempire con supposizioni: è una scelta che le persone coinvolte hanno chiesto al pubblico di rispettare.", "yt_s-0n66ZVsII_220_226_v1"),
 ("turn", "Una nuova identità non cancella il passato", "Quando Noemi dice di volere essere conosciuta anche per sé, non chiede al pubblico di dimenticare la storia con Totti. Chiede che la relazione non sia l'unico filtro attraverso cui guardare tutto il resto. La partecipazione a Ballando le offre un lavoro visibile, una routine di prove e occasioni per parlare in prima persona. Il successo del programma o un singolo voto non possono definire tutta la sua identità, ma aggiungono un capitolo scelto da lei. Per Totti il nuovo capitolo affettivo convive con un'eredità sportiva che lo segue ovunque. I due percorsi si incrociano e continuano a produrre immagini, ma non sono la stessa storia. Totti resta molto più del suo passato sportivo, e Noemi molto più del rapporto che la lega a lui.", "yt_VP0PNnmaYJ8_36_44_v1"),
 ("context", "Quello che le immagini non possono dirci", "Un gesto, una frase o una coreografia mostrano un momento preciso; non rivelano tutto ciò che è accaduto prima o dopo. Per anni la storia di Totti, Ilary e Noemi è stata raccontata con immagini brevi e interpretazioni sicure. Alcune informazioni sono documentate: date di annunci, interviste, libri, programmi e dichiarazioni. Altre restano versioni personali o domande aperte. Le interviste, i libri e i programmi documentano parole e momenti diversi. Il resto della loro vita rimane fuori campo, e non spetta ai titoli riempire quel silenzio.", "yt_Z7UmtQerlKI_78_91_v1"),
("closing", "Una relazione pubblica può conservare uno spazio privato?", "Il bacio di dicembre ci riporta all'inizio. Nel 2022 Totti annunciava una separazione dolorosa e chiedeva rispetto per i figli; nel 2026 lui e Noemi hanno scelto alcuni momenti televisivi per raccontare la loro relazione. Nello stesso anno Noemi ha preso il microfono per dire che vuole essere conosciuta anche oltre il ruolo di compagna. Totti e Noemi hanno condiviso alcune parole e alcuni gesti; molti dettagli della loro vita restano privati. Totti porta con sé la memoria di Roma; Noemi prova a costruire uno spazio riconoscibile con il proprio lavoro e le proprie parole. Quando una relazione nasce davanti a milioni di spettatori, si può ancora scegliere quali parti della propria vita restano private?", "yt_9qn7DIFG9EY_63_102_v1"),
]

VOICEOVER_REWRITES = {
    "La scena dura pochi secondi, ma porta con sé anni di fotografie, titoli e domande.": "Intorno a quel bacio si raccolgono anni di fotografie, titoli e domande.",
    "Per capire perché quel momento colpisce così tanto, bisogna tornare indietro: non alla cronaca rosa, ma al modo in cui la vita privata di due persone famose è diventata un racconto pubblico.": "Quel gesto arriva dopo anni in cui la vita privata di due persone famose è entrata nel costume italiano.",
    "Quando Totti appare con Noemi, l'attenzione nasce anche dalla figura pubblica che lui ha costruito in campo. Ciò che accade lontano dalle telecamere resta loro.": "Quando Totti appare con Noemi, l'attenzione nasce anche dalla figura pubblica che lui ha costruito in campo. Quello che accade lontano dalle telecamere resta loro.",
    "La storia pubblica ha più capitoli di quelli che un titolo riesce a contenere.": "Dopo l'ultima partita Totti deve trovare un posto nuovo nella vita quotidiana, lontano dall'applauso dello stadio.",
    "In quei mesi i protagonisti non offrono una ricostruzione comune; i giornali riempiono le pause con fotografie e ipotesi.": "In quei mesi i protagonisti non offrono una ricostruzione comune; i giornali riempiono le pause con fotografie e ipotesi.",
    "Vanno lette come il suo racconto, non come una sentenza sulle scelte di un'altra persona.": "Totti presenta la sua versione; Ilary ne racconterà una diversa.",
    "L'intervista cambia il ritmo della storia: dopo settimane in cui parlano soprattutto i titoli, il protagonista entra direttamente nella narrazione.": "Dopo settimane di titoli, Totti parla direttamente e racconta la crisi dal proprio punto di vista.",
    "Il pubblico riceve una voce, poi ne attende un'altra; la stampa confronta le date e cerca una sequenza capace di risolvere una vicenda che resta, in parte, privata.": "La stampa confronta le date, mentre ciascuno dei due conserva una memoria diversa della crisi.",
    "In televisione il pubblico è abituato a scegliere una versione e scartare l'altra, come se la storia avesse bisogno di un vincitore.": "I titoli mettono spesso le due versioni una contro l'altra, come se una separazione avesse bisogno di un vincitore.",
    "Il punto documentabile è che entrambi hanno parlato, in tempi diversi, e che il loro racconto comune si è spezzato. Tenere insieme queste prospettive significa attribuire le parole a chi le ha dette e non trasformare un ricordo in un fatto condiviso.": "Totti parla nel 2022; Ilary risponde con Unica e con Che stupida. Le loro versioni restano distinte e non descrivono la rottura nello stesso modo.",
    "La relazione domina i titoli, mentre le informazioni sul suo lavoro e sulla sua vita restano sullo sfondo.": "La relazione domina i titoli, mentre le informazioni sul suo lavoro e sulla sua vita restano sullo sfondo.",
    "La differenza è piccola sullo schermo e grande nel modo di raccontare.": "Da quel momento almeno una parte della relazione viene mostrata per scelta dei protagonisti.",
    "Il libro è una testimonianza autobiografica e va presentato come tale. Le memorie personali hanno valore perché mostrano come una persona rilegge la propria vita; non diventano automaticamente una cronologia accettata da tutti. Qui il racconto si sposta dall'indiscrezione alla memoria: Totti sceglie parole e immagini per descrivere una relazione che per anni era stata raccontata soprattutto da titoli, fotografie e commentatori.": "Nel libro Totti ricostruisce il momento attraverso la propria memoria. Quel ricordo si aggiunge alle interviste e alle apparizioni degli anni precedenti; la data d'inizio della relazione resta raccontata in modi diversi.",
    "La vicenda affettiva acquista spessore quando non viene isolata dal resto: il campione non è soltanto un uomo coinvolto in una separazione, ma una persona che attraversa lutti, cambiamenti di ruolo e nuove relazioni.": "Nelle parole di Totti la nuova relazione arriva dopo lutti e cambiamenti: il ritiro, la morte del padre durante la pandemia e la separazione.",
    "Qui la storia racconta anche il linguaggio della celebrità: il privato non scompare, ma viene filtrato attraverso immagini brevi, commenti e aspettative.": "Per una coppia famosa ogni immagine può diventare un indizio agli occhi di chi guarda; il privato resta oltre il bordo dell'inquadratura.",
    "Per il pubblico è un cambio di scena: non è più soltanto la donna di cui si parla accanto a Totti, ma una concorrente che si allena, balla e viene giudicata.": "Noemi passa dai titoli sul rapporto con Totti a una gara in cui deve allenarsi, ballare e rispondere ai giudici.",
    "La gara non è una trasformazione istantanea. Si costruisce prova dopo prova: passi imparati, errori, miglioramenti e giudizi pronunciati in diretta.": "Il cambiamento arriva prova dopo prova: passi imparati, errori, miglioramenti e giudizi pronunciati in diretta.",
    "La danza offre un terreno diverso dal gossip perché chiede un risultato visibile: una coreografia si può rivedere, un percorso si può confrontare da una settimana all'altra.": "La danza porta un risultato visibile: una coreografia si può rivedere e confrontare da una settimana all'altra.",
    "Il montaggio può mostrare entrambi i momenti: il sostegno di chi le è vicino e la performance che Noemi costruisce in prima persona.": "Totti la sostiene; poi Noemi torna al centro con la performance preparata insieme al suo partner.",
    "I titoli corrono più delle parole dei protagonisti: un oggetto diventa una domanda e la domanda rischia di sembrare un annuncio.": "I titoli corrono più delle parole dei protagonisti: un oggetto diventa una domanda e la domanda rischia di sembrare un annuncio.",
    "Tra luci, conduttrice e spettatori, Totti sorprende Noemi durante una puntata dedicata al suo percorso.": "Tra luci, conduttrice e spettatori, Totti sorprende Noemi durante una puntata già dedicata al suo percorso.",
    "Il gesto unisce la relazione alla nuova visibilità di Noemi, che continua a costruire il proprio percorso sul palco.": "Il gesto unisce la relazione alla nuova visibilità di Noemi, che continua a costruire il proprio percorso sul palco.",
    "La serenità dei figli resta una priorità dichiarata dagli adulti; la loro quotidianità non serve a spiegare la relazione.": "La serenità dei figli resta una priorità dichiarata dagli adulti; la loro quotidianità non serve a spiegare la relazione.",
    "Totti resta molto più del suo passato sportivo, e Noemi molto più del rapporto che la lega a lui.": "Totti resta molto più del suo passato sportivo, e Noemi molto più del rapporto che la lega a lui.",
    "Un gesto, una frase o una coreografia mostrano un momento preciso; non rivelano tutto ciò che è accaduto prima o dopo.": "Un gesto, una frase o una coreografia mostrano un momento preciso; non rivelano tutto ciò che è accaduto prima o dopo.",
    "Le interviste, i libri e i programmi documentano parole e momenti diversi. Il resto della loro vita rimane fuori campo, e non spetta ai titoli riempire quel silenzio.": "Le interviste, i libri e i programmi documentano parole e momenti diversi. Il resto della loro vita rimane fuori campo, e non spetta ai titoli riempire quel silenzio.",
    "Totti e Noemi hanno condiviso alcune parole e alcuni gesti; molti dettagli della loro vita restano privati.": "Totti e Noemi hanno condiviso alcune parole e alcuni gesti; molti dettagli della loro vita restano privati.",
}

def authored_scenes():
    out = []
    for kind, topic, text, clip_id in SCENES:
        for old, new in VOICEOVER_REWRITES.items():
            text = text.replace(old, new)
        out.append((kind, topic, text, clip_id))
    return out

def words(text: str) -> int:
    return len(re.findall(r"\b[\wÀ-ÖØ-öø-ÿ’'-]+\b", text, flags=re.UNICODE))

def duration_ms(asset_id: str) -> int:
    match = re.search(r"_(\d+)_(\d+)_v\d+$", asset_id)
    if not match:
        raise ValueError(f"cannot infer clip duration: {asset_id}")
    return (int(match.group(2)) - int(match.group(1))) * 1000

def main() -> None:
    template = json.loads(TEMPLATE.read_text(encoding="utf-8"))
    item = copy.deepcopy(template["items"][0])
    scenes = authored_scenes()
    extra_clips = [
        (2, "Totti ripercorre la decisione presa da ragazzo", "yt_J7GpwFrGsiU_4010_4069_v1"),
        (5, "Ilary racconta la vita accanto a Totti", "yt_JP6BrYSa_yw_3_36_v1"),
        (10, "Noemi racconta il percorso a Ballando", "yt_oq9ibO9G370_100_121_v1"),
        (16, "Il confronto in studio durante Ballando", "yt_cwE2vWLwLlo_602_641_v1"),
        (23, "Totti ricorda le origini alla Roma", "yt_J7GpwFrGsiU_105_157_v1"),
        (24, "Noemi dedica il percorso della gara alla famiglia", "yt_dKt-CfRqahk_10_24_v1"),
        (24, "Ilary e la vita accanto a Totti", "yt_JP6BrYSa_yw_36_70_v1"),
    ]
    clip_ids = [scene[3] for scene in scenes] + [x[2] for x in extra_clips]
    if len(clip_ids) != len(set(clip_ids)):
        raise SystemExit("duplicate clip IDs in scene plan")
    segments = []
    remainder_sentences = []
    extras_by_scene = {}
    for scene_no, extra_topic, extra_id in extra_clips:
        extras_by_scene.setdefault(scene_no, []).append((extra_topic, extra_id))
    for i, (kind, topic, narration, clip_id) in enumerate(scenes, 1):
        sentences = re.split(r"(?<=[.!?])\s+", narration.strip())
        raccordo_parts = []
        raccordo_words = 0
        for sentence in sentences:
            sentence_words = words(sentence)
            if raccordo_words + sentence_words > 45:
                remainder_sentences.append(sentence)
                remainder_sentences.extend(sentences[sentences.index(sentence)+1:])
                break
            raccordo_parts.append(sentence)
            raccordo_words += sentence_words
        else:
            pass
        # Keep the connective narration brief; the complete authored details return in the epilogue.
        raccordo = " ".join(raccordo_parts)
        for sentence in raccordo_parts:
            if sentence in remainder_sentences:
                remainder_sentences.remove(sentence)
        segments.append({"id": f"story-{i:02d}", "kind": "narration",
                         "topic": f"Raccordo: {topic}", "source_text": raccordo,
                         "target_words": words(raccordo)})
        # The short September 2026 recap carries both an explicit date and
        # the quoted "five years" phrase. Keep its local numbers override;
        # exact-window mixed-chain leaves are serialized by the compiler.
        if i == 23:
            segments[-1]["overlay_categories"] = {"numbers": "disabled"}
        # "Quando Noemi" is a clause, not a distinct person/entity. Do not
        # promise a portrait for that false-positive extraction in this scene.
        if i == 25:
            segments[-1]["overlay_categories"] = {"entities": "disabled"}
        segments.append({"id": f"clip-{i:02d}", "kind": "clip", "topic": topic,
                         "source_text": f"clip d'archivio {i:02d}", "clip_ids": [clip_id],
                         "target_words": 0, "no_voiceover": True,
                         "duration_ms": duration_ms(clip_id),
                         "overlay_categories": {"phrases": "disabled"}})
        for extra_index, (extra_topic, extra_id) in enumerate(extras_by_scene.get(i, []), 1):
            segments.append({"id": f"clip-extra-{i:02d}-{extra_index}", "kind": "clip",
                             "topic": extra_topic, "source_text": f"clip di approfondimento {i:02d}",
                             "clip_ids": [extra_id], "target_words": 0, "no_voiceover": True,
                             "duration_ms": duration_ms(extra_id),
                             "overlay_categories": {"phrases": "disabled"}})
    # Add the remaining authored reporting as one long, readable final epilogue.
    epilogue_source = " ".join(remainder_sentences)
    epilogue_sentences = re.split(r"(?<=[.!?])\s+", epilogue_source)
    epilogue_parts = []
    epilogue_words = 0
    for sentence in epilogue_sentences:
        sentence_words = words(sentence)
        if epilogue_words + sentence_words > 1300:
            break
        epilogue_parts.append(sentence)
        epilogue_words += sentence_words
    epilogue = " ".join(epilogue_parts)
    segments.append({"id": "epilogo-finale", "kind": "narration",
                     "topic": "Epilogo completo finale", "source_text": epilogue,
                     "target_words": words(epilogue)})
    total = sum(s["target_words"] for s in segments)
    item.update({
        "id": "totti_noemi_documentario_overlay_20261230",
        "project": "totti_noemi_documentario_overlay_20261230",
        "title": "Totti e Noemi: dopo il rumore, una nuova vita sotto i riflettori",
        "language": "it", "model": "gemma4:e4b",
        "tone": "Documentaristico, empatico e preciso; attribuisci le dichiarazioni e distingui i fatti dalle interpretazioni.",
        "style": "Documentario longform italiano di circa 38-43 minuti. Testo narrato già scritto e verbatim. Alterna narrazione e clip pertinenti, con tre inserti di archivio sportivo di Totti. Proteggi la privacy dei figli. Verifica immagini e nomi delle entità; mantieni un unico font DejaVu Sans in tutte le animazioni. Usa date, numeri e frasi animate con suoni discreti. Nessun bullet point o grafico.",
        "source": {"type": "clips",
                   "topic": "La relazione pubblica tra Francesco Totti e Noemi Bocchi, dalla separazione del 2022 alla loro vita raccontata in televisione nel 2026.",
                   "source_text": "Testo narrato originale, già scritto e verbatim. Distinguere dichiarazioni pubbliche, ricordi personali e interpretazioni dei media. Riferimenti: ANSA 11 luglio 2022; intervista al Corriere nel settembre 2022; documentario Unica e libro Che stupida di Ilary Blasi; libro Oltre di Totti e servizi Rai 2026; partecipazione di Noemi a Ballando con le stelle nel 2026. Non trasformare indiscrezioni in fatti accertati e non includere dettagli privati sui figli.",
                   "clip_ids": clip_ids, "num_clips": len(clip_ids),
                   "ordering_strategy": "input_order", "grounding_policy": "clips_primary",
                   "fallback_policy": "strict"},
        "media_mode": "mixed",
        "overlay_categories": {"images": "enabled", "maps": "enabled", "phrases": "enabled",
                               "numbers": "enabled", "quotes": "disabled", "brand_text": "enabled",
                               "charts": "disabled", "recaps": "enabled", "titles": "enabled",
                               "bullets": "disabled", "entities": "enabled"},
    })
    item["script_params"].update({
        "target_words": total, "segment_words": max(s["target_words"] for s in segments),
        "min_total_words": total, "max_total_words": total,
        "min_duration_ms": 1_800_000, "max_duration_ms": 2_700_000,
        "source_text_verbatim": True, "segments": segments,
    })
    item["output"].update({"languages": ["it"], "tts_rate": "1.1x",
                           "extract_entities": "enabled",
                           "stock_enabled": "enabled",
                           "stock_bindings": [{"scene_id": "epilogo-finale", "segment_id": "epilogo-finale",
                                               "source": "drive",
                                               "folder_id": "1lL4FIwwL5wfCp6huTpByJUEYzPqBXy4h",
                                               "folder_link": "https://drive.google.com/drive/folders/1lL4FIwwL5wfCp6huTpByJUEYzPqBXy4h",
                                               "start_ms": 0, "end_ms": 4000, "fallback": False}],
                           "publish_final_video_to_drive": True,
                           "delivery": {"drive": "required"}})
    item["output"]["render"].update({
        "enabled": True, "drive_folder_id": "1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS",
        "drive_subfolder_name": "Totti e Noemi - Final background e overlay QA - 2026-12-30",
        "background": {"mode": "asset", "asset_id": "drive-background-gossip-totti"},
    })
    item["overlay_style"] = {"font_family": "dejavu_sans", "color": [1, 1, 1, 1],
                             "stroke_color": "#000000", "stroke_size": 3, "glow_size": 0}
    item["overlay_background"] = {"kind": "video", "asset_id": "drive-background-gossip-totti",
                                   "fit": "cover", "opacity": 1.0, "loop": True}
    item["date_motion_family"] = "typewriter"
    item["metric_motion_family"] = "typewriter"
    item["phrase_motion_family"] = "documentary_highlighting_v1"
    item["animation_counts"] = {"chain_mode_cumulative": 1, "chain_gap_ms": 5000,
                                "chain_handoff_ms": 400, "chain_max_segments": 6}
    item["random_image_effects"] = False
    item["audio"].update({
        "background_music": [{"asset_id": "bgm6", "end": "video_end", "loop": True,
                               "gain_db": -28, "fade_in_ms": 800, "fade_out_ms": 1200,
                               "duck_under_voiceover": True, "duck_gain_db": -30,
                               "duck_attack_ms": 120, "duck_release_ms": 500}],
        "random_sfx_on_clip_start": True,
        "random_sfx_on_image_overlay": True,
        "random_sfx_on_phrase_overlay": True,
        "overlay_group_sfx": {
            "default": {"mode": "none"},
            "images": {"mode": "random", "family": "photo"},
            "phrases": {"mode": "random", "family": "ui"},
            "dates": {"mode": "random", "family": "ui"},
            "numbers": {"mode": "random", "family": "ui"},
            "entities": {"mode": "random", "family": "photo"},
            "clips": {"mode": "random", "family": "transition"}
        }
    })
    item["media_plan"].update({
        "mode": "hybrid",
        "provider_policy": {"youtube": "disabled", "internet_images": "enabled",
                            "image_generation": "disabled", "artlist": "disabled",
                            "geocoding": "enabled"},
        "materialization": {"mode": "selected", "upload_to_drive": True,
                            "wait_for_ready": True},
        "planner": {"candidate_limit": 24, "max_images_per_scene": 2},
        "include_trace": True,
        "extraction": {"enabled": True, "include": ["entities", "important_phrases"],
                       "max_entities_per_segment": 20,
                       "max_important_phrases_per_segment": 6,
                       "image_search_mode": "automatic",
                       "entity_images": {"enabled": True, "required": True,
                                         "entity_types": ["PERSON"], "max_per_entity": 1,
                                         "scope": "entity", "upload_to_drive": True}},
    })
    # The authored payload and selected clips are stable across overlay fixes.
    # Forcing a refresh here bypasses the TTS and render artifact caches on
    # every retry, even when the voiceover text and synthesis settings match.
    payload = {"version": 3, "preset": "custom",
               "correlation_id": "totti-noemi-longform-overlay-20261230-chain-frame-entity-scope-6a46e70a9",
               "final_job": True, "items": [item]}
    out = JOB / "payload-v3.json"
    out.write_text(json.dumps(payload, ensure_ascii=False, indent=2) + "\n",
                   encoding="utf-8")
    print(f"wrote {out}; {len(scenes)} scenes, {len(clip_ids)} unique clips, {total} verbatim words")

if __name__ == "__main__":
    main()
