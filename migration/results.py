from prepare import EVIDENCE, WIN, json, os
from PIL import Image,ImageDraw
import base64,zlib,io
def output(key,raw):
    code=base64.b64encode(raw).decode()
    for i in range(0,len(code),4000): print("MIGDATA",key,code[i:i+4000])
data={}
for root in sorted(EVIDENCE.iterdir()):
    if root.is_dir():
        data[root.name]=json.loads((root/"checks.json").read_text()) if (root/"checks.json").exists() else []
output("rows",zlib.compress(json.dumps(data).encode()))
lines=["|Project|Version|Import|Export|Run|Save from|Colours|Errors|Changed|","|---|---|---|---|---|---|---|---|---|"]
for idx,name in enumerate(data):
    if idx%8==0:
        sheet=Image.new("RGB",(4*240,8*170),"#222933")
        draw=ImageDraw.Draw(sheet)
    for x,r in enumerate(data[name]):
        y=idx%8*170
        label=name.replace("template_","")+" "+r["version"]
        draw.text((x*240+3,y+2),label,fill="white")
        shot=EVIDENCE/name/r["version"]/"game.png"
        if shot.exists():
            with Image.open(shot) as im:
                im.thumbnail((238,146))
                sheet.paste(im,(x*240+1,y+20))
        lines.append("|"+"|".join(map(str,[name]+[r.get(key,"-") for key in ["version","import","export","game","SAVE","pixels"]]+[len(r.get("errors",[])),len(r.get("changed",[]))]))+"|")
    if idx%8==7 or idx==len(data)-1:
        path=EVIDENCE/("sheet"+str(idx//8)+".jpg")
        sheet.save(path,quality=84)
        output(path.stem,path.read_bytes())
table="\n".join(lines)
(EVIDENCE/"results.md").write_text(table)
with open(os.environ["GITHUB_STEP_SUMMARY"],"a") as out: print(table,file=out)
required={"default_project","legacy","godot48","managed_fresh","managed_matched","games_plugin"}
if not required.issubset(data) or any(not rows or any("problem" in r or not r.get("pixels") or not r.get("menu",True) for r in rows) for name,rows in data.items() if name in required):
    raise SystemExit("Incomplete comparisons. See the per-project logs.")

