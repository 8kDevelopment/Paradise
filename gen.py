import json,struct
from PIL import Image,ImageDraw,ImageFont
P='/usr/share/fonts/truetype/google-fonts/Poppins-Bold.ttf';I='/usr/share/fonts/opentype/inter/Inter-%s.otf'
styles={'title':(P,44),'head':(P,19),'btn':(I%'SemiBold',16),'bold':(I%'SemiBold',15),'body':(I%'Regular',14),'small':(I%'Regular',12.5)}
chars=[chr(c) for c in range(32,127)]+['…','·','’','–']
for s in ('1','1.25','1.5','2'):
    f=float(s); W=1024; atlas=Image.new('L',(W,2000)); d=ImageDraw.Draw(atlas); x=y=0; meta={}
    for n,(p,z) in styles.items():
        ft=ImageFont.truetype(p,z*f); a,de=ft.getmetrics(); h=a+de+2; g={}
        if x: y+=ph; x=0
        for c in chars:
            adv=ft.getlength(c); w=int(adv)+8
            if x+w>W: x=0;y+=h
            d.text((x+3,y),c,font=ft,fill=255); g[str(ord(c))]=[x,y,w,adv]; x+=w
        ph=h; meta[n]={'h':h,'asc':a,'g':g}
    atlas.crop((0,0,W,y+ph)).save(f'assets/font_{s}.png'); json.dump(meta,open(f'assets/font_{s}.json','w'))
    Image.open(f'art_{s}.png').convert('RGB').crop((0,0,int(340*f),int(600*f))).save(f'assets/art_{s}.png')
ic=Image.open('icon.png').convert('RGBA'); sizes=[16,24,32,48,64,256]; imgs=[]
import io
for z in sizes:
    b=io.BytesIO(); ic.resize((z,z),Image.LANCZOS).save(b,'PNG'); imgs.append(b.getvalue())
# hand-built COFF object holding .rsrc: icons, group, manifest
man=b'''<?xml version="1.0" encoding="UTF-8" standalone="yes"?><assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0"><trustInfo xmlns="urn:schemas-microsoft-com:asm.v3"><security><requestedPrivileges><requestedExecutionLevel level="asInvoker" uiAccess="false"/></requestedPrivileges></security></trustInfo><application xmlns="urn:schemas-microsoft-com:asm.v3"><windowsSettings><dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true</dpiAware></windowsSettings></application></assembly>'''
grp=struct.pack('<3H',0,1,len(sizes))+b''.join(struct.pack('<4B2HIH',z%256,z%256,0,0,1,32,len(b),i+1) for i,(z,b) in enumerate(zip(sizes,imgs)))
tree=[(3,[(i+1,b) for i,b in enumerate(imgs)]),(14,[(1,grp)]),(24,[(1,man)])]
leaves=[(t,n,b) for t,l in tree for n,b in l]
root=16+8*len(tree); names=sum(16+8*len(l) for _,l in tree); langs=24*len(leaves); ents=root+names+langs
D=lambda n:struct.pack('<IIHHHH',0,0,0,0,0,n)
out=D(len(tree)); o=root
for t,l in tree: out+=struct.pack('<II',t,o|0x80000000); o+=16+8*len(l)
k=0
for t,l in tree:
    out+=D(len(l))
    for n,b in l: out+=struct.pack('<II',n,(root+names+24*k)|0x80000000); k+=1
for k in range(len(leaves)): out+=D(1)+struct.pack('<II',0x409,ents+16*k)
o=ents+16*len(leaves); data=b''; rel=[]
for k,(t,n,b) in enumerate(leaves):
    out+=struct.pack('<IIII',o+len(data),len(b),0,0); rel.append(ents+16*k); data+=b+b'\0'*(-len(b)%8)
sec=out+data; r=b''.join(struct.pack('<IIH',a,0,3) for a in rel)
hdr=struct.pack('<HHIIIHH',0x8664,1,0,60+len(sec)+len(r),1,0,0)
sh=b'.rsrc\0\0\0'+struct.pack('<IIIIIIHHI',0,0,len(sec),60,60+len(sec),0,len(rel),0,0x40000040)
sym=b'.rsrc\0\0\0'+struct.pack('<IhHBB',0,1,0,3,0)
open('rsrc_windows_amd64.syso','wb').write(hdr+sh+sec+r+sym+struct.pack('<I',4))
