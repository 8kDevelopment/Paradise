# Bakes the letters each language needs into small sheets. Arabic and Persian are shaped and reordered here.
import json,math,re,unicodedata
from PIL import Image,ImageDraw,ImageFont
from fontTools.ttLib import TTFont
I='/usr/share/fonts/opentype/inter/Inter-%s.otf'
CJK='/usr/share/fonts/opentype/noto/NotoSansCJK-%s.ttc';TH='/usr/share/fonts/opentype/tlwg/Loma%s.otf';DV='/usr/share/fonts/truetype/dejavu/DejaVuSans%s.ttf'
# The lettering of Paradise Core: Archivo, cut to the widths and weights its launcher uses (fonts/, OFL).
styles={'title':(25,'ExtraBold'),'tab':(17,'ExtraBoldItalic'),'tabs':(13.5,'ExtraBoldItalic'),'play':(20,'ExtraBoldItalic'),'h1':(22,'ExtraBold'),'head':(16.5,'Bold'),'btn':(15.5,'SemiBold'),'bold':(15,'SemiBold'),'body':(15,'Medium'),'small':(13,'Regular'),'preset':(18.5,'ExtraBoldItalic'),'tiny':(10.5,'Bold')}
FILE={'tabs':'tab','preset':'play','h1':'head','tiny':'btn','small':'body','body':'text'};LEAN=('title','tab','tabs','play','preset')
rows=[l.rstrip('\n').split('|') for l in open('strings.txt',encoding='utf8')]
forms={}
for c in list(range(0xFB50,0xFDFF))+list(range(0xFE70,0xFEFD)):
    d=unicodedata.decomposition(chr(c)).split()
    if len(d)>=2 and d[0] in('<initial>','<medial>','<final>','<isolated>'):
        forms.setdefault((''.join(chr(int(x,16)) for x in d[1:]),d[0][1:-1]),chr(c))
def joins(c,side):  # side 'n': joins to the next letter
    return ((c,'initial') if side=='n' else (c,'final')) in forms
def shape(s):
    out=[];n=len(s);i=0
    while i<n:
        c=s[i]
        if c=='\u200c': i+=1;continue
        p=i>0 and joins(s[i-1],'n') and joins(c,'p')
        if c=='ل' and i+1<n and s[i+1] in 'اأإآ':
            out.append(forms[(s[i:i+2],'final' if p else 'isolated')]);i+=2;continue
        x=i+1<n and joins(c,'n') and joins(s[i+1],'p')
        f=('medial' if x else 'final') if p else ('initial' if x else 'isolated')
        out.append(forms.get((c,f),c));i+=1
    return ''.join(out)
def visual(s):
    runs=re.findall(r'\.?[A-Za-z0-9]+(?: [A-Za-z0-9]+)*|[^A-Za-z0-9]',shape(s))
    return ''.join(reversed(runs))
MARK=re.compile('[\u0e31\u0e34-\u0e3a\u0e47-\u0e4e]')
def clusters(s):
    r=[]
    for c in s:
        if MARK.match(c) and r: r[-1]+=c
        else: r.append(c)
    return r
for r in rows:
    if r[0] in('ar','fa'): r[1:]=[visual(x) for x in r[1:]]
json.dump([{'id':r[0],'name':r[1],'s':r[2:]} for r in rows],open('assets/lang.json','w',encoding='utf8'),ensure_ascii=False,separators=(',',':'))
group=lambda i:{'zh':'zh','zt':'zt','th':'th','ar':'ar','fa':'ar'}.get(i,'base')
need={g:{} for g in('base','zh','zt','th','ar')}
def add(g,s,src):
    for c in clusters(s): need[g].setdefault(c,src)
for c in range(32,127): add('base',chr(c),'base')
add('base','…·’–×'+''.join(chr(c) for c in range(0xC0,0x180))+''.join(chr(c) for c in range(0x410,0x450))+'ЁёІіЇїЄєҐґ«»','base')
for r in rows:
    add('base',r[1],group(r[0]))
    for s in r[2:]: add(group(r[0]),s,group(r[0]))
for g in need:
    if g!='base':
        for c in need['base']:
            if need['base'][c]=='base': need[g].pop(c,None)
cm={}
def font(style,src,z):
    b=style not in('body','small')
    if src in('zh','zt'): return ImageFont.truetype(CJK%('Medium' if b else 'Regular'),z,index=2 if src=='zh' else 3)
    if src=='th': return ImageFont.truetype(TH%('-Bold' if b else ''),z*1.05)
    if src=='ar': return ImageFont.truetype(DV%('-Bold' if b else ''),z*.95)
    if src=='inter': return ImageFont.truetype(I%styles[style][1],z*.97)
    return ImageFont.truetype(f'fonts/{FILE.get(style,style)}.ttf',z)
def has(p,c):
    if p not in cm: cm[p]=TTFont(p).getBestCmap()
    return all(ord(x) in cm[p] for x in c)
for s in('1','1.25','1.5','2'):
    f=float(s)
    for g,chars in need.items():
        W=1024;atlas=Image.new('L',(W,24000));d=ImageDraw.Draw(atlas);x=y=0;meta={}
        for n,(z,_) in styles.items():
            if n=='title' and g!='base': continue
            main=font(n,'base',z*f);a,de=main.getmetrics();line=a+de+2;pad=int(z*f*.45);h=line+2*pad
            # A text with a letter Archivo does not have is written in Inter as a whole (the sets named with ~).
            # The set named with ^ is drawn half a pixel to the right, for even spacing on small screens.
            edge=3+int(z*f*.4)*(n in LEAN) # room for what a slanted letter has left of its place
            half=[('^','base')] if s!='2' else []
            sets=[('','base')]+half if n=='title' else [('','base'),('~','inter')]+half if g=='base' else [('',g)]
            for mark,src in sets:
                gl={};x=0;first=font(n,src,z*f);others={};shift=.5 if mark=='^' else 0;path=f'fonts/{FILE.get(n,n)}.ttf'
                lean=n in LEAN and g!='base'
                for c,origin in chars.items():
                    ft=first
                    if src=='base' and not has(path,c): continue
                    if src=='inter' and not has(I%styles[n][1],c): # a language's own name in the list
                        if origin=='base': continue
                        ft=others.setdefault(origin,font(n,origin,z*f))
                    adv=ft.getlength(c)*(1.18 if c==' ' and src=='base' else 1);w=int(adv)+5+edge+int(z*f*.4)*(n in LEAN)
                    if x+w>W: x=0;y+=h
                    if lean:
                        t=Image.new('L',(w,h));ImageDraw.Draw(t).text((edge,pad+a),c,font=ft,fill=255,anchor='ls')
                        k=math.tan(math.radians(12));t=t.transform((w,h),Image.AFFINE,(1,k,-k*(pad+a),0,1,0),Image.BICUBIC);atlas.paste(t,(x,y))
                    else: d.text((x+edge+shift,y+pad+a),c,font=ft,fill=255,anchor='ls')
                    gl[c]=[x,y,w,round(adv,3)];x+=w
                y+=h;meta[n+mark]={'h':line,'asc':a,'pad':pad,'left':edge,'g':gl}
        assert y<24000;t='' if g=='base' else g+'_'
        atlas.crop((0,0,W,y)).save(f'assets/font_{t}{s}.png');json.dump(meta,open(f'assets/font_{t}{s}.json','w'),ensure_ascii=False,separators=(',',':'))
