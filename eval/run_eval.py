"""Run every question through the real cliplm binary and grade the answers."""
import json, re, subprocess, sys, time, os
from PIL import Image, ImageDraw, ImageFont

HERE = os.path.dirname(os.path.abspath(__file__))
BIN = os.path.join(os.path.dirname(HERE), "cliplm")
ENV = dict(os.environ, XDG_CONFIG_HOME=os.path.join(HERE, "cfg"))
SANS = "/usr/share/fonts/liberation/LiberationSans-Regular.ttf"
MONO = "/usr/share/fonts/liberation/LiberationMono-Regular.ttf"


def sh(args, **kw):
    return subprocess.run(args, capture_output=True, text=True, **kw)


def clipboard_text():
    return sh(["wl-paste", "--no-newline"]).stdout


def copy_text(s):
    subprocess.run(["wl-copy"], input=s.encode(), check=True)


def render(q):
    """Draw a question as a screenshot, the way a user would capture one."""
    mono = "def " in q["q"] or "Region" in q["q"]
    font = ImageFont.truetype(MONO if mono else SANS, 26)
    lines = q["q"].split("\n")
    w = max(560, int(max(font.getlength(l) for l in lines)) + 70)
    img = Image.new("RGB", (w, 50 + 40 * len(lines)), "white")
    d = ImageDraw.Draw(img)
    for i, line in enumerate(lines):
        d.text((35, 25 + 40 * i), line, fill="#111111", font=font)
    path = os.path.join(HERE, f"{q['id']}.png")
    img.save(path)
    return path


def ask(q):
    if q["kind"] == "image":
        path = render(q)
        with open(path, "rb") as f:
            subprocess.run(["wl-copy", "--type", "image/png"], stdin=f, check=True)
    else:
        copy_text(q["q"])
    time.sleep(0.4)

    start = time.time()
    proc = sh([BIN], env=ENV, timeout=400)
    elapsed = time.time() - start
    time.sleep(0.6)
    return proc, clipboard_text(), elapsed


def main():
    questions = json.load(open(os.path.join(HERE, "questions.json")))
    only = sys.argv[1:] or None
    saved = clipboard_text()
    results = []
    try:
        for q in questions:
            if only and q["id"] not in only:
                continue
            proc, answer, elapsed = ask(q)
            first = answer.strip().split("\n")[0]
            ok = proc.returncode == 0 and re.search(q["key"], answer) is not None
            lead = re.search(q["key"], first) is not None
            results.append({**q, "answer": answer, "ok": ok, "lead": lead,
                            "secs": elapsed, "exit": proc.returncode})
            mark = "PASS" if ok and lead else ("MESSY" if ok else "FAIL")
            print(f"{mark}  {q['id']:<16} {elapsed:5.1f}s  {answer.strip()[:70]!r}", flush=True)
    finally:
        subprocess.run(["pkill", "-f", "__hold-clipboard"])
        copy_text(saved)

    json.dump(results, open(os.path.join(HERE, "results.json"), "w"), indent=1)
    passed = sum(r["ok"] for r in results)
    lead = sum(r["lead"] for r in results)
    print(f"\n{passed}/{len(results)} correct, {lead}/{len(results)} correct in the first line")
    for r in results:
        if not (r["ok"] and r["lead"]):
            print(f"  wrong: {r['id']} (exit {r['exit']}) -> {r['answer'].strip()[:160]!r}")


main()
