from pathlib import Path
from subprocess import run
from zipfile import ZipFile
import hashlib,shutil

for repo,rev,dest in [
    ('example-game-hangman','f6f569c3da8e77c0d651673ea97e296809edeafd','game'),
    ('scripted_lobby_examples','592a22d08eaea77e2e2a0212c2e57e1897561efd','lobby'),
    ('scripted_api_examples','68ec69815b0fa7fd3aec2185a912549bc2f4ae1b','api')]:
    run(['git','init','-q',dest],check=True)
    run(['git','-C',dest,'fetch','-q','--depth=1',f'https://github.com/blazium-games/{repo}.git',rev],check=True)
    run(['git','-C',dest,'checkout','--detach','FETCH_HEAD'],check=True)
    print(repo,rev)
for url,digest,dest in [
 ('blazium-games/blazium/releases/download/v0.9.155/BlaziumEditor_v0.9.155_linux.x86_64.zip','7615993a1f51f86bd372ed072d7490a186ed52525d973f1d5c07e0fccb514ae5','editor'),
 ('blazium-games/blazium/releases/download/v0.9.155/Blazium_v0.9.155_export_templates.tpz','8f062d48d55f03986e2fe0aef0fc0836f217c70a4b4dd72143959bd26feb716a','templates'),
 ('luau-lang/luau/releases/download/0.751/luau-ubuntu.zip','5078ded062b0fbc9a9250974b4bcaa6cd10886c24ca4cefa75ef6ab6bd4af1e9','luau')]:
    run(['curl','--retry','3','-fsSL','https://github.com/'+url,'-o','release.zip'],check=True)
    with open('release.zip','rb') as src: assert hashlib.file_digest(src,'sha256').hexdigest()==digest
    with ZipFile('release.zip') as z:
        if dest=='templates':
            for name in z.namelist():
                if Path(name).name in ['linux_release.x86_64','web_nothreads_release.zip','web_release.zip']:
                    with z.open(name) as src,open(Path(name).name,'wb') as out: shutil.copyfileobj(src,out)
        else:
            item=next(n for n in z.namelist() if Path(n).name=='luau') if dest=='luau' else max(z.namelist(),key=lambda n:z.getinfo(n).file_size)
            Path(dest).write_bytes(z.read(item))
            Path(dest).chmod(0o755)
    Path('release.zip').unlink()
Path('_sc_').touch()
