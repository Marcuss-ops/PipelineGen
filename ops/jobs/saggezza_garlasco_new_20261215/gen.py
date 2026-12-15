#!/usr/bin/env python3
import json, pathlib
B = pathlib.Path(__file__).resolve().parent
FOLDER = "1VWuLse3zHSKTwaRgWzjTzmwemuezBay0"  # Clips/Saggezza/Garofano (batch Rai2 14/12)
def mmss(s): return f"{s//60:02d}:{s%60:02d}"
def seg(i,t,kind):
    s,e,topic,vec,summary=t
    key={"clips":"clip_id","hooks":"hook_id","micro":"micro_id"}[kind]
    return {key:i,"start":mmss(s),"end":mmss(e),"topic":topic,"vector_description":vec,"summary":summary}
def dump(vid,title,channel,speakers,mentioned,clips,hooks,micro):
    ed={"group":"garlasco","video_url":f"https://www.youtube.com/watch?v={vid}","title":title,"channel":channel,
        "celebrity":"Luciano Garofano","speakers":speakers,"mentioned_people":mentioned,"folder_id":FOLDER,
        "subfolder_name":f"20261215-clips-{vid}",
        "clips":[seg(i+1,t,"clips") for i,t in enumerate(clips)],
        "hooks":[seg(i+1,t,"hooks") for i,t in enumerate(hooks)],
        "micro":[seg(i+1,t,"micro") for i,t in enumerate(micro)]}
    (B/f"editorial/garlasco-{vid}.json").write_text(json.dumps(ed,indent=1,ensure_ascii=False)+"\n")
    print("wrote",vid,len(clips),len(hooks),len(micro))

dump("UYhJ9StL3hk","Garlasco, i Ris travolti dalle critiche - Storie italiane 14/12/2026","Rai",["Fabri","Marino","Edoardo Lucarelli"],["Marino","Fabbri","Capra","Stasi","Muscio"],
 [(130,145,"Tabella sbianchettata 25 settembre 2007","tabella sbianchettata Marino 25 settembre 2007 test originale procura Pavia","Si parla del verbale del 25 settembre 2007 di Marino e della tabella poi modificata, mai consegnata in originale alla nuova procura di Pavia."),
  (240,255,"PUP BIS scomparso il 26 settembre","PUP BIS 26 settembre tabella scomparso analisi Fabbri Capra rodata","Il PUP BIS sparisce dalla tabella il 26 e riappare con i dati grezzi acquisiti dal faldone del RIS."),
  (340,355,"Campione sparito e difesa Stasi 2026","campione BUP BIS sparito tabella difesa Stasi 2026 fascicolo cartaceo","La difesa Stasi scopre nel settembre 2026, nel fascicolo cartaceo, il campione sparito dalla tabella ufficiale."),
  (560,575,"Verbale di quattro righe dalle 9 alle 17","verbale Fabbri Capra 25 settembre ore 17 quattro righe firma RIS","Il verbale del 25 settembre 2007, dalle 9 alle 17, si chiude con poche righe e la firma: il conduttore chiede se è normale.")],
 [(130,145,"La tabella mai consegnata in originale","tabella Marino originale nuova procura Pavia sbianchettata","Marino farà i test del giorno dopo e non li consegna in originale alla nuova procura di Pavia."),
  (755,770,"Io l'ho visto, lo dovevano sapere anche gli altri","Capra Io l'ho visto dovevano sapere anche altri pedali DNA","Capra dice: io l'ho visto, e lo dovevano sapere anche gli altri consulenti.")],
 [(755,768,"Io l'ho visto","Capra Io l'ho visto analisi pedali","Capra conferma: io lo sapevo, io l'ho visto."),
  (240,252,"Il PUP BIS non compare in nessun atto","PUP BIS nessun atto ufficiale relazione tecnica eliminato","Il campione non compare in nessun atto ufficiale né relazione tecnica.")])

dump("iHRqdhy5W9c","Svolta nel caso Garlasco: Garofano sentito in Procura","Tg1",["Luciano Garofano"],["Garofano","Marino","Sempio","Muscio"],
 [(5,20,"Garofano sentito a Pavia per 90 minuti","Garofano sentito Procura Pavia persona informata RIS Parma 2007 interrogatorio 90 minuti","I magistrati di Pavia sentono Garofano come persona informata: guidava il RIS di Parma nel 2007."),
  (70,85,"Chiusura indagini e richiesta processo Sempio","chiusura indagini 28 settembre Sempio processo quattro perizie DNA unghie impronta","Mancano tre giorni alla consegna degli atti per chiedere il processo per Andrea Sempio, con quattro perizie."),
  (130,145,"Fino a prova contraria c'è una sentenza e un colpevole","famiglia Poggi silenzio sentenza definitiva colpevole prova contraria","La famiglia Poggi resta in silenzio; i legali dicono: fino a prova contraria c'è una sentenza definitiva e un colpevole.")],
 [(5,20,"Convocazione a sorpresa a Pavia","convocazione sorpresa Pavia Garofano Procura indagini RIS","Convocazione a sorpresa in Procura a Pavia, a poche ore dalla chiusura delle indagini."),
  (70,85,"Tre giorni alla richiesta di processo","tre giorni atti processo Sempio perizie DNA","A tre giorni dalla consegna, i magistrati sono pronti a chiedere il processo per Sempio.")],
 [(130,142,"C'è una sentenza definitiva","sentenza definitiva colpevole famiglia Poggi legali","Secondo i legali della famiglia c'è una sentenza definitiva e un colpevole, fino a prova contraria."),
  (190,202,"Difesa avrà 20 giorni per replicare","difesa 20 giorni replicare atti fascicolo leggere analizzare","La difesa avrà 20 giorni per replicare dopo aver letto gli atti.")])

dump("9kGw6JuWdHY","Garlasco, Garofano: \"No cover-up, I rule out being investigated\" - Italian Stories 29/09/2026","Rai",["Luciano Garofano"],["Garofano","Marino","Muscio","Stasi"],
 [(5,20,"Speculazione vergognosa sul RIS","Garofano speculazione vergognosa insinuazioni operato RIS dati grezzi 2007","Garofano definisce vergognosa la speculazione sul lavoro del RIS e sui dati grezzi mancanti del 2007."),
  (70,85,"Onestà e scrupolosità dei collaboratori","Garofano onestà scrupolosità collaboratori comandante RIS Muscio contatti","Garofano rivendica onestà propria e dei collaboratori e contatti con la dottoressa Muscio."),
  (190,205,"Gravissimo dire combutta per mandare Stasi in galera","combutta pubblico ministero galera Stasi gravissimo nascondere documenti","Garofano: dire che nascondevano documenti per mandare Stasi in galera è gravissimo, una combutta mai esistita.")],
 [(5,20,"Vergognosa la speculazione sul nostro operato","vergognosa speculazione operato RIS insinuazioni Garofano","Garofano attacca le insinuazioni sul loro operato come vergognose e ignobili."),
  (190,205,"Una combutta con il PM per Stasi","combutta PM Stasi galera motivo Garofano","Nessun motivo per una combutta con il pubblico ministero contro Stasi, dice Garofano.")],
 [(70,82,"Io ero informato e avevo i contatti","comandante RIS informato contatti Muscio non osservavo tutto","Da comandante era informato e aveva i contatti, pur senza osservare tutto."),
  (130,142,"Due test negativi di Marino il 20","Marino due negativi 20 Portera 19 test comunicati dovere","Il 19 testa Portera, il 20 Marino fa due negativi e non li comunica: qui Garofano è contestato.")])

dump("QBHqElqvrI4","Garlasco, the unpublished emails from the Parma RIS regarding Stasi's footprints - Ore 14","Rai",["Luciano Garofano"],["Garofano","Marino","Stasi","Muscio"],
 [(10,25,"Email RIS di Parma sulle impronte di Stasi","email RIS Parma impronte Stasi Garofano Marino pedal","Il contributo parte dalle email del RIS di Parma sulle impronte di Stasi."),
  (200,215,"Marino consumò il campione il 19 e 20","Marino consumato campione 19 20 laboratorio ripetere analisi pedali","Si ipotizza che Marino avesse consumato il campione con le corse del 19 e non potesse ripeterle il 20."),
  (260,275,"Atti consegnati al PM il 24 settembre 2007","atti pubblico ministero 24 settembre 2007 elementi negativi valutati Marino","Il 24 settembre 2007 gli atti al PM avevano, secondo Garofano, tutti gli elementi, compresi i negativi.")],
 [(10,25,"Le email inedite del RIS di Parma","email inedite RIS Parma impronte Stasi","Le email inedite del RIS di Parma riguardano le impronte di Stasi sui pedali."),
  (260,275,"Il 24 settembre atti completi al PM","24 settembre 2007 atti PM elementi negativi Marino Garofano","Garofano: gli atti del 24 settembre davano tutti gli elementi necessari, compresi quelli negativi.")],
 [(200,212,"Campione consumato, niente ripetizione","campione consumato Marino 20 ripetere analisi impossibilità","Marino avrebbe consumato il campione il 19 e il 20 non poteva ripetere le analisi."),
  (320,332,"DNA del cucchiaino somma umano e microbico","cucchiaino DNA umano microbico somma risultato parziale quantificazione","Il DNA quantificato dal cucchiaino era somma di DNA umano e microbico, con risultato parziale.")])

dump("gV-lVES4ymE","Garlasco, Garofano at the Prosecutor's Office: Available for questioning - Storie italiane","Rai",["Luciano Garofano"],["Garofano","Marino"],
 [(5,20,"Garofano in Procura, disponibile all'interrogatorio","Garofano Procura disponibile interrogatorio RIS 2007 Stasi","Garofano si rende disponibile a essere sentito in Procura sul suo periodo al RIS."),
  (70,85,"Risposta RIS incompleta, mancavano documenti","RIS risposta incompleta documenti mancanti procura Pavia Marino","La prima risposta del RIS alla procura fu incompleta: mancavano alcuni documenti del 2007.")],
 [(5,20,"Disponibile a rispondere in Procura","disponibile interrogatorio Procura Garofano RIS","Garofano si dice disponibile per l'interrogatorio in Procura."),
  (70,85,"Documenti mancanti nella risposta del RIS","documenti mancanti incompleta RIS procura Marino tabella","Mancavano documenti nella risposta trasmessa alla procura di Pavia.")],
 [(70,82,"Prima risposta incompleta","risposta incompleta documenti mancanti RIS","La risposta era incompleta, mancavano alcuni documenti."),
  (130,142,"Tabella sbianchettata inviata il 30 gennaio","tabella sbianchettata 30 gennaio RIS PM Parma analisi 26 settembre","Il 30 gennaio il RIS invia ai PM di Parma la cosiddetta tabella sbianchettata.")])

dump("NsewauSNyck","Garlasco, Luciano Garofano's emails about Stasi's shoes - Storie italiane","Rai",["Luciano Garofano"],["Garofano","Stasi","Marino"],
 [(8,23,"Email di Garofano sulle scarpe di Stasi","email Garofano scarpe Stasi RIS impronte suole","Le email di Garofano riguardano le scarpe e le impronte di Stasi."),
  (150,165,"Misurazioni DNA sui pedali della bici","misurazioni DNA pedali bicicletta Stasi prelievi RIS tabella","La procura chiede al RIS le misurazioni del DNA di tutti i prelievi fatti sui pedali."),
  (240,255,"Tabella delle analisi del 26 settembre","tabella analisi 26 settembre RIS pedali DNA Marino","La tabella del 26 settembre riassume le analisi sui pedali della bici di Stasi.")],
 [(8,23,"Le email sulle scarpe di Stasi","email Garofano scarpe Stasi impronte","Email di Garofano sulle scarpe di Stasi al centro del racconto."),
  (150,165,"Tutte le misurazioni sui pedali","misurazioni DNA tutti prelievi pedali bicicletta Stasi","Chiesti al RIS tutti i prelievi fatti sui pedali della bicicletta.")],
 [(150,162,"Tutti i prelievi sui pedali","prelievi pedali DNA misurazioni RIS","Servono le misurazioni del DNA di tutti i prelievi sui pedali."),
  (240,252,"Analisi del 26 settembre in tabella","tabella 26 settembre analisi pedali","La tabella riporta le analisi del 26 settembre sui pedali.")])

dump("2Qt9fMfo8T0","Garlasco, accusations against the RIS: General Garofano speaks out - Domenica In","Rai",["Luciano Garofano"],["Garofano","Marino"],
 [(10,25,"Accuse al RIS, Garofano parla a Domenica In","accuse RIS Garofano Domenica In difende operato","Garofano risponde alle accuse rivolte al RIS e difende l'operato del 2007."),
  (140,155,"Nessun interesse a nascondere documenti","nascondere documenti nessun interesse Garofano RIS pedali","Garofano ribadisce: nessun interesse a nascondere documenti importanti."),
  (230,245,"Test negativi del 19 e 20 in discussione","test negativi 19 20 Marino Portera comunicati PM","Si discute se i test negativi del 19 e del 20 furono comunicati al pubblico ministero.")],
 [(10,25,"Garofano risponde alle accuse al RIS","Garofano parla accuse RIS Domenica In","Il generale Garofano speaks out sulle accuse al RIS."),
  (140,155,"Mai voluto nascondere nulla","nascondere mai interesse Garofano documenti","Nessun interesse da parte loro a nascondere chi che sia, dice Garofano.")],
 [(140,152,"Nessun interesse a nascondere","nessun interesse nascondere documenti Garofano","Non c'era interesse a nascondere documenti così importanti."),
  (230,242,"Due negativi non comunicati","due negativi Marino non comunicati dovere","I due negativi di Marino non furono comunicati: era un dovere, gli viene contestato.")])

dump("Mo8kbFXojUY","Garlasco, Garofano, former RIS member: \"We didn't make any mistakes\" - Cinque Minuti","Rai",["Luciano Garofano"],["Garofano"],
 [(8,23,"Non abbiamo fatto errori, dice Garofano","non abbiamo fatto errori Garofano RIS difende operato","Garofano afferma: non abbiamo fatto errori nel lavoro del RIS."),
  (100,115,"Onestà dei collaboratori rivendicata","onestà collaboratori Garofano scrupolosità RIS comandante","Garofano rivendica onestà e scrupolosità dei suoi collaboratori.")],
 [(8,23,"Non abbiamo fatto errori","nessun errore RIS Garofano Cinque Minuti","Garofano: non abbiamo fatto errori."),
  (100,115,"Rivendico onestà e scrupolosità","onestà scrupolosità collaboratori Garofano","Rivendico con forza l'onestà dei miei collaboratori e la mia, dice Garofano.")],
 [(8,20,"Nessun errore nel nostro operato","nessun errore operato RIS Garofano","Non abbiamo fatto errori, afferma l'ex capo del RIS."),
  (100,112,"Onestà e scrupolosità totale","onestà scrupolosità totale Garofano collaboratori","Onestà e scrupolosità dei collaboratori e del comandante.")])

dump("VHR5x1pon_k","Garlasco, the mystery of the phone call between Marino and Garofano - Ore 14","Rai",["Luciano Garofano","Alberto Marino"],["Garofano","Marino","Sempio"],
 [(8,23,"Telefonata Garofano-Marino il 5 gennaio 2026","telefonata Garofano Marino 5 gennaio 2026 tabulati limiti","Garofano e Marino non si sentivano da anni, poi la telefonata del 5 gennaio 2026 emerge dai tabulati."),
  (70,85,"Prima risposta RIS incompleta nell'autunno","RIS autunno risposta incompleta documenti mancanti procura autunno","In autunno il RIS risponde in modo incompleto alla richiesta di documenti della procura."),
  (130,145,"Contatti 22 giorni prima della nuova richiesta","contatti 22 giorni prima procura Pavia documenti mancanti 30 gennaio tabella","I contatti riprendono 22 giorni prima che la procura torni a chiedere i documenti mancanti sui pedali.")],
 [(8,23,"Il mistero della telefonata del 5 gennaio","mistero telefonata 5 gennaio Garofano Marino chi chiama","Chi ha chiamato tra Garofano e Marino il 5 gennaio? Non lo sappiamo ancora."),
  (130,145,"22 giorni prima della richiesta della Procura","22 giorni prima procura documenti pedali tabella sbianchettata","22 giorni prima che la procura chieda di nuovo i documenti, riprendono i contatti.")],
 [(8,20,"Chi chiama l'altro?","chi chiama Garofano Marino tabulati auguri","Non sappiamo chi dei due abbia chiamato, né se fossero solo auguri."),
  (130,142,"Il 30 gennaio la tabella sbianchettata","30 gennaio tabella sbianchettata RIS PM Parma","Il 30 gennaio il RIS invia la tabella sbianchettata ai PM di Parma.")])
