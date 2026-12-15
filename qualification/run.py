#!/usr/bin/env python3
"""Paired, bounded qualification for frozen Bifrost/Yggdrasil executables."""
import signal, threading
import argparse, hashlib, json, os, pathlib, re, shutil, subprocess, sys, tempfile, time

MAX_OUTPUT = 32 * 1024

def sha(path):
    h = hashlib.sha256()
    with path.open("rb") as f:
        for block in iter(lambda: f.read(1024 * 1024), b""): h.update(block)
    return h.hexdigest()

def timed_command(argv, cwd, env, timeout):
    fd, name = tempfile.mkstemp(prefix="qual-time-")
    os.close(fd)
    stats = pathlib.Path(name)
    wrapped = ["/usr/bin/time", "-l" if sys.platform == "darwin" else "-v", "-o", str(stats)] + argv
    started = time.monotonic_ns()
    def drain(stream, dest):
        with stream:
            while chunk := stream.read(65536):
                dest.extend(chunk[:max(0, MAX_OUTPUT + 1 - len(dest))])

    out, err = bytearray(), bytearray()
    timed_out = False
    try:
        p = subprocess.Popen(wrapped, cwd=cwd, env=env, start_new_session=True,
                             stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    except OSError as exc:
        stats.unlink(missing_ok=True)
        raise RuntimeError("timing wrapper unavailable") from exc
    readers = [threading.Thread(target=drain, args=(stream, dest), daemon=True)
               for stream, dest in ((p.stdout, out), (p.stderr, err))]
    for reader in readers:
        reader.start()
    try:
        p.wait(timeout=timeout)
    except subprocess.TimeoutExpired:
        timed_out = True
        try:
            os.killpg(p.pid, signal.SIGKILL)
        except ProcessLookupError:
            pass
        p.wait(timeout=5)
    for reader in readers:
        reader.join(timeout=2)
        if reader.is_alive():
            raise RuntimeError("command left an open output stream")
    elapsed = (time.monotonic_ns() - started) / 1_000_000
    raw = stats.read_text(errors="replace") if stats.exists() else ""
    stats.unlink(missing_ok=True)
    rss = None
    m = re.search(r"^\s*(\d+)\s+maximum resident set size", raw, re.I | re.M)
    if m: rss = int(m.group(1)) / 1024
    m = re.search(r"Maximum resident set size \(kbytes\):\s*(\d+)", raw)
    if m: rss = int(m.group(1))
    return {"exit_code": None if p is None else p.returncode, "timed_out": timed_out,
            "wall_ms": round(elapsed, 3), "peak_rss_kib": None if rss is None else round(rss, 1),
            "stdout": out[:MAX_OUTPUT].decode("utf-8", "replace"),
            "stderr": err[:MAX_OUTPUT].decode("utf-8", "replace"),
            "stdout_truncated": len(out) > MAX_OUTPUT, "stderr_truncated": len(err) > MAX_OUTPUT}

def scrub(text, root):
    return re.sub(r"run time: [0-9.e+-]+", "run time: <duration>", text.replace(str(root), "<scratch>"))

def binary_info(path):
    return {"label": path.name, "sha256": sha(path), "bytes": path.stat().st_size}

def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--baseline", type=pathlib.Path, required=True)
    ap.add_argument("--candidate", type=pathlib.Path, required=True)
    ap.add_argument("--host", type=pathlib.Path, required=True, help="pinned Shen/JIT stage-1 executable")
    ap.add_argument("--output", type=pathlib.Path, required=True)
    ap.add_argument("--repeat", type=int, default=3)
    ap.add_argument("--timeout", type=float, default=30)
    args = ap.parse_args()
    if not 1 <= args.repeat <= 20: ap.error("--repeat must be between 1 and 20")
    args.baseline, args.candidate, args.host = args.baseline.resolve(), args.candidate.resolve(), args.host.resolve()
    paths = {"bifrost": args.baseline / "bifrost", "yggdrasil": args.baseline / "yggdrasil",
             "candidate-bifrost": args.candidate / "bifrost", "candidate-yggdrasil": args.candidate / "yggdrasil"}
    missing = [str(p) for p in list(paths.values()) + [args.host] if not p.is_file()]
    result = {"schema": 2, "repeat": args.repeat, "timeout_seconds": args.timeout,
              "host": {"label": args.host.name, "sha256": sha(args.host)} if args.host.is_file() else {},
              "executables": {k: binary_info(p) for k, p in paths.items() if p.is_file()}, "cases": [], "comparisons": []}
    if missing:
        result.update(status="UNKNOWN", missing=missing)
        args.output.parent.mkdir(parents=True, exist_ok=True); args.output.write_text(json.dumps(result, indent=2, sort_keys=True) + "\n")
        print(json.dumps({"status": "UNKNOWN", "missing": missing}, sort_keys=True)); return 1
    env = os.environ.copy(); env["YGGDRASIL_HOST"] = str(args.host); env["BIFROST_SHEN_JIT"] = str(args.host); env.pop("GODEBUG", None)
    root = pathlib.Path(tempfile.mkdtemp(prefix="bifrost-qualification-"))
    try:
        (root / "typed.shen").write_text("(define twice { number --> number } X -> (* 2 X))\n")
        # Exercise the release binary before supplying the old binary's
        # checkout-relative data files for the paired timing comparison.
        offline = timed_command([str(paths["candidate-bifrost"]), "--impls", "shen-jit"],
                                root, env, args.timeout)
        result["comparisons"].append({"name":"standalone_corpus",
            "completed":offline["exit_code"] == 0 and not offline["timed_out"],
            "eof_cases":all(re.search(r"^" + case + r" +PASS +PASS$", offline["stdout"], re.M)
                            for case in ("lineread-eof-no-newline","read-eof-no-newline"))})
        shutil.copytree(pathlib.Path(__file__).resolve().parents[1] / "programs", root / "programs")
        commands = [("bifrost.matrix", ["--impls", "shen-jit"], 0, "bifrost"),
                    ("yggdrasil.check", ["check", "typed.shen"], 0, "yggdrasil"),
                    ("bifrost.list", ["-list"], 0, "bifrost"), ("bifrost.no_ports", ["-impls", "missing"], 2, "bifrost"),
                    ("bifrost.bad_suite", ["-suite", "/dev/null"], 2, "bifrost"), ("yggdrasil.no_args", [], 2, "yggdrasil"),
                    ("yggdrasil.bad_command", ["not-a-command"], 2, "yggdrasil"),
                    ("yggdrasil.missing_host", ["check", "/dev/null", "--host", "/dev/null"], 1, "yggdrasil")]
        for iteration in range(1, args.repeat + 1):
            for name, tail, expected, app in commands:
                pair = [app, "candidate-" + app]
                records = {}
                for key in pair if iteration % 2 else reversed(pair):
                    r = timed_command([str(paths[key])] + tail, root, env, args.timeout)
                    for field in ("stdout", "stderr"):
                        r[field] = scrub(r[field], root)
                    if name == "bifrost.matrix":
                        r["stderr"] = re.sub(r"\(\d+\.\d+s\)$", "(elapsed)", r["stderr"], flags=re.M)
                        rows = re.findall(r"^\S+ +(?:PASS|DVRG|FAIL) +(?:PASS|DIVERGE|FAIL)$",
                                          r["stdout"], re.M)
                        r["executed"] = len(rows)
                        if not rows:
                            raise RuntimeError("matrix did not execute any case")
                        r["cases_per_second"] = round(len(rows) * 1000 / r["wall_ms"], 2)
                    records[key] = r
                old, new = (records[key] for key in pair)
                equal = (not any(r["stdout_truncated"] or r["stderr_truncated"] for r in (old, new)) and old["exit_code"] == new["exit_code"] == expected and not old["timed_out"] and not new["timed_out"] and old["stdout"] == new["stdout"] and old["stderr"] == new["stderr"])
                result["cases"].append({"name": name, "iteration": iteration, "expected_exit": expected, "equal": equal, "baseline": old, "candidate": new})
        fixture = root / "fib.shen"; fixture.write_text("(define fib\n  0 -> 0\n  1 -> 1\n  N -> (+ (fib (- N 1)) (fib (- N 2))))\n")
        runner = root / "execute"
        subprocess.run(["go", "build", "-o", str(runner), "./qualification/testdata/execute.go"],
                       cwd=pathlib.Path(__file__).resolve().parents[1], timeout=120, check=True)
        outputs = {}
        for label, binary in (("baseline", paths["yggdrasil"]), ("candidate", paths["candidate-yggdrasil"])):
            out = root / label; out.mkdir()
            run = timed_command([str(binary), "shake", str(fixture), str(out), "--host", str(args.host)], root, env, args.timeout)
            downstream = timed_command([str(runner), str(out)], root, env, args.timeout)
            for record in (run, downstream):
                for field in ("stdout", "stderr"):
                    record[field] = scrub(record[field], root)
            outputs[label] = {"run": run, "files": {p.name: sha(p) for p in out.iterdir() if p.is_file()}, "downstream": downstream}
        result["actual_execution"] = outputs
        result["comparisons"].append({"name": "yggdrasil.shake", "equal_exit": outputs["baseline"]["run"]["exit_code"] == outputs["candidate"]["run"]["exit_code"] == 0,
                                      "downstream_equal": all(o["downstream"]["exit_code"] == 0 and
                                          o["downstream"]["stdout"].strip() == "55" and
                                          set(o["files"]) == {"kernel.kl","fib.kl","yggdrasil.manifest","yggdrasil.manifest.txt"}
                                          for o in outputs.values()),
                                      "stable_outputs": all(outputs["baseline"]["files"].get(f) == outputs["candidate"]["files"].get(f)
                                          for f in ("kernel.kl","yggdrasil.manifest","yggdrasil.manifest.txt"))})
        result["status"] = "PASS" if all(c["equal"] for c in result["cases"]) and all(all(v for v in c.values() if isinstance(v, bool)) for c in result["comparisons"]) else "FAIL"
    finally: shutil.rmtree(root, ignore_errors=True)
    args.output.parent.mkdir(parents=True, exist_ok=True); args.output.write_text(json.dumps(result, indent=2, sort_keys=True) + "\n")
    print(json.dumps({"status": result["status"], "cases": len(result["cases"]), "output": str(args.output)}, sort_keys=True)); return 0 if result["status"] == "PASS" else 1

if __name__ == "__main__": raise SystemExit(main())
