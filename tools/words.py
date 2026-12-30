#!/usr/bin/env python3
"""Makes lang.json: Paradise's own words (words.txt) and Tequila's translations of its settings (GPL).
Usage: words.py <folder launcher/src/locales of Tequila's source>"""
import json,re,sys,os,glob
here=os.path.dirname(os.path.abspath(__file__)); root=os.path.dirname(here)
rows=[l.rstrip('\n').split('|') for l in open(here+'/words.txt',encoding='utf8') if l.strip()]
en=rows[0][1:]
for r in rows: assert len(r)==len(rows[0]),(r[0],len(r),len(rows[0]))
out={r[0]:dict(zip(en,r[1:])) for r in rows[1:]}
texts=set()
for s in json.load(open(root+'/schema.json',encoding='utf8'))['settings']: texts|={s['label'],s['about']}
for f in glob.glob(root+'/*.go')+glob.glob(root+'/ui/*.js'):
    texts|=set(m.replace("\\'","'") for m in re.findall(r"'((?:[^'\\\n]|\\.){2,300})'",open(f,encoding='utf8').read())) if f.endswith('.js') else set(re.findall(r'"((?:[^"\\\n]|\\.){2,300})"',open(f,encoding='utf8').read()))
def load(p):
    if not os.path.exists(p): return {}
    return {json.loads('"'+a+'"'):json.loads('"'+b+'"') for a,b in re.findall(r'^\s*"((?:[^"\\]|\\.)*)":\s*"((?:[^"\\]|\\.)*)",?$',open(p,encoding='utf8').read(),re.M)}
for mine,theirs in dict(es='es',fr='fr',de='de',it='it',pt='pt-BR',pl='pl',tr='tr',ru='ru',zh='zh-CN',zt='zh-TW',ar='ar',ja='ja',ko='ko',vi='vi').items():
    d=load(f'{sys.argv[1]}/{theirs}.ts'); d.update(load(f'{sys.argv[1]}/tequila/{theirs}.ts'))
    for t in texts:
        v=d.get(t)
        if v and v!=t and t not in out[mine] and not re.search('vodka',v,re.I): out[mine][t]=v
json.dump(out,open(root+'/lang.json','w',encoding='utf8'),ensure_ascii=False,separators=(',',':'),sort_keys=True)
print({k:len(v) for k,v in out.items()})
