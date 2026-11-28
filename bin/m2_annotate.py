"""M2 claim verdict annotation: worksheet, import to gold, scoring.

  template  run/bench/m2_claims*.jsonl -> run/eval/annotation/claims_todo.csv
            One row per claim (claims from several runs are merged by article
            and overlapping quote). Blind: the model's label, stance,
            confidence and evidence are NOT in the sheet. Claims already in
            gold are skipped. --with-sources adds the model's evidence URLs,
            but that leaks the verdict (no URL = model found nothing), so it
            is off by default and not for gold annotation.
  import    filled CSV -> eval/tier1/gold/claims.jsonl (append, validated)
  score     gold vs one or more model runs: accuracy, confusion, false
            "refuted", calibration (ECE), agreement between runs

The worksheet contains article quotes and model output, so it lives in run/
(gitignored). Only the human annotation goes to eval/ (see eval/README.md).
Stdlib only; run with `python -I bin/m2_annotate.py ...`.
"""

from __future__ import annotations

import argparse
import collections
import csv
import json
import os
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
GOLD = Path(os.environ.get("PRAVDOMER_GOLD", ROOT / "eval/tier1/gold/claims.jsonl"))  # override for tests
SHEET = ROOT / "run/eval/annotation/claims_todo.csv"
ARTICLES = ROOT / "run/eval/articles"

LABELS = ["supported", "mostly_supported", "disputed", "refuted", "unverifiable"]
KINDS = ["fact", "opinion", "prediction"]
CONFIDENCE = ["high", "medium", "low"]
# Columns the annotator fills in; everything before them is context.
FILL = ["kind", "label", "confidence", "evidence_url", "evidence_passage", "evidence_retrieved", "note", "annotator"]
CONTEXT = ["key", "article", "lang", "article_url", "claim", "quote", "model_kind", "seen_in_runs"]


def load_runs(paths: list[Path]) -> list[list[dict]]:
    runs = []
    for p in paths:
        with p.open() as f:
            runs.append([json.loads(l) for l in f if l.strip()])
    return runs


def overlap(a: str, b: str) -> float:
    """Share of the shorter quote's words found in the other quote."""
    wa, wb = set(a.lower().split()), set(b.lower().split())
    if not wa or not wb:
        return 0.0
    return len(wa & wb) / min(len(wa), len(wb))


def group(runs: list[list[dict]]) -> list[dict]:
    """Merges the same claim across runs: same article, quote overlap >= 0.6."""
    groups: list[dict] = []
    for ri, run in enumerate(runs):
        for c in run:
            cl = c.get("claim") or {}
            if not cl.get("quote"):
                continue
            g = next((g for g in groups if g["article"] == c["article"] and overlap(g["quote"], cl["quote"]) >= 0.6), None)
            if g is None:
                g = {"article": c["article"], "lang": c.get("lang", ""), "quote": cl["quote"], "claim": cl.get("claim", ""),
                     "kind": cl.get("kind", ""), "runs": {}}
                groups.append(g)
            g["runs"].setdefault(ri, c)
    return groups


def gold_rows() -> list[dict]:
    if not GOLD.exists():
        return []
    with GOLD.open() as f:
        return [json.loads(l) for l in f if l.strip()]


def match_gold(gold: list[dict], article: str, quote: str) -> dict | None:
    return next((r for r in gold if r["article"] == article and overlap(r["quote"], quote) >= 0.6), None)


def article_meta() -> dict[str, dict]:
    with (ROOT / "eval/tier1/articles.csv").open() as f:
        return {r["id"]: r for r in csv.DictReader(f)}


def cmd_template(args: argparse.Namespace) -> int:
    runs = load_runs(args.runs)
    gold, meta = gold_rows(), article_meta()
    rows = []
    for g in group(runs):
        if match_gold(gold, g["article"], g["quote"]):
            continue
        urls: list[str] = []
        for c in g["runs"].values():
            for e in (c.get("verdict") or {}).get("evidence", []):
                if e.get("url") and e["url"] not in urls:
                    urls.append(e["url"])
        rows.append({"article": g["article"], "lang": g["lang"], "article_url": meta.get(g["article"], {}).get("url", ""),
                     "claim": g["claim"], "quote": g["quote"], "model_kind": g["kind"],
                     "seen_in_runs": f"{len(g['runs'])}/{len(runs)}"})
        if args.with_sources:
            rows[-1]["model_sources"] = " | ".join(urls)
    rows.sort(key=lambda r: (r["lang"], r["article"]))
    for i, r in enumerate(rows, 1):
        r["key"] = f"{r['article']}#{i}"
    args.out.parent.mkdir(parents=True, exist_ok=True)
    with args.out.open("w", newline="") as f:
        w = csv.DictWriter(f, fieldnames=CONTEXT + (["model_sources"] if args.with_sources else []) + FILL)
        w.writeheader()
        w.writerows(rows)
    print(f"{len(rows)} claims to annotate -> {args.out}", file=sys.stderr)
    return 0


def article_text(aid: str) -> str | None:
    p = ARTICLES / f"{aid}.json"
    if not p.exists():
        return None
    return json.loads(p.read_text()).get("doc", {}).get("text")


def validate(r: dict) -> list[str]:
    errs = []
    if r["kind"] not in KINDS:
        errs.append(f"kind must be one of {KINDS}")
    if r["kind"] == "fact":
        if r["label"] not in LABELS:
            errs.append(f"label must be one of {LABELS}")
        if r["label"] != "unverifiable" and not (r["evidence_url"] and r["evidence_passage"]):
            errs.append("label other than unverifiable needs evidence_url and evidence_passage")
        if r["confidence"] and r["confidence"] not in CONFIDENCE:
            errs.append(f"confidence must be one of {CONFIDENCE}")
    elif r["label"]:
        errs.append("opinion/prediction is not checked: leave label empty")
    if not r["annotator"]:
        errs.append("annotator missing")
    return errs


def cmd_import(args: argparse.Namespace) -> int:
    with args.sheet.open(newline="") as f:
        rows = [{k: (v or "").strip() for k, v in r.items()} for r in csv.DictReader(f)]
    gold = gold_rows()
    out, skipped, bad = [], 0, 0
    for r in rows:
        if not r.get("kind"):
            skipped += 1  # not annotated yet
            continue
        errs = validate(r)
        text = article_text(r["article"])
        if text is not None and r["quote"] not in text:
            errs.append("quote is not a verbatim substring of the article text")
        if errs:
            bad += 1
            print(f"{r['key']}: " + "; ".join(errs), file=sys.stderr)
            continue
        # The same claim may be annotated by a second person (10 % overlap for
        # Cohen's kappa); only the same annotator twice is a duplicate.
        mine = [g for g in gold + out if g["annotator"] == r["annotator"]]
        if match_gold(mine, r["article"], r["quote"]):
            print(f"{r['key']}: already in gold for {r['annotator']}, skipped", file=sys.stderr)
            continue
        g = {"article": r["article"], "quote": r["quote"], "claim": r["claim"], "kind": r["kind"],
             "label": r["label"] if r["kind"] == "fact" else "", "confidence": r["confidence"],
             "evidence": ([{"url": r["evidence_url"], "passage": r["evidence_passage"],
                            "retrieved": r["evidence_retrieved"]}] if r["evidence_url"] else []),
             "annotator": r["annotator"], "note": r["note"],
             # false = article text not available here, quote not checked
             "quote_verified": text is not None}
        out.append(g)
    if bad and not args.partial:
        print(f"{bad} invalid rows, nothing written (use --partial to import the valid ones)", file=sys.stderr)
        return 1
    GOLD.parent.mkdir(parents=True, exist_ok=True)
    with GOLD.open("a") as f:
        for g in out:
            f.write(json.dumps(g, ensure_ascii=False) + "\n")
    print(f"imported {len(out)}, not annotated {skipped}, invalid {bad} -> {GOLD}", file=sys.stderr)
    return 0


def cmd_score(args: argparse.Namespace) -> int:
    gold = [g for g in gold_rows() if g["kind"] == "fact"]
    runs = load_runs(args.runs)
    conf: collections.Counter = collections.Counter()
    per_lang: dict[str, list[int]] = collections.defaultdict(lambda: [0, 0])
    bins: list[list[float]] = [[0, 0, 0] for _ in range(10)]  # n, sum conf, correct
    matched = 0
    for run in runs:
        for c in run:
            cl, v = c.get("claim") or {}, c.get("verdict") or {}
            g = match_gold(gold, c["article"], cl.get("quote", ""))
            if g is None:
                continue
            matched += 1
            pred = v.get("label", "missing")
            conf[(g["label"], pred)] += 1
            if pred in ("not_checked", "missing"):
                continue
            ok = pred == g["label"]
            pl = per_lang[c.get("lang", "")]
            pl[0] += ok
            pl[1] += 1
            if pred != "unverifiable" and v.get("confidence") is not None:
                b = bins[min(9, int(v["confidence"] * 10))]
                b[0] += 1
                b[1] += v["confidence"]
                b[2] += ok
    checked = [(gl, p) for (gl, p) in conf.elements() if p not in ("not_checked", "missing")]
    n = len(checked)
    acc = sum(gl == p for gl, p in checked) / n if n else None
    false_ref = sum(1 for gl, p in checked if p == "refuted" and gl != "refuted")
    pred_ref = sum(1 for _, p in checked if p == "refuted")
    total = sum(b[0] for b in bins)
    ece = sum(abs(b[1] / b[0] - b[2] / b[0]) * b[0] for b in bins if b[0]) / total if total else None
    res = {
        "gold_facts": len(gold), "runs": len(runs), "matched": matched, "checked": n,
        "accuracy": round(acc, 3) if acc is not None else None,
        "accuracy_per_lang": {k: round(a / t, 3) for k, (a, t) in per_lang.items() if t},
        "refuted_predicted": pred_ref, "refuted_false": false_ref,
        "ece_confident_labels": round(ece, 3) if ece is not None else None,
        "confusion_gold_to_pred": {f"{gl}->{p}": k for (gl, p), k in sorted(conf.items())},
    }
    print(json.dumps(res, indent=1, ensure_ascii=False))
    return 0


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = ap.add_subparsers(dest="cmd", required=True)
    t = sub.add_parser("template")
    t.add_argument("runs", nargs="+", type=Path, help="run/bench/m2_claims*.jsonl")
    t.add_argument("--out", type=Path, default=SHEET)
    t.add_argument("--with-sources", action="store_true", help="add model evidence URLs (leaks the verdict)")
    i = sub.add_parser("import")
    i.add_argument("sheet", nargs="?", type=Path, default=SHEET)
    i.add_argument("--partial", action="store_true", help="import valid rows even if some are invalid")
    s = sub.add_parser("score")
    s.add_argument("runs", nargs="+", type=Path)
    args = ap.parse_args()
    return {"template": cmd_template, "import": cmd_import, "score": cmd_score}[args.cmd](args)


if __name__ == "__main__":
    sys.exit(main())
