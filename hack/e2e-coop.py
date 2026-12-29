#!/usr/bin/env python3
"""Plays the co-op mode for real: two installs of the game, one hosts and the
other joins through the network of this computer. For each incident: the checks
fail after setup, the wrong role cannot repair anything, the right one can, both
players are paid, and the reset leaves an empty arena.

    HOST=kubesouls-dev GUEST=kubesouls-guest hack/e2e-coop.py [options]

    --only REGEX    only the incidents that match
    --shifts FILE   also On-Call shifts for two, one JSON line each: see server/cmd/oncall -duo
    --doors         also what goes wrong at the door: password, address, dropped connection, upgrade
    --release NAME  the installed release, on both clusters
    --ports N       the first of three free ports, 18180 by default
"""
import argparse, base64, concurrent.futures, http.cookiejar, json, os, re, signal, subprocess, sys, time, urllib.error, urllib.request

root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
a = argparse.ArgumentParser(); a.add_argument("--only", default="."); a.add_argument("--shifts"); a.add_argument("--doors", action="store_true")
a.add_argument("--release", default="kubesouls"); a.add_argument("--ports", type=int, default=18180)
opt = a.parse_args()
SYS, ARENA = opt.release + "-system", opt.release + "-arena"
DEV, PLATFORM = "dev", "platform"
PASSWORD = "correct horse battery"
children = []

def ok(*t): print("ok   ", *t, flush=True)
def fail(*t): print("FAIL ", *t, flush=True); sys.exit(1)

def run(cluster, *args, stdin=None, check=True):
    env = dict(os.environ, KUBECONFIG=f"{root}/.kubeconfig" + ("" if cluster == "kubesouls" else "-" + cluster))
    p = subprocess.run(["kubectl", *args], input=stdin, capture_output=True, text=True, env=env, timeout=120)
    if check and p.returncode: fail("kubectl", *args, p.stderr)
    return p

class Game:
    """The page of a player, without the page."""
    def __init__(self, cluster, port):
        self.cluster, self.base = cluster, f"http://localhost:{port}"
        if f"kind-{cluster}" != run(cluster, "config", "current-context").stdout.strip(): fail("not the kind cluster", cluster)
        self.web = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
    def login(self):
        token = base64.b64decode(run(self.cluster, "-n", SYS, "get", "secret", "kubesouls-token", "-o", "jsonpath={.data.token}").stdout).decode()
        until("the page of " + self.cluster, lambda: self.call("login", {"token": token}, True) == "", 60)
    def call(self, path, body=None, quiet=False):
        req = urllib.request.Request(f"{self.base}/api/{path}", None if body is None else json.dumps(body).encode(), {"Origin": self.base}, method="GET" if body is None else "POST")
        try:
            with self.web.open(req, timeout=15) as r: text = r.read().decode()
            return json.loads(text) if text else ""
        except urllib.error.HTTPError as e:
            text = e.read().decode().strip()
            if quiet: return "error: " + text
            fail(self.cluster, path, body, "answers", e.code, text)
        except OSError as e:
            if quiet: return "error: " + str(e)
            raise
    def state(self): return self.call("state")
    def coop(self): return self.state()["coop"]
    def do(self, do, arg="", quiet=False): return self.call("coop/do", {"do": do, "arg": arg}, quiet)
    def link(self):
        l = self.coop().get("link") or {}
        return l.get("error") or l.get("status")

def until(what, check, seconds=60):
    end = time.time() + seconds
    while time.time() < end:
        v = check()
        if v: return v
        time.sleep(0.4)
    fail("never happened:", what)

def start(args, **env):
    p = subprocess.Popen(args, env=dict(os.environ, **env), stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, start_new_session=True)
    children.append(p); return p

def stop(p):
    try: os.killpg(p.pid, signal.SIGTERM); p.wait(10)
    except (ProcessLookupError, PermissionError, subprocess.TimeoutExpired): pass  # macOS: EPERM for a group that has already ended

host = Game(os.environ.get("HOST", "kubesouls-dev"), opt.ports + 1)
guest = Game(os.environ.get("GUEST", "kubesouls-guest"), opt.ports + 2)
# Both shells act on the cluster of the host.
def shell(side, role, script, check=True):
    pod = "toolbox-0" if side is host else "toolbox-guest-0"
    return run(host.cluster, "-n", SYS, "exec", "-i", pod, "--", "env", f"KUBECONFIG=/etc/kubesouls/kube/{role}", "sh", "-s", stdin=script, check=check)

def open_room(name, incident):
    if host.coop()["side"]: host.call("coop/close", {})
    until("an empty arena", lambda: host.state()["mission"]["phase"] == "idle", 90)
    host.call("coop/open", {"name": "Ada", "look": {}, "incident": incident})
    guest.call("coop/leave", {}, True)
    address = until("make host to be heard", lambda: host.coop()["host"].get("lan"), 40)
    guest.call("coop/join", {"address": address, "name": name, "password": PASSWORD, "look": {}})
    seen = until("an answer of the host", lambda: guest.link() not in ("checking", None) and guest.link(), 30)
    if seen in ("confirm", "changed"):
        if guest.coop()["link"]["code"] != host.coop()["host"]["code"]: fail("the two codes are different")
        guest.call("coop/confirm", {})
        seen = until("an answer of the host", lambda: guest.link() not in ("checking", seen) and guest.link(), 30)
    if seen == "waiting":
        if host.coop()["host"].get("knock") != name: fail("nobody knocks")
        host.call("coop/answer", {"yes": True})
    until("the guest in the room", lambda: guest.link() == "joined" and guest.coop().get("room"))
    until("the shell of the guest", lambda: run(host.cluster, "-n", SYS, "get", "pod", "toolbox-guest-0", "-o", "jsonpath={.status.containerStatuses[0].ready}", check=False).stdout == "true", 90)
    return address

def permissions(address):
    everything = ["pods", "deployments.apps", "statefulsets.apps", "jobs.batch", "cronjobs.batch", "configmaps", "secrets", "services", "networkpolicies.networking.k8s.io",
                  "roles.rbac.authorization.k8s.io", "rolebindings.rbac.authorization.k8s.io", "serviceaccounts", "persistentvolumeclaims", "horizontalpodautoscalers.autoscaling", "poddisruptionbudgets.policy"]
    never = (f"list pods -n {SYS}", f"get secrets -n {SYS}", "list pods -n default", "list nodes", "list namespaces", "patch pods --subresource=ephemeralcontainers", "impersonate serviceaccounts",
             "create serviceaccounts --subresource=token", "patch resourcequotas", "bind roles", "escalate roles")
    def check(role):
        ask = [f"{v} {what}" for what in everything for v in ("list", "create", "patch", "delete")] + list(never)
        got = shell(guest, role, "".join(f"kubectl auth can-i {q} 2>/dev/null;" for q in ask), check=False).stdout.split()
        mine = everything[:7] if role == DEV else everything[7:]
        want = ["yes" if v == "list" or what in mine else "no" for what in everything for v in ("list", "create", "patch", "delete")] + ["no"] * len(never)
        return [(role, q, g) for q, g, w in zip(ask, got, want) if g != w] or len(got) != len(want)
    with concurrent.futures.ThreadPoolExecutor() as pool:
        for wrong in pool.map(check, (DEV, PLATFORM)):
            if wrong: fail("permissions:", wrong)
    out = shell(guest, DEV, "kubectl get pods -n default", check=False).stderr
    if "Forbidden" not in out: fail("the guest is not Forbidden outside the arena:", out)
    def refused(role, want, script):
        p = shell(guest, role, script, check=False)
        if p.returncode == 0 or want not in p.stderr: fail(role, "was not refused:", script, p.stdout, p.stderr)
    refused(DEV, "No pod can run", """kubectl run spy --image=localhost/x --overrides='{"spec":{"serviceAccountName":"kubesouls-platform"}}'""")
    refused(DEV, "tokens of the two roles", """kubectl apply -f - <<Y
{"apiVersion":"v1","kind":"Secret","type":"kubernetes.io/service-account-token","metadata":{"name":"spy","annotations":{"kubernetes.io/service-account.name":"kubesouls-platform"}}}
Y""")
    refused(PLATFORM, "not currently held", "kubectl create role up --verb=patch --resource=deployments")
    refused(PLATFORM, "not currently held", f"kubectl create rolebinding up --role=kubesouls-dev --serviceaccount={ARENA}:kubesouls-platform")
    refused(PLATFORM, "keep their own permissions", f"kubectl create role down --verb=get --resource=pods && kubectl create rolebinding down --role=down --serviceaccount={ARENA}:kubesouls-dev")
    shell(guest, PLATFORM, "kubectl delete role down")
    refused(PLATFORM, "belongs to the game", "kubectl delete serviceaccount kubesouls-dev")
    ok("each role edits its own kinds only, reads the others, and is Forbidden outside the arena")
    lan = address.split(":")[0]
    node = run(host.cluster, "get", "nodes", "-o", "jsonpath={.items[0].status.addresses[0].address}").stdout
    for target in (f"http://kubesouls.{SYS}", f"https://{address if ':' in address else address + ':8443'}", f"http://{lan}:{opt.ports + 1}", f"http://{lan}", f"https://{node}:10250", "https://1.1.1.1"):
        if shell(guest, DEV, f"curl -ks -o /dev/null --max-time 3 {target}", check=False).returncode == 0: fail("the guest reaches", target)
    ok("from its shell the guest reaches the Kubernetes API, and neither the game, the network of the host nor the Internet")

def begin(incident, host_role):
    host.do("incident", incident)
    guest_role = PLATFORM if host_role == DEV else DEV
    host.do("role", host_role); guest.do("role", guest_role)
    guest.do("ready", "yes"); host.do("ready", "yes")
    until("the start of the game", lambda: host.state()["mission"]["phase"] == "active", 90)
    until("the game on the page of the guest", lambda: guest.state()["mission"]["phase"] == "active" and guest.state()["world"]["pods"])
    return {host_role: host, guest_role: guest}

def limits():
    cpu = mem = 0
    for ns in (SYS, ARENA):
        for p in json.loads(run(host.cluster, "-n", ns, "get", "pods", "-o", "json").stdout)["items"]:
            for c in p["spec"]["containers"]:
                l = c["resources"]["limits"]
                cpu += int(l["cpu"][:-1]) if l["cpu"].endswith("m") else int(l["cpu"]) * 1000
                mem += int(l["memory"][:-2]) * (1024 if l["memory"].endswith("Gi") else 1)
    if cpu > 2000 or mem > 2048: fail(f"limits add up to {cpu}m and {mem}Mi")
    return cpu, mem

def finish(name, begun, before):
    until("the end of " + name, lambda: host.state()["mission"]["phase"] == "completed", 150)
    cpu, mem = limits()
    until("the reward of the guest", lambda: guest.state()["mission"].get("earned"))
    for g, old in zip((host, guest), before):
        s = g.state()
        if s["mission"]["missionId"] not in s["profile"]["coop"]: fail(name, "is not in the profile of", g.cluster)
        if s["profile"]["results"] != old["results"]: fail("the campaign of", g.cluster, "changed")
        if s["mission"]["earned"]["stars"] < 1 or s["profile"]["millicores"] < old["millicores"]: fail(name, "did not pay", g.cluster, s["mission"]["earned"])
    host.do("stop")
    until("an empty arena", lambda: host.state()["mission"]["phase"] == "idle", 90)
    left = run(host.cluster, "-n", ARENA, "get", "pods,deployments,replicasets,statefulsets,jobs,cronjobs,services,configmaps,secrets,persistentvolumeclaims,serviceaccounts,horizontalpodautoscalers,poddisruptionbudgets,networkpolicies,roles,rolebindings", "-o", "name").stdout.split()
    left = [x for x in left if not re.search(r"/(kube-root-ca.crt|default|kubesouls-(base|ingress|internal|server|player|dev|platform|guest))$", x)]
    if left: fail(name, "leaves", left)
    if host.coop()["room"]["playing"]: until("the room", lambda: not host.coop()["room"]["playing"])
    ok(f"{name}: broken, solved by two, clean ({time.time() - begun:.0f}s, {cpu}m and {mem}Mi)")

def incident(name, host_role):
    begun, before = time.time(), (host.state()["profile"], guest.state()["profile"])
    who = begin(name, host_role)
    phase, files = 1, f"{root}/charts/kubesouls/coop/{name}/solutions/"
    while True:
        time.sleep(4)  # the healthy part comes up, so that the failure is the intended one
        c = host.state()["mission"]["coop"]
        for t in c["tasks"]:
            if t["done"]: fail(name, "task", t["id"], "is done before the solution")
        for t in c["tasks"]:
            script, other = open(files + t["id"] + ".sh").read(), PLATFORM if t["role"] == DEV else DEV
            p = shell(who[other], other, script, check=False)
            if p.returncode == 0 or "orbidden" not in p.stderr: fail(other, "does the task", t["id"], "of the other role:", p.stdout, p.stderr)
            p = shell(who[t["role"]], t["role"], script, check=False)
            if p.returncode: fail(name, t["id"], "the solution stopped:", p.stdout, p.stderr)
            then = files + t["id"] + "-then.sh"
            if os.path.exists(then): shell(who[other], other, open(then).read())
        if c["phase"] == c["total"]: break
        phase += 1
        until(f"phase {phase} of {name}", lambda: (host.state()["mission"].get("coop") or {}).get("phase") == phase, 90)
        if host.state()["mission"].get("budget"): 
            if phase < c["total"]: fail("the error budget started too early")
    finish(name, begun, before)

def shift(s, host_role):
    v = host.call("coop/shift", {"code": s["id"].removeprefix("coop-call-")})
    if v["id"] != s["id"]: fail("another shift", v["id"], s["id"])
    begun, before = time.time(), (host.state()["profile"], guest.state()["profile"])
    who = begin(s["id"], host_role)
    time.sleep(5)
    if all(t["done"] for t in host.state()["mission"]["coop"]["tasks"]): fail(s["id"], "is solved before the solution")
    for x in s["steps"]:
        p = shell(who[x["role"]], x["role"], "set -eu\n" + x["script"], check=False)
        if p.returncode: fail(s["id"], s["faults"], x, p.stdout, p.stderr)
    finish(f"{s['id']} ({s['faults']})", begun, before)

def upgrade(name):
    """What "make up" does to somebody who has already hosted: the server and Helm must not fight for a field."""
    env = dict(os.environ, KUBECONFIG=f"{root}/.kubeconfig" + ("" if host.cluster == "kubesouls" else "-" + host.cluster))
    for state in ("open", "closed"):
        if state == "closed":
            host.call("coop/close", {})
            until("no shell for the guest", lambda: not run(host.cluster, "-n", SYS, "get", "pod", "toolbox-guest-0", "-o", "name", check=False).stdout, 60)
        p = subprocess.run(["helm", "upgrade", opt.release, f"{root}/charts/kubesouls", "--reuse-values", "--wait", "--timeout", "2m"], capture_output=True, text=True, env=env)
        if p.returncode: fail("helm upgrade with the room", state, p.stderr)
        n = run(host.cluster, "-n", SYS, "get", "statefulset", "toolbox-guest", "-o", "jsonpath={.spec.replicas}").stdout
        if n != str(int(state == "open")): fail("after an upgrade with the room", state, "the shells of the guest are", n)
    ok("the game can be upgraded after hosting, with the room open or closed")
    for _ in range(3): open_room(name, "coop-big-release")
    ok("a room that closes and opens again at once has its shell")

def doors(address, name):
    begin("coop-big-release", DEV)
    # The connection drops, and the game waits.
    out = subprocess.run(["pkill", "-f", f"port-forward --address 0.0.0.0 service/kubesouls {opt.ports + 3}:8443"]).returncode
    if out: fail("no port-forward to stop")
    t = time.time()
    until("the host to notice", lambda: host.state()["mission"]["coop"]["held"], 20)
    until("the guest back", lambda: guest.link() == "joined" and not host.state()["mission"]["coop"]["held"], 40)
    ok(f"a dropped connection stops the clock, and is back in {time.time() - t:.0f}s")
    # The server of the host restarts in the middle of a game.
    game = host.state()["mission"]["coop"]["game"]
    run(host.cluster, "-n", SYS, "rollout", "restart", "deployment/kubesouls")
    run(host.cluster, "-n", SYS, "rollout", "status", "deployment/kubesouls", "--timeout=120s")
    until("the page of the host", lambda: isinstance(host.call("state", quiet=True), dict), 40)
    until("the same game", lambda: guest.link() == "joined" and guest.state()["mission"]["phase"] == "active" and guest.state()["mission"]["coop"]["game"] == game, 60)
    ok("the room and the game survive a restart of the server of the host")
    host.do("hint", "open-the-catalog")
    if guest.do("hint", "open-the-catalog", quiet=True) == "" or guest.do("stop", quiet=True) != "error: role": fail("the guest does what only the host may")
    host.call("coop/remove", {"name": name})
    until("the guest sent away", lambda: guest.link() == "removed", 20)
    until("the question to the host", lambda: host.coop()["room"]["asking"], 20)
    host.do("alone")
    if host.state()["mission"]["coop"]["held"]: fail("alone, the clock still waits")
    ok("a removed player is out at once, and the host goes on alone")
    host.do("stop"); until("an empty arena", lambda: host.state()["mission"]["phase"] == "idle", 90)
    host.call("coop/close", {})
    until("no shell for the guest", lambda: not run(host.cluster, "-n", SYS, "get", "pod", "toolbox-guest-0", "-o", "name", check=False).stdout, 60)
    join = lambda who, password: guest.call("coop/join", {"address": address, "name": who, "password": password, "look": {}})
    join(name, PASSWORD); until("the closed door", lambda: guest.link() == "closed", 20)
    open_room(name, "coop-big-release"); guest.call("coop/leave", {})
    join(name, "not the password"); until("the wrong password", lambda: guest.link() == "password", 20)
    guest.call("coop/join", {"address": "127.0.0.1:1", "name": name, "password": PASSWORD, "look": {}}); until("the closed port", lambda: guest.link() == "noport", 20)
    guest.call("coop/join", {"address": "192.0.2.1", "name": name, "password": PASSWORD, "look": {}}); until("the wrong address", lambda: guest.link() == "unreachable", 20)
    ok("closed room, wrong password, closed port and wrong address each have their own message")

try:
    start(["kubectl", "-n", SYS, "port-forward", "service/kubesouls", f"{opt.ports + 2}:80"], KUBECONFIG=f"{root}/.kubeconfig-{guest.cluster}")
    start([f"{root}/hack/host.sh"], CLUSTER=host.cluster, RELEASE=opt.release, PORT=str(opt.ports + 1), COOP_PORT=str(opt.ports + 3))
    host.login(); guest.login()
    until("the end of the preflight", lambda: host.state()["mission"]["phase"] != "booting" and guest.state()["mission"]["phase"] != "booting", 90)
    incidents = [m["id"] for m in host.call("coop")["incidents"] if re.search(opt.only, m["id"])]
    name = f"Linus{int(time.time()) % 100000}"
    address = open_room(name, "coop-big-release")
    ok("the guest is in the room, from", guest.cluster, "to", host.cluster, "through", address)
    shifts = [json.loads(l) for l in open(opt.shifts)] if opt.shifts else []
    if opt.doors: permissions(address)
    for i, m in enumerate(incidents): incident(m, (DEV, PLATFORM)[i % 2])
    for i, s in enumerate(shifts): shift(s, (DEV, PLATFORM)[i % 2])
    if opt.doors: upgrade(name); doors(address, name)
    host.call("coop/remove", {"name": name}); host.call("coop/close", {})
finally:
    for p in children: stop(p)
