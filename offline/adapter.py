"""Run unmodified sample function bodies in Luau with an in-memory host."""
from pathlib import Path
import subprocess as sp,json,time,sys
sys.path.insert(0,'game/tests')
import lobby_fixture as fixture

chat=Path('lobby/examples/chat-filter/main.luau').read_text()
roster=Path('lobby/examples/host-change-and-leave/main.luau').read_text()
hello=Path('api/examples/hello/hello.luau').read_text()
calls=[]
def invoke(source):
    Path('probe.luau').write_text(source)
    return sp.check_output(['./luau','probe.luau'],text=True,timeout=2).strip()
def greet(name):
    assert name.isalnum()
    result=invoke('local std={time={now=function() return 123 end}}\nlocal route=(function()\n'+hello+
        '\nend)()\nlocal res=route.handler({method="GET",query={name="'+name+'"},channel="local",plan="demo"})\nassert(res.ok)\nprint(res.data.hello)')
    assert result==name
    calls.append(['hello',result])
    return {'ok':True,'data':{'hello':result,'channel':'local','plan':'demo'},'server_time':123}
def observe(peer,action):
    members=','.join(json.dumps(k) for k in fixture.members)
    host=json.dumps(fixture.room.get('host',''))
    result=invoke(roster+f'''
local lobby={{get_members=function() return {{{members}}} end, set_data=function(_,k,v) print(k,v) end,
    get_data=function() return {host} end,broadcast=function(_,k) print(k) end}}
{action}({{get_id=function() return "{peer}" end}},lobby)''')
    calls.append([action,peer,result])
    if action=='_on_peer_leave' and peer==lastHost and members:
        observe(next(iter(fixture.members)),'_on_host_changed')
original=fixture.handle
oldleave=fixture.leave
lastHost=''
history=[]
async def handle(player,command,data):
    global lastHost
    if command=='chat_lobby':
        history.append((int(time.monotonic()*1000),player['id'],data['chat']))
        code='local now=0\nlocal system={get_time_since_epoch=function() return now end}\n'+chat
        for stamp,peer,message in history:
            code+=f'\nnow={stamp}\nprint(_can_peer_chat({{get_id=function() return "{peer}" end}},nil,{json.dumps(message)},{{}}))'
        result=invoke(code).splitlines()[-1]
        calls.append(['chat-filter',data['chat'],result])
        if result!='true': raise ValueError("Chat refused")
    await original(player,command,data)
    if command=='create_lobby':
        lastHost=player['id']
        observe(lastHost,'_on_lobby_created')
    if command=='join_lobby':
        observe(player['id'],'_on_peer_joined')
async def leave(peer,*args,**kwargs):
    member=peer in fixture.members
    await oldleave(peer,*args,**kwargs)
    if member: observe(peer,'_on_peer_leave')
fixture.handle=handle
fixture.leave=leave
def clear():
    fixture.room.clear()
    fixture.members.clear()
    fixture.secret.clear()
    history.clear()
