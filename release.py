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
if num(new) <= num(old): sys.exit(f'{new} must be higher than {old}')
head, rest = log.split('\n\n', 1)
try:
    open('update.go', 'w', encoding='utf8').write(src.replace(f'const appVersion = "{old}"', f'const appVersion = "{new}"'))
    open('CHANGELOG.txt', 'w', encoding='utf8').write(f'{head}\n\n{new}\n' + ''.join(f'- {n}\n' for n in notes) + '\n' + rest)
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
    z.write('LICENSE', 'Paradise/LICENSE.txt')
with zipfile.ZipFile(os.path.join(out, 'Paradise-source.zip'), 'w', zipfile.ZIP_DEFLATED) as z:
    for f in sorted(glob.glob('*.go') + glob.glob('*.txt') + glob.glob('*.py') + glob.glob('*.html') + glob.glob('assets/*') + glob.glob('tools/*') + glob.glob('fonts/*') + ['go.mod', 'LICENSE', 'rsrc_windows_amd64.syso']):
        z.write(f, 'paradise/' + f)
for f in ('Paradise.zip', 'Paradise-source.zip'): assert zipfile.ZipFile(os.path.join(out, f)).testzip() is None
print(f'Paradise {new} is ready in {out}. GitHub release tag: v{new}')
