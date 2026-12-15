#!/usr/bin/env python3
import json, pathlib
B = pathlib.Path(__file__).resolve().parent
FOLDER = "1Yro3fvTYtVljrf3ND_zba3-oB_mAEJJM"
def mmss(s): return f"{s//60:02d}:{s%60:02d}"
def seg(i, t, kind):
    s,e,topic,vec,summary = t
    key = {"clips":"clip_id","hooks":"hook_id","micro":"micro_id"}[kind]
    return {key:i,"start":mmss(s),"end":mmss(e),"topic":topic,"vector_description":vec,"summary":summary}
def dump(vid,title,channel,speakers,mentioned,clips,hooks,micro):
    ed={"group":"biglino","video_url":f"https://www.youtube.com/watch?v={vid}","title":title,"channel":channel,
        "celebrity":"Mauro Biglino","speakers":speakers,"mentioned_people":mentioned,"folder_id":FOLDER,
        "subfolder_name":f"20261215-clips-{vid}",
        "clips":[seg(i+1,t,"clips") for i,t in enumerate(clips)],
        "hooks":[seg(i+1,t,"hooks") for i,t in enumerate(hooks)],
        "micro":[seg(i+1,t,"micro") for i,t in enumerate(micro)]}
    (B/f"editorial/biglino-{vid}.json").write_text(json.dumps(ed,indent=1,ensure_ascii=False)+"\n")
    print("wrote",vid,len(clips),len(hooks),len(micro))

dump("ZxUJ6gLmZOo","Ufo, Rai, Disclosure | Massimo Mazzucco intervista Mauro Biglino","Mauro Biglino Official Channel",["Massimo Mazzucco","Mauro Biglino"],["Mount Graham","Guy Consolmagno"],
 [(130,170,"UFO esistono, non sappiamo chi li produce","UFO ufficiali esistono produzione leggi fisica gravità Americani","Ora si dice ufficialmente che gli UFO esistono, ma non sappiamo cosa sono né chi li muove."),
  (1155,1195,"Bara non significa creò dal nulla","bara Bereshit Elohim creazione traduzione inizio interventi","Per Biglino bara in Genesi 1 non è creazione dal nulla: gli Elohim fecero alcuni interventi."),
  (1325,1365,"Sette giorni, sette tipi di intervento","sette giorni interventi Elohim cosa buona funziona Bibbia","I sette giorni sarebbero sette interventi degli Elohim, verificati come funzionanti."),
  (1405,1445,"Due più due può fare cinque con gli UFO","UFO logica due più due cinque alieni Marte","Con UFO e alieni la nostra logica può chiudere la ricerca: due più due può fare anche cinque."),
  (195,235,"Mount Graham e figli delle stelle","Mount Graham osservatorio esobiologia Indiani figli stelle Consolmagno","L'osservatorio sul Mount Graham sorge dove le tradizioni locali parlano di incontri con i figli delle stelle.")],
 [(130,145,"Esistono, ma non sappiamo cosa sono","UFO esistono non sappiamo cosa sono chi produce gravità","Gli hanno detto ufficialmente che esistono, senza dire cosa sono né chi li produce."),
  (1155,1170,"In principio creò Dio, traduzione discussa","bara principio creò Dio Elohim traduzione Genesi","La traduzione In principio creò Dio nasconde il significato tecnico del verbo bara.")],
 [(1325,1340,"Sette interventi, ogni volta funziona","sette giorni interventi Elohim funziona Bibbia","Ogni intervento finiva con la verifica: questa cosa è buona, funziona."),
  (1405,1420,"La logica nostra non basta","logica UFO alieni domande classiche Marte","Le domande classiche sugli alieni nascono dalla nostra logica, non necessariamente dalla loro.")])

dump("9Ayl8sneruU","Prima di noi: una civiltà superiore? | Mauro Biglino con Virginia Camerieri","Mauro Biglino Official Channel",["Virginia Camerieri","Mauro Biglino"],["Yahweh","Mosè","Giacobbe"],
 [(500,540,"Elohim è plurale, non Dio unico","Elohim plurale Dio teologia assemblea almeno due","Elohim è plurale: un'assemblea non la fa uno da solo, almeno due; la teologia lo traduce Dio."),
  (830,870,"Mosè chiede chi sei a Yahweh","Yahweh YHWH Mosè chi sei Elohim nome","Mosè chiede a Yahweh chi sei: domanda assurda se fosse un Dio unico; YHWH è il nome da ricordare."),
  (1380,1420,"Esperimenti per fabbricare Homo sapiens","Elohim esperimenti Homo sapiens Sumeri adamu Adam","Gli scienziati oggi rifanno come gli Elohim: esperimenti per fabbricare l'Homo sapiens; i Sumeri parlano di adamu."),
  (1920,1960,"Sistema finanziario descritto in Bibbia","sistema finanziario Bibbia Yahweh Giacobbe prestiti denaro padrone schiavo","Per Biglino il sistema finanziario attuale è descritto in Bibbia: chi presta è padrone, chi riceve è schiavo."),
  (2000,2040,"Leggi finanziarie e casa al tempio","leggi finanziarie tempio casa sacerdote valutazione Levitico debiti","Le leggi di Yahweh sul debito al tempio: la casa valutata dal sacerdote, valutazione non discutibile.")],
 [(500,515,"Elohim plurale, non un Dio solo","Elohim plurale non Dio unico assemblea","Se Elohim è al plurale, non può indicare un'unica figura divina."),
  (830,845,"Tu chi sei? Mosè a Yahweh","Mosè Yahweh chi sei YHWH nome","Mosè deve spiegare ai suoi chi stanno seguendo: tu chi sei?")],
 [(1380,1395,"Uomo vuole fare come gli Elohim","uomo fare come Elohim esperimenti Homo sapiens","L'uomo vuole fare come gli Elohim: portare avanti esperimenti per fabbricare l'Homo sapiens."),
  (1935,1950,"Prestare denaro è potere","prestare denaro padrone schiavo Bibbia finanza","Chi presta denaro è padrone, chi riceve denaro in prestito è schiavo.")])

dump("PyAV3S29emI","MAURO BIGLINO si RACCONTA ! [ PODCAST ] Arcade Boyz","Arcade Boyz",["Arcade Boyz","Mauro Biglino"],["Avi Loeb","Harvard"],
 [(1100,1140,"Se il libro racconta altro, la fede resta","fede libro racconta altra storia Dio esiste conseguenze verità ispirata","Se il libro racconta un'altra storia, chi ha fede non deve basarla su quel libro; ciò non dice che Dio non esiste."),
  (1400,1440,"Facciamo finta che siano veri","facciamo finta veri allegoria metafora poesia epica Felice Vinci","Trattare epica e mito come veri ha prodotto risultati inattesi, documentati anche da Felice Vinci."),
  (2000,2040,"Metodo facciamo finta che, onestà intellettuale","facciamo finta che metodo verità onestà intellettuale fumetti Elohim","Per Biglino facciamo finta che è un metodo vero: sulla verità assoluta oggi si può solo ipotizzare."),
  (2300,2340,"Fumetto per avvicinare i giovani alla Bibbia","fumetto ragazzi Bibbia avvicinare giovani divulgazione","Il fumetto serve ad avvicinare i ragazzi alla Bibbia senza i modi dell'oratorio."),
  (140,180,"Parliamo di cose serie e umane","professore terminologia serie pubblico giovane umano","Biglino chiede di lasciare stare il titolo di professore e parlare in modo diretto e umano.")],
 [(1100,1115,"Il libro racconta un'altra storia","libro altra storia Dio esiste fede","Che quel libro racconti un'altra storia non significa che Dio non esista."),
  (2000,2015,"La verità non ce l'abbiamo","verità non abbiamo facciamo finta metodo onestà","Su questi temi la verità non ce l'abbiamo: il metodo è fare finta che sia vero e verificare.")],
 [(1400,1415,"Facciamo finta che siano veri","facciamo finta veri mito allegoria metafora inatteso","Da letture trattate come vere è uscito l'inatteso, cose da pelle d'oca."),
  (2300,2315,"Capire se il fumetto avvicina alla Bibbia","fumetto ragazzi Bibbia oratorio capire avvicinare","Con il fumetto si fa capire ai ragazzi se si può avvicinare alla Bibbia.")])

dump("ZPYtGMIxJOI","Ep.7 S3 | Gli dei della Bibbia con MAURO BIGLINO | PORETCAST","PoretCast di Giacomo Poretti",["Giacomo Poretti","Mauro Biglino"],["Gesù","Paolo"],
 [(200,240,"Bibbia libro meno letto e più stampato","Bibbia libro meno letto più stampato venduto leggere affascinante","La Bibbia sarebbe il libro meno letto pur essendo il più stampato: Biglino invita a leggerla come racconto affascinante."),
  (1100,1140,"Religione costruita sull'Antico Testamento","religione Antico Testamento fondamento storico Paolo Gesù","Una religione è stata costruita partendo dall'Antico Testamento per darle un fondamento storico."),
  (2200,2240,"Libertà dai condizionamenti","libertà condizionamenti cultura Gesù curiosità","La curiosità libera dai condizionamenti della cultura: essere liberi è il concetto centrale discusso."),
  (1800,1840,"L'uomo vuole sentirsi dire che non muore","religioni uomo non muore fisicamente sentimento morte","Le religioni hanno capito che l'uomo vuole sentirsi dire che non muore, anche se fisicamente muore."),
  (600,640,"Frequentare social a una certa età","social età frequentare ambienti intelligente conversazione","Per ironia, a una certa età frequentano i social con più prudenza e intelligenza.")],
 [(200,215,"Il libro più stampato e meno letto","Bibbia meno letto più stampato mondo","La Bibbia è il libro meno letto al mondo pur essendo il più stampato e venduto."),
  (1800,1815,"Vuole sentirsi dire che non muore","uomo non muore religioni sentimento","L'uomo vuol sentirsi dire che non muore: questo sentimento guida le religioni.")],
 [(1100,1115,"Fondamento storico cercato nell'Antico Testamento","antico testamento fondamento storico religione nuova","La nuova religione cerca fondamento storico legandosi all'Antico Testamento."),
  (2200,2215,"Liberi dai condizionamenti","libertà condizionamenti cultura curiosità","Essere liberi dai condizionamenti del mondo e della cultura, questo è il punto.")])

dump("lj6AtKVjhpk","La conoscenza nascosta | Will John intervista Mauro Biglino","Mauro Biglino Official Channel",["Will John","Mauro Biglino"],["Yahweh","Edizioni San Paolo"],
 [(100,140,"Incongruenze inviate a Edizioni San Paolo","incongruenze Edizioni San Paolo Vaticano casa editrice cattolica ragione","Biglino mandò incongruenze bibliche a Edizioni San Paolo, che gli rispose che aveva assolutamente ragione."),
  (500,540,"Elohim plurale, Yahweh uno di loro per Israele","Elohim plurale Yahweh Israele affidato popolo Bibbia Dio","Elohim indica molti individui; Yahweh è uno di loro, cui fu affidato il popolo di Israele."),
  (1000,1040,"Gesù maestro, opera messianica politica","Gesù Rabbi maestro opera messianica liberare Israele dominio straniero condanna politica","Per Biglino Gesù ebbe opera messianica di liberazione di Israele e fu condannato per motivi politici."),
  (1800,1840,"Conoscenza nascosta e letture letterali","conoscenza nascosta lettura letterale Bibbia testi incongruenze","La conoscenza nascosta emerge leggendo letteralmente i testi e segnalando le incongruenze."),
  (140,180,"Altre incongruenze da trovare e inviare","inviato incongruenze trovare altre cose risposta editrice","Dopo la prima risposta, gli fu chiesto di trovare e inviare altre incongruenze.")],
 [(500,515,"Elohim non significa Dio","Elohim non significa Dio plurale individui Yahweh","Elohim non significa Dio: è plurale e indica una molteplicità di individui."),
  (100,115,"Avevo assolutamente ragione, disse l'editrice","Edizioni San Paolo assolutamente ragione incongruenze Vaticano","La più importante casa editrice cattolica gli rispose che aveva assolutamente ragione.")],
 [(500,515,"Yahweh, uno degli Elohim","Yahweh uno Elohim affidato Israele","Yahweh è uno degli Elohim, quello cui fu affidato Israele."),
  (1000,1015,"Condannato per motivi politici","Gesù condannato politico opera messianica Israele","Gesù è stato condannato, in sostanza, per motivi politici.")])

dump("Yzi7BYKL-sA","Massimo Mazzucco intervista Mauro Biglino","Massimo Mazzucco Recovery",["Massimo Mazzucco","Mauro Biglino"],["Avi Loeb","Harvard"],
 [(100,140,"Parlare di alieni senza ironia in TV","UFO alieni TV Rai ironia serietà mainstream credere","Per la prima volta in TV mainstream l'argomento UFO fu trattato con serietà, senza ironia."),
  (900,940,"Cinque testimoni antichi in tribunale","testimoni antichi tribunale condannato prove movente migliaia","Biglino usa il paragone: in tribunale cinque testimoni bastano; qui ci sono migliaia di testimoni antichi."),
  (1500,1540,"Prove concrete cercate su palla infuocata","palla infuocata Pacifico 2014 Papua Nuova Guinea leghe sconosciute Avi Loeb","Avi Loeb cercò residui di una palla infuocata del 2014 e trovò leghe sconosciute sulla Terra."),
  (2400,2440,"Perché ancora poche prove tangibili","prove tangibili San Tommaso testimonianze alieni vedere credere","Anche con molte testimonianze antiche, mancano prove tangibili del tipo San Tommaso: se non vedo non credo."),
  (940,980,"Miti, epica e fantasia del tempo","miti epica fantasia informazioni tempo testi antichi religiosi","I racconti antichi mescolano informazioni del tempo, fantasia ed epica: serve distinguere.")],
 [(900,915,"Migliaia di testimoni antichi","migliaia testimoni antichi Bibbia testi religione","Non parla solo Biglino: ci sono migliaia di testimoni antichi nei testi."),
  (1500,1515,"Leghe che non conosciamo sulla Terra","leghe sconosciute Terra palla infuocata Pacifico","I residui trovati sono leghe che non conosciamo sulla Terra.")],
 [(900,915,"In tribunale cinque testimoni bastano","tribunale cinque testimoni condannato","Con cinque testimoni che dicono la stessa cosa, in tribunale quella persona viene condannata."),
  (2400,2415,"Se non vedo non credo","San Tommaso se non vedo non credo prove","La richiesta moderna è San Tommaso: prove concrete, tangibili.")])

dump("HvxpjcnJ8DM","Ep.129 Gli alieni sono tra noi con Mauro Biglino - Muschio Selvaggio Podcast","MuschioSelvaggio",["Muschio Selvaggio","Mauro Biglino"],["Avi Loeb","Harvard"],
 [(100,140,"Alieni sono tra noi, premessa del podcast","alieni sono tra noi podcast titolo discussione","Il titolo pone la tesi: gli alieni sono tra noi, e la puntata la discute con Biglino."),
  (1100,1140,"Patriarchi contemporanei fino al diluvio","patriarchi contemporanei sommati diluvio Genesi cronologia vite","I patriarchi in Genesi non vanno sommati uno dopo l'altro: vivevano in contemporanea fino al diluvio."),
  (2000,2040,"Migliaia di testimoni antichi dei cieli","migliaia testimoni antichi Bibbia epica prove moventi","Migliaia di testimoni antichi raccontano gli stessi eventi, dai testi religiosi all'epica."),
  (3000,3040,"Residui di metalli fusi sconosciuti","metalli fusi leghe sconosciute palla infuocata oceano Pacifico Loeb","Loeb trovò residui di metalli fusi e leghe sconosciute dopo l'impatto del 2014 in Pacifico."),
  (1140,1180,"Di alieni non parla solo Biglino","alieni non solo Biglino Avi Loeb Harvard influenti scienza","Di alieni non parla solo Biglino: ne parla anche Avi Loeb, decano a Harvard.")],
 [(1100,1115,"Vivevano in contemporanea","patriarchi contemporanea diluvio Genesi","I patriarchi non si sommano in sequenza: vivevano quasi tutti insieme fino al diluvio."),
  (3000,3015,"Leghe che noi non conosciamo","leghe non conosciamo Terra metalli fusi Pacifico","Sono leghe che noi non conosciamo sulla Terra, trovate pochi mesi fa.")],
 [(1140,1155,"Un decano di Harvard ne parla","Avi Loeb Harvard decano alieni influenti","Ne parla anche Avi Loeb, decano di Harvard tra i più influenti al mondo in scienza."),
  (2000,2015,"Migliaia di testimoni antichi","testimoni antichi migliaia Bibbia epica","Abbiamo migliaia di testimoni antichi, non un solo libro.")])

dump("6my0xf0wyyw","INTERVISTA INTEGRALE A MAURO BIGLINO 120 MIN DA NON PERDERE!!!!","Il Nuovo Rinascimento Italiano",["Mauro Biglino"],["Enoch","Noè","Anunnaki"],
 [(180,220,"La Bibbia non parla del Dio trascendente","Bibbia non parla Dio trascendente spirituale dubbio certezze traduzione","Una certezza di Biglino: la Bibbia non parla del Dio trascendente e spirituale dei teologi."),
  (1100,1140,"Sumeri, Anunna lamentano assegnazione terra","Sumeri Anunna Elohim assegnazione terra lamentati tavolette","Nelle tavolette sumero-accadiche gli Anunna si lamentano per l'assegnazione ritenuta insignificante."),
  (1800,1840,"Genesi, Elohim fecero l'uomo con zelem","Genesi Elohim zelem immagine tagliato fuori Bibbia Salmo","In Genesi gli Elohim fecero l'uomo con qualcosa che contiene la loro immagine, lo zelem."),
  (3000,3040,"Enoch camminava con gli Elohim","Enoch patriarca antidiluviano camminava Elohim Bibbia","Di Enoch la Bibbia dice che camminava avanti e indietro con gli Elohim."),
  (3600,3640,"Odore rilassante per gli Elohim dopo sacrifici","sacrifici odore rilassante Elohim Noè fumo Yahweh si calmò","La Bibbia collega fumo dei sacrifici e calma di Yahweh: odore rilassante per gli Elohim, in ebraico.")],
 [(180,195,"La Bibbia non parla di Dio trascendente","Bibbia non parla Dio trascendente spirituale","La Bibbia non parla del Dio trascendente: parla di una storia concreta."),
  (3000,3015,"Enoch camminava con gli Elohim","Enoch camminava Elohim avanti indietro","Enoch, patriarca antidiluviano, camminava con gli Elohim.")],
 [(3600,3615,"Annusò il fumo e si calmò","annusò fumo si calmò Yahweh Noè sacrificio","Yahweh annusò il fumo, subito si calmò e disse mai più farò una cosa simile."),
  (1800,1815,"Fatti con lo zelem degli Elohim","zelem immagine Elohim fatti uomo Genesi","Siamo stati fatti con quel qualcosa che contiene l'immagine degli Elohim.")])

dump("zBKIP7NKvtI","I genitali degli dèi: i segreti del toro sacro | Mauro Biglino con Gian Matteo Corrias","Mauro Biglino Official Channel",["Gian Matteo Corrias","Mauro Biglino"],["Yahweh","Francesca Stavrakopoulou","Isaia"],
 [(260,300,"Yahweh attestato in Sardegna nuragica","Yahweh Sardegna nuragico trigramma Yod He Vav culto","Il nome Yahweh è attestato anche nel culto nuragico sardo, nella forma Yod He Vav."),
  (1000,1040,"Statua di toro a Betel e Dan, Osea Samaria","Betel Dan toro dorato Primo Libro Re Osea Samaria simulacro","Templi di Yahweh a Betel e Dan ospitavano statue di giovane dio toro; Osea parla di culto a Samaria."),
  (1700,1740,"Isaia 34, potenza sessuale e toro","Isaia 34 potenza sessuale toro genitali dèi","Isaia 34 conferma l'associazione tra potenza sessuale divina e immagine del toro."),
  (2600,2640,"Dimensioni abnormi organi genitali divini","organi genitali dimensioni abnormi Stavrakopoulou Exeter racconti mitologici","Corrias cita Stavrakopoulou: i racconti danno a Yahweh dimensioni abnormi degli organi genitali."),
  (340,380,"Grandi nuraghi e culto degli antenati","nuraghi culto antenati ritualità incubatoria Bronzo santuario","I grandi nuraghi furono risemantizzati come santuari legati a culto degli antenati e immortalità.")],
 [(1000,1015,"Una statua dorata di dio toro","statua dorata giovane dio toro Betel Dan","Ogni tempio ospitava una statua dorata dalla forma taurina."),
  (260,275,"Yahweh anche in Sardegna","Yahweh Sardegna nuragico nome attestato","Oltre al nome Yahweh attestato, gli antichi sardi svilupparono un culto specifico.")],
 [(1700,1715,"Potenza sessuale e immagine del toro","Isaia potenza sessuale toro conferma","Isaia conferma il legame diretto tra potenza sessuale e immagine del toro."),
  (2600,2615,"Dimensioni abnormi nei racconti","dimensioni abnormi genitali Yahweh racconti","I racconti mitologici insistono sulle dimensioni abnormi dei suoi organi genitali.")])

dump("kGKV1mMmXl0","L’enigma di Maryam, sorella di Aronne | Mauro Biglino","Mauro Biglino Official Channel",["Mauro Biglino","Gian Matteo Corrias"],["Maryam","Aronne","Zacariah","Imran","Amram"],
 [(200,240,"Leggere i testi per quello che dicono","testi quello che dicono dati interpretazioni Corano Bibbia non confermare","Biglino avverte: non usare il Corano per confermare la Bibbia; leggere i testi per ciò che dicono."),
  (1000,1040,"Zacariah e il rizq presso Maryam","Zacariah Maryam rizq sostentamento Allah versetto non specifica","Zacariah trova presso Maryam un rizq da Allah; il versetto non specifica cosa fosse."),
  (2200,2240,"Amram padre di Aronne Mosè e Miryam","Amram Imran Aronne Mosè Miryam Esodo Numeri sorella","Amram è padre di Aronne, Mosè e Miryam; Esodo 15 dice Miryam sorella di Aronne."),
  (2600,2640,"Bambina votata fin dalla nascita","voto madre bambina ambiente religioso discendenza scelta seme","Maryam è destinata fin dalla nascita a un ambiente religioso, in una discendenza scelta."),
  (1700,1740,"Disputa per custodia con calami aqlam","aqlam qalam calami scrivere custode Maryam disputa","La disputa per la custodia di Maryam usa calami, aqlam plurale di qalam.")],
 [(2200,2215,"Miryam, sorella di Aronne","Miryam sorella Aronne Esodo profetessa tamburello","Esodo presenta Miryam profetessa, sorella di Aronne, con il tamburello in mano."),
  (1000,1015,"Il versetto non dice cosa fosse","rizq versetto non specifica sostentamento Maryam Zacariah","Le interpretazioni aggiungono frutti fuori stagione: il testo chiama solo rizq.")],
 [(2200,2235,"Amram padre dei tre","Amram padre Aronne Mosè Miryam Numeri","Amram, probabile Imran coranico, è padre di Aronne, Mosè e Miryam."),
  (2600,2615,"Scelta fin dalla nascita","scelta nascita discendenza voto madre seme","Una bambina già scelta fin dalla nascita per un ambiente religioso.")])
