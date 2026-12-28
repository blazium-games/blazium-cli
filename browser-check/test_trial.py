"""In-process contract checks with synthetic seats and no engine download."""
from hashlib import sha256
from io import BytesIO
from pathlib import Path
from tempfile import TemporaryDirectory
from time import time
import json
import secrets
import unittest

from trial import Trial, Refusal

class Checks(unittest.TestCase):
    def setUp(self):
        local = TemporaryDirectory()
        self.addCleanup(local.cleanup)
        self.ids = {key:secrets.token_hex(32) for key in ("owner","peer","upload")}
        self.spec={"TEST_"+k.upper():sha256(v.encode()).hexdigest() for k,v in self.ids.items()}
        self.spec.update(TEST_HOST="room.invalid",TEST_DEADLINE=str(int(time()+90)))
        self.app=Trial(Path(local.name),self.spec)
        self.addCleanup(self.app.room.stop)

    def req(self,seat=None,path="/engine-bridge/index.html",data=None,**fields):
        raw=json.dumps(data).encode() if data is not None else b""
        env={"PATH_INFO":path,"REQUEST_METHOD":"POST" if raw else "GET","HTTP_HOST":"room.invalid",
             "HTTP_ORIGIN":"https://room.invalid","CONTENT_TYPE":"application/json",
             "CONTENT_LENGTH":str(len(raw)),"wsgi.input":BytesIO(raw)}
        if seat:
            env["HTTP_AUTHORIZATION"]="Bearer "+self.ids[seat]
        env.update(fields)
        headers=[]
        out=b"".join(self.app(env,lambda code,items:headers.extend([code,dict(items)])))
        return headers[0],headers[1],out

    def test_starts_closed(self):
        self.assertEqual(self.req(path="/ready")[0],"200 OK")
        for role in (None,*self.ids):
            self.assertEqual(self.req(role)[0],"404 Not Found")
        self.assertEqual(self.req("upload","/editor",{})[0],"404 Not Found")

    def test_access_and_origin(self):
        self.app.ready=True
        self.assertEqual(self.req("owner")[0],"200 OK")
        self.assertIn(b"https://room.invalid",self.req("peer","/engine-bridge/bridge.js")[2])
        for seat in (None,"upload"):
            for path in self.app.assets:
                self.assertEqual(self.req(seat,path)[0],"404 Not Found")
        for field in ({"HTTP_ORIGIN":"https://other.invalid"},{"HTTP_HOST":"other.invalid"},{"QUERY_STRING":"unneeded"}):
            self.assertEqual(self.req("owner",**field)[0],"404 Not Found")
        headers=self.req("peer")[1]
        self.assertEqual(headers["Cross-Origin-Opener-Policy"],"same-origin")
        self.assertEqual(headers["Cross-Origin-Embedder-Policy"],"require-corp")
        self.assertIn("no-store",headers["Cache-Control"])

    def test_expiry_and_budget(self):
        self.app.ready=True
        self.app.remaining=4100
        self.assertEqual(self.req("owner")[0],"404 Not Found")
        self.app.remaining=100000
        self.app.end=time()-1
        self.assertEqual(self.req("peer")[0],"404 Not Found")

    def test_room_and_shutdown(self):
        self.app.ready=True
        body={"schema":"blazium_scene_get_current"}
        for seat in ("owner","peer"):
            self.assertEqual(json.loads(self.req(seat,"/room/join",body)[2])["session"],1)
        self.assertEqual(self.req("owner","/room/opt",{"enabled":True,"session":1})[0],"404 Not Found")
        self.assertEqual(json.loads(self.req("peer","/room/checkpoint",{"revision":0,"session":1})[2])["error"],"owner_only")
        self.assertFalse(json.loads(self.req("peer","/room/finish",{"stop":True})[2])["ok"])
        self.assertTrue(json.loads(self.req("owner","/room/finish",{"stop":True})[2])["stopped"])
        self.assertEqual(self.req("owner")[0],"404 Not Found")

    def test_distinct_permits_required(self):
        invalid=dict(self.spec, TEST_PEER=self.spec["TEST_OWNER"])
        self.assertRaises(Refusal,Trial,self.app.folder,invalid)

    def test_private_worklet_delivery(self):
        self.app.ready=True
        path="/blazium.editor.audio.worklet.js"
        self.app.assets[path]=b"fixture"
        status, headers, _ = self.req("owner")
        self.assertEqual(status,"200 OK")
        setting=headers["Set-Cookie"]
        self.assertIn("Secure; HttpOnly; SameSite=Strict",setting)
        cookie=setting.split(";")[0]
        self.assertEqual(self.req(path=path)[0],"404 Not Found")
        self.assertEqual(self.req(path=path,HTTP_COOKIE=cookie)[2],b"fixture")
        self.assertEqual(self.req(path=path,HTTP_COOKIE=cookie,HTTP_ORIGIN="https://unrelated.invalid")[0],"404 Not Found")
        self.assertEqual(self.req(HTTP_COOKIE=cookie)[0],"404 Not Found")
        self.assertEqual(self.req(path="/engine-bridge/project/main.tscn",HTTP_COOKIE=cookie)[0],"404 Not Found")
        self.assertEqual(self.req(path="/room/join",data={},HTTP_COOKIE=cookie)[0],"404 Not Found")
        self.req("owner")
        self.assertEqual(self.req(path=path,HTTP_COOKIE=cookie)[0],"404 Not Found")
