#!/usr/bin/env python3
import json, pathlib
B=pathlib.Path(__file__).resolve().parent
FOLDER="1VWuLse3zHSKTwaRgWzjTzmwemuezBay0"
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

dump("0qYStIsqLOo","Garlasco, la Procura riapre il caso: cosa cambia per Stasi - Storie italiane 01/12/2026","Rai",["Francesca Nanni"],["Stasi","Nanni","Tontodonati","Pavia"],
 [(5,20,"Avete in mano la mia vita, dice Stasi","Stasi avete mano vita giustizia colpevole innocente revisione Milano Nanni","A distanza di oltre 12 anni le parole di Stasi pesano alla luce dell'istanza di revisione della Procura generale di Milano."),
  (70,85,"DNA sui pedali frutto di manipolazione","DNA pedali manipolazione Procura Milano Nanni Stasi bici","La Procura generale punta sul DNA sui pedali, che sarebbe frutto di manipolazione."),
  (95,110,"Omicidio iniziato dopo le 9:45, alibi tesi","azione omicida 9:45 mezzora tesi laurea alibi Stasi stomaco colazione","L'analisi sul cibo nello stomaco di Chiara colloca l'inizio dopo le 9:45: combacia con l'alibi della tesi di Stasi.")],
 [(5,20,"Avete in mano la mia vita","avete mano vita Stasi giustizia innocente colpevole","Stasi: avete in mano la mia vita, spero sia giustizia e non necessità di un colpevole."),
  (70,85,"La Procura riapre il caso","Procura riapre caso DNA pedali manipolazione Milano","La Procura generale di Milano chiede di riaprire il caso Stasi.")],
 [(5,18,"Spero sia giustizia","speranza giustizia Stasi innocente trovare colpevole","Spero sia guidato da giustizia e non dalla necessità di trovare un colpevole in un innocente."),
  (95,108,"Uccisione dopo le 9:45","uccisione 9:45 mezzora alibi tesi Stasi","L'azione omicida iniziò non prima delle 9:45 e durò almeno mezz'ora.")])

dump("G8WaQduUNRo","Garlasco: chiesta la revisione della condanna per Alberto Stasi - Storie italiane 01/12/2026","Rai",["Francesca Nanni"],["Stasi","Nanni","Brescia"],
 [(5,20,"Richiesta di revisione a Brescia","revisione Brescia condanna Stasi elementi nuovi valutazione indizi","Presentata richiesta di revisione a Brescia: elementi nuovi o non valutati impongono un approfondimento."),
  (70,85,"Atti trasmessi dalla Procura di Pavia","atti Procura Pavia difesa Poggi difesa Stasi memorie Brescia","Acquisite memorie dalle difese e gli atti di indagine trasmessi dalla Procura di Pavia."),
  (130,145,"Rispetto per l'autorità giudiziaria","rispetto autorità Brescia stampa divulgazione richiesta","La richiesta non è resa nota alla stampa per rispetto dell'autorità giudiziaria di Brescia.")],
 [(5,20,"Si impone un'assoluzione, forse con dubbio","assoluzione dubbio elementi nuovi condanna Stasi Brescia","Se confermati, gli elementi nuovi imporrebbero un'assoluzione, anche con motivazione di dubbio."),
  (130,145,"Non si deve sapere dai giornali","giornali Brescia valutare divulgare rispetto richiesta","Non sarebbe serio che Brescia apprenda la richiesta dai giornali, spiega la Procura.")],
 [(5,18,"Assoluzione anche con dubbio","assoluzione motivazione dubbio Stasi revisione","Si imporrebbe un'assoluzione, eventualmente anche con motivazione di dubbio."),
  (70,82,"Atti anche di riapertura indagini","atti riapertura indagini Pavia memorie difese","Valutati gli atti di indagine, anche quelli relativi alla riapertura.")])

dump("_2rUd7i88mI","Garlasco, la revisione di Stasi: 5 elementi per riscrivere la condanna - Ore 14 Sera 03/12/2026","Rai",["Francesca Nanni"],["Stasi","Nanni","Albani","Pavia"],
 [(8,23,"Cinque elementi per riaprire il processo","cinque elementi revisione Stasi Nanni Tontodonati 16 anni definitivo","Cinque elementi, definiti 39 volte nuovi, potrebbero portare a prosciogliere Stasi, condannato in via definitiva."),
  (70,85,"DNA maschile sulle unghie di Chiara","DNA maschile unghie Chiara Albani profilo Y Stasi escluso","Il secondo elemento è il DNA maschile sulle unghie: escluso il profilo di Stasi nelle nuove analisi."),
  (130,145,"Impronta 33 sulle scale della cantina","impronta 33 scale cantina corpo Chiara consulenza dattiloscopica","Il terzo elemento è l'impronta 33 sulla parete delle scale che portano in cantina, dove venne trovato il corpo.")],
 [(8,23,"32 pagine che riscrivono la storia","32 pagine Nanni Tontodonati storia giudiziaria Stasi","32 pagine, 19 anni dopo, che potrebbero riscrivere la storia giudiziaria di Alberto Stasi."),
  (70,85,"Profilo di Stasi escluso sulle unghie","profilo Stasi escluso unghie DNA maschile Albani Y","Nelle nuove analisi genetiche il profilo di Stasi sarebbe escluso dalle unghie di Chiara.")],
 [(8,20,"Condanna definitiva a 16 anni","condanna definitiva 16 anni Stasi prosciolto elementi nuovi","Condanna definitiva a 16 anni, rimessa in discussione dai cinque elementi nuovi."),
  (190,202,"Dalle 9:35 al computer per la tesi","9:35 computer tesi Stasi compatibile condanna orario","Stasi dalle 9:35 era al computer a lavorare alla tesi.")])

dump("s7S91UnmOBw","Garlasco, Garofano e Marino nel mirino dei PM - Ore 14 Sera 10/12/2026","Rai",["Luciano Garofano"],["Garofano","Marino","Pavia"],
 [(5,20,"Garofano e Marino nel mirino dei PM","Garofano Marino mirino PM Pavia indagini RIS 2007","Garofano e Marino finiscono nel mirino dei magistrati di Pavia."),
  (70,85,"Perquisizioni RIS di Parma in corso","perquisizioni RIS Parma Marino casa Moscova Pavia ordine","Le perquisizioni alla casa di Marino e al RIS di Parma proseguono su ordine della Procura di Pavia."),
  (140,155,"Scambio volontario cucchiaino-pedali ipotizzato","scambio volontario cucchiaino reperto 29 pedali BP Umberto Dei","Si indaga se lo scambio tra cucchiaino della colazione e campione sui pedali sia stato volontario.")],
 [(5,20,"Nel mirino dei magistrati","mirino magistrati Garofano Marino RIS","Garofano e Marino nel mirino dei PM di Pavia."),
  (140,155,"Scambio volontario tra campioni?","scambio volontario campioni cucchiaino pedali BP","Si ipotizza uno scambio volontario tra il cucchiaino e il campione sui pedali.")],
 [(70,82,"Perquisizioni ancora in corso","perquisizioni corso casa Marino RIS Parma mattina","Le perquisizioni sono ancora in corso, iniziate la mattina presto."),
  (140,152,"Il famoso BP sui pedali","BP pedali bici Umberto Dei settembre 2007 campione","Il campione repertato a settembre 2007 sui pedali della bici Umberto Dei di Stasi.")])

dump("ge1TWn2MT-M","Garlasco, il giallo dei test spariti - Storie italiane 12/10/2026","Rai",["Luciano Garofano"],["Garofano","Stasi","Marino","Sempio"],
 [(5,20,"Non abbiamo nulla da temere","nulla temere sereni Garlasco 2007 indagini Pavia faro","\"Non abbiamo nulla da temere\": la Procura di Pavia accende un faro sulle indagini del 2007."),
  (70,85,"Spiega il sangue di Chiara sui pedali","sangue Chiara pedali PM spiega Stasi bicicletta interrogatorio","Il PM incalza Stasi: devi spiegarmi che ci faceva il sangue di Chiara su entrambi i pedali."),
  (140,155,"Sangue mestruale, Stasi risponde","sangue mestruale Chiara Stasi non fatto nulla pedali","Stasi: non ho fatto nulla a Chiara, non so spiegare il sangue sui pedali.")],
 [(70,85,"Cosa ci faceva il sangue sui pedali?","sangue entrambi pedali bicicletta PM chiede spiegazione","Il PM: spiegami che cosa ci faceva il sangue di Chiara su tutti e due i pedali della tua bici."),
  (5,20,"Nulla da temere","nulla temere indagini 2007 Pavia faro Garlasco","Non abbiamo nulla da temere, sulle indagini del 2007 sotto esame.")],
 [(70,82,"Non lo so, oltre a quella idea","non lo so Stasi pedali sangue spiegazione PM","Stasi ripete: non lo so, oltre quell'idea non lo so."),
  (140,152,"Non ho fatto nulla a Chiara","non fatto nulla Chiara Stasi pedali sangue","Non ho fatto nulla da Chiara, dice Stasi al PM.")])

dump("1jKqbXRrvfE","Garlasco, il test negativo sui pedali della bici di Stasi - Storie italiane 07/10/2026","Rai",["Alberto Marino"],["Marino","Stasi","Pavia"],
 [(5,20,"Appunto di Marino: risultato negativo","appunto Marino risultato negativo pedali sangue test combur","L'appunto di Marino sull'analisi del sangue sui pedali riporta un risultato: negativo."),
  (70,85,"Bigliettino del 20 settembre 2007","bigliettino 20 settembre Marino combur positivo opti negativo sangue umano","Il bigliettino del 20 settembre: positivo al combur test, negativo all'opti test sul sangue umano."),
  (140,155,"Due test negativi andati a processo positivi","due test negativi processo positivi Procura comunicato pedali","Due test negativi su tracce importanti sono andati a processo come positivi, dice la Procura.")],
 [(5,20,"Il risultato è negativo","risultato negativo appunto Marino pedali sangue","L'appunto di Marino: il risultato del test sui pedali sarebbe negativo."),
  (70,85,"Positivo al combur, negativo all'opti","combur positivo opti negativo 20 settembre Marino sangue umano","Positivo sul sangue in genere, negativo sul sangue umano: il 20 settembre 2007.")],
 [(5,18,"Negativo, negativo di questo test","negativo test Marino appunto pedali","Il risultato sarebbe negativo, negativo di questo test."),
  (140,152,"A processo con i test positivi","processo test positivi negativi Procura pedali","Test negativi andarono invece a processo con i test positivi.")])

dump("sRQe2TUqRS0","Garlasco, svolta: indagato il colonnello del RIS Alberto Marino - Ore 14 del 04/12/26","Rai",["Alberto Marino"],["Marino","Pavia","Stasi"],
 [(5,20,"Perquisizioni a casa di Marino","perquisizioni casa Marino RIS Parma Moscova Pavia mattina","Si perlustra la casa del tenente colonnello Alberto Marino, poi il reparto investigazioni scientifiche."),
  (70,85,"Marino indagato per false deposizioni al PM","Marino indagato false deposizioni PM SIT tabella 38 griglie sbianchettate","Marino è indagato per false deposizioni al PM, con la tabella dalle 38 griglie sbianchettate."),
  (105,120,"Scambio volontario cucchiaino e pedali","scambio volontario cucchiaino 29 pedali BP settembre 2007","Si indaga se lo scambio cucchiaino-pedali sia stato volontario.")],
 [(5,20,"Perquisizioni da stamattina presto","perquisizioni mattina presto casa Marino RIS","Perquisizioni iniziate questa mattina presto a casa di Marino."),
  (70,85,"Indagato per false deposizioni","indagato false deposizioni PM tabella sbianchettata griglie","Marino indagato per la SIT e la tabella sbianchettata.")],
 [(70,82,"Tabella dalle 38 griglie sbianchettate","tabella 38 griglie sbianchettate Marino SIT","La tabella con le 38 griglie sbianchettate al centro della SIT."),
  (130,142,"Il reperto 29, il cucchiaino","reperto 29 cucchiaino colazione divano cereali Chiara","Il reperto 29 è il cucchiaino dell'ultima colazione, sul divano vicino ai cereali.")])

dump("Xgu1elSm5z4","Garlasco: Garofano in Procura per dichiarazioni spontanee - Ore 14 del 09/12/2026","Rai",["Luciano Garofano"],["Garofano","Marino","Pavia"],
 [(5,20,"Garofano in Procura dai magistrati di Pavia","Garofano Procura Pavia dichiarazioni spontanee magistrati RIS","Garofano si presenta in Procura a Pavia per rendere dichiarazioni spontanee."),
  (70,85,"Le prossime ore decisive per Marino","ore decisive Marino Garofano dichiarazioni spontanee Pavia cambierà","Le prossime ore saranno decisive per Marino, in base a ciò che dirà Garofano."),
  (140,155,"Audit tiepido sostituito da veemenza PM","audit tiepido felpato Procura Pavia veemenza indagini RIS","La Procura di Pavia entra con grande veemenza dopo un audit tiepido.")],
 [(5,20,"Dichiarazioni spontanee in Procura","dichiarazioni spontanee Garofano Procura Pavia","Garofano in Procura per dichiarazioni spontanee ai magistrati."),
  (70,85,"Ore decisive per Marino","ore decisive Marino Garofano Pavia dichiarazioni","Ore importanti: décideranno il destino di Marino le parole di Garofano.")],
 [(70,82,"Tutto cambierà con Garofano","Garofano dichiarazioni cambierà Marino ore decisive","In base a quel che dirà Garofano, tutto cambierà."),
  (140,152,"Veemenza della Procura di Pavia","veemenza Procura Pavia audit tiepido RIS","La Procura è entrata con grande veemenza.")])

dump("0A1AhWl2FqI","Garlasco: Garofano si sfoga e difende Marino - Lo stato delle cose 07/12/2026","Rai",["Luciano Garofano"],["Garofano","Marino"],
 [(5,20,"Indagato per informazioni reticenti","indagato informazioni reticenti PM 25 settembre Garofano non ricordo","Garofano: indagato per dichiarazioni del 25 settembre; chiede cose di 20 anni fa, ho detto non ricordo."),
  (70,85,"Marino ha sempre lavorato con onestà totale","Marino onestà totale 20 anni Garofano conosco consulente PM","Garofano difende Marino: lo conosco da 20 anni, ha sempre lavorato con onestà totale."),
  (130,145,"Risultati negativi comunicati, non nascosto l'unico","risultati negativi pedali comunicati nascosto unico Garofano","I risultati negativi sui pedali ce n'erano tanti e li abbiamo comunicati, non nascosto l'unico.")],
 [(70,85,"Ha sempre lavorato con onestà totale","onestà totale Marino 20 anni Garofano difende","Marino ha sempre lavorato con onestà totale, dice Garofano."),
  (5,20,"Non mi ricordo, sono cose di 20 anni fa","non ricordo 20 anni fa 25 settembre Garofano indagini","Mi hanno chiesto di ricordare cose di 20 anni fa: ho detto che non mi ricordo.")],
 [(5,18,"Sembra di sì, sono indagato","indagato sembra sì decreto perquisizione Garofano","Sembra di sì, perché è quello che ho capito dal decreto di perquisizione."),
  (130,142,"Non abbiamo nascosto l'unico negativo","nascosto unico negativo pedali tanti comunicati","Non è che abbiamo nascosto l'unico negativo: ce n'erano tanti e li abbiamo comunicati.")])

dump("QEOCLO-FZR4","Pedali della bici di Stasi, Marino spiega la doppia analisi del DNA - Storie italiane 01/10/2026","Rai",["Alberto Marino"],["Marino","Stasi"],
 [(5,20,"Marino spiega la doppia analisi","Marino spiega doppia analisi DNA pedali Stasi bici","Marino spiega la doppia analisi del DNA sui pedali della bici di Stasi."),
  (50,65,"Analisi del 19 e del 20 settembre","analisi 19 20 settembre pedali DNA Marino Portera","Si confrontano le analisi del 19 e del 20 settembre sui pedali.")],
 [(5,20,"La doppia analisi sui pedali","doppia analisi pedali Marino DNA","Marino spiega la doppia analisi sui pedali della bici."),
  (50,65,"19 e 20 settembre a confronto","19 20 settembre analisi pedali confronto","Le analisi del 19 e del 20 settembre sui pedali a confronto.")],
 [(5,18,"Marino spiega la doppia analisi","Marino doppia analisi DNA pedali","Marino racconta la doppia analisi del DNA sui pedali."),
  (50,62,"Settembre 2007, i pedali","settembre 2007 pedali bici Stasi DNA","Le analisi di settembre 2007 riguardano i pedali della bici.")])

dump("ZS29-m69XXk","Garlasco, le intercettazioni dei Sempio sul generale Garofano - Ore 14 del 01/10/2026","Rai",["Andrea Sempio"],["Sempio","Garofano","Tizzoni","Capra"],
 [(5,20,"Sempio: scelto tra me e gli avvocati","Sempio scegli avvocati Garofano divergenze impronta 33","Sempio racconta lo scontro: Garofano gli avrebbe imposto di scegliere tra lui e gli avvocati."),
  (70,85,"Messaggi con la parte civile non si fanno","messaggi parte civile Tizzoni Capra genetista accordo Garofano","Non si fa vedere che prendi accordi con la parte civile, il loro genetista Capra."),
  (140,155,"Consulenza Garofano ha prosciugato la famiglia","consulenza Garofano famiglia Sempio vita prosciugata economia costi","La famiglia Sempio, travolta dall'inchiesta, è stata prosciugata economicamente anche dalla consulenza Garofano.")],
 [(5,20,"O me, o cambiate gli avvocati","o me avvocati Sempio Garofano scegli","\"O seguite quello che dico io o cambiate gli avvocati\", avrebbe detto Garofano a Sempio."),
  (70,85,"Non puoi scrivere al genetista di parte civile","genetista parte civile Capra accordi Garofano non normale","Non è normale scrivere al genetista della parte civile per accordi, dice Sempio.")],
 [(5,18,"Sei scemo? La replica di Sempio","sei scemo replica Sempio Garofano avvocati","Io gli ho detto: sei scemo? Racconta Sempio della lite con Garofano."),
  (190,202,"Impronta 33 divide le parti","impronta 33 procedura difesa Sempio strategia","La strategia sulla famosa impronta 33 divide le parti.")])

dump("4LYk8VbFG9g","Il caso delle analisi sui pedali: confronto Garofano e De Rensis - Storie italiane 01/10/2026","Rai",["Luciano Garofano"],["Garofano","Marino","Stasi","De Rensis"],
 [(5,20,"Confronto sulle analisi dei pedali","confronto Garofano De Rensis analisi pedali DNA Stasi","Il confronto tra Garofano e De Rensis verte sulle analisi dei pedali."),
  (70,85,"Verbale 25 settembre firmato da Fabbri","verbale 25 settembre Fabbri firma pedali analisi 2007","Il verbale del 25 settembre 2007 è firmato da Fabbri, presente quel giorno."),
  (140,155,"Il 26 settembre c'è Capra, non Fabbri","26 settembre Capra Fabbri assente pedali PUP BIS","Il 26 settembre c'è Capra per i Poggi e non Fabbri: il PUP BIS sparisce."),
  (210,225,"Tutti gli elementi consegnati il 24 settembre","elementi 24 settembre PM consegnati negativi Marino Garofano","Garofano: gli atti del 24 settembre avevano tutti gli elementi, compresi i negativi.")],
 [(140,155,"Il PUP BIS sparisce il 26","PUP BIS sparisce 26 settembre Capra pedali","Il PUP BIS scompare dalla tabella il 26 settembre."),
  (70,85,"Fabbri firma il verbale del 25","Fabbri firma verbale 25 settembre","Fabbri firma il verbale del 25 settembre 2007.")],
 [(5,18,"Confronto Garofano-De Rensis","confronto Garofano De Rensis pedali","Confronto sulle analisi dei pedali tra Garofano e De Rensis."),
  (140,152,"Capra il 26, Fabbri assente","Capra 26 settembre Fabbri assente PUP BIS","Il 26 c'è il dottor Capra per la famiglia Poggi, Fabbri non c'è.")])
