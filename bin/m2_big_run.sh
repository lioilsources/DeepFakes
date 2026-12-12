#!/bin/sh
# Multi-day M2 claims run: one short L40S window per UTC day, articles from
# run/eval/m2_big/selection.csv (columns day,id,...). The next day's window is
# queued only after the previous day finished, and never on a UTC day that has
# already spent Brave queries. Outputs: run/eval/m2_big/day<N>/. A finished day
# has a DONE file and is skipped, so the script can simply be started again.
# est_min 180 puts the window behind the 3 h jobs already in the queue (qctl
# runs the shortest first); the window itself takes about 15 minutes.
# Run it detached (it takes days): nohup bin/m2_big_run.sh > run/m2_big_run.log 2>&1 &
set -u
cd "$(dirname "$0")/.."
BIG=run/eval/m2_big
for d in $(tail -n +2 $BIG/selection.csv | cut -d, -f1 | sort -un); do
  out=$BIG/day$d
  [ -e $out/DONE ] && continue
  mkdir -p $out
  ids=$(awk -F, -v d="$d" 'NR>1 && $1==d {printf "%s%s", s, $2; s=","}' $BIG/selection.csv)
  # The queue name is unique per attempt: qctl ls also lists finished jobs.
  python3 -I - "$d" run/brave_budget.json > $out/job.json <<'PY' || exit 1
import datetime as dt, json, sys
now = dt.datetime.now(dt.timezone.utc)
job = {"name": f"deepfake-m2-big-d{sys.argv[1]}-{now:%m%d%H%M}", "kind": "cmd", "profile": "off", "est_min": 180,
       "cmd": "GUARD_MIN=45 /srv/work/deepfake/serve_qwen36.sh",
       "note": f"Pravdomer 300 tvrzeni, den {sys.argv[1]}/3, realne ~15 min"}
try:
    s = json.load(open(sys.argv[2]))
except FileNotFoundError:
    s = {}
if s.get("day") == now.date().isoformat() and s.get("used", 0) > 0:
    nxt = now.date() + dt.timedelta(days=1)
    job["not_before"] = f"{nxt}T00:05:00Z"
print(json.dumps(job))
PY
  until ssh -o ConnectTimeout=15 -o BatchMode=yes tcloud true 2>/dev/null; do sleep 120; done
  ssh tcloud "~/bin/qctl add -" < $out/job.json || { echo "day $d: qctl add failed"; exit 1; }
  echo "day $d queued $(date): $ids"
  JOB_JSON=$out/job.json SKIP_STANCE=1 SMOKE_ARGS="--ids $ids" M2_BRAVE_DAILY_LIMIT=150 \
    bin/m2_l40s_eval.sh > $out/eval.log 2>&1
  for f in m2_smoke.csv m2_claims.jsonl m2_smoke_summary.json m2_smoke.out m2_api.log; do
    [ run/bench/$f -nt $out/job.json ] && cp run/bench/$f $out/
  done
  grep -q "^smoke 1 exit 0 " $out/eval.log || { echo "day $d FAILED $(date), see $out/eval.log"; exit 1; }
  touch $out/DONE
  echo "day $d done $(date), brave $(cat run/brave_budget.json)"
done
echo "all days done $(date)"
