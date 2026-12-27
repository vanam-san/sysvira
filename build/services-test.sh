#!/usr/bin/env bash
# Installs a hub on Ubuntu and an agent on Fedora, in containers with systemd,
# and checks the whole life of the connection. Run build/package.sh first, then
# run this on the Docker host: build/services-test.sh VERSION
# The containers are privileged because systemd needs it. They're removed after.
set -euo pipefail
cd "$(dirname "$0")/.."
version="${1:?usage: build/services-test.sh VERSION}"
net=sysvira-test hub=sysvira-test-hub agent=sysvira-test-agent fedora=sysvira-test-fedora-package
clean() { docker rm -f "$hub" "$agent" "$fedora" >/dev/null 2>&1 || true; docker network rm "$net" >/dev/null 2>&1 || true; }
trap clean EXIT
clean
docker build -q -t sysvira-test-ubuntu - > /dev/null <<'D' &
FROM ubuntu:24.04
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends systemd systemd-sysv dbus curl ca-certificates iproute2 procps python3 && rm -rf /var/lib/apt/lists/*
CMD ["/sbin/init"]
D
docker build -q -t sysvira-test-fedora - > /dev/null <<'D' &
FROM fedora:45
RUN dnf -y install systemd iproute procps-ng python3 && dnf clean all
CMD ["/sbin/init"]
D
wait
mkdir -p .work
docker network create "$net" > /dev/null
docker run -d --privileged --name "$hub" --hostname hub --network "$net" --network-alias hub.example.lan -v "$PWD/dist:/dist:ro" sysvira-test-ubuntu > /dev/null
docker run -d --privileged --name "$agent" --hostname lab-03 --network "$net" -v "$PWD/dist:/dist:ro" sysvira-test-fedora > /dev/null
on() { docker exec -i "$@"; }
step() { echo "== $*"; }
fail() { echo "FAILED: $*"; on "$hub" journalctl -u sysvira-hub -n 20 --no-pager || true; on "$agent" journalctl -u sysvira-agent -n 20 --no-pager || true; exit 1; }
until_ok() { for _ in $(seq 60); do "$@" > /dev/null 2>&1 && return 0; sleep 0.5; done; return 1; }
for c in "$hub" "$agent"; do until_ok on "$c" systemctl list-units || fail "systemd didn't start in $c"; done

# Runs beside the rest, because it needs neither the hub nor the agent.
fedora_package() {
  step "Fedora package"
  docker run -d --privileged --name "$fedora" --hostname lab-04 -v "$PWD/dist:/dist:ro" sysvira-test-fedora > /dev/null
  until_ok on "$fedora" systemctl list-units
  on "$fedora" dnf -y install "/dist/sysvira-server-$version-linux-amd64.rpm" > /dev/null
  printf 'lab-04\n8443\nadmin\ncorrect horse battery\n' | on "$fedora" sysvira setup --hub > /dev/null
  on "$fedora" systemctl is-active sysvira-hub
  on "$fedora" dnf -y reinstall "/dist/sysvira-server-$version-linux-amd64.rpm" > /dev/null
  on "$fedora" systemctl is-active sysvira-hub
  on "$fedora" dnf -y remove sysvira-server > /dev/null
  on "$fedora" sh -c '! ls /etc/systemd/system/sysvira* 2>/dev/null'
}
fedora_package > .work/fedora-package.log 2>&1 &
packages="$!"

step "hub from the server package"
on "$hub" dpkg -i "/dist/sysvira-server-$version-linux-amd64.deb" > /dev/null
[ -z "$(on "$hub" ss -Hltn '( sport = :8443 )')" ] || fail "a port is open before setup"
printf 'hub.example.lan\n8443\nadmin\nshort\ncorrect horse battery\n' | on "$hub" sysvira setup --hub
on "$hub" systemctl is-active sysvira-hub
[ "$(on "$hub" stat -c '%a %U' /var/lib/sysvira/hub)" = "700 sysvira" ] || fail "the hub's folder isn't protected"
{ on -u nobody "$hub" sysvira hub agents 2>&1 || true; } | grep -q "only an administrator" || fail "an ordinary account can manage the hub"
on "$hub" grep -rq "correct horse" /var/lib/sysvira && fail "the password was stored"

step "agent from the standalone program"
key="$(on "$hub" sysvira hub key create --name Lab | grep ^svk_)"
on "$agent" sh -c "mkdir /tmp/x && tar -xzf /dist/sysvira-$version-linux-amd64.tar.gz -C /tmp/x sysvira"
printf '%s\nevents,services,apps\n' "$key" | on "$agent" /tmp/x/sysvira setup --agent > .work/agent-setup.log 2>&1 &
waiting="$!"
until_ok sh -c "docker exec $hub sysvira hub agents | grep -q WAITING" || { cat .work/agent-setup.log; fail "no request on the hub"; }
code="$(on "$hub" sysvira hub agents | sed -n 's/.*code //p')"
until_ok grep -q "$code" .work/agent-setup.log || fail "the codes differ"
[ "$(on "$agent" sysvira agent status --brief)" = waiting ] || fail "the agent doesn't wait"
on "$hub" sysvira hub accept lab-03
wait "$waiting" || fail "setup didn't end after accepting"
cat .work/agent-setup.log
until_ok sh -c "docker exec $hub sysvira hub agents | grep ONLINE" || fail "the agent isn't online"
on "$agent" ss -Hltunp | grep sysvira && fail "the agent opened a port"
on -u nobody "$agent" sysvira agent status
[ "$(on "$agent" stat -c '%a %U' /var/lib/sysvira/agent)" = "700 sysvira" ] || fail "the agent's folder isn't protected"

step "readings in the browser's interface"
on "$hub" python3 - <<'P' || fail "the readings are wrong"
import http.cookiejar, json, ssl, time, urllib.request
context = ssl._create_unverified_context()
web = urllib.request.build_opener(urllib.request.HTTPSHandler(context=context), urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
def ask(path, body=None):
    request = urllib.request.Request("https://hub.example.lan:8443/api/" + path, None if body is None else json.dumps(body).encode(), {"Content-Type": "application/json", "Origin": "https://hub.example.lan:8443"})
    return json.load(web.open(request, timeout=20))
ask("login", {"name": "admin", "password": "correct horse battery"})
time.sleep(12)
machine = ask("state")["machines"][0]
assert machine["online"] and machine["memory"] > 0 and machine["cpu"] is not None, machine
detail = ask("machines/%s?range=1h" % machine["id"])
last = detail["machine"]["last"]
print("apps:", [a["name"] for a in last["apps"]][:6])
processes = ask("machines/%s/list/processes" % machine["id"])
assert any(p["pid"] == 1 for p in processes["rows"])
print("processes:", len(processes["rows"]), processes["status"])
print("statuses:", {k: v["state"] for k, v in detail["machine"]["info"]["statuses"].items()})
try:
    ask("machines/%s/list/connections" % machine["id"])
    raise SystemExit("connections aren't shared, but were sent")
except urllib.error.HTTPError as error:
    assert error.code == 403
P

step "change what is shared, restart and update"
on "$agent" sysvira agent share services
until_ok sh -c "docker exec $agent sysvira agent status | grep -q 'connected'" || fail "no connection after a change"
on "$agent" sysvira agent share
on "$hub" systemctl restart sysvira-hub
sleep 3
on "$agent" /tmp/x/sysvira setup --update
until_ok sh -c "docker exec $hub sysvira hub agents | grep ONLINE" || fail "the agent didn't come back"
{ on "$hub" sh -c "cp /usr/bin/sysvira /tmp/new; /tmp/new setup --update" 2>&1 || true; } | grep "from a package" || fail "setup replaced a packaged program"
before="$(on "$hub" systemctl show -P MainPID sysvira-hub)"
on "$hub" dpkg -i "/dist/sysvira-server-$version-linux-amd64.deb" > /dev/null
[ "$before" != "$(on "$hub" systemctl show -P MainPID sysvira-hub)" ] || fail "an upgrade kept the old hub running"
until_ok sh -c "docker exec $hub sysvira hub agents | grep ONLINE" || fail "the agent didn't come back after the upgrade"

step "remove access"
on "$hub" sysvira hub remove lab-03
until_ok sh -c "[ \"\$(docker exec $agent sysvira agent status --brief)\" = removed ]" || fail "the agent doesn't know that it was removed"
sleep 7
[ "$(on "$agent" systemctl is-active sysvira-agent || true)" = inactive ] || fail "a removed agent keeps running"

step "remove everything"
on "$agent" /tmp/x/sysvira setup --remove --forget
on "$agent" sh -c '! ls /etc/systemd/system/sysvira* /usr/local/bin/sysvira /var/lib/sysvira/agent 2>/dev/null' || fail "files are left"
on "$hub" dpkg -r sysvira-server > /dev/null
on "$hub" sh -c '! ls /etc/systemd/system/sysvira* 2>/dev/null && ls -d /var/lib/sysvira/hub' || fail "removing the package"

wait "$packages" || { cat .work/fedora-package.log; fail "the Fedora package"; }
cat .work/fedora-package.log
echo "All service checks passed."
