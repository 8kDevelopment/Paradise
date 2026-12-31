#!/usr/bin/env python3
"""Takes over a new Tequila: schema.json (its settings) and known.json (its files with their SHA-256).
Usage: tequila.py <folder of Tequila's source> <tequila-win64.zip>. Needs rustc, because the settings come out of Tequila's own code."""
import sys,os,re,json,hashlib,zipfile,subprocess,tempfile
here=os.path.dirname(os.path.abspath(__file__)); root=os.path.dirname(here); src=os.path.abspath(sys.argv[1]); zp=sys.argv[2]
t=open(src+'/launcher/src-tauri/src/settings.rs',encoding='utf8').read()
a=t.index('#[allow(dead_code)]\n#[path'); b=t.index('];',t.index('const PS5_PRO_RT:'))+3
body=t[a:b].replace('../../../crates/larp-game/src/settings.rs',src+'/crates/larp-game/src/settings.rs')
main=r'''
fn q(s:&str)->String{let mut o=String::from("\"");for c in s.chars(){match c{'"'=>o.push_str("\\\""),'\\'=>o.push_str("\\\\"),'\n'=>o.push_str("\\n"),c=>o.push(c)}}o.push('"');o}
fn main(){let mut v=vec![];
for d in file_settings(){let w=SETTINGS.iter().find(|s|s.key==d.key);
let when=match w.map(|s|s.when){Some(title::When::Now)=>"now",Some(title::When::Reset)=>"reset",Some(title::When::Start(_))=>"start",None=>"native"};
let ch:Vec<String>=d.choices.iter().map(|c|q(c.text)).collect();
v.push(format!("{{\"key\":{},\"label\":{},\"about\":{},\"choices\":[{}],\"usual\":{},\"advanced\":{},\"launch\":{},\"native\":{},\"free\":{},\"when\":{},\"env\":{}}}",q(d.key),q(d.label),q(d.about),ch.join(","),q(d.default_detail.unwrap_or("")),d.page==Page::Untested,d.at_launch,w.is_none(),d.free.is_some(),q(when),q(w.and_then(|s|s.env).unwrap_or(""))));}
let p=|l:&[(&str,&str)]|l.iter().map(|(a,b)|format!("{}:{}",q(a),q(b))).collect::<Vec<_>>().join(",");
println!("{{\"settings\":[\n{}\n],\"ps5pro\":{{{}}},\"ps5prort\":{{{}}}}}",v.join(",\n"),p(PS5_PRO_PRESET),p(PS5_PRO_RT));}
'''
with tempfile.TemporaryDirectory() as d:
    open(d+'/m.rs','w',encoding='utf8').write('#![allow(warnings)]\nuse std::collections::*;\nuse std::path::Path;\n'+body+main)
    subprocess.run(['rustc','--edition','2024','-o',d+'/m',d+'/m.rs'],check=True)
    s=json.loads(subprocess.run([d+'/m'],check=True,capture_output=True).stdout)
for x in s['settings']:
    x['about']=x['about'].replace('vodka.exe','tequila.exe')
    if x['key']=='rain_fix': x['label'],x['about']='Rain fix','Default follows Weather fix. On or Off overrides it at once. Missions and cutscenes keep their own rain.'
f=lambda n,o:open(root+'/'+n,'w',encoding='utf8').write(o)
f('schema.json','{"settings":[\n'+',\n'.join(json.dumps(x,ensure_ascii=False) for x in s['settings'])+'\n],"ps5pro":'+json.dumps(s['ps5pro'])+',"ps5prort":'+json.dumps(s['ps5prort'])+'}\n')
z=zipfile.ZipFile(zp); names=[n for n in z.namelist() if not n.endswith('/')]
if all('/' in n for n in names) and len({n.split('/')[0] for n in names})==1: cut=len(names[0].split('/')[0])+1
else: cut=0
log=z.read([n for n in names if n[cut:]=='CHANGELOG.md'][0]).decode()
exe=z.read([n for n in names if n[cut:]=='tequila.exe'][0]); builds=re.findall(rb'[0-9a-f]{12}-20\d{12}',exe)
k={'Version':re.search(r'(?m)^## v(\S+)',log)[1],'Date':re.search(r'(?m)^## v\S+ \((\S+)\)',log)[1],'Build':max(set(builds),key=builds.count).decode(),'Zip':hashlib.sha256(open(zp,'rb').read()).hexdigest(),'Size':os.path.getsize(zp),
   'Files':{n[cut:]:hashlib.sha256(z.read(n)).hexdigest() for n in sorted(names)}}
old=[o for o in json.load(open(root+'/known.json',encoding='utf8')) if o['Version']!=k['Version']]
f('known.json',json.dumps([k]+old[:3],indent=0)+'\n') # the older ones tell an update which files belonged to them
print(k['Version'],k['Date'],k['Build'],k['Zip'],len(k['Files']),'files,',len(s['settings']),'settings')
