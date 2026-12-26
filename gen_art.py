# Draws the sunset and the small icon in four sizes and the icon, then packs the icon and manifest for Windows.
import art,subprocess,os,re,tempfile
from PIL import Image
def shot(html,w,h,z,out):
    f=tempfile.mktemp('.html');open(f,'w').write(html)
    subprocess.run(['google-chrome','--headless','--no-sandbox','--disable-gpu','--default-background-color=00000000',f'--force-device-scale-factor={z}',f'--window-size={w},{h}','--screenshot='+out,f],check=True,capture_output=True);os.remove(f)
body=lambda s:'<body style="margin:0;background:transparent">'+s+'</body>'
# The small icon, and beside it a palm for the four presets.
sheet='<div style="position:absolute;left:0;top:0;line-height:0">'+art.icon('width="28" height="28"','m')+'</div><svg style="position:absolute;left:32px;top:0" width="80" height="48" viewBox="33 40 190 114"><path d="'+art.d(art.palm(),-2,14,.72)+'" fill="#fff"/></svg>'
for z in('1','1.25','1.5','2'):
    t=tempfile.mktemp('.png');shot(body(sheet),144,48,z,t);im=Image.open(t).convert('RGBA');f=float(z)
    assert im.size==(int(144*f),int(48*f)),im.size;im.save(f'assets/art_{z}.png');os.remove(t)
shot(body(art.icon('width="256" height="256"')),256,256,1,'icon.png')
src=open('gen.py').read();exec(compile('import struct\nfrom PIL import Image\n'+src[src.index("ic=Image.open('icon.png')"):],'gen.py','exec'))
