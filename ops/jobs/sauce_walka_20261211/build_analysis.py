#!/usr/bin/env python3
"""Build the structured clip analysis for the 2026-12-11 Sauce Walka job.

Inputs: transcripts/<video_id>.json fetched from GET /api/clips/transcript.
Outputs: clips_analysis.json + <video_id>.json, with three tiers per video:
  clips       <= 60s, editorial moments
  hook_clips  <= 15s, opening bumpers
  microclips  1-5 sentences, cryptic/impact lines
"""
import json
import os

OUTDIR = os.path.dirname(os.path.abspath(__file__))


def mmss(sec):
    sec = int(round(sec))
    m, s = divmod(sec, 60)
    return f"{m:02d}:{s:02d}"


videos = []

# --------------------------------------------------------------------------
# 1. The Family — Sauce Walka's baby's mother spoke to the feds
# --------------------------------------------------------------------------
videos.append({
    "video_url": "https://www.youtube.com/watch?v=rvXDnJoCgn4",
    "title": "Sauce Walka’s Baby’s Mother Spoke to the Feds! The Complaint Is Out. (FULL BREAKDOWN)",
    "clips": [
        {"start": 18.359, "end": 38.5, "topic": "Sauce Walka minaccia la madre di suo figlio: «Se volessi ti farei arrestare»",
         "vector_description": "Sauce Walka Albert Walker Medein chiamata carcere madre figlio minaccia arresto polizia live Kick streaming controllo coppia traffico esseri umani",
         "summary": "Nella clip che apre il video, Sauce Walka ordina alla madre di suo figlio di «creargli un lavoro» e la provoca: se volesse potrebbe farla arrestare. Lei gli risponde di chiamare la polizia."},
        {"start": 39.31, "end": 51.0, "topic": "Arresto a Wichita Falls: accusa federale di traffico di esseri umani",
         "vector_description": "arresto Sauce Walka Wichita Falls Texas FBI Texas Department of Public Safety accusa federale traffico esseri umani dicembre 2026",
         "summary": "Il servizio giornalistico annuncia l'arresto del rapper a Wichita Falls, frutto dell'indagine congiunta tra FBI e polizia del Texas, con l'accusa di traffico di esseri umani."},
        {"start": 70.945, "end": 92.0, "topic": "Bambi: «Avevo 19 anni e lui frequentava già un'altra»",
         "vector_description": "Bambi Sa'Dasia madre figlio Sauce Walka 19 anni grooming reclutamento Houston strip club relazione tossica Drake testimonianza",
         "summary": "La madre del figlio di Sauce Walka racconta di averlo conosciuto a 19 anni, quando lui frequentava un'altra donna: fu quella donna a invitarla a Houston per ballare."},
        {"start": 244.0, "end": 302.0, "topic": "L'infanzia che spiega tutto: zio pimp, madre prostituta",
         "vector_description": "Sauce Walka infanzia zio pimp gang GD madre prostituta strada povertà Houston modello familiare ciclo trauma",
         "summary": "Il video ricostruisce l'ambiente in cui è cresciuto il rapper: uno zio noto come pimp e una madre che si prostituiva. «La persona più cool della famiglia era il pimp»."},
        {"start": 762.975, "end": 792.0, "topic": "La «tassa d'ingresso»: 300 dollari, poi un prestito da 10.000",
         "vector_description": "entry fee tassa ingresso 300 dollari prestito 10.000 dollari stable pimp reclutamento AV1 vittima traffico sessuale",
         "summary": "Secondo il complaint, la vittima gli diede 300 dollari e lui le rispose «quando avrai più soldi, chiamami». Poi ottenne un prestito da 10.000 dollari per pagare la «tassa» ed entrare nel suo stable."},
        {"start": 907.0, "end": 922.5, "topic": "La violenza: murata al muro, coltello al petto, minaccia alle protesi",
         "vector_description": "violenza domestica soffocamento coltello petto minaccia protesi mammarie abuso Sauce Walka ottobre 2020 vittima AV1",
         "summary": "La testimonianza descrive il primo pestaggio: l'ha spinta contro il muro, strangolata e minacciata con un coltello al petto, dicendo che le avrebbe tagliato le protesi."},
        {"start": 1110.0, "end": 1140.0, "topic": "I soldi nel cassetto e i voli per Tampa con il contante",
         "vector_description": "money drawer cassetto soldi contanti Austin Tampa strip club OnlyFans trasferimenti cash controllo finanziario vittima",
         "summary": "La vittima metteva i guadagni nel «cassetto dei soldi» e volava da Austin a Tampa per consegnare il contante a Sauce Walka, che pubblicava le foto sui social."},
        {"start": 1217.61, "end": 1248.0, "topic": "Tracciata con l'iPhone e la confessione su Kick",
         "vector_description": "tracking GPS iPhone controllo vittima confessione Kick Sauce Walka I sell pussy real pimp sfruttamento prostituzione",
         "summary": "Il complaint cita il tracciamento della vittima tramite iPhone e il video Kick in cui il rapper si definisce «un vero pimp» e dice di aver preso soldi dalle donne."},
        {"start": 1251.96, "end": 1290.0, "topic": "«Vendo vagine»: la confessione integrale diventa prova",
         "vector_description": "I sell vaginas real pimp mia madre stripper alpha male investire denaro sesso OnlyFans confessione video virale",
         "summary": "Nel video virale Sauce Walka rivendica di aver «venduto» donne, dice che sua madre era una spogliarellista e che una donna deve «investire» per stare con lui."},
        {"start": 1409.0, "end": 1434.0, "topic": "«Prendo i soldi come ricarico il telefono»",
         "vector_description": "soldi ricarica telefono carta di credito black card alpha male scopo vita donna scopo accanto a me mercificazione",
         "summary": "Il rapper paragona il denaro a una ricarica telefonica e sostiene che tutto abbia uno scopo: «Una donna ha uno scopo accanto a me, o non deve starmi vicino»."},
        {"start": 1475.936, "end": 1500.0, "topic": "La tesi finale: se lo dice al mondo, lo ha detto anche ai clienti",
         "vector_description": "tesi finale grooming ricetta reclutamento testimonianza pubblica clienti OnlyFans conseguenze legali Family TV",
         "summary": "Nel finale il narratore sostiene che la testimonianza pubblica della donna confermi il reclutamento: raccontando tutto, ha implicitamente detto di averlo detto anche ai clienti."},
    ],
    "hook_clips": [
        {"start": 29.081, "end": 38.6, "topic": "«Se volessi, potrei farti arrestare adesso»",
         "vector_description": "minaccia arresto polizia Sauce Walka controllo madre figlio live streaming",
         "summary": "La frase più aggressiva della telefonata: il rapper dice alla madre di suo figlio che potrebbe farla arrestare quando vuole."},
        {"start": 247.418, "end": 257.0, "topic": "«Mio zio era un pimp famoso, mia madre una prostituta»",
         "vector_description": "zio pimp madre prostituta infanzia Houston modello familiare",
         "summary": "La sintesi dell'ambiente familiare in cui è cresciuto Sauce Walka."},
        {"start": 916.222, "end": 928.0, "topic": "«Murata al muro, coltello al petto: la prima aggressione»",
         "vector_description": "violenza soffocamento coltello protesi mammarie abuso vittima",
         "summary": "Il dettaglio più violento della testimonianza, in pochi secondi."},
        {"start": 1251.96, "end": 1262.0, "topic": "«Vendo vagine»: la frase che lo incastra",
         "vector_description": "I sell vaginas real pimp confessione Kick prova federale",
         "summary": "La confessione usata dai federali come prova: «Sì, vendo vagine»."},
        {"start": 1288.458, "end": 1301.5, "topic": "«Una donna ha uno scopo accanto a me»",
         "vector_description": "donna scopo accanto alpha male investire denaro mercificazione",
         "summary": "La visione della donna secondo Sauce Walka, detta senza filtri."},
        {"start": 1475.936, "end": 1487.0, "topic": "«Se lo racconta al mondo, lo ha detto anche ai clienti»",
         "vector_description": "testimonianza pubblica clienti conseguenze grooming reclutamento",
         "summary": "La chiusura del narratore: la confessione pubblica della vittima è anche una prova del reclutamento."},
    ],
    "microclips": [
        {"start": 18.359, "end": 25.0, "topic": "«Mi creerai un lavoro»: l'ordine alla madre di suo figlio",
         "vector_description": "ordine lavoro madre figlio controllo live",
         "summary": "Sauce Walka pretende che la madre di suo figlio gli «crei un lavoro», mentre lei gli rinfaccia ciò che fa in camera."},
        {"start": 39.31, "end": 49.5, "topic": "L'arresto e l'accusa federale in dieci secondi",
         "vector_description": "arresto Wichita Falls FBI traffico esseri umani",
         "summary": "La notizia dell'arresto con l'accusa federale di traffico di esseri umani."},
        {"start": 70.945, "end": 80.5, "topic": "«Avevo 19 anni e lui frequentava un'altra»",
         "vector_description": "19 anni relazione grooming madre figlio",
         "summary": "L'inizio della storia raccontata dalla madre del figlio di Sauce Walka."},
        {"start": 762.975, "end": 773.0, "topic": "«Quando avrai più soldi, chiamami»",
         "vector_description": "300 dollari tassa ingresso pimp vittima",
         "summary": "Il primo pagamento e la richiesta che segna l'inizio dello sfruttamento."},
        {"start": 1217.61, "end": 1223.5, "topic": "Tracciata con l'iPhone",
         "vector_description": "tracking iPhone controllo vittima",
         "summary": "Il complaint sostiene che Sauce Walka controllasse la vittima tracciandone la posizione."},
        {"start": 1475.936, "end": 1484.0, "topic": "«Lo ha detto anche ai clienti»",
         "vector_description": "testimonianza pubblica clienti conseguenze",
         "summary": "La frase che chiude il ragionamento del narratore sulla testimonianza pubblica."},
    ],
})

# --------------------------------------------------------------------------
# 2. End Of Sentence — OTF Jam stands on testifying
# --------------------------------------------------------------------------
videos.append({
    "video_url": "https://www.youtube.com/watch?v=q4Ay_5XzM7g",
    "title": "OTF Jam STANDS ON Testifying Against Lil Durk Calling Him A B****",
    "clips": [
        {"start": 25.3, "end": 47.0, "topic": "Il paradosso: uccidere era facile, testimoniare è stata «la cosa più difficile»",
         "vector_description": "OTF Jam Lil Durk testimonianza tradimento omicidio rapimento Quando Rondo Lil Pab dichiarazione Instagram",
         "summary": "Jam dice che testimoniare contro Lil Durk è stata la cosa più difficile della sua vita. Il narratore ribatte che uccidere, rapinare e sparare gli erano sembrati facili."},
        {"start": 50.317, "end": 73.0, "topic": "Jam: «Ho giurato su ciò in cui credevo»",
         "vector_description": "OTF Jam giuramento lealtà codice strada testimonianza tradimento OTF gang",
         "summary": "Nella sua deposizione Jam spiega di aver tradito il giuramento che aveva seguito per tutta la vita, e di essersi sentito in colpa per questo."},
        {"start": 74.0, "end": 104.0, "topic": "Ha scambiato tre anni con l'ergastolo: la rabbia non è per sé",
         "vector_description": "tre anni ergastolo famiglia abbandono figlio Lil Durk assoluzione Natale Jam rancore",
         "summary": "Il commento del narratore: Jam non è arrabbiato con se stesso, ma con la famiglia che lo ha abbandonato e con il fatto che Durk sarà a casa per Natale."},
        {"start": 137.0, "end": 175.0, "topic": "La deposizione: «Mi sentivo male, stavo per svenire»",
         "vector_description": "deposizione tribunale testimone OTF Jam nausea svenimento tradimento emotivo processo Lil Durk",
         "summary": "Jam racconta il momento in cui ha deciso di collaborare: nausea, senso di svenimento, la sensazione di essere «fatto a pezzi»."},
        {"start": 210.0, "end": 240.0, "topic": "«Se hai il coraggio di uccidere, perché non di andartene?»",
         "vector_description": "coraggio uccidere rapinare testimoniare tradire famiglia OTF gang scelta vita",
         "summary": "Il narratore si chiede perché Jam non abbia avuto il coraggio di lasciare quella vita e scegliere la famiglia invece della gang."},
        {"start": 332.931, "end": 364.0, "topic": "«Testifichi e loro vengono assolti: che significa not guilty?»",
         "vector_description": "verdetto assoluzione Lil Durk not guilty testimonianza inutile processo Los Angeles giuria",
         "summary": "La reazione di Jam al verdetto: testimoniare contro qualcuno e vederlo comunque assolto, senza capire cosa significhi «non colpevole»."},
        {"start": 600.0, "end": 623.0, "topic": "Il verdetto: Lil Durk assolto, la reazione di Jam",
         "vector_description": "Lil Durk assolto giuria federale Los Angeles corte celebrazioni OTF reazione Jam",
         "summary": "Le immagini delle celebrazioni davanti al tribunale di Los Angeles dopo l'assoluzione di Lil Durk, commentate con rabbia."},
        {"start": 725.486, "end": 754.0, "topic": "«La fama è la peggiore droga»",
         "vector_description": "fama droga peggiore Lil Durk King Von interviste vita privata tradimento OTF",
         "summary": "Il narratore paragona la fama a una droga e accusa Durk e Von di aver speculato sulla loro storia."},
        {"start": 966.0, "end": 995.0, "topic": "«Mi chiesero dove sarei stato tra 10 anni. Dissi: dai feds»",
         "vector_description": "Lil Durk Redman testo profezia feds carcere 10 anni confessione rap",
         "summary": "Durk aveva già cantato che sarebbe finito dai federali: il narratore usa la sua stessa rima come profezia avverata."},
        {"start": 1128.76, "end": 1158.0, "topic": "La squadra legale più costosa di sempre",
         "vector_description": "avvocati all-star costo processo Lil Durk assoluzione prova oltre ragionevole dubbio",
         "summary": "Secondo il narratore la cosa più costosa comprata da Durk non è una casa o un'auto, ma il team di avvocati che lo ha fatto assolvere."},
        {"start": 1177.0, "end": 1222.0, "topic": "Assolto su cinque capi, ma non è libero: secondo processo nel 2027",
         "vector_description": "assoluzione cinque capi accusa omicidio Los Angeles Chicago Atlanta RICO secondo processo 2027",
         "summary": "Durk è stato assolto su tutti e cinque i capi d'accusa, ma i federali hanno già pronti nuovi capi e un secondo processo per il 2027."},
        {"start": 1347.995, "end": 1380.0, "topic": "Il racconto dei 10.000 in contanti e dell'iPhone nuovo",
         "vector_description": "10.000 dollari contanti iPhone Xbox accoglienza carcere Lil Durk generosità tradimento Jam",
         "summary": "Jam ricorda che Durk gli diede 10.000 dollari in contanti, un iPhone e una Xbox per tenerlo lontano dai guai dopo il carcere."},
        {"start": 1640.0, "end": 1672.0, "topic": "«Sembra che sia stato tutto dannatamente facile»",
         "vector_description": "conclusione testimonianza facile tradimento OTF Jam carcere ergastolo analisi",
         "summary": "La chiusura: tutta la sofferenza raccontata da Jam sembra, alla fine, una scusa per uscire dal carcere."},
    ],
    "hook_clips": [
        {"start": 25.3, "end": 38.0, "topic": "Uccidere era niente; testimoniare è stata la cosa più difficile",
         "vector_description": "OTF Jam uccidere rapinare sparare testimoniare difficile",
         "summary": "Il paradosso su cui si apre il video."},
        {"start": 74.0, "end": 85.0, "topic": "Ha scambiato tre anni con l'ergastolo",
         "vector_description": "tre anni ergastolo carcere famiglia abbandono",
         "summary": "La sintesi del prezzo pagato da Jam per la sua collaborazione."},
        {"start": 332.931, "end": 345.0, "topic": "«Testifichi e vengono assolti: che significa not guilty?»",
         "vector_description": "verdetto assoluzione not guilty testimonianza inutile",
         "summary": "La domanda che riassume la rabbia di Jam dopo il verdetto."},
        {"start": 725.486, "end": 738.0, "topic": "«La fama è la peggiore droga conosciuta»",
         "vector_description": "fama droga Lil Durk King Von",
         "summary": "La tesi del narratore sul ruolo della fama nella caduta di Durk."},
        {"start": 973.653, "end": 986.0, "topic": "«Dissi: dai feds»",
         "vector_description": "Lil Durk Redman profezia feds 10 anni",
         "summary": "La rima-profezia di Durk sul proprio destino."},
        {"start": 1128.76, "end": 1142.0, "topic": "La cosa più costosa che Durk abbia comprato: gli avvocati",
         "vector_description": "avvocati costosi assoluzione Lil Durk processo",
         "summary": "Il commento sul team legale che ha cambiato l'esito del processo."},
    ],
    "microclips": [
        {"start": 44.822, "end": 50.0, "topic": "«La cosa più difficile? Sedersi e tradire tutti»",
         "vector_description": "tradire tutti testimonianza OTF Jam",
         "summary": "Il sarcasmo del narratore sulla versione di Jam."},
        {"start": 332.931, "end": 340.0, "topic": "Testifichi e vengono assolti: follia",
         "vector_description": "assoluzione follia testimonianza",
         "summary": "La reazione al verdetto di assoluzione."},
        {"start": 600.0, "end": 612.0, "topic": "Lil Durk assolto",
         "vector_description": "Lil Durk assolto giuria federale",
         "summary": "Il momento del verdetto davanti al tribunale di Los Angeles."},
        {"start": 973.653, "end": 980.0, "topic": "«Dove sarò tra 10 anni? Dai feds»",
         "vector_description": "feds profezia Lil Durk rap",
         "summary": "La strofa che anticipava il carcere."},
        {"start": 1177.0, "end": 1183.5, "topic": "Assolto su tutti e cinque i capi, ma non è libero",
         "vector_description": "assolto cinque capi non libero nuove accuse",
         "summary": "L'assoluzione non chiude il caso: restano le nuove accuse federali."},
        {"start": 1640.0, "end": 1652.0, "topic": "«Sembra che sia stato tutto facile»",
         "vector_description": "conclusione testimonianza facile",
         "summary": "Il giudizio finale sull'intervista di Jam."},
    ],
})

# --------------------------------------------------------------------------
# 3. End Of Sentence — Feds expose Sauce Walka pimped his baby mother
# --------------------------------------------------------------------------
videos.append({
    "video_url": "https://www.youtube.com/watch?v=4C6p1AY95yg",
    "title": "Feds EXPOSE Sauce Walka PIMPED His BabyMomma For 1 Million Dollars",
    "clips": [
        {"start": 0.0, "end": 20.0, "topic": "Il complaint federale: ergastolo e la chiamata dal carcere",
         "vector_description": "Sauce Walka criminal complaint ergastolo traffico esseri umani chiamata carcere Kick fiducia rilascio",
         "summary": "Il video apre con la notizia del complaint federale: Sauce Walka rischia l'ergastolo e, dal carcere, si dice certo di tornare presto in libertà."},
        {"start": 47.541, "end": 75.0, "topic": "10.000 di ingresso, un milione incassato in tre anni",
         "vector_description": "10.000 dollari entry fee un milione tre anni sfruttamento prostituzione traffico AV1",
         "summary": "Secondo l'accusa, la vittima ha pagato 10.000 dollari per entrare nello «stable» e ha prodotto circa un milione di dollari in tre anni, quasi tutto trattenuto dal rapper."},
        {"start": 200.098, "end": 238.0, "topic": "«Quanto?»: il commento che accusa",
         "vector_description": "Instagram OnlyFans promozione vittime commento How much reclutamento social media traffico",
         "summary": "Il complaint cita i post in cui la vittima appariva quasi nuda e il commento di un follower che chiedeva «quanto?», usato come prova della promozione."},
        {"start": 240.0, "end": 282.0, "topic": "300 dollari, poi il prestito da 10.000 per entrare nello stable",
         "vector_description": "300 dollari prestito 10.000 stable pimp tassa ingresso controllo vittima",
         "summary": "La vittima gli diede 300 dollari e lui le disse «quando avrai più soldi, chiamami»; poi prese un prestito da 10.000 dollari per pagare la tassa d'ingresso."},
        {"start": 355.0, "end": 394.0, "topic": "Il coltello, le protesi e la chirurgia come «investimento»",
         "vector_description": "violenza coltello protesi mammarie chirurgia plastica investimento sfruttamento abuso Sauce Walka",
         "summary": "La testimonianza descrive la minaccia con il coltello al petto e l'accusa di aver pagato la chirurgia plastica della vittima per «trasformarla in una bambola» da far lavorare."},
        {"start": 453.629, "end": 488.0, "topic": "I club di Houston e il denaro «nelle sue mani»",
         "vector_description": "strip club Houston Centerfolds Splendors Treasures Mile High Scores prostituzione denaro controllo",
         "summary": "La vittima lavorava in diversi club di Houston, tra cui Centerfolds, Treasures e Scores, e doveva consegnare i guadagni al rapper."},
        {"start": 525.83, "end": 543.0, "topic": "La foto di lui che riceve i soldi: «Thank you, ma'am»",
         "vector_description": "Instagram foto contanti Thank you ma'am prova pubblica traffico denaro vittima",
         "summary": "Il narratore mostra un post dello stesso Sauce Walka in cui la vittima gli consegna del denaro, la scena che l'accusa descrive."},
        {"start": 552.0, "end": 578.0, "topic": "L'aggressione in Escalade a Tampa: chiusa in auto coperta di sangue",
         "vector_description": "Escalade Tampa Florida aggressione auto sangue punti faccia violenza vittima",
         "summary": "Il racconto dell'assalto in auto a Tampa: picchiata e chiusa nell'Escalade perché nessuno vedesse il sangue, poi picchiata di nuovo per aver macchiato l'auto."},
        {"start": 578.0, "end": 637.0, "topic": "La confessione su Kick: «Vendo bianche, nere e ispaniche»",
         "vector_description": "Kick confession I sell pussy real pimp bianche nere ispaniche madre ballerina prova video",
         "summary": "Il video virale su Kick in cui Sauce Walka si definisce un vero pimp, rivendica di aver venduto donne e dice che sua madre era una ballerina."},
        {"start": 643.0, "end": 687.0, "topic": "«Mia madre era una ballerina»: la radice del trauma",
         "vector_description": "madre ballerina trauma infantile povertà ciclo violenza empatia pimp",
         "summary": "Il narratore interpreta la confessione come il prodotto di un trauma infantile: la madre che si prostituiva e l'ambiente che gli ha insegnato quel modello."},
        {"start": 822.671, "end": 848.0, "topic": "La gelosia per Drake e la minaccia di far sparare sulla sua auto",
         "vector_description": "Drake gelosia madre figlio minaccia sparare auto Maybach vendetta Sauce Walka",
         "summary": "Dopo che Drake si è avvicinato alla madre di suo figlio, Sauce Walka minaccia di far sparare sulla sua auto e di farlo aggredire."},
        {"start": 1046.0, "end": 1092.0, "topic": "L'affitto da 2.400 negato e il ritorno in club tre settimane dopo il parto",
         "vector_description": "affitto 2.400 dollari rifiuto parto strip club tre settimane povertà Adam22 intervista",
         "summary": "La vittima racconta di aver chiesto 2.400 dollari per l'affitto dopo il parto: lui rifiutò e lei tornò a ballare in club tre settimane e mezza dopo."},
        {"start": 1095.0, "end": 1138.0, "topic": "Picchiata con il figlio presente",
         "vector_description": "aggressione figlio neonato presente due donne pestaggio video ricatto",
         "summary": "La testimonianza dell'aggressione avvenuta mentre il figlio era in casa: due donne la aggredirono e lui avrebbe filmato la scena."},
        {"start": 1227.71, "end": 1245.0, "topic": "«No, chiama Drake. Può pagarlo lui»",
         "vector_description": "Drake pagamento asilo figlio gelosia ossessione madre figlio Sauce Walka",
         "summary": "La vittima racconta che, quando chiedeva soldi per il figlio, Sauce Walka rispondeva di chiamare Drake: la gelosia per il rapper emerge in ogni conversazione."},
        {"start": 1356.599, "end": 1390.0, "topic": "L'avvocato: «L'incubo di ogni legale: un cliente che parla dal carcere»",
         "vector_description": "avvocato Bradford Cohen Kodak clienti carcere dichiarazioni pubbliche processo traffico",
         "summary": "Il commento legale: un imputato per traffico di esseri umani che parla dal carcere è il peggior cliente possibile, perché i prosecutor guardano ogni video."},
        {"start": 1478.0, "end": 1517.0, "topic": "Il pimp che si è innamorato del suo prodotto",
         "vector_description": "pimp innamorato prodotto contraddizione relazione figlio sfruttamento traffico conclusione",
         "summary": "La contraddizione finale: un pimp che mette incinta e frequenta la donna che sfrutta è come chi vende un prodotto e poi se lo tiene per sé."},
    ],
    "hook_clips": [
        {"start": 4.982, "end": 18.0, "topic": "«Ergastolo, è ufficiale»",
         "vector_description": "ergastolo complaint federale ufficiale Sauce Walka",
         "summary": "L'apertura del video: l'accusa federale è ufficiale e prevede l'ergastolo."},
        {"start": 47.541, "end": 60.0, "topic": "10.000 di ingresso e un milione incassato",
         "vector_description": "10.000 entry fee milione tre anni",
         "summary": "I due numeri che riassumono l'accusa."},
        {"start": 210.5, "end": 220.0, "topic": "«Quanto?»: il commento che accusa",
         "vector_description": "Instagram commento How much promozione vittime",
         "summary": "La domanda di un follower sotto i post della vittima, usata come prova."},
        {"start": 362.961, "end": 376.0, "topic": "Coltello al petto, minaccia alle protesi",
         "vector_description": "coltello petto protesi mammarie violenza",
         "summary": "Il dettaglio più violento del complaint."},
        {"start": 1227.71, "end": 1240.0, "topic": "«No, chiama Drake»",
         "vector_description": "Drake pagamento figlio gelosia",
         "summary": "La risposta che mostra l'ossessione per Drake."},
        {"start": 1401.376, "end": 1414.0, "topic": "«Ancora qualche giorno e tornerai da me»",
         "vector_description": "carcere ritorno libertà chiamata fiducia Sauce Walka",
         "summary": "La chiamata dal carcere in cui si dice certo di tornare presto."},
    ],
    "microclips": [
        {"start": 47.541, "end": 55.098, "topic": "10.000 di ingresso, un milione in tre anni",
         "vector_description": "10.000 milione tre anni sfruttamento",
         "summary": "La sintesi economica dell'accusa in una frase."},
        {"start": 244.811, "end": 253.0, "topic": "«Quando avrai più soldi, chiamami»",
         "vector_description": "300 dollari chiamami pimp",
         "summary": "La frase che segna l'inizio del rapporto di sfruttamento."},
        {"start": 320.343, "end": 327.0, "topic": "«Cammina a testa bassa»",
         "vector_description": "testa bassa controllo vittima pimp",
         "summary": "Una delle regole imposte alla vittima, citata nel complaint."},
        {"start": 525.83, "end": 534.0, "topic": "«Thank you, ma'am»",
         "vector_description": "foto contanti Instagram prova",
         "summary": "Il post in cui la vittima consegna i soldi al rapper."},
        {"start": 1087.611, "end": 1095.0, "topic": "Tre settimane e mezzo dopo il parto, di nuovo in club",
         "vector_description": "parto strip club tre settimane affitto rifiutato",
         "summary": "L'immagine che riassume lo sfruttamento: di nuovo a ballare poche settimane dopo il parto."},
        {"start": 1227.71, "end": 1233.0, "topic": "«Chiama Drake»",
         "vector_description": "Drake figlio pagamento",
         "summary": "La risposta data alla madre del figlio quando chiedeva soldi."},
        {"start": 1499.035, "end": 1512.0, "topic": "Si è innamorato del suo prodotto",
         "vector_description": "pimp prodotto contraddizione conclusione",
         "summary": "La metafora finale del narratore sull'assurdità del caso."},
    ],
})

# --------------------------------------------------------------------------
# 4. King Akademiks — Sauce Walka's other BM story time reaction
#    (49 min stream: only the Sauce Walka / Bambi blocks are selected; the
#    Draya / Ayesha Curry / dating-advice middle section is deliberately cut.)
# --------------------------------------------------------------------------
videos.append({
    "video_url": "https://www.youtube.com/watch?v=xXXSY3P9DEE",
    "title": "They tryna bury him! Akademiks reacts to Sauce Walka’s other BM now doing story times about him",
    "clips": [
        {"start": 42.58, "end": 92.0, "topic": "«Avevo 19 anni e lui frequentava un'altra»: il reclutamento a Houston",
         "vector_description": "Bambi Sa'Dasia 19 anni Sauce Walka Houston Scottsdale strip club reclutamento grooming Drake relazione tossica",
         "summary": "Bambi racconta di aver conosciuto Sauce Walka a 19 anni, quando lui stava con un'altra: fu quella donna a invitarla a Houston per ballare, e lui le fece subito regali."},
        {"start": 94.259, "end": 152.0, "topic": "La festa a tre e la fuga: «Avevo paura»",
         "vector_description": "festa a tre Houston 19 anni paura camera ospiti fuga manipolazione relazione",
         "summary": "La sera del viaggio i due non volevano andare a ballare ma restare a casa «per una festa a tre»: lei, 19enne, si spaventò e la mattina dopo tornò a casa."},
        {"start": 199.452, "end": 238.0, "topic": "«Si mostra per ciò che ha guadagnato vendendo»",
         "vector_description": "Bambi OnlyFans corpo guadagni vendita immagine pronta a tradire chi l'ha promossa feds",
         "summary": "Akademiks commenta il racconto di Bambi: si mostra per ciò che ha ottenuto vendendo, e sembra pronta a tradire chi l'ha promossa."},
        {"start": 238.272, "end": 265.224, "topic": "Pimp o management? «Se la promuovi, ti meriti una parte»",
         "vector_description": "pimp management promozione OnlyFans marketing sfruttamento interpretazione Sauce Walka taglio guadagni",
         "summary": "La domanda di Akademiks: era pimping o solo management? Se Sauce l'ha promossa e ha costruito il suo pubblico, «una parte dei guadagni se la merita»."},
        {"start": 299.394, "end": 330.0, "topic": "Drake avvistato in club con la madre del figlio di Sauce",
         "vector_description": "Drake club Bambi incontro novembre 2026 Maybach gelosia Sauce Walka corna tradimento",
         "summary": "Akademiks ricorda l'avvistamento di Drake in un club con Bambi, la stessa donna che poco prima aveva parlato con lui: «di cosa dovrebbero parlare?»."},
        {"start": 367.0, "end": 406.0, "topic": "Teenage Fever: la canzone subliminale dopo l'incontro con Drake",
         "vector_description": "Teenage Fever Drake Instagram storia musica subliminale Bambi Kylie stesso padre figlio",
         "summary": "Bambi pubblica una foto con Teenage Fever di Drake: per Akademiks è un messaggio subliminale, soprattutto dopo l'incontro in club."},
        {"start": 424.0, "end": 466.0, "topic": "Il verso che parla di «qualcuno di nuovo»: il codice di Bambi",
         "vector_description": "testo Teenage Fever I met someone new last night codice Instagram Drake Bambi messaggio nascosto",
         "summary": "Akademiks isola il verso «ho conosciuto qualcuno di nuovo la scorsa notte» e lo legge come il messaggio che Bambi voleva mandare a Drake."},
        {"start": 467.335, "end": 525.0, "topic": "«Drake, devi sapere quando hai vinto»",
         "vector_description": "Drake vittoria Sauce Walka carcere Bambi BBL mantenimento figlio avvertimento Akademiks",
         "summary": "Il monologo di Akademiks: Drake ha vinto, Sauce è in carcere, e continuare a pagare le spese della madre del figlio è un passo troppo avanti."},
        {"start": 598.737, "end": 640.0, "topic": "Nessun «free my baby daddy»: la lealtà messa in dubbio",
         "vector_description": "free my baby daddy loyalty arresto Sauce Walka Bambi silenzio social Instagram story tempo",
         "summary": "Akademiks nota che Bambi non ha pubblicato nulla per sostenere Sauce dopo l'arresto: nessun «free my baby daddy», solo il silenzio."},
        {"start": 640.0, "end": 700.0, "topic": "«The show must go on»: la foto 12 ore dopo l'arresto",
         "vector_description": "the show must go on caption Instagram 12 ore arresto corpo foto Bambi fedeltà pimp donne",
         "summary": "Poche ore dopo l'arresto, Bambi pubblica una foto con la didascalia «the show must go on»: per Akademiks è la prova che l'amore non c'entra."},
        {"start": 2371.597, "end": 2410.0, "topic": "L'assistente chiede 200 dollari per la spesa",
         "vector_description": "assistente 200 dollari spesa supermercato figlio mantenimento Sauce Walka intervista Adam22",
         "summary": "Nell'intervista, Bambi racconta che l'assistente di Sauce le chiedeva 200 dollari per la spesa del figlio mentre lui era in carcere."},
        {"start": 2410.0, "end": 2440.0, "topic": "«Drake paga le bollette dei miei figli»: il flex imbarazzante",
         "vector_description": "Drake paga bollette figli flex Albert imbarazzo mantenimento intervista Sauce Walka",
         "summary": "Akademiks legge il messaggio in cui Sauce scrive «Drake paga le bollette dei miei figli» e lo definisce un flex imbarazzante: un altro uomo mantiene la sua famiglia."},
        {"start": 2475.0, "end": 2530.0, "topic": "«Non l'ho mai visto mettere le mani su nessuno tranne me»",
         "vector_description": "violenza domestica mani addosso testimonianza Bambi rissa mob boss paura intervista",
         "summary": "Bambi dice di non aver mai visto Sauce aggredire altri uomini, ma di aver subito lei stessa le sue mani: «l'ho sentito parlare di violenza, ma non l'ho mai visto»."},
        {"start": 2545.0, "end": 2600.0, "topic": "L'artista con la S550 che non può pagare la benzina",
         "vector_description": "Mercedes S550 artista Sauce Walka benzina povertà apparenza regalo contratto sfruttamento",
         "summary": "Il racconto dell'artista a cui Sauce comprò una Mercedes S550 ma che era così al verde da dover chiedere 20 dollari per la benzina."},
        {"start": 2735.0, "end": 2782.0, "topic": "«Vorrei co-parentare, ma è impossibile»",
         "vector_description": "co-parenting figlio padre carcere fiducia Bambi sex worker vita privata intervista TikTok",
         "summary": "Bambi dice che vorrebbe co-parentare e far conoscere il padre al figlio, ma non si fida di ciò che accade a casa sua; rivendica di essere una sex worker solo sul lavoro."},
        {"start": 2880.0, "end": 2925.0, "topic": "Il figlio di un anno portato allo strip club Splash House",
         "vector_description": "figlio anno Splash House strip club bambino Sauce Walka blunts notte pericolo genitorialità",
         "summary": "La testimonianza più dura: Sauce avrebbe portato il figlio di un anno allo strip club Splash House e lo avrebbe esposto a notti insonni e fumo."},
        {"start": 2925.0, "end": 2954.0, "topic": "«Guarda i red flag»: il consiglio finale",
         "vector_description": "red flag istinto relazioni violente consiglio donne vittime grooming prevenzione",
         "summary": "Il consiglio di Bambi alle ragazze che incontrano uomini come Sauce: non ignorare i red flag e fidarsi dell'istinto, perché si sente quando qualcuno non è genuino."},
    ],
    "hook_clips": [
        {"start": 42.58, "end": 56.0, "topic": "«Avevo 19 anni e lui frequentava un'altra»",
         "vector_description": "19 anni relazione grooming Sauce Walka Bambi Houston",
         "summary": "L'apertura dello story time di Bambi."},
        {"start": 152.012, "end": 164.0, "topic": "«Stanno facendo il training per i feds»",
         "vector_description": "training feds denuncia collaborazione Bambi testimonianza",
         "summary": "La battuta di Akademiks: le donne di Sauce sembrano addestrarsi per i federali."},
        {"start": 467.335, "end": 480.0, "topic": "«Drake, devi sapere quando hai vinto»",
         "vector_description": "Drake vittoria Sauce carcere avvertimento",
         "summary": "Il messaggio diretto a Drake dopo la vittoria sul rapper in carcere."},
        {"start": 623.318, "end": 636.0, "topic": "«The show must go on»",
         "vector_description": "the show must go on arresto Instagram caption",
         "summary": "La didascalia che, per Akademiks, smonta l'immagine della donna innamorata."},
        {"start": 2418.817, "end": 2431.0, "topic": "«Drake paga le bollette dei miei figli»",
         "vector_description": "Drake bollette figli flex imbarazzo mantenimento",
         "summary": "Il messaggio che imbarazza Sauce più di tutto il resto."},
        {"start": 2888.823, "end": 2900.0, "topic": "«Mio figlio allo Splash House»",
         "vector_description": "figlio Splash House strip club bambino",
         "summary": "La frase che riassume la denuncia sulla genitorialità."},
    ],
    "microclips": [
        {"start": 131.492, "end": 140.0, "topic": "«Non riesco a smettere di pensare a te»",
         "vector_description": "DM ritorno single Houston Bambi",
         "summary": "Il messaggio con cui Sauce riapre la relazione sei mesi dopo."},
        {"start": 199.452, "end": 208.0, "topic": "«Si mostra per quello che ha guadagnato»",
         "vector_description": "guadagni vendita immagine OnlyFans",
         "summary": "Il commento di Akademiks sul corpo e sui guadagni di Bambi."},
        {"start": 299.394, "end": 308.0, "topic": "Drake in club con la baby mama",
         "vector_description": "Drake club Bambi incontro",
         "summary": "L'avvistamento che ha cambiato la narrazione."},
        {"start": 371.215, "end": 378.0, "topic": "Teenage Fever",
         "vector_description": "Teenage Fever Drake musica Instagram",
         "summary": "La canzone scelta da Bambi dopo l'incontro con Drake."},
        {"start": 623.318, "end": 631.0, "topic": "The show must go on",
         "vector_description": "show must go on caption arresto",
         "summary": "La didascalia postata dopo l'arresto di Sauce."},
        {"start": 2377.857, "end": 2385.0, "topic": "200 dollari per la spesa",
         "vector_description": "200 dollari spesa assistente figlio",
         "summary": "La richiesta di soldi per il supermercato durante l'assenza di Sauce."},
        {"start": 2418.817, "end": 2426.0, "topic": "Drake paga le bollette",
         "vector_description": "Drake bollette figli flex",
         "summary": "Il messaggio usato come prova dell'imbarazzo."},
        {"start": 2557.138, "end": 2565.0, "topic": "S550 senza benzina",
         "vector_description": "Mercedes S550 benzina artista povertà",
         "summary": "Il regalo costoso che nasconde la povertà dell'artista."},
        {"start": 2934.783, "end": 2943.0, "topic": "Guarda i red flag",
         "vector_description": "red flag istinto relazioni",
         "summary": "Il consiglio finale alle vittime di uomini come Sauce."},
    ],
})

for v in videos:
    for tier in ("clips", "hook_clips", "microclips"):
        for i, c in enumerate(v[tier], 1):
            c["clip_id"] = i
            c["start"] = mmss(c["start"])
            c["end"] = mmss(c["end"])
            v[tier][i - 1] = {k: c[k] for k in ("clip_id", "start", "end", "topic", "vector_description", "summary")}


def sec(t):
    m, s = t.split(":")
    return int(m) * 60 + int(s)


for v in videos:
    for tier, limit in (("clips", 60), ("hook_clips", 15), ("microclips", 20)):
        prev = -1
        for c in v[tier]:
            d = sec(c["end"]) - sec(c["start"])
            assert d > 0 and d <= limit, (v["title"], tier, c, d)
            # Rounded MM:SS may overlap by at most 1s; that is an editorial
            # continuity choice, not a duplicate range.
            assert sec(c["start"]) >= prev - 1, ("overlap", v["title"], tier, c)
            prev = sec(c["end"])

with open(os.path.join(OUTDIR, "clips_analysis.json"), "w") as fh:
    fh.write(json.dumps({"videos": videos}, ensure_ascii=False, indent=2) + "\n")
for v in videos:
    vid = v["video_url"].split("v=")[1]
    with open(os.path.join(OUTDIR, f"{vid}.json"), "w") as fh:
        fh.write(json.dumps(v, ensure_ascii=False, indent=2) + "\n")

print("OK")
for v in videos:
    print(v["title"][:48], "clips=%d hooks=%d micro=%d" % (len(v["clips"]), len(v["hook_clips"]), len(v["microclips"])))
