"""Offline tests for the disposable lobby. No browser, server or asset download."""
from pathlib import Path
from concurrent.futures import ThreadPoolExecutor
import unittest

from lobby import scratch as transient_workspace, FILES, Lobby, Refusal, SCENE, TOOL, Workspace

HERE = Path(__file__).resolve().parent
OWNER, PEER = "owner", "peer"


def request(ident=1, tool=TOOL):
    return {"jsonrpc":"2.0","id":ident,"method":"tools/call","params":{"name":tool,"arguments":{}}}


class RoomTests(unittest.TestCase):
    def setUp(self):
        self.room = Lobby(None)
        self.addCleanup(self.room.stop)
        self.join(OWNER)
        self.join(PEER)

    def join(self, seat):
        return self.room.post(seat,"join",{"schema":"blazium_scene_get_current"})

    def post(self, actor, action, **data):
        return self.room.post(actor,action,{"session":1,**data})

    def first(self):
        result = self.post(OWNER,"edit",id="first",base=0,x=120)
        self.assertEqual(result,{"revision":1,"duplicate":False})

    def test_order_conflict_retry(self):
        self.first()
        with self.assertRaisesRegex(Refusal,"revision_conflict"):
            self.post(PEER,"edit",id="other",base=0,x=150)
        with self.assertRaisesRegex(Refusal,"catch_up_first"):
            self.post(PEER,"edit",id="second",base=1,x=220)
        for seat in (OWNER,PEER):
            self.post(seat,"ack",revision=1,x=120)
        self.post(PEER,"edit",id="second",base=1,x=220)
        self.assertEqual(self.post(OWNER,"edit",id="first",base=0,x=120),{"revision":1,"duplicate":True})
        with self.assertRaisesRegex(Refusal,"retry_mismatch"):
            self.post(OWNER,"edit",id="first",base=0,x=121)
        self.assertEqual(self.room.edits,[{"revision":1,"x":120},{"revision":2,"x":220}])

    def test_racing_editors(self):
        def propose(seat):
            try:
                return self.post(seat,"edit",id="same",base=0,x=125)["revision"]
            except Refusal as e:
                return str(e)
        with ThreadPoolExecutor(max_workers=2) as pool:
            self.assertCountEqual(pool.map(propose,(OWNER,PEER)),[1,"revision_conflict"])
        self.assertEqual(len(self.room.edits),1)

    def test_reconnect_replays_and_expires_previous_seat(self):
        self.first()
        self.post(PEER,"ack",revision=1,x=120)
        self.post(PEER,"opt",enabled=True)
        self.assertEqual(self.join(PEER),{"session":2,"head":1})
        self.assertEqual(self.room.events(PEER,2,0,0),[{"type":"edit","revision":1,"x":120}])
        self.assertEqual(self.room.ack[PEER],0)
        with self.assertRaisesRegex(Refusal,"stale_session"):
            self.post(PEER,"ack",revision=1,x=120)
        self.assertEqual(self.room.rpc(PEER,request())["error"]["code"],-32001)

    def test_actor_shape_and_command_limits(self):
        with self.assertRaises(Refusal):
            self.join("visitor")
        for data in (dict(base=True,x=10),dict(base=-1,x=10),dict(base=0,x=641),
                     dict(base=0,x=30.2),dict(base=0,x=5,seat=OWNER)):
            with self.assertRaisesRegex(Refusal,"invalid_operation"):
                self.post(PEER,"edit",id="a",**data)
        with self.assertRaisesRegex(Refusal,"unsupported_action"):
            self.post(OWNER,"chat")
        with self.assertRaisesRegex(Refusal,"bad_ack"):
            self.post(OWNER,"ack",revision=1,x=120)

    def test_mcp_pairing_read_only_and_revoke_inflight(self):
        self.assertEqual(self.room.rpc(OWNER,request())["error"]["code"],-32001)
        self.post(OWNER,"opt",enabled=True)
        self.assertEqual(self.room.rpc(PEER,request())["error"]["code"],-32001)
        self.assertEqual(self.room.rpc(OWNER,request(tool="save_scene"))["error"]["code"],-32602)
        with ThreadPoolExecutor(max_workers=1) as pool:
            task = pool.submit(self.room.rpc,OWNER,request(),2)
            event,=self.room.events(OWNER,1,0,0)
            self.assertEqual(event,{"type":"inspect","serial":1})
            self.post(OWNER,"answer",scene=SCENE,serial=1)
            self.assertEqual(task.result()["result"]["structuredContent"]["path"],"res://main.tscn")
            task=pool.submit(self.room.rpc,OWNER,request(2),2)
            self.assertEqual(self.room.events(OWNER,1,0,1),[{"type":"inspect","serial":2}])
            self.post(OWNER,"opt",enabled=False)
            self.assertEqual(task.result()["error"]["code"],-32001)
        with self.assertRaisesRegex(Refusal,"unexpected_result"):
            self.post(OWNER,"answer",scene=SCENE,serial=2)

    def test_checkpoint_only_owner_after_both_acknowledge(self):
        with transient_workspace(HERE) as tmp:
            repo = self.room.workspace = Workspace(Path(tmp)/"scene",HERE.parent/"engine-bridge"/"project")
            self.assertEqual(set(repo.files),set(FILES))
            self.first()
            self.post(OWNER,"ack",revision=1,x=120)
            with self.assertRaisesRegex(Refusal,"owner_only"):
                self.post(PEER,"checkpoint",revision=1)
            with self.assertRaisesRegex(Refusal,"unconfirmed_revision"):
                self.post(OWNER,"checkpoint",revision=1)
            self.post(PEER,"ack",revision=1,x=120)
            result=self.post(OWNER,"checkpoint",revision=1)
            self.assertTrue(result["scene_bytes_verified"])
            self.assertIn(b"position = Vector2(120, 112)",repo.git("show","HEAD:main.tscn"))
            self.assertIn(b"position = Vector2(64, 112)",repo.git("show","HEAD^:main.tscn"))
            with self.assertRaisesRegex(Refusal,"head_changed"):
                self.post(OWNER,"checkpoint",revision=1)


if __name__=="__main__":
    unittest.main()
