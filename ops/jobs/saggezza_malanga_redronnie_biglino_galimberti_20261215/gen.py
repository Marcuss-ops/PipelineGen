#!/usr/bin/env python3
import json, pathlib
B=pathlib.Path(__file__).resolve().parent
F={
 "malanga":"1cNmJFAKBaHTbAhcnNDoDMyuik2CsmvVv",
 "biglino":"1Yro3fvTYtVljrf3ND_zba3-oB_mAEJJM",
 "galimberti":"1JFriKTZ5q6s7rbs23DIMAuxx_LRoZGwN",
}
def mmss(s): return f"{s//60:02d}:{s%60:02d}"
def seg(i,t,kind):
    s,e,topic,vec,summary=t
    key={"clips":"clip_id","hooks":"hook_id","micro":"micro_id"}[kind]
    return {key:i,"start":mmss(s),"end":mmss(e),"topic":topic,"vector_description":vec,"summary":summary}
def dump(grp,vid,title,channel,speakers,mentioned,clips,hooks,micro):
    ed={"group":grp,"video_url":f"https://www.youtube.com/watch?v={vid}","title":title,"channel":channel,
        "celebrity":speakers[0] if speakers else grp,"speakers":speakers,"mentioned_people":mentioned,"folder_id":F[grp],
        "subfolder_name":f"20261215-clips-{vid}",
        "clips":[seg(i+1,t,"clips") for i,t in enumerate(clips)],
        "hooks":[seg(i+1,t,"hooks") for i,t in enumerate(hooks)],
        "micro":[seg(i+1,t,"micro") for i,t in enumerate(micro)]}
    (B/f"editorial/{grp}-{vid}.json").write_text(json.dumps(ed,indent=1,ensure_ascii=False)+"\n")
    print("wrote",grp,vid,len(clips),len(hooks),len(micro))

# MALANGA / RED RONNIE (non-Rai, 40s clips)
dump("malanga","o7PWAT53ytQ","RED RONNIE INTERVISTA CORRADO MALANGA - PT 1","AUDIOBOOK - Corrado Malanga Experience Com",["Red Ronnie","Corrado Malanga"],["Corrado Malanga","Red Ronnie"],
 [(5,45,"Come mai crede agli alieni","Malanga studente dottorato crede agli alieni coerente consapevole problema","Uno studente chiede a Malanga come fa a credere agli alieni: se sono coerente, forse il problema è di chi lo pensa."),
  (130,170,"Bibbia letta a 15 anni","Bibbia 15 anni fantascienza Colosimo alieni domande","A 15 anni Malanga legge la Bibbia dei fascicoli e la trova il più bel libro di fantascienza; poi Colosimo sugli alieni."),
  (260,300,"Chiedere a loro ciò che sanno","centro ufologico nazionale chiedere alieni ricerche migliaia anni","Invece di rifare ricerche per migliaia di anni, chiede agli alieni ciò che già sanno, scrivendo al centro ufologico nazionale.")],
 [(130,145,"Il più bel libro di fantascienza","Bibbia 15 anni più bel libro fantascienza","A 15 anni la Bibbia mi è sembrata il più bel libro di fantascienza che avessi letto."),
  (260,275,"Chiediamogli a loro","chiediamogli a loro cose che sanno centro ufologico","Chiediamogli le cose che già sanno, invece di rifare tutte le ricerche.")],
 [(130,142,"La Bibbia come fantascienza","Bibbia fantascienza 15 anni libro","La Bibbia mi è sembrata il più bel libro di fantascienza."),
  (5,17,"L'intervista più facile o difficile","intervista facile difficile Carmelo Bene treno termini","Per Red Ronnie è l'intervista più facile o più difficile: Malanga va come un treno.")])

dump("malanga","Hjp_5esMDJw","RED RONNIE INTERVISTA CORRADO MALANGA - PT 2","AUDIOBOOK - Corrado Malanga Experience Com",["Red Ronnie","Corrado Malanga"],["Corrado Malanga"],
 [(5,45,"Invasione degli Ultracorpi e baccelli","invasione ultracorpi baccelli alieni posto anima emozione","Red Ronnie cita il film del 1956: gli alieni prendono il posto delle persone, senza anima né emozione."),
  (130,170,"Il corpo è un cappotto","corpo cappotto parte animica mentale spirituale contenitore","Il corpo è un cappotto che si consuma, mosso dalla parte animica, mentale e spirituale."),
  (250,290,"Coscienza è presenza di vita","coscienza bicchiere morto animale vivo vita esperienza separazione","La coscienza è dimostrazione di vita: un bicchiere non ha coscienza, un animale sì. Viviamo per capire la separazione.")],
 [(250,265,"La vita è presenza di coscienza","vita presenza coscienza bicchiere morto animale vivo","La coscienza è la dimostrazione della vita: fine."),
  (130,145,"Il corpo cappotto che si consuma","corpo cappotto consuma muove dentro noi","Il corpo si consuma come un cappotto, ma si muove perché siamo noi dentro.")],
 [(250,262,"Un bicchiere non ha coscienza","bicchiere coscienza morto animale vivo","Un bicchiere non ha coscienza ed è morto; un animale ha coscienza ed è vivo."),
  (5,17,"Senza anima né emozione","baccelli anima emozione ultracorpi","Prendono il tuo posto: sei sempre tu, ma senza anima né emozione.")])

dump("malanga","uiQMlzO3rgM","RED RONNIE INTERVISTA CORRADO MALANGA - PT 3","AUDIOBOOK - Corrado Malanga Experience Com",["Red Ronnie","Corrado Malanga"],["Franco Battiato","Corrado Malanga"],
 [(5,45,"Angeli immortali senza memoria","Battiato angeli immortali memoria guarigione meditazione cantare","Battiato: siamo angeli immortali caduti nelle tenebre senza memoria, destinati a errare fino a guarigione."),
  (70,110,"Non immortali ma eterni","eterni non immortali esperienza consapevolezza giostra","Non siamo immortali ma eterni: acquisita la consapevolezza totale, l'esperienza finisce e scendiamo dalla giostra."),
  (130,170,"L'amore non è bisogno","amore bisogno sesso armonia distacco rapporto disarmonico","Se dici ho bisogno di amore, il rapporto è disarmonico: per essere in armonia non devi aver bisogno di nessuno.")],
 [(70,85,"Siamo eterni, non immortali","eterni non immortali c'è differenza giostra esperienza","C'è una bella differenza: non siamo immortali, siamo eterni."),
  (5,20,"Angeli caduti senza memoria","angeli caduti tenebre senza memoria Battiato","Siamo angeli immortali caduti nelle tenebre senza più memoria.")],
 [(70,82,"Scendiamo da questa giostra","giostra consapevolezza esperienza finisce scendere","Acquisita la consapevolezza, scendiamo da questa giostra che ci siamo costruiti."),
  (130,142,"Ho bisogno di amore è disarmonia","bisogno amore disarmonico armonia nessuno","Dire ho bisogno di amore vuol dire vivere un rapporto disarmonico.")])

dump("malanga","62MsZzQdbcw","LA VERSIONE DI MALANGA E L'IMPROVVISA VALANGA MEDIATICA - BN News","Border Nights",["Corrado Malanga"],["Corrado Malanga","Far West","Le Iene","Mazzucco"],
 [(5,45,"Far West e Le Iene su Malanga","Far West Salvo Sottile Le Iene Italia1 Malanga ipnosi ribalta mediatica","Prima Far West di Salvo Sottile, poi Le Iene: Malanga torna al centro anche se non fa più ipnosi da anni."),
  (130,170,"Triade Color Test della famiglia","Triade Color Test fusione tre sfere animica mentale spirituale moglie","La moglie ottiene la fusione delle tre sfere del Triade Color Test: parte animica, mentale, spirituale."),
  (250,290,"PDF 11 pagine, chiudi gli occhi","PDF 11 pagine chiudi occhi leggere simulazione mentale","Il test è un PDF di 11 pagine: leggilo un paio di volte, chiudi gli occhi e fai ciò che c'è scritto.")],
 [(250,265,"Chiudi gli occhi e fai","PDF chiudi occhi paio volte fai scritto","Quando l'hai letto un paio di volte, chiudi gli occhi e fai quello che c'è scritto."),
  (5,20,"Valanga mediatica improvvisa","valanga mediatica Far West Le Iene Malanga","A distanza di neanche 3 mesi, dopo Far West se ne occupano anche Le Iene.")],
 [(130,142,"Fusione delle tre sfere","fusione tre sfere Triade Color Test","La moglie riesce a ottenere la fusione delle tre sfere simulate."),
  (250,262,"Un PDF da leggersi","PDF 11 pagine leggere chiudi occhi","Un PDF da leggersi di 11 pagine, io non c'entro minimamente.")])

dump("malanga","fHoSJjoheM8","Malanga, Le Iene e la Matrice Nascosta","Arte Mysticka",["Corrado Malanga"],["Malanga"],
 [(5,45,"Informazione matrice e vita quotidiana","informazione matrice inconscio vita fenomenica docente","Malanga parla dell'informazione matrice e di come via inconscio influenza la vita quotidiana di ogni essere umano."),
  (130,170,"Parte spirituale lasciata dormire","parte spirituale animica dormiente dimenticata materiali","La parte spirituale e animica è lasciata dormire nel dimenticatoio, mentre prevalgono gli aspetti materiali."),
  (250,290,"Civiltà senza arte e simbologia","civiltà arte simbologia cause effetti inconscio","Non esiste civiltà che si dica tale se non produce arte e simbologia delle cause genitive della vita.")],
 [(130,145,"La spirituale resta dormiente","spirituale dormiente dimenticatoio prevalgono materiali","La grande parte spirituale la lasciamo dormire lì, nel dimenticatoio."),
  (5,20,"L'informazione che causa effetti","informazione matrice cause effetti vita quotidiana","L'informazione matrice che causa con cause genera effetti nella vita quotidiana.")],
 [(130,142,"Prevalgono gli aspetti materiali","aspetti materiali contingenti desideri quotidiani","Facciamo prevalere gli aspetti materiali e contingenti."),
  (250,262,"Senza arte non c'è civiltà","civiltà arte simbologia cause genitive","Non esiste civiltà se non produce arte e simbologia.")])

dump("malanga","85VTLeMxttQ","Alieni, Malanga: Sono sulla Terra da migliaia di anni","Tag24",["Corrado Malanga"],["Corrado Malanga"],
 [(5,45,"Alieni sulla Terra da migliaia di anni","alieni terra migliaia anni sfruttano umanità Malanga","Malanga sostiene che gli alieni sono sulla Terra da migliaia di anni e sfruttano l'umanità."),
  (130,170,"Testi e prove antiche","testi antichi prove alieni Malanga intervista","Malanga porta testi e prove antiche della presenza aliena sulla Terra.")],
 [(5,20,"Da migliaia di anni qui","alieni migliaia anni terra sfruttano","Sono sulla Terra da migliaia di anni e sfruttano l'umanità."),
  (130,145,"Prove nei testi antichi","testi antichi alieni prove","Le prove sarebbero nei testi antichi della storia umana.")],
 [(5,17,"Sfruttano l'umanità","sfruttano umanità alieni terra","Gli alieni sfruttano l'umanità da migliaia di anni."),
  (65,77,"Sono sempre stati qui","sempre stati qui alieni presenza","La loro presenza sulla Terra sarebbe antichissima.")])

# BIGLINO 40s clips
dump("biglino","Ni_oJH0QM0M","Il Dio della Bibbia non era il Padre di Gesù","Mauro Biglino Official Channel",["Mauro Biglino"],["Yahweh","Gesù","Bibbia"],
 [(5,45,"Yahweh non è il Dio unico","Yahweh Dio unico Israele rivendicazioni Bibbia prive fondamento","Biglino: Yahweh non è il Dio unico d'Israele e le rivendicazioni basate sulla Bibbia sono prive di fondamento."),
  (200,240,"Coloni e rivendicazioni moderne","coloni Israele rivendicazioni moderne Bibbia terra promessa","Gran parte degli israeliti, anche i coloni di oggi, basa rivendicazioni su quei testi.")],
 [(5,20,"Non è il Dio unico d'Israele","Yahweh non Dio unico Israele Bibbia","Yahweh non è il Dio unico d'Israele: le rivendicazioni sono prive di fondamento."),
  (200,215,"I coloni di oggi","coloni oggi israeliti rivendicazioni","Anche i coloni che arrivano oggi da quelle rivendicazioni partono.")],
 [(5,17,"Rivendicazioni senza fondamento","rivendicazioni prive fondamento Bibbia Yahweh","Le rivendicazioni sulla Bibbia sono totalmente prive di fondamento."),
  (65,77,"Yahweh non è unico","Yahweh unico Israele Dio","Yahweh non è il Dio unico d'Israele.")])

dump("biglino","1OspaFIw9Nc","Enoch e i misteri del mondo prima del Diluvio","Mauro Biglino Official Channel",["Mauro Biglino"],["Enoch","Diluvio","Bibbia"],
 [(5,45,"Enoch e il mondo prima del Diluvio","Enoch misteri mondo prima diluvio Biglino risposte","Biglino risponde su Enoch e sui misteri del mondo prima del Diluvio."),
  (200,240,"Testi antichi e diluvio","testi antichi diluvio Enoch racconto","I testi antichi raccontano il mondo prima del Diluvio con Enoch testimone.")],
 [(5,20,"I misteri prima del Diluvio","misteri prima diluvio Enoch","Che cosa c'era prima del Diluvio secondo Enoch e i testi antichi."),
  (200,215,"Enoch testimone antico","Enoch testimone diluvio testi","Enoch diventa la chiave per leggere il racconto del Diluvio.")],
 [(5,17,"Prima del Diluvio","prima diluvio Enoch misteri","I misteri del mondo prima del Diluvio in Enoch."),
  (200,212,"Il racconto del Diluvio","racconto diluvio Enoch testi antichi","Il racconto del Diluvio letto nei testi antichi.")])

dump("biglino","qyBeE0eIUvo","ISRAELE: IL NUOVO PROGETTO MONDIALE","Mauro Biglino Official Channel",["Mauro Biglino"],["Israele","Bibbia"],
 [(5,45,"Israele nuovo progetto mondiale","Israele nuovo progetto mondiale Biglino lettura Bibbia","Biglino legge il tema di Israele come nuovo progetto mondiale nei testi antichi."),
  (200,240,"Terra promessa e potere","terra promessa potere Israele Bibbia governo","Terra promessa, potere e governo: il filo biblico secondo Biglino.")],
 [(5,20,"Il nuovo progetto mondiale","nuovo progetto mondiale Israele","Israele e un progetto che riguarda il mondo intero."),
  (200,215,"Terra promessa potere governo","terra promessa potere governo Bibbia","La terra promessa è anche una questione di potere e governo.")],
 [(5,17,"Progetto mondiale","progetto mondiale Israele","Un progetto mondiale che parte da Israele e dai suoi testi."),
  (200,212,"Terra e potere","terra promessa potere governo","Terra, potere e governo legati al racconto biblico.")])

dump("biglino","ehHLFcEMDt0","Sono sempre stati qui - Biglino con Elisabetta Soro","Mauro Biglino Official Channel",["Mauro Biglino","Elisabetta Soro"],["Elohim","Bibbia"],
 [(5,45,"Sono sempre stati qui","sono sempre stati qui Elohim presenza Biglino Soro","Con Elisabetta Soro: gli esseri dei testi antichi sono sempre stati qui, tra noi."),
  (200,240,"Presenza nei testi antichi","presenza testi antichi Elohim sempre stati qui","La loro presenza è scritta nei testi antichi, biblici e non solo.")],
 [(5,20,"Sono sempre stati qui","sempre stati qui esseri testi antichi","Gli esseri dei racconti antichi sono sempre stati qui."),
  (200,215,"Scritti nei testi","testi antichi presenza scritta","La presenza è documentata nei testi antichi.")],
 [(5,17,"Sempre stati qui","sempre stati qui presenza","Sono sempre stati qui: questa la tesi di partenza."),
  (200,212,"Nei testi antichi","testi antichi presenza Elohim","La loro storia è nei testi antichi.")])

dump("biglino","zqrBpuGRU38","Il destino delle religioni - Biglino risponde","Mauro Biglino Official Channel",["Mauro Biglino"],["Bibbia","Religioni"],
 [(5,45,"Il destino delle religioni","destino religioni Biglino domande risposte","Biglino risponde alle domande sul destino delle religioni."),
  (200,240,"Religioni e verità finale","religioni verità finale controllo umanità Bibbia","Le religioni si presentano come detentrici della verità finale: è il loro potere.")],
 [(5,20,"Che fine faranno le religioni","destino religioni domande community","Qual è il destino delle religioni secondo i testi antichi?"),
  (200,215,"Detentrici della verità finale","verità finale religioni controllo","Si pongono come detentrici della verità finale e promettono di vincere la morte.")],
 [(5,17,"Risponde alle domande","destino religioni risposte domande","Biglino risponde alle vostre domande sulle religioni."),
  (200,212,"Verità finale","verità finale religioni morte","La promessa della verità finale le fa durare millenni.")])

dump("biglino","ybIx6b8Itfs","Disclosure e testi antichi: il ritorno degli Elohim?","Mauro Biglino Official Channel",["Mauro Biglino"],["Elohim","Disclosure"],
 [(5,45,"Il ritorno degli Elohim","ritorno Elohim disclosure testi antichi Biglino","Disclosure e testi antichi: Biglino chiede se gli Elohim stanno tornando.") ,
  (200,240,"Rivelazione e testi sacri","rivelazione testi sacri disclosure Elohim","La disclosure moderna rilegge i testi sacri come verbali di contatto.")],
 [(5,20,"Gli Elohim stanno tornando","ritorno Elohim disclosure","Disclosure e testi antichi: il ritorno degli Elohim è possibile?"),
  (200,215,"Verbali di contatto","testi sacri verbali contatto disclosure","I testi sacri letti come verbali di contatto antico.")],
 [(5,17,"Ritorno degli Elohim","ritorno Elohim disclosure","Il ritorno degli Elohim tra disclosure e testi antichi."),
  (200,212,"Testi come verbali","testi verbali contatto","I racconti sacri diventano verbali di un contatto.")])

dump("biglino","B_UXMsLUKUk","CANALE ITALIA - Versace intervista Biglino","Mauro Biglino Official Channel",["Gianluca Versace","Mauro Biglino"],["Bibbia","Elohim"],
 [(5,45,"Intervista a Canale Italia","Canale Italia Versace intervista Biglino Bibbia Elohim","Gianluca Versace intervista Biglino su Bibbia ed Elohim."),
  (200,240,"Ciò che dice davvero la Bibbia","Bibbia dice davvero Elohim traduzione testi","Biglino torna a ciò che la Bibbia dice davvero, traduzione alla mano.")],
 [(5,20,"Intervista in TV","Versace Biglino Canale Italia intervista","Biglino ospite a Canale Italia con Gianluca Versace."),
  (200,215,"Traduzione alla mano","traduzione Bibbia davvero dice","Ciò che dice davvero la Bibbia, parola per parola.")],
 [(5,17,"Biglino in intervista","Biglino intervista Versace","Biglino racconta la sua lettura della Bibbia in TV."),
  (200,212,"Dice davvero la Bibbia","Bibbia dice davvero traduzione","Bisogna leggere ciò che la Bibbia dice davvero.")])

dump("biglino","B-fB5iWWG7M","Mauro Biglino e gli Elohim (Studio Aperto)","Istvan Stef",["Mauro Biglino"],["Elohim","Studio Aperto"],
 [(5,45,"Biglino e gli Elohim a Studio Aperto","Biglino Elohim Studio Aperto intervista televisione","Intervista televisiva su Biglino e gli Elohim."),
  (200,240,"Gli Elohim nella Bibbia","Elohim Bibbia esseri intervento umanità","Gli Elohim della Bibbia come esseri che intervengono sull'umanità.")],
 [(5,20,"Elohim in televisione","Elohim televisione Studio Aperto Biglino","Biglino parla degli Elohim anche in televisione."),
  (200,215,"Intervento sull'umanità","Elohim intervento umanità Bibbia","Nei racconti, gli Elohim intervengono sulla nascita della civiltà.")],
 [(5,17,"Biglino e gli Elohim","Biglino Elohim Studio Aperto","Mauro Biglino e gli Elohim a Studio Aperto."),
  (200,212,"La Bibbia li chiama Elohim","Bibbia chiama Elohim esseri","La Bibbia chiama Elohim gli esseri di quei racconti.")])

# GALIMBERTI (Rai solo Ii64 15s; others non-Rai 40s)
dump("galimberti","Ii64QuchZ58","Barriera - Galimberti - Le Parole della Settimana","Rai",["Umberto Galimberti"],["Galimberti"],
 [(70,85,"Toccare con la plastica fredda","plastica fredda calore corpo affettività relazione minimo","La plastica fredda: toccare è fredda, toccarsi con la plastica non è il calore del corpo."),
  (130,145,"Il bacio sulla mano fa partire il corpo","bacio mano corpo parla ballerina cigno canto","Quando il giovane le ha baciato la mano, la ballerina è partita: il corpo parla.")],
 [(70,85,"La plastica è fredda","plastica fredda corpo calore","Toccare con la plastica non è il calore del corpo."),
  (130,145,"Il corpo parla","corpo parla bacio mano canto cigno","Il corpo parla: al bacio sulla mano, lei è partita.")],
 [(70,82,"Meglio qualcosa che niente","meglio qualcosa niente plastica affettività","La plastica è fredda, ma meglio qualcosa che niente."),
  (190,202,"Diventato più difficile toccarci","difficile toccarci vedersi lockdown sentimenti barriera","È diventato più difficile vedersi e toccarsi: barriera invisibile sui sentimenti.")])

dump("galimberti","53OFBbuJi98","Come essere felici? - Umberto Galimberti","Marco Montemagno",["Umberto Galimberti","Marco Montemagno"],["Galimberti"],
 [(5,45,"Come essere felici","felici Galimberti felicità senso vita intervista Montemagno","Galimberti risponde a Marco Montemagno sulla felicità e sul senso della vita."),
  (200,240,"Felicità e desiderio","felicità desiderio Galimberti Montemagno ragazzi","La felicità è legata al desiderio e a ciò che si agisce, non a ciò che si possiede.")],
 [(5,20,"Come essere felici","come essere felici Galimberti","Come essere felici? La domanda a Galimberti."),
  (200,215,"Desiderio e azione","desiderio azione felicità","La felicità sta in ciò che fai e desideri.")],
 [(5,17,"Essere felici","felici felicità Galimberti domanda","Essere felici: la domanda di Marco Montemagno."),
  (200,212,"Ciò che fai, ciò che sei","fai sei senso vita azione","Il senso della vita è nelle cose che hai fatto.")])

dump("galimberti","J6gAeCD5n7Y","Intervista a Galimberti: Perché uomini e donne tradiscono?","Rinascimento Culturale",["Umberto Galimberti"],["Galimberti"],
 [(5,45,"Perché si tradisce","tradiscono uomini donne Galimberti amore desiderio","Galimberti spiega perché uomini e donne tradiscono: amore, desiderio e mancanza."),
  (200,240,"Amore e tradimento oggi","amore tradimento oggi Galimberti coppia","Il tradimento racconta la crisi della coppia e del desiderio oggi.")],
 [(5,20,"Uomini e donne che tradiscono","tradiscono uomini donne perché","Perché uomini e donne tradiscono secondo Galimberti."),
  (200,215,"Crisi del desiderio","desiderio crisi coppia tradimento","Il desiderio in crisi alimenta il tradimento.")],
 [(5,17,"Perché tradiscono","perché tradiscono Galimberti","Perché uomini e donne tradiscono: parola a Galimberti."),
  (200,212,"Desiderio in crisi","desiderio crisi tradimento amore","La crisi del desiderio è al centro del tradimento.")])

dump("galimberti","bsNzl7cAEuQ","Come ricominciare quando la vita ribalta - Galimberti","Psicologia - Luca Mazzucchelli",["Umberto Galimberti","Luca Mazzucchelli"],["Galimberti"],
 [(5,45,"Ricominciare dopo un dolore","ricominciare vita ribalta lutto dolore paralizza percorso","Quando la vita ha una débâcle, un lutto, un dolore che paralizza: come si ricomincia?"),
  (70,110,"La salvezza è nell'azione","azione agire senso vita fare artigiano Mauskowski","La sola salvezza è l'azione: il senso della vita è nelle cose che hai fatto; l'artigiano sa di essere artigiano facendo."),
  (190,230,"Nihilisti attivi contro tristi passivi","nihilisti attivi tristi passivi futuro droghiamoci ragazzi generazioni","I nichilisti attivi agiscono; i tristi passivi dicono tanto il futuro non c'è.")],
 [(70,85,"Devi agire, devi agire","agire azione salvezza senso vita fare","L'unica salvezza consiste nell'azione. Devi agire."),
  (5,20,"Quando la vita ti ribalta","vita ribalta ricominciare dolore lutto","Quando la vita ci ribalta, occorre ricominciare.")],
 [(70,82,"Non ripiegarti sul dolore","ripiegarsi dolore fallimento riflessione meditazione","Riflettere vuol dire ripiegarsi: sei già ripiegato dal dolore."),
  (190,202,"Nichilisti attivi agiscono","nichilisti attivi agiscono futuro nostro","I nichilisti attivi agiscono perché il futuro è loro.")])

dump("galimberti","77LGRC95aXA","In ricordo di Emanuele Severino - Galimberti","Casa della Cultura Via Borgogna 3 Milano",["Umberto Galimberti"],["Emanuele Severino","Galimberti"],
 [(5,45,"In ricordo di Severino","ricordo Severino Galimberti Casa Cultura Milano","Galimberti ricorda Emanuele Severino alla Casa della Cultura di Milano."),
  (200,240,"L'eredità di Severino","eredità Severino pensiero Galimberti lezione","L'eredità del pensiero di Severino nella lezione di Galimberti.")],
 [(5,20,"Ricordo di Severino","Severino ricordo Galimberti","In ricordo di Emanuele Severino, parla Galimberti."),
  (200,215,"Eredità del maestro","Severino eredità pensiero maestro","L'eredità di Severino nel pensiero dei suoi allievi.")],
 [(5,17,"In ricordo di Severino","ricordo Severino Galimberti","Galimberti ricorda il suo maestro Severino."),
  (200,212,"Pensiero che resta","pensiero Severino eredità","Il pensiero di Severino resta nella lezione di Galimberti.")])

dump("galimberti","hH5ao5oM5uw","Umberto Galimberti al Libro Possibile 2026","Il Libro Possibile ",["Umberto Galimberti"],["Galimberti"],
 [(5,45,"Galimberti al Libro Possibile","Libro Possibile 2026 Galimberti giovani futuro","Galimberti ospite al Libro Possibile 2026 sui giovani e il futuro."),
  (200,240,"Abbiamo tolto il futuro ai giovani","tolto futuro giovani Galimberti generazioni vecchi","Abbiamo tolto il futuro ai giovani: tre generazioni contro natura.")],
 [(5,20,"Al Libro Possibile 2026","Libro Possibile Galimberti 2026","Galimberti al Libro Possibile 2026."),
  (200,215,"Il futuro tolto ai giovani","futuro tolto giovani generazioni","Abbiamo tolto il futuro ai giovani, dice Galimberti.")],
 [(5,17,"Libro Possibile 2026","Libro Possibile 2026 Galimberti","Galimberti al Libro Possibile 2026."),
  (200,212,"Contro natura","tre generazioni contro natura giovani","Tre generazioni di ragazzi contro natura.")])
