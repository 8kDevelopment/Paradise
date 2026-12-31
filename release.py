#!/usr/bin/env python3
"""Makes a new Paradise version.

  python3 release.py 1.7.0 "First change" "Second change"

Checks the number is new, writes the changelog, runs the tests, builds Paradise.exe,
and puts Paradise.zip and Paradise-source.zip in the folder given by OUT (default: dist).
If anything fails, the version and changelog go back to what they were."""
import glob, os, re, subprocess, sys, zipfile

def num(v):
    if not re.fullmatch(r'\d{1,4}\.\d{1,4}\.\d{1,4}', v): sys.exit(f'{v} is not a version such as 1.7.0')
    return tuple(map(int, v.split('.')))

if len(sys.argv) < 3: sys.exit(__doc__)
new, notes = sys.argv[1], sys.argv[2:]
os.chdir(os.path.dirname(os.path.abspath(__file__)))
out = os.path.abspath(os.environ.get('OUT', 'dist')); os.makedirs(out, exist_ok=True)
src, log = open('update.go', encoding='utf8').read(), open('CHANGELOG.txt', encoding='utf8').read()
old = re.search(r'const appVersion = "([\d.]+)"', src)[1]
again = '--again' in notes  # builds the version of now once more
notes = [n for n in notes if n != '--again']
if num(new) <= num(old) and not (again and new == old): sys.exit(f'{new} must be higher than {old}')
head, rest = log.split('\n\n', 1)
try:
    open('update.go', 'w', encoding='utf8').write(src.replace(f'const appVersion = "{old}"', f'const appVersion = "{new}"'))
    if not again: open('CHANGELOG.txt', 'w', encoding='utf8').write(f'{head}\n\n{new}\n' + ''.join(f'- {n}\n' for n in notes) + '\n' + rest)
    win = dict(os.environ, GOOS='windows', GOARCH='amd64')
    exe = os.path.join(out, 'Paradise.exe')
    subprocess.run(['go', 'vet', '.'], check=True)
    subprocess.run(['go', 'vet', '.'], check=True, env=win)
    subprocess.run(['go', 'build', '-trimpath', '-ldflags', '-s -w -H windowsgui', '-o', exe, '.'], check=True, env=win)
    subprocess.run(['go', 'test', '-count=1', '.'], check=True, env=dict(os.environ, REALAPP=exe))
except BaseException:
    open('update.go', 'w', encoding='utf8').write(src); open('CHANGELOG.txt', 'w', encoding='utf8').write(log)
    raise
crlf = lambda p: open(p, encoding='utf8').read().replace('\n', '\r\n')
with zipfile.ZipFile(os.path.join(out, 'Paradise.zip'), 'w', zipfile.ZIP_DEFLATED) as z:
    z.write(exe, 'Paradise/Paradise.exe')
    z.writestr('Paradise/README.txt', crlf('README.txt').replace('VERSION', new))
    for f in ('CHANGELOG.txt', 'INSTALL.txt', 'update.txt'): z.writestr('Paradise/' + f, crlf(f))
    z.write('LICENSE', 'Paradise/LICENSE.txt'); z.writestr('Paradise/NOTICE.txt', crlf('NOTICE.txt'))
tequila = os.environ.get('TEQUILA_ZIP')  # the official tequila-win64.zip: also makes Paradise-Full.zip
if tequila:
    import hashlib, json
    want = json.load(open('known.json'))[0]
    assert hashlib.sha256(open(tequila, 'rb').read()).hexdigest() == want['Zip'], 'this is not the official Tequila'
    with zipfile.ZipFile(tequila) as t, zipfile.ZipFile(os.path.join(out, 'Paradise.zip')) as p, zipfile.ZipFile(os.path.join(out, 'Paradise-Full.zip'), 'w', zipfile.ZIP_DEFLATED) as z:
        for f in p.infolist(): z.writestr(f, p.read(f), zipfile.ZIP_DEFLATED)
        for f in t.infolist():
            if not f.is_dir(): z.writestr('Paradise/Tequila/' + f.filename.replace('\\', '/'), t.read(f), zipfile.ZIP_DEFLATED)
        z.writestr('Paradise/Tequila/PARADISE-NOTE.txt', crlf('TEQUILA.txt').replace('TVERSION', want['Version']))
with zipfile.ZipFile(os.path.join(out, 'Paradise-source.zip'), 'w', zipfile.ZIP_DEFLATED) as z:
    for f in sorted(glob.glob('*.go') + glob.glob('*.txt') + glob.glob('*.py') + glob.glob('*.json') + glob.glob('ui/*') + glob.glob('assets/*') + glob.glob('tools/*') + glob.glob('scenes/*') + ['go.mod', 'LICENSE', 'icon.png', 'rsrc_windows_amd64.syso']):
        z.write(f, 'paradise/' + f)
for f in ('Paradise.zip', 'Paradise-source.zip'): assert zipfile.ZipFile(os.path.join(out, f)).testzip() is None
print(f'Paradise {new} is ready in {out}. GitHub release tag: v{new}')
