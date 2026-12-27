from PIL import Image
import subprocess as sp,time
im=Image.open("shots/desktop.png").convert("RGB")
def click(*args):
    sp.run(["xdotool",*map(str,args)],check=True)
def region(rgb):
    r,g,b=rgb
    return r<30 and g<30 and b>90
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
swipe(left+3,top,width//3,0)
