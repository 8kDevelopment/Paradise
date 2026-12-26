"""Draws Paradise's palm and beach art. One palm outline is used everywhere, also inside the game panel."""
import math,json,sys
# palm outline in a 360 x 363 box: ('L',x,y) or ('Q',cx,cy,x,y)
C=(186,128)
# notch, control out, tip, control back, next notch
F=[((172,146),(116,138),(84,226),(74,116),(160,132)),
   ((160,132),(98,70),(34,132),(92,48),(166,112)),
   ((166,112),(150,50),(92,34),(178,28),(186,106)),
   ((186,106),(206,34),(286,40),(238,58),(204,112)),
   ((204,112),(266,58),(328,126),(262,88),(212,130)),
   ((212,130),(286,118),(296,214),(258,148),(200,146))]
def palm():
    p=[('M',56,318),('Q',104,286,150,284),('Q',188,220,172,146)]
    for a,c1,t,c2,b in F:p+=[('Q',*c1,*t),('Q',*c2,*b)]
    p+=[('Q',216,222,190,284),('Q',256,284,304,318)]
    return p
def d(p,dx=0,dy=0,s=1,flip=False):
    f=lambda x,y:f'{(((360-x) if flip else x)*s+dx):.1f} {(y*s+dy):.1f}'
    return ' '.join(q[0]+' '.join(f(q[i],q[i+1]) for i in range(1,len(q),2)) for q in p)+'Z'
def crown():
    p=[('M',*F[0][0])]
    for a,c1,t,c2,b in F:p+=[('Q',*c1,*t),('Q',*c2,*b)]
    return p
DEFS='''<linearGradient id="s" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#0c5a55"/><stop offset=".45" stop-color="#e8705a"/><stop offset=".72" stop-color="#ffb347"/></linearGradient>
<linearGradient id="u" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#fff0b8"/><stop offset="1" stop-color="#ffb13d"/></linearGradient>'''
def icon(attrs='',ids=''):
    """Square logo: sunset, sun, sea, palm. 256 x 256."""
    return f'''<svg {attrs} xmlns="http://www.w3.org/2000/svg" viewBox="0 0 256 256"><defs>{DEFS}<clipPath id="r"><rect width="256" height="256" rx="58"/></clipPath></defs><g clip-path="url(#r)"><rect width="256" height="256" fill="url(#s)"/><circle cx="128" cy="150" r="62" fill="url(#u)"/><rect y="176" width="256" height="80" fill="#0e6f69"/><path d="M0 200Q64 188 128 200T256 200V256H0Z" fill="#0a4f4b"/><path d="{d(palm(),-2,14,.72)}" fill="#06231f"/></g></svg>'''.replace('"s"',f'"{ids}s"').replace('#s)',f'#{ids}s)').replace('"u"',f'"{ids}u"').replace('#u)',f'#{ids}u)').replace('"r"',f'"{ids}r"').replace('#r)',f'#{ids}r)')
def panel():
    """Left side of Paradise.exe, 340 x 600. The title sits on top and the meters below 410, so both ends are dark."""
    def frond(x,y,a,l,w,c):  # one long leaf
        X=x+l*math.cos(a);Y=y+l*math.sin(a)+l*.42
        mx=x+l*.55*math.cos(a);my=y+l*.55*math.sin(a)-l*.16
        nx=x+l*.5*math.cos(a);ny=y+l*.5*math.sin(a)+w-l*.05
        return f'<path d="M{x:.1f} {y:.1f}Q{mx:.1f} {my:.1f} {X:.1f} {Y:.1f}Q{nx:.1f} {ny:.1f} {x:.1f} {y:.1f}Z" fill="{c}"/>'
    def tree(x,y,bx,by,s,c,c2,n=9):
        o=f'<path d="M{bx-9*s:.1f} {by}Q{(x+bx)/2-26*s:.1f} {(y+by)/2:.1f} {x-3.5*s:.1f} {y}L{x+3.5*s:.1f} {y}Q{(x+bx)/2-10*s:.1f} {(y+by)/2:.1f} {bx+9*s:.1f} {by}Z" fill="{c}"/>'
        for i in range(n):
            a=math.pi+math.pi*i/(n-1);o+=frond(x,y,a,(112 if i%2 else 126)*s,20*s,c if i%2 else c2)
        return o
    stripes=''.join(f'<rect x="60" y="{y}" width="220" height="{h}" fill="#ef7f5d"/>' for y,h in((262,3),(280,5),(299,7)))
    glints=''.join(f'<rect x="{170-w/2}" y="{y}" width="{w}" height="3" rx="1.5" fill="#ffd27a" opacity="{o}"/>' for w,y,o in((150,334,.75),(112,344,.6),(78,354,.45),(50,364,.3),(28,374,.2)))
    return f'''<svg xmlns="http://www.w3.org/2000/svg" width="340" height="600" viewBox="0 0 340 600"><defs>
<linearGradient id="sky" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#07322f"/><stop offset=".22" stop-color="#0c4f4a"/><stop offset=".52" stop-color="#b8604f"/><stop offset=".78" stop-color="#f08a5a"/><stop offset="1" stop-color="#ffc061"/></linearGradient>
<linearGradient id="sun" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#fff0b8"/><stop offset="1" stop-color="#ffa638"/></linearGradient>
<linearGradient id="sea" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#1a8f87"/><stop offset=".3" stop-color="#0c5751"/><stop offset="1" stop-color="#06231f"/></linearGradient>
<linearGradient id="sand" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#0d3b36"/><stop offset=".5" stop-color="#06231f"/></linearGradient><clipPath id="disc"><circle cx="170" cy="268" r="74.5"/></clipPath><clipPath id="up"><rect width="340" height="326"/></clipPath></defs>
<rect width="340" height="330" fill="url(#sky)"/><g clip-path="url(#up)"><circle cx="170" cy="268" r="74" fill="url(#sun)"/><g clip-path="url(#disc)">{stripes}</g></g>
<path d="M0 326Q26 306 60 312T120 326Z" fill="#8a4a45" opacity=".55"/><path d="M238 326Q276 300 340 308V326Z" fill="#8a4a45" opacity=".55"/>
<rect y="326" width="340" height="274" fill="url(#sea)"/>{glints}
{tree(62,232,40,410,.62,'#0a3a35','#0d4640',9)}
{tree(236,176,290,410,1.12,'#052522','#083530',11)}
<path d="M0 392Q90 366 190 388T340 376V600H0Z" fill="url(#sand)"/></svg>'''
def segs():
    """The palm for the game panel, as VODKA stores its logo: (curve, x, y, x, y) in the 588,545 box."""
    out=[]
    for q in palm():
        v=[round(a)+(588 if i%2==0 else 545) for i,a in enumerate(q[1:])]
        out.append((1,*v) if q[0]=='Q' else (0,*v,0,0))
    return out
if __name__=='__main__':
    open('icon.html','w').write('<body style="margin:0;background:transparent">'+icon('width="256" height="256"')+'</body>')
    open('panel.html','w').write('<body style="margin:0;background:#06231f">'+panel()+'</body>')
    s=segs();print(len(s),'parts',sum(8 if a[0] else 1 for a in s),'points')
    ink=f'<svg width="{{0}}" height="{{0}}" viewBox="0 0 360 363"><path fill="#ffa638" d="M0 85Q0 0 85 0H275Q360 0 360 85V278Q360 363 275 363H85Q0 363 0 278Z"/><path fill="#24140a" d="{d(palm())}"/></svg>'
    open('sheet.html','w').write('<body style="margin:0;background:#141c1b;display:flex;gap:24px;padding:20px;align-items:flex-start">'+panel()+'<div>'+icon('width="256" height="256"')+'<br>'+icon('width="48" height="48"','b')+' '+icon('width="24" height="24"','c')+'</div><div>'+ink.format(256)+'<br>'+ink.format(40)+' '+ink.format(19)+'</div></body>')
