"""Fixed-path legacy SVG publication: prepare in read-only job, publish on trusted main."""
import argparse
import base64
import hashlib
import json
import os
import re
import stat
import sys
import urllib.request
import xml.etree.ElementTree as ET
from pathlib import Path

API = "https://api.github.com"
REPOSITORY = "/repos/sherzot/sherzot"
PROFILE_REPO_ID = 1483667098
FILES = {
    "metrics": sorted(f"{card}-{theme}.svg" for card in ("github-stats","top-languages","activity","dashboard") for theme in ("light","dark")),
    "output": ["github-contribution-grid-snake-dark.svg","github-contribution-grid-snake.svg"],
}
MAX = 2 * 1024 * 1024
SHA = re.compile(r"[0-9a-f]{40}")

def read_set(kind, directory):
    root = Path(directory)
    if root.is_symlink() or not root.is_dir() or sorted(x.name for x in root.iterdir()) != FILES[kind]:
        raise ValueError("unexpected SVG paths")
    result = {}
    for name in FILES[kind]:
        path = root / name
        fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
        with os.fdopen(fd, "rb") as f:
            st = os.fstat(f.fileno())
            if not stat.S_ISREG(st.st_mode) or st.st_nlink != 1 or not 0 < st.st_size <= MAX:
                raise ValueError("invalid SVG file")
            data = f.read(MAX + 1)
            if len(data) != st.st_size or b"<!doctype" in data.lower() or b"<!entity" in data.lower():
                raise ValueError("invalid SVG data")
            if ET.fromstring(data).tag != "{http://www.w3.org/2000/svg}svg":
                raise ValueError("invalid SVG root")
        result[name] = data
    return result

def digest(data):
    return hashlib.sha256(json.dumps({k:hashlib.sha256(v).hexdigest() for k,v in data.items()},sort_keys=True,separators=(",",":")).encode()).hexdigest()

def blob_sha(data):
    return hashlib.sha1(f"blob {len(data)}\0".encode()+data).hexdigest()

class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None

def api(token, method, path, body=None, status=200):
    req = urllib.request.Request(API+(path if path.startswith("/installation/") else REPOSITORY+path),headers={"Authorization":"Bearer "+token,"Accept":"application/vnd.github+json","X-GitHub-Api-Version":"2026-03-10","Content-Type":"application/json","User-Agent":"profile-legacy-publisher"},method=method,data=None if body is None else json.dumps(body).encode())
    with urllib.request.build_opener(NoRedirect).open(req,timeout=15) as response:
        raw = response.read(8*1024*1024+1)
        if response.status!=status or len(raw)>8*1024*1024 or 'rel="next"' in response.headers.get("Link", ""):
            raise ValueError("invalid API response")
        return json.loads(raw)

def verify_installation_and_rules(kind, call):
    installed = call("GET", "/installation/repositories?per_page=100")
    repos = installed["repositories"]
    if installed["total_count"] != 1 or len(repos) != 1:
        raise ValueError("installation scope mismatch")
    repo = repos[0]
    if (repo["id"], repo["full_name"], repo["private"]) != (PROFILE_REPO_ID, "sherzot/sherzot", False):
        raise ValueError("installation identity mismatch")
    # Effective rules are necessary evidence; bypass lists are owner verified.
    for branch in ("main", kind, "automation%2Fprofile-sync%2Fprotection-probe", "feat%2Fprofile-engine-protection-probe"):
        rules = call("GET", "/rules/branches/" + branch + "?per_page=100")
        types = {r["type"] for r in rules}
        required = {"creation", "update", "deletion", "non_fast_forward"}
        if branch == "main":
            required |= {"pull_request", "required_status_checks"}
        if not required <= types:
            raise ValueError("missing ref restrictions")

def publish(kind, data, expected, main, call):
    if not SHA.fullmatch(main) or digest(data)!=expected or sorted(data)!=FILES[kind]:
        raise ValueError("candidate mismatch")
    get=lambda p:call("GET",p)
    ref=lambda name:get("/git/ref/heads/"+name)["object"]["sha"]
    if ref("main")!=main:
        raise ValueError("main drift")
    parent=ref(kind)
    if not SHA.fullmatch(parent):
        raise ValueError("invalid branch")
    base=get("/git/commits/"+parent)["tree"]["sha"]
    if not SHA.fullmatch(base):
        raise ValueError("invalid tree")
    def tree(sha):
        t=get("/git/trees/"+sha+"?recursive=1")
        if t["sha"]!=sha or t["truncated"]:
            raise ValueError("incomplete tree")
        return {e["path"]:(e["mode"],e["type"],e["sha"]) for e in t["tree"] if e["type"]!="tree"}
    old=tree(base)
    want=dict(old)
    changes=[]
    for name, b in data.items():
        entry=("100644","blob",blob_sha(b))
        if name in old and old[name][:2]!=entry[:2]:
            raise ValueError("existing path is not regular")
        if old.get(name)!=entry:
            want[name]=entry
            changes.append((name,b,entry))
    if not changes:
        return "no_change"
    entries=[]
    for name,b,e in changes:
        o=call("POST","/git/blobs",{"encoding":"base64","content":base64.b64encode(b).decode()},201)
        if o["sha"]!=e[2]:
            raise ValueError("blob mismatch")
        entries.append({"path":name,"mode":e[0],"type":e[1],"sha":e[2]})
    new=call("POST","/git/trees",{"base_tree":base,"tree":entries},201)["sha"]
    if not SHA.fullmatch(new) or tree(new)!=want:
        raise ValueError("tree mismatch")
    c=call("POST","/git/commits",{"message":"chore: refresh public profile SVGs","tree":new,"parents":[parent]},201)
    if not SHA.fullmatch(c["sha"]) or c["tree"]["sha"]!=new or [p["sha"] for p in c["parents"]]!=[parent]:
        raise ValueError("commit mismatch")
    if ref("main")!=main or ref(kind)!=parent:
        raise ValueError("ref drift")
    updated=call("PATCH","/git/refs/heads/"+kind,{"sha":c["sha"],"force":False})
    if updated["object"]["sha"]!=c["sha"]:
        raise ValueError("ref mismatch")
    return "published"

def main():
    p=argparse.ArgumentParser()
    p.add_argument("action",choices=["digest","publish"])
    p.add_argument("kind",choices=FILES.keys())
    p.add_argument("directory")
    args=p.parse_args()
    try:
        data=read_set(args.kind,args.directory)
        if args.action=="digest":
            print(digest(data))
            return 0
        if os.getenv("GITHUB_REPOSITORY")!="sherzot/sherzot" or os.getenv("GITHUB_REF")!="refs/heads/main" or os.getenv("GITHUB_EVENT_NAME") not in {"schedule","push","workflow_dispatch"}:
            raise ValueError("untrusted event")
        token=os.environ["LEGACY_APP_TOKEN"]
        if not re.fullmatch(r"ghs_[!-~]{12,1020}", token):
            raise ValueError("invalid installation credential")
        call=lambda method,path,body=None,status=200:api(token,method,path,body,status)
        verify_installation_and_rules(args.kind, call)
        print(publish(args.kind,data,os.environ["EXPECTED_DIGEST"],os.environ["GITHUB_SHA"],call))
        return 0
    except Exception:
        print("legacy publication blocked",file=sys.stderr)
        return 1

if __name__=="__main__":
    sys.exit(main())
