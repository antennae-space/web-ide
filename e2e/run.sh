#!/usr/bin/env bash
# Browser tests: builds nothing, uses ../bin/web-ide-pod and the front in ../pod/webdist/dist.
# Each suite gets a fresh pod (temporary data and projects folder); suites ending with "+" reuse
# the pod of the previous one (session restore tests). Usage: ./run.sh [-j N] [suite...]
# -j N (or E2E_JOBS): N workers run the suites in parallel, each one with its own temporary
# folder and block of ports (default: a quarter of the CPUs, 8 at most; -j 1: one by one).
# --shard I/N (or E2E_SHARD): only the I-th of N shares of the suites (CI jobs side by side).
# A suite running over E2E_SUITE_TIMEOUT seconds (300) is stopped and fails.
set -u
cd "$(dirname "$0")"
ROOT=$(cd .. && pwd)
# A git identity for the commits of the tests and of the pods: CI runners have none.
export GIT_AUTHOR_NAME=e2e GIT_AUTHOR_EMAIL=e2e@x GIT_COMMITTER_NAME=e2e GIT_COMMITTER_EMAIL=e2e@x
SUITES=()
JOBS=${E2E_JOBS:-}
SHARD=${E2E_SHARD:-}
while [ $# -gt 0 ]; do
  case $1 in
    -j) JOBS=$2; shift 2 ;;
    -j*) JOBS=${1#-j}; shift ;;
    --shard) SHARD=$2; shift 2 ;;
    --shard=*) SHARD=${1#--shard=}; shift ;;
    *) SUITES+=("$1"); shift ;;
  esac
done
# The longest first (their times on a CI runner): the workers end together.
ALL=(relay multipod sync features restore+ externals capabilities official database database-ssh identity plugins kanban chat renew desks speech keeper doodle lan preview todo docker editor decorations questions git agent llm harness browser push subagents quota orchestrator kanbanai editing agents kanbangit lsp langpack langpacks langinstall mousenav commands deskconsoles deskfocus popups keyboard mobile milestones projects help forwards explorer plan kanbanagents mcptools services i18n debug debugtool perf)
# A suite is suites/<name>.cjs (the core) or plugins/<id>/e2e/<name>.cjs (a built-in plugin).
suite_file() {
  local f
  for f in "suites/$1.cjs" "$ROOT"/plugins/*/e2e/"$1".cjs; do [ -f "$f" ] && { echo "$f"; return; }; done
  return 1
}
# Every suite file is in ALL, and every name of ALL has its file.
listed=" ${ALL[*]//+/} "
for f in suites/*.cjs "$ROOT"/plugins/*/e2e/*.cjs; do
  n=$(basename "$f" .cjs)
  [[ $listed == *" $n "* ]] || { echo "e2e: $f is not in the list of run.sh"; exit 1; }
done
for s in "${ALL[@]}"; do suite_file "${s%+}" >/dev/null || { echo "e2e: no file for the suite ${s%+}"; exit 1; }; done
for s in "${SUITES[@]}"; do suite_file "${s%+}" >/dev/null || { echo "e2e: unknown suite ${s%+}"; exit 1; }; done
[ ${#SUITES[@]} -eq 0 ] && SUITES=("${ALL[@]}")
# Shard I of N: the chains (a suite and the "+" ones after it) dealt in snake order, 1..N then
# N..1, so that each share gets long and short suites alike.
if [ -n "$SHARD" ]; then
  I=${SHARD%/*} N=${SHARD#*/}
  [[ $I =~ ^[0-9]+$ && $N =~ ^[0-9]+$ ]] && [ "$I" -ge 1 ] && [ "$I" -le "$N" ] || { echo "e2e: bad shard $SHARD (I/N)"; exit 1; }
  MINE=() k=-1
  for s in "${SUITES[@]}"; do
    [[ $s == *+ ]] || k=$((k + 1))
    r=$((k % (2 * N)))
    [ $r -ge "$N" ] && r=$((2 * N - 1 - r))
    [ $((r + 1)) -eq "$I" ] && MINE+=("$s")
  done
  # A "+" suite asked for without the one before it.
  [ ${#MINE[@]} -gt 0 ] && [[ ${MINE[0]} == *+ ]] && MINE[0]=${MINE[0]%+}
  [ ${#MINE[@]} -eq 0 ] && { echo "e2e: shard $SHARD has no suite"; exit 0; }
  SUITES=("${MINE[@]}")
fi
[ -d node_modules/playwright-core ] || npm install --no-audit --no-fund >/dev/null
if [ -z "$JOBS" ]; then JOBS=$(($(nproc) / 4)); [ "$JOBS" -gt 8 ] && JOBS=8; [ "$JOBS" -lt 1 ] && JOBS=1; fi
# wait -n -p needs bash 5.1.
((BASH_VERSINFO[0] * 100 + BASH_VERSINFO[1] >= 501)) || JOBS=1

# Parallel: the suites are cut into chains (a suite and the "+" ones following it), each chain
# runs as ./run.sh -j 1 in a worker; perf runs alone at the end, its measures need a quiet machine.
if [ "$JOBS" -gt 1 ]; then
  CHAINS=() SOLO=()
  for s in "${SUITES[@]}"; do
    if [[ $s == *+ ]] && [ ${#CHAINS[@]} -gt 0 ]; then CHAINS[-1]+=" $s"
    elif [ "$s" = perf ]; then SOLO+=("$s")
    else CHAINS+=("$s"); fi
  done
fi
if [ "$JOBS" -gt 1 ] && [ $((${#CHAINS[@]} + ${#SOLO[@]})) -gt 1 ]; then
  OUTS=$(mktemp -d)
  # Ports of worker k: E2E_PORT_BASE + 100k (pod), +1 (relay), +2 (TURN), +3 (fake push
  # service of the push suite), +5 (usage endpoint of Claude), +6 (web pages of the llm
  # suite, the one address web_fetch may reach: WEBIDE_WEB_ALLOW), +20 (LAN; the lan
  # suite takes up to +60 for its other pods). Below the ephemeral range of the listen(0).
  BASE=${E2E_PORT_BASE:-21000}
  declare -A SLOT NAME START
  FREE=($(seq 0 $((JOBS - 1))))
  FAILED=()
  T0=$SECONDS
  # Each worker in its own process group: an interrupt stops its pods, browsers and suites.
  set -m
  stop_all() { for p in "${!SLOT[@]}"; do kill -TERM -- "-$p" 2>/dev/null; done; wait; rm -rf "$OUTS"; exit 130; }
  trap stop_all INT TERM
  launch() {
    local slot=${FREE[0]} name=${1%% *} port
    FREE=("${FREE[@]:1}")
    port=$((BASE + 100 * slot))
    E2E_PORT=$port E2E_RELAY_PORT=$((port + 1)) E2E_TURN_PORT=$((port + 2)) E2E_PUSH_PORT=$((port + 3)) E2E_LAN_PORT=$((port + 20)) \
      E2E_POD_LOG="/tmp/web-ide-e2e-$name.pod.log" ./run.sh -j 1 $1 >"$OUTS/$name.log" 2>&1 </dev/null &
    SLOT[$!]=$slot NAME[$!]=$1 START[$!]=$SECONDS
  }
  reap() {
    local pid st
    wait -n -p pid; st=$?
    FREE+=("${SLOT[$pid]}")
    if [ $st -eq 0 ]; then printf '  ok    %3ds  %s\n' $((SECONDS - START[$pid])) "${NAME[$pid]}"
    else printf '  FAIL  %3ds  %s\n' $((SECONDS - START[$pid])) "${NAME[$pid]}"; FAILED+=("${NAME[$pid]%% *}"); fi
    unset "SLOT[$pid]" "NAME[$pid]" "START[$pid]"
  }
  echo "e2e: ${#CHAINS[@]} chains on $JOBS workers${SOLO[*]:+, then ${SOLO[*]} alone}"
  for c in "${CHAINS[@]}"; do
    [ ${#FREE[@]} -eq 0 ] && reap
    launch "$c"
  done
  while [ ${#SLOT[@]} -gt 0 ]; do reap; done
  for c in ${SOLO[@]+"${SOLO[@]}"}; do launch "$c"; reap; done
  for f in ${FAILED[@]+"${FAILED[@]}"}; do
    echo; echo "======== $f"; cat "$OUTS/$f.log"
  done
  rm -rf "$OUTS"
  echo "e2e: $((SECONDS - T0))s"
  [ ${#FAILED[@]} -eq 0 ] && { echo "e2e: all passed"; exit 0; }
  echo "e2e: failures: ${FAILED[*]}"; exit 1
fi

PORT=${E2E_PORT:-4519}
RELAY_PORT=${E2E_RELAY_PORT:-4430}
LAN_PORT=${E2E_LAN_PORT:-4520}
# Not the default 3478: the Go tests of the relay bind that one, and may run meanwhile.
TURN_PORT=${E2E_TURN_PORT:-3479}
PUSH_PORT=${E2E_PUSH_PORT:-4432}
MODELS=${E2E_MODELS:-$HOME/.cache/web-ide-e2e/models}
TMP=$(mktemp -d)
KEEPER_PID=
RELAY_PID=
stop_pod() {
  # The pod may have been restarted by its suite (keeper): its pid is in pod.pid.
  local pid
  pid=$(cat "$TMP/pod.pid" 2>/dev/null) && rm -f "$TMP/pod.pid" && {
    kill "$pid" 2>/dev/null
    while kill -0 "$pid" 2>/dev/null; do sleep 0.1; done
  }
  [ -n "$KEEPER_PID" ] || return 0
  kill "$KEEPER_PID" 2>/dev/null
  while kill -0 "$KEEPER_PID" 2>/dev/null; do sleep 0.1; done
  KEEPER_PID=
}
stop_relay() {
  [ -n "$RELAY_PID" ] || return
  kill "$RELAY_PID" 2>/dev/null
  while kill -0 "$RELAY_PID" 2>/dev/null; do sleep 0.1; done
  RELAY_PID=
}
# The relay of the relay suite (its own pid, never a pkill: the pod running the assistant
# has the same name).
start_relay() {
  # A fresh relay per suite: a relay kept from the previous suite still holds the pod record
  # of that run, and a pod with another secret is refused by it.
  rm -rf "$TMP/relaydata"
  mkdir -p "$TMP/relaydata"
  # TURN on loopback: without -turn-ip the relay advertises the machine IP, and Chromium
  # filters candidates it cannot reach; the suite asserts the pair is a relay one.
  # The push suite runs a fake push service: the relay lets its endpoints through.
  # The quota suite gives the relay a monthly TURN quota (E2E_RELAY_QUOTA), and E2E_TURN_TTL
  # shortens its credentials.
  # A fake OAuth App and webhook secret: the identity suite links GitHub up to the redirect to
  # github.com, and makes the account a supporter with a signed sponsorship event. The relay
  # looks for the VIPs its CLI writes every second (WEBIDE_LEVEL_POLL), not every 30 s.
  QUOTA=()
  [ -n "${E2E_RELAY_QUOTA:-}" ] && QUOTA=(-quota "$E2E_RELAY_QUOTA")
  WEBIDE_TURN_TTL=${E2E_TURN_TTL:-} WEBIDE_LEVEL_POLL=1s WEBIDE_GITHUB_CLIENT=e2e-client WEBIDE_GITHUB_SECRET=e2e-secret WEBIDE_GITHUB_WEBHOOK=e2e-hook "$ROOT/bin/web-ide-pod" -data "$TMP/relaydata" -addr "127.0.0.1:$RELAY_PORT" -turn-ip 127.0.0.1 -turn-port "$TURN_PORT" \
    ${QUOTA[@]+"${QUOTA[@]}"} -push-test-endpoint "http://127.0.0.1:$PUSH_PORT/push/" relay >"$TMP/relay.log" 2>&1 </dev/null &
  RELAY_PID=$!
  export E2E_RELAY_PID=$RELAY_PID
  for _ in $(seq 50); do curl -s -o /dev/null "http://127.0.0.1:$RELAY_PORT/" && break; sleep 0.1; done
}
trap 'stop_pod; stop_relay; rm -rf "$TMP"' EXIT
start_pod() {
  rm -rf "$TMP/data" "$TMP/ws" "$TMP/official"
  # No official plugin unless the suite gives some (official, database): the list of the build
  # would be downloaded by every pod.
  mkdir -p "$TMP/official/archives/current" && echo '[]' >"$TMP/official/official.json"
  # Programs a suite puts on the PATH of the pod (the server of a language pack: langpack).
  mkdir -p "$TMP/bin"
  EXTRA=()
  # The identity, sync and push suites pair the pod with the CLI, so its pod must reach the relay too.
  if [ "${1:-}" = relay ] || [ "${1:-}" = identity ] || [ "${1:-}" = sync ] || [ "${1:-}" = push ] || [ "${1:-}" = multipod ] || [ "${1:-}" = quota ] || [ "${1:-}" = renew ]; then EXTRA=(-relay "http://127.0.0.1:$RELAY_PORT" -force-turn); fi
  # The LAN link only in its suite, on loopback and with the addresses typed (no mDNS): a
  # paired pod of another suite must not take the port of the IDE's own pod.
  if [ "${1:-}" = lan ]; then EXTRA+=(-lan "127.0.0.1:$LAN_PORT" -mdns=false -name alpha)
  # The multipod suite tests *Update this pod*: alpha stands for a release, no pod installs the
  # development version a build of the source tree reports.
  elif [ "${1:-}" = multipod ]; then EXTRA+=(-lan "127.0.0.1:$LAN_PORT" -mdns=false -name alpha -preferred -pod-version v1.11.0)
  else EXTRA+=(-lan off); fi
  mkdir -p "$TMP/ws" "$TMP/data" "$MODELS"
  # Speech models are kept between runs (downloaded once from Hugging Face).
  ln -s "$MODELS" "$TMP/data/models"
  cp -r fixtures/. "$TMP/ws/"
  python3 - "$TMP/ws/demo/app.db" <<'PY'
import sqlite3, sys
c = sqlite3.connect(sys.argv[1])
c.executescript('''CREATE TABLE users(id INTEGER PRIMARY KEY, name TEXT NOT NULL, email TEXT);
CREATE INDEX users_email ON users(email);
CREATE TABLE orders(id INTEGER PRIMARY KEY, user_id INTEGER REFERENCES users(id), total REAL);''')
c.executemany('INSERT INTO users(name, email) VALUES (?, ?)', [('user%d' % i, 'u%d@x.org' % i) for i in range(250)])
c.commit()
PY
  # Global instructions and skills of the assistant come from the fixtures, not ~/.claude.
  rm -rf "$TMP/home" && cp -r home "$TMP/home"
  # The suite keeper runs the terminals in a keeper, and restarts the pod (E2E_RESTART_POD).
  if [ "$1" = keeper ]; then
    "$ROOT/bin/web-ide-pod" keeper -data "$TMP/data" >"$TMP/keeper.log" 2>&1 </dev/null &
    KEEPER_PID=$!
    for _ in $(seq 50); do [ -S "$TMP/data/keeper.sock" ] && break; sleep 0.1; done
  fi
  # The projects folder is in /tmp: another scratch folder keeps the approvals of the changes out
  # of the projects.
  cat >"$TMP/launch-pod.sh" <<EOF
WEBIDE_TEST_PLUGINS=1 XDG_DATA_HOME="$TMP/xdg" WEBIDE_OFFICIAL_DIR="$TMP/official" WEBIDE_PEER_IDLE=4s WEBIDE_INSTRUCTIONS_HOME="$TMP/home" WEBIDE_QUOTA_URL="http://127.0.0.1:$((PORT + 5))/api/oauth/usage" WEBIDE_WEB_ALLOW="127.0.0.1:$((PORT + 6))" WEBIDE_SCRATCH="$TMP/scratch" WEBIDE_CLAUDE="$ROOT/e2e/bin/claude" PATH="$TMP/bin:$ROOT/e2e/bin:$HOME/go/bin:$HOME/sdk/go/bin:$PATH" "$ROOT/bin/web-ide-pod" -addr "127.0.0.1:$PORT" -data "$TMP/data" -projects "$TMP/ws" \\
  -static "$ROOT/pod/webdist/dist" ${EXTRA[@]+"${EXTRA[@]}"} >>"$TMP/pod.log" 2>&1 </dev/null &
echo \$! >"$TMP/pod.pid"
for _ in \$(seq 50); do [ -s "$TMP/data/token" ] && curl -s -o /dev/null "http://127.0.0.1:$PORT/" && break; sleep 0.1; done
EOF
  cat >"$TMP/restart-pod.sh" <<EOF
pid=\$(cat "$TMP/pod.pid")
kill -TERM "\$pid"
while kill -0 "\$pid" 2>/dev/null; do sleep 0.1; done
bash "$TMP/launch-pod.sh"
EOF
  : >"$TMP/pod.log"
  bash "$TMP/launch-pod.sh"
}
export E2E_URL="http://127.0.0.1:$PORT" E2E_PORT="$PORT" E2E_WS="$TMP/ws" E2E_OUT="${E2E_OUT:-$TMP}" E2E_RESTART_POD="$TMP/restart-pod.sh" E2E_DATA="$TMP/data"
export E2E_LAN_PORT="$LAN_PORT" E2E_TURN_PORT="$TURN_PORT" E2E_PUSH_PORT="$PUSH_PORT" E2E_QUOTA_PORT=$((PORT + 5)) E2E_WEB_PORT=$((PORT + 6)) E2E_TMP="$TMP"
export E2E_RELAY_URL="http://127.0.0.1:$RELAY_PORT" E2E_RELAY_PORT="$RELAY_PORT" E2E_RELAY_DATA="$TMP/relaydata" E2E_RELAY_LOG="$TMP/relay.log" E2E_BIN="$ROOT/bin/web-ide-pod"
mkdir -p "$E2E_OUT"
status=0
for s in "${SUITES[@]}"; do
  if [[ $s == *+ ]]; then s=${s%+}; else
    stop_relay
    # The relay comes up first for the suites that need it: a pod started before the relay
    # fails its first dial and sits in exponential backoff.
    if [ "$s" = relay ] || [ "$s" = identity ] || [ "$s" = sync ] || [ "$s" = push ] || [ "$s" = multipod ] || [ "$s" = quota ] || [ "$s" = renew ]; then
      # The quota suite runs the relay with a monthly TURN quota (milestone 5).
      if [ "$s" = quota ]; then export E2E_RELAY_QUOTA=256KB; else unset E2E_RELAY_QUOTA; fi
      # The renew and quota suites shorten the TURN credentials: a tunnel renews them (#86).
      if [ "$s" = renew ] || [ "$s" = quota ]; then export E2E_TURN_TTL=10s; else unset E2E_TURN_TTL; fi
      start_relay
    fi
    stop_pod; start_pod "$s"
  fi
  export E2E_TOKEN=$(cat "$TMP/data/token")
  # Pod id of the relay client: the pod id + secret live in relay.json of its data folder.
  export E2E_POD_ID=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["podId"])' "$TMP/data/relay.json" 2>/dev/null)
  echo "== $s"
  timeout -k 10 "${E2E_SUITE_TIMEOUT:-300}" node "$(suite_file "$s")"
  st=$?
  [ $st -eq 124 ] || [ $st -eq 137 ] && echo "  FAIL $s stopped after ${E2E_SUITE_TIMEOUT:-300} s"
  [ $st -eq 0 ] || status=1
done
POD_LOG=${E2E_POD_LOG:-/tmp/web-ide-e2e-pod.log}
[ $status -eq 0 ] && echo "e2e: all passed" || { echo "e2e: failures (pod log: $POD_LOG)"; cp "$TMP/pod.log" "$POD_LOG" 2>/dev/null; }
exit $status
