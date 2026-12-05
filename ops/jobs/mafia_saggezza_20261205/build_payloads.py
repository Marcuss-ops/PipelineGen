#!/usr/bin/env python3
"""Build specs + canonical /api/clips/process payloads for Mafia/Saggezza.

Destination: Clips/Saggezza/Mafia (explicit folder_id, flat, no child folder).
One payload per source video: hooks (<=15s) + main clips (<=73s, under the
deployed 600s SegmentPolicy bound).

Usage:
  python3 build_payloads.py
  python3 build_payloads.py --video 0hQRF2jXjOA
"""
from __future__ import annotations

import argparse
import json
from pathlib import Path

HERE = Path(__file__).resolve().parent
FOLDER_ID = "1OL17zOidQ-2o0WLXfXyEVBn_uGrsKp99"  # Clips/Saggezza/Mafia
CATEGORY = "Saggezza"
BASE_TAGS = ["mafia", "saggezza", "intervista"]

# (start, end, topic, vector_description, summary)
SPECS = [
    {
        "video_id": "0hQRF2jXjOA",
        "title": "Confessioni di un killer di mafia: Dopo un omicidio ascoltavo i Pink Floyd per rilassarmi",
        "channel": "Roberto Saviano Official",
        "duration": 382,
        "speakers": ["Antonio Patti", "Roberto Saviano"],
        "hooks": [
            ("00:13", "00:25", "Reazione fisica pre-omicidio",
             "Antonio Patti killer mafia tensione ansia pre-omicidio reazione fisiologica urinare confessione Roberto Saviano",
             "Il collaboratore di giustizia confessa la reazione fisica causata dall'ansia prima di compiere un delitto: lo stimolo di urinare."),
            ("01:30", "01:44", "Rituale post-omicidio con i Pink Floyd",
             "Antonio Patti ascolto Pink Floyd The Wall doppio disco rilassamento post-omicidio casa finestra pioggia",
             "Subito dopo aver sparato a una vittima, il sicario torna a casa e si rilassa ascoltando l'intero doppio album The Wall dei Pink Floyd."),
            ("03:21", "03:35", "Esecuzione in auto",
             "omicidio in automobile colpi pistola testa sangue veicolo campagne Trapani Cosa Nostra",
             "Racconto crudo e diretto dell'esecuzione di un giovane all'interno della propria auto con cinque colpi alla testa."),
            ("04:45", "04:59", "Salvare una condannata a morte",
             "salvataggio condannato a morte Cosa Nostra ristorante camminare protezione segreta codice mafia",
             "Il killer spiega come salvare la vita a un uomo condannato dalla mafia sia molto più difficile che ucciderlo."),
            ("05:54", "06:09", "Banalità del male e routine del killer",
             "omicidio come lavoro normalità routine sicario mafia Cosa Nostra mancanza rimorso esecutore",
             "L'intervistato paragona l'uccidere sconosciuti a un semplice lavoro quotidiano o all'andare a mangiare, senza alcuna difficoltà emotiva."),
        ],
        "clips": [
            ("00:00", "00:30", "Abitudini e tensione prima di un delitto",
             "Roberto Saviano intervista Antonio Patti Insider abitudini pre-omicidio ansia emozione tensione fisiologica sicario Cosa Nostra",
             "Roberto Saviano chiede ad Antonio Patti quali fossero le sue abitudini prima di uccidere; il pentito rivela la forte tensione fisica che precedeva gli agguati."),
            ("00:30", "01:28", "L'agguato sotto casa a Titta Pavia",
             "omicidio Titta Pavia Renault 4 vivaio pistola calibro 38 senza cane colpo alla tempia pioggia segnale auto Cosa Nostra Trapani",
             "Ricostruzione dettagliata dell'omicidio di Titta Pavia sotto la pioggia, colpito alla tempia con una calibro 38 su segnalazione di un complice."),
            ("01:28", "01:55", "Rilassarsi con The Wall dopo aver ucciso",
             "Pink Floyd The Wall doppio album rilassamento post-omicidio cadavere strada pioggia finestra distacco emotivo",
             "Dopo l'esecuzione, Patti rientra a casa, osserva il corpo sotto la pioggia dalla finestra e si rilassa ascoltando The Wall dei Pink Floyd."),
            ("01:55", "02:23", "Organizzazione degli agguati e controllo del territorio",
             "logistica omicidio mafia basista battuta vedette assenza telecamere occultamento cadavere Cosa Nostra",
             "Spiegazione operativa di come un killer non agisca mai completamente solo ma si affidi a vedette e basisti, evidenziando l'assenza di telecamere all'epoca."),
            ("02:23", "03:36", "L'inganno del motorino e l'omicidio di Salvatore Giacalone",
             "Salvatore Giacalone Ninuzzo Titone Barone Angelo Vespino rubato trappola esecuzione in auto cinque colpi testa Cosa Nostra",
             "Antonio Patti attira il giovane Salvatore Giacalone in auto con la scusa di un Vespino rubato per poi freddarlo con cinque colpi alla testa."),
            ("03:36", "04:29", "Occultamento del cadavere e lupara bianca",
             "Natale Evola Gaspare Raia discarica abusiva pulizia auto sangue depezzamento cadavere lupara bianca fosso",
             "Il racconto prosegue con la gestione del corpo abbandonato vicino a una discarica, la pulizia dell'auto insanguinata e la distruzione del cadavere da parte dei complici."),
            ("04:29", "05:08", "L'eccezione: salvare la vita a Salvatore Angelo",
             "Salvatore Angelo grazia condanna a morte mafia salvataggio strategia ristorante protezione collaboratore di giustizia",
             "Un caso insolito in cui il killer decide di risparmiare un uomo condannato a morte, frequentandolo pubblicamente per dissuadere l'organizzazione dal colpirlo."),
            ("05:08", "06:08", "La mentalità dell'esecutore e la normalizzazione della morte",
             "esecutore ordini mafia assenza responsabilità morale normalizzazione omicidio lavoro quotidiano Cosa Nostra",
             "Patti descrive la propria assenza di sensi di colpa definendosi un semplice esecutore di ordini per cui uccidere era diventato un lavoro routinario."),
        ],
    },
    {
        "video_id": "w83j2bzCZ0Q",
        "title": 'Roberto Saviano spiega il piano del figlio di Totò Riina: "Riavvicinare i più giovani a cosa nostra"',
        "channel": "Fanpage.it",
        "duration": 2449,
        "speakers": ["Salvo Riina", "Roberto Saviano"],
        "hooks": [
            ("01:02", "01:17", "Assolvere Totò Riina per l'omicidio Di Matteo",
             "Salvo Riina Totò Riina omicidio Giuseppe Di Matteo bambino codice valori mafia negazione responsabilità",
             "Salvo Riina respinge l'accusa che il padre abbia ordinato la morte del piccolo Giuseppe Di Matteo, appellandosi al presunto codice d'onore paterno."),
            ("04:19", "04:33", "Il falso mito della democrazia ai boss",
             "Roberto Saviano democrazia propaganda mafiosa podcast Clan dei Casalesi Bidognetti libertà di parola",
             "Saviano smonta la tesi secondo cui dare microfono senza contraddittorio a un condannato per mafia rappresenti un esercizio di democrazia."),
            ("15:16", "15:31", "Il mito dell'uomo con la U maiuscola",
             "Totò Riina uomo con la U maiuscola omicidio Vincenzo Milazzo Antonella Bonomo donna incinta Matteo Messina Denaro",
             "Di fronte all'elogio del padre come uomo d'onore, Saviano ricorda l'esecuzione della donna incinta Antonella Bonomo ordinata da Riina."),
            ("16:33", "16:48", "Cos'è l'onestà per Cosa Nostra",
             "codice mafioso onestà omertà non tradire legge Cosa Nostra uomini d'onore Roberto Saviano",
             "Saviano decodifica il linguaggio mafioso spiegando che per i boss essere onesti non significa rispettare la legge ma non tradire l'organizzazione."),
            ("36:29", "36:44", "La nostalgia mafiosa contro il crack a Palermo",
             "Palermo crack droga disvalori nostalgia ordine mafioso Cosa Nostra controllo territorio giovani",
             "Salvo Riina attribuisce l'emergenza crack a Palermo alla crisi dei valori familiari, evocando implicitamente il rimpianto per il vecchio ordine mafioso."),
        ],
        "clips": [
            ("00:42", "01:40", "La riscrittura dell'omicidio di Giuseppe Di Matteo",
             "Salvo Riina Totò Riina Giuseppe Di Matteo Santino Di Matteo Giovanni Brusca fratelli Graviano consenso silenzioso stragi anni 90",
             "Salvo Riina tenta di scagionare il padre dall'uccisione del piccolo Giuseppe Di Matteo attribuendola ai Graviano e a Brusca; Saviano spiega perché nessun delitto simile poteva avvenire senza il via libera di Riina."),
            ("03:32", "04:30", "Intervistare i mafiosi senza contraddittorio",
             "giornalismo intervista mafiosi piattaforma propaganda Lo Sperone podcast Clan dei Casalesi Francesco Bidognetti democrazia",
             "Saviano chiarisce la differenza tra il giornalismo d'inchiesta e l'offrire una vetrina propagandistica acritica dove un condannato per mafia può spacciare la propria versione per democrazia."),
            ("06:15", "07:03", "La menzogna del mafioso ribelle al sistema",
             "Corleone latifondo baronato Cosa Nostra potere estorsione complicità sistema economico ideologia mafiosa",
             "Alla narrazione di un Totò Riina ribelle contro i latifondisti, Saviano oppone la realtà storica: la mafia nasce al servizio dei padroni per poi sostituirli."),
            ("10:25", "11:25", "La falsa storia del primo omicidio di Totò Riina",
             "Francesco Napoli Luciano Liggio Michele Navarra Corleonesi primo omicidio Totò Riina rissa bocce depistaggio storico",
             "Salvo Riina derubrica il primo arresto del padre a una banale rissa per legittima difesa, ma Saviano ricostruisce l'esecuzione mafiosa di Francesco Napoli per conto di Luciano Liggio."),
            ("15:55", "16:59", "Il doppio significato della parola onestà",
             "semantica mafiosa onestà omertà codice d'onore uomini d'onore Cosa Nostra lealtà criminale",
             "Analisi linguistica del concetto di onestà rivendicato da Salvo Riina, che nel lessico di Cosa Nostra indica esclusivamente l'omertà e l'obbedienza interna al clan."),
            ("23:28", "24:29", "Edilizia, appalti e il mito dei veri mafiosi",
             "sacco edilizio appalti imprese mafiose colletti bianchi flussi finanziari riciclaggio Cosa Nostra",
             "Salvo Riina ammette il controllo diretto delle imprese edili ma sposta l'etichetta di veri mafiosi su chi gestisce i flussi finanziari dietro le quinte."),
            ("28:10", "29:05", "Il boss dipinto come un Robin Hood scomodo",
             "retorica Robin Hood Totò Riina stragi Chinnici Falcone Borsellino Terranova vittimismo mafioso social media",
             "Saviano smaschera l'operazione comunicativa volta a trasformare uno stragista sanguinario in un ribelle scomodo eliminato dai poteri forti."),
            ("30:45", "31:40", "Le teorie complottiste sugli arresti di Provenzano e Messina Denaro",
             "Bernardo Provenzano Matteo Messina Denaro pale eoliche arresti latitanza malattia complottismo deresponsabilizzazione",
             "Salvo Riina sostiene che i grandi latitanti vengano fatti arrestare quando si ammalano e non servono più al sistema, una tesi usata per assolvere i capi dalle proprie responsabilità."),
            ("37:47", "38:47", "La strage di Capaci e il revisionismo su Giovanni Falcone",
             "strage di Capaci Giovanni Falcone Maxiprocesso Direzione Nazionale Antimafia Giulio Andreotti Giuseppe Ayala revisionismo",
             "Di fronte ai dubbi insinuati da Salvo Riina sui mandanti di Capaci, Saviano ricorda i motivi reali per cui Totò Riina ordinò l'attentato dopo le condanne del Maxiprocesso."),
            ("39:24", "40:24", "L'annuncio del libro come messaggio trasversale",
             "Salvo Riina secondo libro ricatto silenzioso ideologia mafiosa social media marketing criminale Roberto Saviano",
             "La chiusura del podcast svela lo scopo finale dell'ospitata: annunciare un nuovo libro per mandare segnali ai complici rimasti impuniti e sedurre i giovani con l'estetica del potere."),
        ],
    },
    {
        "video_id": "zFwhy16WEDg",
        "title": "🎙️ Intervista a Carlo Taormina: MAFIA E POLITICA e i casi di YARA GAMBIRASIO, COGNE",
        "channel": "iMiTV Italia",
        "duration": 3922,
        "speakers": ["Carlo Taormina"],
        "hooks": [
            ("00:00", "00:14", "La tesi shock su Bossetti e Yara Gambirasio",
             "Carlo Taormina Massimo Bossetti Yara Gambirasio assoluzione causa morte dichiarazione shock",
             "Carlo Taormina apre l'intervista affermando che Massimo Bossetti ha ragione a sostenere di non aver ucciso Yara Gambirasio."),
            ("00:36", "00:48", "Rapporti tra capi mafia e istituzioni",
             "processi capi mafia vertici istituzioni statali Stato mafia Carlo Taormina rivelazione",
             "L'avvocato rivela di aver sempre riscontrato collegamenti con i vertici dello Stato in tutti i processi in cui ha difeso boss mafiosi."),
            ("08:04", "08:18", "Ingiustizia nel delitto di Cogne",
             "delitto di Cogne Annamaria Franzoni errore giudiziario ingiustizia Carlo Taormina difesa",
             "Taormina dichiara nettamente che nel caso di Cogne non è stata fatta giustizia nei confronti di Annamaria Franzoni."),
            ("33:28", "33:41", "Gli accordi necessari tra governo e criminalità",
             "governo criminalità organizzata trattativa Stato mafia accordi politica Carlo Taormina",
             "Secondo il penalista, un governo non può fare a meno di avere contatti e stringere accordi con la criminalità organizzata."),
            ("37:12", "37:26", "Narcotraffico e bilancio dello Stato",
             "traffico droga narcotici bilancio Stato economia sommersa mafia riciclaggio",
             "Taormina sostiene che i proventi del traffico di droga rappresentino una quota rilevante che sostiene i conti e l'economia del Paese."),
        ],
        "clips": [
            ("02:40", "03:26", "L'esperienza politica accanto a Silvio Berlusconi",
             "Carlo Taormina Silvio Berlusconi politica regole compromessi mani pulite Forza Italia Popolo della Libertà",
             "Taormina ripercorre il suo stretto rapporto con Silvio Berlusconi, spiegando come in politica, a differenza delle aule di tribunale, non esistano regole."),
            ("08:04", "09:01", "Il caso Cogne e lo scarto dei 10 minuti",
             "caso Cogne Annamaria Franzoni Samuele Lorenzi perizia orario morte Garlasco Chiara Poggi scarto dieci minuti",
             "Analisi tecnica della condanna di Annamaria Franzoni, basata secondo il suo ex legale su una modifica di dieci minuti nell'orario della morte del piccolo Samuele."),
            ("11:13", "12:10", "Il ruolo mediatico del RIS e di Luciano Garofano",
             "Luciano Garofano RIS Parma consulente tecnico processo mediatico Corte d'Assise giudici popolari Cogne",
             "L'avvocato critica l'onnipresenza televisiva dell'ex comandante del RIS Luciano Garofano durante il processo di Cogne e la sua influenza sui giudici popolari."),
            ("18:02", "19:00", "Caso Yara: il DNA nucleare e lo scontro con Salvagni",
             "Yara Gambirasio Massimo Bossetti Claudio Salvagni DNA nucleare DNA mitocondriale prova regina",
             "Pur riconoscendo l'impegno dell'avvocato Salvagni, Taormina definisce insuperabile la prova del DNA nucleare di Bossetti."),
            ("19:00", "20:00", "La riqualificazione del reato: morte per abbandono",
             "Yara Gambirasio dissanguamento abbandono di incapace riqualificazione reato ergastolo Massimo Bossetti",
             "Taormina espone la sua linea difensiva alternativa: Yara non sarebbe stata uccisa sul colpo ma sarebbe morta dissanguata dopo l'abbandono, escludendo così l'ergastolo."),
            ("27:55", "28:55", "Intelligenza artificiale nei tribunali e divieti normativi",
             "intelligenza artificiale giustizia magistrati avvocati divieto utilizzo processo ricerca giuridica",
             "Critica alle norme che limitano l'uso dell'intelligenza artificiale per giudici e avvocati, proponendo invece l'obbligo di trasparenza sul suo impiego."),
            ("30:13", "31:13", "Giulio Andreotti, la Democrazia Cristiana e i rapporti con la mafia",
             "Giulio Andreotti processo mafia anni 90 Democrazia Cristiana potere economico criminalità organizzata",
             "Riflessione sulla sentenza Andreotti e sulla continuità storica dei legami tra potere politico, finanza e criminalità organizzata."),
            ("33:28", "34:28", "La convivenza tra istituzioni, forze dell'ordine e boss mafiosi",
             "trattativa Stato mafia Calabria Sicilia Carabinieri Polizia Guardia di Finanza capi mafia controllo territorio",
             "Taormina afferma che storici vertici delle forze dell'ordine e del governo mantenevano contatti con i boss per garantire l'ordine pubblico."),
            ("36:05", "37:05", "L'ingresso incontrastato della droga e il silenzio dell'intelligence",
             "narcotraffico porti aeroporti carceri AISI AISE intelligence traffico stupefacenti",
             "Domanda provocatoria sul perché apparati investigativi e di intelligence d'eccellenza non fermino l'ingresso di tonnellate di stupefacenti in Italia."),
            ("41:55", "42:44", "Il cartello tra Mafia, 'Ndrangheta e Camorra nel Nord Italia",
             "Cosa Nostra 'Ndrangheta Camorra cartello criminale Nord Italia infiltrazione economica collusione politica",
             "Secondo l'avvocato le tre grandi organizzazioni mafiose hanno formato un cartello unico colonizzando l'economia del Centro e del Nord Italia."),
            ("44:34", "45:34", "I tentativi di corruzione all'Ucciardone durante il Maxiprocesso",
             "carcere Ucciardone Maxiprocesso Luciano Liggio Giovanni Brusca parcella avvocato ricatto mafioso",
             "Ricordo delle difese dei boss al carcere dell'Ucciardone e della regola aurea per evitare il ricatto mafioso: rifiutare favori e pagamenti fuori parcella."),
            ("53:03", "54:03", "Il caso Fabrizio Corona e Alfonso Signorini",
             "Fabrizio Corona Alfonso Signorini estorsione mondo dello spettacolo televisione cinismo",
             "Valutazione giuridica sulla vicenda Corona-Signorini: Taormina esclude l'ipotesi estorsiva e attacca le dinamiche del mondo televisivo."),
            ("59:28", "01:00:28", "Calciopoli, Varopoli e la riforma della classe arbitrale",
             "Calciopoli Varopoli arbitri FIGC diritto sportivo industria calcio riforma indipendenza",
             "Dall'esperienza di Calciopoli all'attualità arbitrale, il giurista chiede un organismo completamente indipendente dalla FIGC per gestire gli arbitri."),
            ("01:02:39", "01:03:39", "La burocratizzazione della giustizia e i processi telematici",
             "processo telematico camera di consiglio magistratura burocrazia diritto di difesa Corte d'Appello Cassazione",
             "Critica finale alla digitalizzazione dei processi che ha svuotato le aule di giustizia, trasformando i magistrati in burocrati lontani dagli imputati."),
        ],
    },
    {
        "video_id": "qzVsTXQveN8",
        "title": "Il mafioso che azionò il telecomando della strage di Capaci: chi è Giovanni Brusca?",
        "channel": "Roberto Saviano Official",
        "duration": 1829,
        "speakers": ["Roberto Saviano", "Giovanni Brusca"],
        "hooks": [
            ("00:00", "00:14", "Giovanni Brusca è un uomo libero",
             "Giovanni Brusca scarcerazione uomo d'onore collaboratore di giustizia strage di Capaci Giovanni Falcone",
             "Roberto Saviano apre ricordando che Giovanni Brusca, l'esecutore materiale della strage di Capaci, è oggi un uomo libero."),
            ("01:09", "01:23", "Libero secondo la legge italiana",
             "scarcerazione Giovanni Brusca legge collaboratori di giustizia indignazione debolezza Stato democrazia",
             "La libertà di Brusca non è un errore giudiziario ma l'applicazione della legge sui pentiti, segno della fragilità delle democrazie."),
            ("06:16", "06:30", "Cosa rompe davvero il pentimento",
             "pentimento codice omertà potere mafioso Cosa Nostra collaboratori di giustizia",
             "Collaborare con la giustizia non cancella l'identità mafiosa di un boss, ma distrugge per sempre il suo potere violando l'omertà."),
            ("09:54", "10:11", "L'ordine in codice per uccidere Giuseppe Di Matteo",
             "uccidete il cagnolino fratelli Graviano Giovanni Brusca omicidio Giuseppe Di Matteo bambino acido",
             "Il racconto del messaggio in codice inviato dai fratelli Graviano a Brusca per ordinare l'uccisione del piccolo Giuseppe Di Matteo."),
            ("14:51", "15:06", "La mafia non è l'antistato",
             "mafia parte dello Stato antistato Italia vocazione mafiosa imprenditoria politica",
             "Saviano smonta la retorica dell'antistato affermando che le organizzazioni mafiose sono storicamente parte integrante del sistema statale."),
        ],
        "clips": [
            ("00:00", "01:00", "L'elenco dei crimini di Giovanni Brusca",
             "Giovanni Brusca Giovanni Falcone Giuseppe Di Matteo Rocco Chinnici omicidi acido autobomba strage di Capaci",
             "Elenco dei principali delitti commessi o ordinati da Giovanni Brusca, dalla strage di Capaci all'omicidio di Rocco Chinnici fino al sequestro del piccolo Di Matteo."),
            ("01:22", "02:23", "Perché lo Stato ha bisogno dei collaboratori di giustizia",
             "legge collaboratori di giustizia costi indagini intercettazioni pedinamenti confidenti processi antimafia",
             "Spiegazione economica e operativa del perché le procure non possono fare a meno dei pentiti per chiudere grandi inchieste e sequestrare capitali."),
            ("04:15", "05:15", "Stipendi, capitalizzazione e pentiti sui social",
             "stipendio pentiti capitalizzazione programma protezione Luigi Giuliano Carmine Schiavone Augusto La Torre social",
             "Analisi dei benefici economici garantiti ai grandi collaboratori e critica ai piccoli pentiti che, usciti dal programma, si riciclano come opinionisti sui social."),
            ("07:38", "08:38", "Il sequestro di Giuseppe Di Matteo",
             "Giuseppe Di Matteo Santino Di Matteo San Giuseppe Iato fratelli Graviano sequestro trattativa",
             "Ricostruzione del sequestro del figlio dodicenne del pentito Santino Di Matteo e del ruolo dei fratelli Graviano nell'imporre la condanna a morte."),
            ("10:16", "11:16", "Chi era Giovanni Brusca prima delle stragi",
             "Giovanni Brusca u verru scannacristiani Bernardo Brusca San Giuseppe Iato codice d'onore",
             "Ritratto criminale di Brusca: non un cane sciolto, ma il figlio di un capomafia cresciuto nel rispetto del codice tradizionale di Cosa Nostra."),
            ("11:45", "12:34", "I tesori nascosti di Cosa Nostra mai ritrovati",
             "tesoro Cosa Nostra riciclaggio Lussemburgo Andorra Malta Cipro Barbados patrimoni mafiosi",
             "Nonostante le collaborazioni e i sequestri immobiliari, i grandi flussi di denaro contante esteri di Cosa Nostra non sono mai stati recuperati."),
            ("14:06", "15:06", "La sentenza del Maxiprocesso e la vendetta di Riina",
             "Maxiprocesso sentenza definitiva Totò Riina Giovanni Falcone vendetta stragista Stato mafia",
             "La condanna definitiva del Maxiprocesso delegittima la leadership di Totò Riina, spingendolo a dichiarare guerra ai magistrati e ai referenti politici."),
            ("17:57", "18:57", "Le tre fazioni di Cosa Nostra: gli stragisti",
             "fazioni Cosa Nostra ala stragista Totò Riina attentati giornalisti magistrati strategia terrore",
             "Prima parte dell'analisi sulle correnti interne a Cosa Nostra dopo il Maxiprocesso, partendo dall'ala stragista guidata da Totò Riina."),
            ("20:12", "21:12", "L'ala pacifista di Bernardo Provenzano",
             "Bernardo Provenzano ala pacifista strategia sommersione consenso potere mafioso",
             "La visione strategica di Bernardo Provenzano, convinto che la mafia debba tornare nell'ombra per accumulare potere e consenso senza provocare lo Stato."),
            ("21:44", "22:44", "Gli attendisti di Matteo Messina Denaro",
             "Matteo Messina Denaro attendisti Alfonso Sabella Nino Di Matteo opportunismo Cosa Nostra",
             "Il posizionamento opportunista di Matteo Messina Denaro, capace di sfruttare la stagione stragista per poi allinearsi alla linea sommergibile di Provenzano."),
            ("23:06", "24:06", "Cosa ha svelato la collaborazione di Brusca",
             "dichiarazioni Giovanni Brusca attentati Milano Firenze Roma armerie guerra interna Cosa Nostra",
             "Il valore investigativo del pentimento di Brusca, che permise di fermare il piano di attentati sul continente e sequestrare arsenali da guerra."),
            ("26:13", "27:13", "È giusto che Giovanni Brusca sia libero?",
             "giustizia penale scarcerazione Giovanni Brusca Mostri di Ponticelli errori giudiziari legge premiale",
             "Riflessione morale sul paradosso della giustizia italiana: un pluriomicida esce per legge mentre innocenti o piccoli delinquenti scontano pene durissime."),
            ("29:14", "30:14", "Il compromesso strutturale tra Stato e crimine",
             "danni collaterali uomini d'onore capitale mafioso economia italiana trattativa permanente",
             "Conclusione amara sul potere economico delle mafie, con cui gli apparati statali finiscono per negoziare pur di evitare il caos sociale ed economico."),
        ],
    },
]


def to_seconds(stamp: str) -> int:
    parts = [int(p) for p in stamp.split(":")]
    if len(parts) == 3:
        h, m, s = parts
    elif len(parts) == 2:
        h, (m, s) = 0, parts
    else:
        raise ValueError(f"timestamp non valido: {stamp}")
    return h * 3600 + m * 60 + s


def build_segments(spec: dict) -> list[dict]:
    segments: list[dict] = []
    seen: set[tuple[int, int, str]] = set()
    for kind, rows in (("hook", spec["hooks"]), ("clip", spec["clips"])):
        for start, end, topic, vector, summary in rows:
            start_s, end_s = to_seconds(start), to_seconds(end)
            if start_s >= end_s:
                raise ValueError(f"{spec['video_id']} {kind} {start}-{end}: start >= end")
            if end_s > spec["duration"]:
                raise ValueError(
                    f"{spec['video_id']} {kind} {start}-{end}: end oltre la durata ({spec['duration']}s)"
                )
            duration = end_s - start_s
            if duration < 4 or duration > 600:
                raise ValueError(
                    f"{spec['video_id']} {kind} {start}-{end}: durata {duration}s fuori [4,600]"
                )
            if (start_s, end_s, kind) in seen:
                raise ValueError(f"{spec['video_id']} {kind} {start}-{end}: duplicato")
            seen.add((start_s, end_s, kind))
            name = topic if kind == "clip" else f"Hook - {topic}"
            tags = list(BASE_TAGS)
            if kind == "hook":
                tags.append("hook")
            segments.append(
                {
                    "start": start,
                    "end": end,
                    "name": name,
                    "category": CATEGORY,
                    "summary": summary,
                    "topics": [w for w in vector.split() if w],
                    "tags": tags,
                    "source_title": spec["title"],
                    "source_channel": spec["channel"],
                    "speakers": list(spec["speakers"]),
                    "hook": topic if kind == "hook" else "",
                }
            )
    return segments


def build_payload(spec: dict) -> dict:
    return {
        "url": f"https://www.youtube.com/watch?v={spec['video_id']}",
        "concurrency": 4,
        "force_keyframes": True,
        "keep_audio": True,
        "write_summary": True,
        "strategy": "verify",
        # The clip must commit and index even when no transcript is available;
        # transcript acquisition still runs and is reported per item.
        "require_transcript_ready": False,
        "require_all_languages_before_video": False,
        "segments": build_segments(spec),
        "destination": {"folder_id": FOLDER_ID, "create_subfolder": False},
    }


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--video", default="", help="limita a un video_id")
    args = ap.parse_args()

    selected = [s for s in SPECS if not args.video or s["video_id"] == args.video]
    if not selected:
        print(f"video non trovato: {args.video}")
        return 2

    total = 0
    for spec in selected:
        payload = build_payload(spec)
        spec_doc = {
            "video_id": spec["video_id"],
            "title": spec["title"],
            "channel": spec["channel"],
            "duration_seconds": spec["duration"],
            "folder_id": FOLDER_ID,
            "folder_path": "Clips/Saggezza/Mafia",
            "clips": [
                {
                    "clip_id": i + 1,
                    "kind": "hook" if seg["name"].startswith("Hook - ") else "clip",
                    **{k: seg[k] for k in ("start", "end", "name", "summary")},
                }
                for i, seg in enumerate(payload["segments"])
            ],
        }
        (HERE / f"spec.{spec['video_id']}.json").write_text(
            json.dumps(spec_doc, ensure_ascii=False, indent=2) + "\n", encoding="utf-8"
        )
        (HERE / f"payload.{spec['video_id']}.json").write_text(
            json.dumps(payload, ensure_ascii=False, indent=2) + "\n", encoding="utf-8"
        )
        hooks = sum(1 for s in payload["segments"] if s["name"].startswith("Hook - "))
        print(f"{spec['video_id']}: {len(payload['segments'])} segmenti ({hooks} hook)")
        total += len(payload["segments"])
    print(f"TOTALE: {total} segmenti")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
