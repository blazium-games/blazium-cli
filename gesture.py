from PIL import Image
import subprocess as sp,time
im=Image.open("shots/desktop.png").convert("RGB")
def click(*args):
    sp.run(["xdotool",*map(str,args)],check=True)
def region(rgb):
    r,g,b=rgb
    return abs(r-33)+abs(g-71)+abs(b-107)<25
ys=[]
for y in range(0,im.height,8):
    xs=[x for x in range(0,im.width,4) if region(im.getpixel((x,y)))]
    if len(xs)>100:ys.append((y,min(xs),max(xs)))
assert ys,im.size
top,left,right=ys[len(ys)//3]
print("surface",ys[0],ys[-1],left,right,flush=True)
width=right-left
def swipe(x,y,dx,dy):
    click("mousemove",x,y)
    time.sleep(0.25)
    click("mousedown",1)
    for i in range(1,17):
        click("mousemove",x+dx*i//16,y+dy*i//16)
        time.sleep(.009)
    click("mouseup",1)
    time.sleep(.55)
for turn in range(3):
    if turn==1:
        swipe((left+right)//2,ys[0][0]+2,0,width//9)
    swipe(left+max(2,width//300),top,width//4,0)
    if "UPGRADE_BACK" in sp.check_output(["adb","logcat","-d"],text=True,errors="replace"):break
    swipe(right-max(1,width//600),top,-width//4,0)
    if "UPGRADE_BACK" in sp.check_output(["adb","logcat","-d"],text=True,errors="replace"):break
