# Answer quality check

Twenty real questions with a known answer, run through the built binary and the
real clipboard, graded by regular expression. It is the only honest way to tell
whether a change to the prompt or the pipeline made answers better or worse.

```bash
go build -o cliplm . && mv cliplm eval/
cd eval && python3 run_eval.py            # all of them
cd eval && python3 run_eval.py bat-ball   # just one
```

It needs `wl-clipboard`, Python with Pillow (for the screenshot questions), and
a configured provider. **It takes over your clipboard** for the few minutes it
runs, and restores it afterwards. It is not part of `go test`, since it costs
real model calls.

Each question is graded twice: whether the answer is correct anywhere in the
reply, and whether it is correct in the **first line** — which is what the
notification shows and what you see first when you paste.

## Results, 2026-12-23, against `claude -p` on Hyprland

| | correct | answer in first line | single-line replies |
|---|---|---|---|
| prompt before | 20/20 | 19/20 | 17/20 |
| prompt now | 19/20 | 18/20 | 19/20 |

Median 7-8 seconds a question; screenshots about 2 seconds slower than text.
All five screenshot questions were read correctly, including a table and a
block of code.

The one difference is `toc-dfa`, where the model answers "C) 4" to a question
whose answer is 3. Asked eight times under both prompts it was wrong every
time; the single correct answer in the first run came from the model
contradicting itself halfway through and happening to land on the right
option. So the prompts are equally accurate here, and the wrong answer is the
model's, not the tool's. A wrong answer arrives looking exactly as confident as
a right one.
