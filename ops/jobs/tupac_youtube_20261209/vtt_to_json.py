#!/usr/bin/env python3
import json, re, sys, glob, os

TS = re.compile(r'(\d{1,2}):(\d{2}):(\d{2})[.,](\d{3})\s*-->\s*(\d{1,2}):(\d{2}):(\d{2})[.,](\d{3})')
TAG = re.compile(r'<[^>]+>')

def ms(h,m,s,f): return ((int(h)*60+int(m))*60+int(s))*1000+int(f)

def parse_vtt(path):
    raw = open(path, encoding='utf-8', errors='ignore').read().replace('\r\n','\n')
    blocks = re.split(r'\n\s*\n', raw)
    cues=[]
    for b in blocks:
        lines=[l for l in b.split('\n') if l.strip()]
        if not lines: continue
        ti=None
        for i,l in enumerate(lines):
            m=TS.search(l)
            if m:
                ti=i; start=ms(*m.groups()[:4]); end=ms(*m.groups()[4:]); break
        if ti is None: continue
        text=' '.join(TAG.sub('',l).strip() for l in lines[ti+1:]).strip()
        text=re.sub(r'\s+',' ',text)
        if not text: continue
        cues.append({'start_ms':start,'end_ms':end,'text':text})
    # merge consecutive identical and trim rolling overlap in display text
    merged=[]
    for c in cues:
        if merged and c['text']==merged[-1]['text']:
            merged[-1]['end_ms']=max(merged[-1]['end_ms'],c['end_ms']); continue
        merged.append(c)
    return merged

def dedup_text(cues):
    acc=[]
    for c in cues:
        w=c['text'].split()
        n=min(len(w),len(acc),90)
        hit=0
        for L in range(n,0,-1):
            if acc[-L:]==w[:L]:
                hit=L; break
        acc.extend(w[hit:])
    return ' '.join(acc)

def fmt(ms):
    s=ms//1000; h,s=divmod(s,3600); m,s=divmod(s,60)
    return f'{h:02d}:{m:02d}:{s:02d}'

def main():
    for path in sorted(glob.glob('vtt/*.en.vtt')):
        vid=os.path.basename(path).split('.')[0]
        cues=parse_vtt(path)
        text=dedup_text(cues)
        out={'ok':True,'video_id':vid,'language':'en','source_language':'en',
             'source_type':'youtube_auto_caption','is_original':True,'provider':'yt-dlp',
             'text':text,'cues':cues,'cue_count':len(cues)}
        json.dump(out,open(f'transcripts/{vid}.json','w',encoding='utf-8'),ensure_ascii=False,indent=1)
        with open(f'text/{vid}.txt','w',encoding='utf-8') as f:
            for c in cues:
                f.write(f"[{fmt(c['start_ms'])}-{fmt(c['end_ms'])}] {c['text']}\n")
        print(vid,'cues=',len(cues),'dur=',fmt(cues[-1]['end_ms']) if cues else '0','chars=',len(text))
    # endpoint transcripts -> text
    for path in sorted(glob.glob('transcripts/*.json')):
        vid=os.path.basename(path).split('.')[0]
        if os.path.exists(f'text/{vid}.txt'): continue
        d=json.load(open(path))
        cues=d.get('cues') or []
        with open(f'text/{vid}.txt','w',encoding='utf-8') as f:
            for c in cues:
                f.write(f"[{fmt(c['start_ms'])}-{fmt(c['end_ms'])}] {c['text']}\n")
        print(vid,'endpoint cues=',len(cues),'dur=',fmt(cues[-1]['end_ms']) if cues else '0','chars=',len(d.get('text') or ''))

if __name__=='__main__': main()
