from PIL import Image
import subprocess as sp,time
im=Image.open("shots/desktop.png").convert("RGB")
def click(*args):
    sp.run(["xdotool",*map(str,args)],check=True)
def region(rgb):
    r,g,b=rgb
    return abs(r-33)+abs(g-71)+abs(b-107)<25
ys=[]
for y in range(0,im.height,2):
    xs=[x for x in range(0,im.width,2) if region(im.getpixel((x,y)))]
    if len(xs)>100:ys.append((y,min(xs),max(xs)))
assert ys,im.size
top,left,right=ys[len(ys)//3]
print("surface",ys[0],ys[-1],left,right,flush=True)
width=right-left
def swipe(x,y,dx,dy):
    print("edge swipe",x,y,dx,dy,flush=True)
    click("mousemove",x,y)
    time.sleep(0.25)
    click("mousedown",1)
    for i in range(1,17):
        click("mousemove",x+dx*i//16,y+dy*i//16)
        time.sleep(.009)
    click("mouseup",1)
    time.sleep(.55)
# A landscape frame is rotated inside the emulator's portrait window.
y0,y1=ys[0][0],ys[-1][0]
width=right-left
height=y1-y0
for turn in range(3):
    if height>width:
        x=left+width//3
        swipe(x,y0+4,0,height//4)
    else:
        swipe(left+3,top,width//4,0)
    if "UPGRADE_BACK" in sp.check_output(["adb","logcat","-d"],text=True,errors="replace"):break
    if height>width:
        swipe(x,y1-4,0,-height//4)
    else:
        swipe(right-3,top,-width//4,0)
    if "UPGRADE_BACK" in sp.check_output(["adb","logcat","-d"],text=True,errors="replace"):break
    sp.run(["import","-window","root",f"shots/after{turn}.png"])
