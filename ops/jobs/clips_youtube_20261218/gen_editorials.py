#!/usr/bin/env python3
"""Genera gli editoriali del batch 2026-12-18 (finestre scelte a mano dai trascritti)."""
import json, pathlib, re, unicodedata

HERE = pathlib.Path(__file__).resolve().parent
SOURCES = json.loads((HERE / "sources.json").read_text())
PREFIX = "20261218-clips-"

STOP = set("""a ad al alla alle allo anche avere aveva avevano che chi ci con come cosa da dal dalla dalle dallo dei del della delle dello di dove essere era erano gli ha hanno i il in io la le lei lo loro ma me mi ne nei nel nella nelle nello no noi non o od ogni per perche piu quale quali quando quello questa questo se sei si sia siamo siete sono su sul sulla sulle suo sua tra fra tu un una uno vi voi e ed ai pero quindi allora ecco direi dice detto fatto fare fa stato stata stati state viene vengono cioe beh""".split())

def mmss(sec):
    t=int(round(sec)); return f"{t//60:02d}:{t%60:02d}"

def parse(ts):
    p=[int(x) for x in ts.split(":")]
    return p[0]*60+p[1]

def norm(s):
    s=unicodedata.normalize("NFKD", s.lower())
    return "".join(c for c in s if not unicodedata.combining(c))

def load_cues(group, vid):
    d=json.loads((HERE/f"transcripts/{group}/{vid}.json").read_text())
    return d["cues"]

def window_text(cues, start_s, end_s):
    parts=[]
    for c in cues:
        cs, ce = c["start_ms"]/1000.0, c["end_ms"]/1000.0
        if ce > start_s and cs < end_s:
            parts.append(c["text"].strip())
    txt=" ".join(parts)
    txt=re.sub(r"\s+"," ",txt).strip()
    return txt

def keywords(text, n=10):
    words=re.findall(r"[A-Za-zÀ-ÿ0-9]{4,}", text)
    out=[]
    for w in words:
        lw=norm(w)
        if lw in STOP or lw.isdigit(): continue
        if lw not in [norm(x) for x in out]:
            out.append(w.lower())
        if len(out)>=n: break
    return out

# Spec: (kind, start, end, topic, speakers)
SPECS = {
"dJbNyMmWZFQ": {
 "group":"corona",
 "clips":[
  ("00:28","00:41","Già 160 milioni per una diffamazione da Mediaset lasciano perplessi",["Avv. Chiesa"]),
  ("00:51","01:04","Atto di citazione di Raul Bova: chiede 300 milioni di euro",["Avv. Chiesa"]),
  ("01:04","01:18","Non 300.000 euro, 300 milioni: ho riletto l'atto più di una volta",["Avv. Chiesa"]),
  ("01:47","01:59","300 milioni per una diffamazione è veramente fuori dal mondo",["Avv. Chiesa"]),
  ("02:42","02:56","Un milione e mezzo per una vita e 300 milioni a Raul Bova",["Avv. Chiesa"]),
 ],
 "hooks":[
  ("01:58","02:10","Quando difendi succedono cose strane: il sole sorge all'incontrario",["Avv. Chiesa"]),
  ("02:20","02:33","Fabrizio non si intimidisce con uno squadrone di marescialli",["Avv. Chiesa"]),
 ],
 "micro":[
  ("01:26","01:37","300 milioni non te li riconoscono nemmeno in America",["Avv. Chiesa"]),
  ("00:16","00:28","160 milioni per diffamazione, non per avere rapinato qualcuno",["Avv. Chiesa"]),
 ],
},
"wqsUAewUeVE": {
 "group":"milano",
 "clips":[
  ("00:03","00:16","16enne morto in un parco a Milano per mano di un ventunenne",["Dario Orgoglio Italiano"]),
  ("01:16","01:29","La lettera del professor Buonomo: è lecito dire che non era un bravo ragazzo?",["Dario Orgoglio Italiano"]),
  ("01:53","02:07","In fondo ha ragione il professore: dire le cose come stanno",["Dario Orgoglio Italiano"]),
  ("02:17","02:30","Riccardo Argentin non era un bravo ragazzo, frequentava lo spaccio",["Dario Orgoglio Italiano"]),
  ("03:02","03:15","Com'è possibile non conoscere i contatti del proprio figlio?",["Dario Orgoglio Italiano"]),
  ("04:48","05:02","Il buonismo non porta da nessuna parte, deve essere di monito",["Dario Orgoglio Italiano"]),
 ],
 "hooks":[
  ("01:29","01:42","Siamo abituati a dipingere solo le parti positive quando ci sono tragedie",["Dario Orgoglio Italiano"]),
  ("05:02","05:15","Certo che non meritava quella fine, ma è corso incontro a questa fine",["Dario Orgoglio Italiano"]),
 ],
 "micro":[
  ("03:48","04:01","In tantissime famiglie non c'è cura dei propri figli, totale disinteresse",["Dario Orgoglio Italiano"]),
  ("04:26","04:37","Probabilmente non è successo e si è arrivati a questo drammatico epilogo",["Dario Orgoglio Italiano"]),
 ],
},
"72jOi7zcPkc": {
 "group":"garlasco",
 "clips":[
  ("00:02","00:14","Garlasco e la revisione di Stasi: vuoi credere che tutto sia già deciso?",["Il Commissario Spina"]),
  ("00:26","00:39","L'ammissibilità a marzo 2027, dopo l'udienza preliminare per Sempio",["Il Commissario Spina"]),
  ("00:50","01:02","Stanno litigando con le agende: un corto circuito giudiziario",["Il Commissario Spina"]),
  ("01:10","01:23","La stampa traduce le parole della procuratrice Nanni a proprio piacimento",["Il Commissario Spina"]),
  ("02:19","02:33","Stasi ha diritto a una giustizia seria e a una stampa seria",["Il Commissario Spina"]),
  ("03:11","03:24","L'impronta sul pigiama di Chiara Poggi è di una donna",["Il Commissario Spina"]),
  ("04:20","04:33","La dottoressa Nanni: cinque nuovi elementi da controllare",["Il Commissario Spina"]),
  ("05:40","05:54","La difesa di Stasi ha acquisito la testimonianza del perito Testi",["Il Commissario Spina"]),
 ],
 "hooks":[
  ("03:34","03:48","Come si fa a gioire per un risultato che non è per niente definitivo?",["Il Commissario Spina"]),
  ("04:54","05:07","Secondo noi è necessario il giudizio di revisione",["Il Commissario Spina"]),
 ],
 "micro":[
  ("07:57","08:09","Ho la sensazione che ci stiano prendendo per il culo anche questa volta",["Il Commissario Spina"]),
  ("08:19","08:33","I professionisti seri invitano alla calma e alla riflessione",["Il Commissario Spina"]),
 ],
},
"wvZDvSjDNrg": {
 "group":"barbieri",
 "clips":[
  ("00:52","01:06","L'auto dei rapinatori aveva la targa clonata: ci sono molti dubbi",["Il Commissario Spina"]),
  ("01:24","01:38","O c'è una talpa o un commando in attesa da ore che lei apra la finestra",["Il Commissario Spina"]),
  ("01:39","01:53","L'assenza di shock: strano riuscire a parlare così poco dopo",["Il Commissario Spina"]),
  ("03:01","03:15","Cosa si può raccontare: il sorriso e il gesto di sistemare gli occhiali",["Il Commissario Spina"]),
  ("06:16","06:30","Chi ha voglia di spiegare: chi ha subito il trauma o chi lo racconta?",["Il Commissario Spina"]),
  ("07:03","07:17","La linguetta di gusto: cosa c'è di gustoso in questo racconto?",["Il Commissario Spina"]),
 ],
 "hooks":[
  ("01:07","01:21","Prima anticipo alcune incongruenze che fanno riflettere",["Il Commissario Spina"]),
  ("07:50","08:04","Il corpo non va d'accordo con quello che dice",["Il Commissario Spina"]),
 ],
 "micro":[
  ("02:38","02:52","Molte persone si stanno ponendo dei dubbi su questo evento",["Il Commissario Spina"]),
  ("08:06","08:20","Mentiamo continuamente a noi stessi e agli altri",["Il Commissario Spina"]),
 ],
},
"WdAJsGf8fOg": {
 "group":"barbieri",
 "clips":[
  ("00:02","00:16","Ho intervistato Maria Sole Barbieri, vittima della rapina in villa",["Hoara Borselli","Maria Sole Barbieri"]),
  ("00:36","00:50","Cinque uomini in villa, la babysitter nasconde il figlio e chiama i soccorsi",["Hoara Borselli"]),
  ("01:26","01:40","Ti sei cercata la rapina: l'odio social e le accuse di averla costruita",["Hoara Borselli"]),
  ("02:47","03:01","Rea di aver detto di avere 100.000 euro in contanti in casa",["Maria Sole Barbieri"]),
  ("03:51","04:05","Se sono riuscite a scriverti te lo meriti, perché ostenta",["Maria Sole Barbieri"]),
  ("06:17","06:31","Due mesi che ci seguono: non sono arrivati dai social",["Maria Sole Barbieri"]),
  ("07:38","07:52","Il classico basista: in casa è entrato qualcuno che sapeva",["Maria Sole Barbieri"]),
  ("13:33","13:47","Togliete i figli, è psicopatica: la gente non capisce lo shock",["Maria Sole Barbieri"]),
  ("15:57","16:11","Il marito tumefatto in azienda è un grande, la donna che reagisce è matta",["Maria Sole Barbieri"]),
  ("22:03","22:17","La tennista professionista mi ha insegnato a resettare dopo la sconfitta",["Maria Sole Barbieri"]),
  ("24:45","24:59","Vorrei rassicurare: la rapina è accaduta realmente",["Maria Sole Barbieri"]),
  ("26:07","26:21","Il gioiello a cui tenevo tanto: la collana regalata alla nascita di mia figlia",["Maria Sole Barbieri"]),
 ],
 "hooks":[
  ("01:09","01:23","L'odio social: fino a mettere in dubbio la veridicità della rapina",["Hoara Borselli"]),
  ("23:07","23:21","La donna che non ce la fa da sola, quella che piange e che frigna",["Maria Sole Barbieri"]),
 ],
 "micro":[
  ("16:14","16:28","La fissa per i follower: i social stanno imbruttendo le persone",["Maria Sole Barbieri"]),
  ("25:19","25:33","La rapina è reale: sono stati i carabinieri a chiamare i giornalisti",["Maria Sole Barbieri"]),
 ],
},
"TAs-BQqK75s": {
 "group":"yara",
 "clips":[
  ("00:34","00:48","Bossetti va a lavorare: mi sono commosso quando ha detto mi tremavano le gambe",["Taormina"]),
  ("02:45","02:59","Bossetti ha sempre chiesto la perizia sul DNA per uscire da innocente",["Claudio Salvagni"]),
  ("04:35","04:49","La Costituzione ci impone di credere nella possibilità del reinserimento",["Pietro Leone"]),
  ("11:28","11:42","C'è il suo DNA: il bias cognitivo del processo moderno",["Claudio Salvagni"]),
  ("12:16","12:30","La traccia 31G20 non proviene dagli slip di Yara",["Claudio Salvagni"]),
  ("17:05","17:19","Il reperto 31G20 fotografato dopo l'esame elettroforetico",["Claudio Salvagni"]),
  ("17:20","17:34","È come avere i risultati del sangue prima di aver fatto il prelievo",["Claudio Salvagni"]),
  ("23:56","24:10","Cinque positività al liquido seminale omesse nelle relazioni",["Claudio Salvagni"]),
  ("24:30","24:44","Sotto un margine ungueale un reperto pilifero attaccato all'unghia",["Claudio Salvagni"]),
  ("32:08","32:22","Il DNA magicamente riapparso e distrutto due giorni dopo l'autorizzazione",["Claudio Salvagni"]),
  ("36:10","36:24","Possibile che la palestra di Yara non sia stata sequestrata?",["Claudio Salvagni"]),
  ("37:32","37:46","Yara non è uscita con le sue gambe dal centro sportivo",["Claudio Salvagni"]),
  ("39:33","39:47","Quante perizie sono state fatte sul caso? Zero",["Giuseppe Galassi"]),
 ],
 "hooks":[
  ("11:11","11:25","Nel caso Bossetti abbiamo sentito ripetere mille volte: c'è il suo DNA",["Claudio Salvagni"]),
  ("31:51","32:05","Un intero processo convinti che il DNA da analizzare non ci fosse più",["Claudio Salvagni"]),
 ],
 "micro":[
  ("08:28","08:42","L'opinione pubblica è forcaiola: dieci anni sono sempre pochi",["Steccanella"]),
  ("20:40","20:54","Se lo slip è stato fotografato dopo, da dove arriva il DNA?",["Claudio Salvagni"]),
 ],
},
}

def build(vid, cfg):
    group=cfg["group"]
    src=SOURCES[group]
    idx=src["urls"].index(f"https://www.youtube.com/watch?v={vid}")
    cues=load_cues(group,vid)
    ed={
      "group":group,
      "video_url":f"https://www.youtube.com/watch?v={vid}",
      "title":src["titles"][idx],
      "channel":src["channels"][idx],
      "celebrity":src["celebrity"],
      "editorial_topics":src.get("editorial_topics",[]),
      "speakers":[],
      "mentioned_people":src.get("appearances",[]),
      "folder_id":src["folder_id"],
      "subfolder_name":f"{PREFIX}{vid}",
      "max_clip":src.get("max_clip",14),
    }
    for kind, idkey in (("clips","clip_id"),("hooks","hook_id"),("micro","micro_id")):
        items=[]
        for i,(st,en,topic,speakers) in enumerate(cfg[kind],1):
            s,e=parse(st),parse(en)
            dur=e-s
            if dur<4 or dur>14:
                raise SystemExit(f"{vid} {kind} {st}-{en}: durata {dur}s fuori [4,14]")
            txt=window_text(cues,s,e)
            kw=keywords(topic+" "+txt,12)
            base=[w.lower() for w in re.findall(r"[A-Za-zÀ-ÿ0-9]{3,}", " ".join(src.get("editorial_topics",[])))]
            vec=" ".join(dict.fromkeys(kw+base))
            items.append({idkey:i,"start":mmss(s),"end":mmss(e),"topic":topic,
                          "vector_description":vec,"summary":txt[:600],"speakers":speakers})
        ed[kind]=items
    return ed

def main():
    out=HERE/"editorial"; out.mkdir(exist_ok=True)
    for vid,cfg in SPECS.items():
        ed=build(vid,cfg)
        p=out/f"{cfg['group']}-{vid}.json"
        p.write_text(json.dumps(ed,ensure_ascii=False,indent=1)+"\n")
        print(vid,cfg['group'],len(ed['clips']),len(ed['hooks']),len(ed['micro']))

if __name__=="__main__":
    main()
