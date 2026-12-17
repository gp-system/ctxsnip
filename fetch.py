import urllib.request,json,base64,hashlib,tarfile,io,pathlib
url='https://registry.npmjs.org/@colbymchenry%2fcodegraph-linux-x64/1.6.7'
d=json.load(urllib.request.urlopen(url))['dist']
data=urllib.request.urlopen(d['tarball']).read()
if 'sha512-'+base64.b64encode(hashlib.sha512(data).digest()).decode()!=d['integrity']: raise ValueError('checksum')
t=tarfile.open(fileobj=io.BytesIO(data))
root=pathlib.Path.home()/'.local/lib/codegraph-1.6.7'
root.mkdir(parents=True)
t.extractall(root,filter='data')
exe=next(root.rglob('bin/codegraph'))
exe.chmod(0o755)
(exe.parent.parent/'node').chmod(0o755)
p=pathlib.Path.home()/'.local/bin/codegraph'
p.parent.mkdir(parents=True,exist_ok=True)
if p.exists() and p.read_bytes()==exe.read_bytes():p.unlink()
p.symlink_to(exe)
