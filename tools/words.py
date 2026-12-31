#!/usr/bin/env python3
"""Makes lang.json: Paradise's own words (words.txt) and Tequila's translations of its settings (GPL).
Usage: words.py <folder launcher/src/locales of Tequila's source>"""
import json,re,sys,os,glob
here=os.path.dirname(os.path.abspath(__file__)); root=os.path.dirname(here)
out={}
for name in ('words.txt','words2.txt','words3.txt','words4.txt'): # one language a line, one text a column
    rows=[l.rstrip('\n').split('|') for l in open(here+'/'+name,encoding='utf8') if l.strip()]
    en=rows[0][1:]
    for r in rows: assert len(r)==len(rows[0]),(name,r[0],len(r),len(rows[0]))
    for r in rows[1:]: out.setdefault(r[0],{}).update(zip(en,r[1:]))
# texts of Paradise that say the same as one of Tequila's: mine|theirs
same=dict(l.rstrip('\n').split('|',1) for l in open(here+'/same.txt',encoding='utf8') if l.strip())
texts=set()
for s in json.load(open(root+'/schema.json',encoding='utf8'))['settings']: texts|={s['label'],s['about']}
for f in glob.glob(root+'/*.go')+glob.glob(root+'/ui/*.js'):
    texts|=set(m.replace("\\'","'") for m in re.findall(r"'((?:[^'\\\n]|\\.){2,300})'",open(f,encoding='utf8').read())) if f.endswith('.js') else set(re.findall(r'"((?:[^"\\\n]|\\.){2,300})"',open(f,encoding='utf8').read()))
def load(p):
    if not os.path.exists(p): return {}
    return {json.loads('"'+a+'"'):json.loads('"'+b+'"') for a,b in re.findall(r'^\s*"((?:[^"\\]|\\.)*)":\s*"((?:[^"\\]|\\.)*)",?$',open(p,encoding='utf8').read(),re.M)}
for mine,theirs in dict(es='es',fr='fr',de='de',it='it',pt='pt-BR',pl='pl',tr='tr',ru='ru',zh='zh-CN',zt='zh-TW',ar='ar',ja='ja',ko='ko',vi='vi').items():
    d=load(f'{sys.argv[1]}/{theirs}.ts'); d.update(load(f'{sys.argv[1]}/tequila/{theirs}.ts'))
    for t in texts|set(same):
        v=d.get(same.get(t,t))
        if v and '{' not in v and (v!=t or t in same) and t not in out[mine] and not re.search('vodka',v,re.I): out[mine][t]=v
# European Portuguese: Tequila's own words for it, and Paradise's Brazilian ones for the rest.
pp=dict(out['pt']); d=load(f'{sys.argv[1]}/pt-PT.ts'); d.update(load(f'{sys.argv[1]}/tequila/pt-PT.ts'))
for t in texts|set(same):
    v=d.get(same.get(t,t))
    if v and '{' not in v and not re.search('vodka',v,re.I): pp[t]=v
out['pp']=pp
json.dump(out,open(root+'/lang.json','w',encoding='utf8'),ensure_ascii=False,separators=(',',':'),sort_keys=True)
print({k:len(v) for k,v in out.items()})
