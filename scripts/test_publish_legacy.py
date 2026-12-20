import hashlib
import json
import tempfile
import unittest
from pathlib import Path

import publish_legacy as p

A, B, C, D, E = (i*40 for i in "abcde")
SVG = b'<svg xmlns="http://www.w3.org/2000/svg"><rect/></svg>'

class LegacyPublisherTest(unittest.TestCase):
    def fixture(self, kind, mode):
        data = {name: SVG for name in p.FILES[kind]}
        old = {"unrelated.svg": ("100644", "blob", E)}
        want = dict(old)
        want.update({k: ("100644", "blob", p.blob_sha(v)) for k,v in data.items()})
        if mode == "no_change":
            old = dict(want)
        if mode == "bad_mode":
            old[next(iter(data))] = ("120000", "blob", E)
        writes = []
        def tree_entries(tree):
            return [{"path": name, "mode": mode, "type": typ, "sha": sha}
                    for name, (mode, typ, sha) in tree.items()]
        def call(method, path, body=None, status=200):
            if method != "GET":
                writes.append((method,path,body))
            if path == "/git/ref/heads/main":
                return {"object":{"sha":E if mode=="drift" or (mode=="late_drift" and writes) else A}}
            if path == "/git/ref/heads/"+kind:
                return {"object":{"sha":B}}
            if path == "/git/commits/"+B:
                return {"tree":{"sha":C}}
            if path == "/git/trees/"+C+"?recursive=1":
                return {"sha":C,"truncated":mode=="truncated","tree":tree_entries(old)}
            if method == "POST" and path == "/git/blobs":
                return {"sha":E if mode=="bad_blob" else p.blob_sha(SVG)}
            if method == "POST" and path == "/git/trees":
                self.assertEqual(body["base_tree"],C)
                self.assertEqual(sorted(e["path"] for e in body["tree"]), p.FILES[kind])
                return {"sha":D}
            if path == "/git/trees/"+D+"?recursive=1":
                return {"sha":D,"truncated":False,"tree":tree_entries(old if mode=="bad_tree" else want)}
            if method == "POST" and path == "/git/commits":
                self.assertEqual(body["parents"],[B])
                self.assertEqual(body["tree"],D)
                return {"sha":E,"parents":[{"sha":A if mode=="bad_commit" else B}],"tree":{"sha":D}}
            if method == "PATCH" and path == "/git/refs/heads/"+kind:
                self.assertEqual(body,{"sha":E,"force":False})
                return {"object":{"sha":A if mode=="bad_ref" else E}}
            self.fail("unexpected API request: "+method+" "+path)
        return data,writes,call
    def test_fixed_paths_and_fast_forward(self):
        for kind in p.FILES:
            with self.subTest(kind=kind):
                data,writes,call=self.fixture(kind,"")
                self.assertEqual(p.publish(kind,data,p.digest(data),A,call),"published")
                self.assertEqual(writes[-1][0:2],("PATCH","/git/refs/heads/"+kind))
                self.assertEqual(len(writes),len(data)+3)
    def test_no_change_no_write(self):
        data,writes,call=self.fixture("output","no_change")
        self.assertEqual(p.publish("output",data,p.digest(data),A,call),"no_change")
        self.assertEqual(writes,[])
    def test_fail_closed(self):
        for mode in ["drift","late_drift","bad_mode","truncated","bad_blob","bad_tree","bad_commit","bad_ref"]:
            with self.subTest(mode=mode):
                data,writes,call=self.fixture("output",mode)
                with self.assertRaises(ValueError):
                    p.publish("output",data,p.digest(data),A,call)
                if mode!="bad_ref":
                    self.assertFalse(any(w[0]=="PATCH" for w in writes))
                if mode in {"drift","bad_mode","truncated"}:
                    self.assertEqual(writes,[])
    def test_digest_mismatch(self):
        data,writes,call=self.fixture("output","")
        with self.assertRaises(ValueError):
            p.publish("output",data,"0"*64,A,call)
        self.assertEqual(writes,[])
    def test_read_set_and_reject_bad_xml(self):
        for payload in [SVG,b"<notsvg/>",b'<!DOCTYPE svg><svg xmlns="http://www.w3.org/2000/svg"/>',b""]:
            with self.subTest(payload=payload),tempfile.TemporaryDirectory() as tmp:
                for name in p.FILES["output"]:
                    (Path(tmp)/name).write_bytes(payload)
                if payload==SVG:
                    self.assertEqual(p.read_set("output",tmp),{name:SVG for name in p.FILES["output"]})
                    (Path(tmp)/"unexpected.svg").write_bytes(SVG)
                with self.assertRaises(ValueError):
                    p.read_set("output",tmp)
    def test_symlink_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            root=Path(tmp)/"stage";root.mkdir()
            outside=Path(tmp)/"outside.svg";outside.write_bytes(SVG)
            (root/p.FILES["output"][0]).symlink_to(outside)
            (root/p.FILES["output"][1]).write_bytes(SVG)
            with self.assertRaises(OSError):
                p.read_set("output",root)

if __name__=="__main__":
    unittest.main()
