# Testing WaTUI

WaTUI is tested in layers, from the fastest to the one that needs your phone. Most changes need
only the first; a new feature or a release should go through all of them.

| Layer | What it shows | How | Needs |
|-------|---------------|-----|-------|
| [Go tests](#1-go-tests) | Logic, every screen, the bridge's API | `go test -race ./...` in both modules | Go |
| [By hand against the mock](#2-by-hand-against-the-mock-bridge) | How it looks and feels | `make demo` | Go |
| [Scripted terminal runs](#3-scripted-terminal-runs) | The real binary, from key press to what the bridge got | `scripts/pty_drive.py` | Go, Python 3, pyte |
| [Real WhatsApp](#5-against-real-whatsapp) | What the mock can't fake | `watbridge` and `watui` | Your phone |
| [Release check](#6-checking-a-release) | What was published | `gh release download`, `shasum` | gh |

None of the first three touch WhatsApp or your settings: they run against the mock bridge in
`internal/mockbridge`, which serves the same REST API as `watbridge` with made-up chats.

## 1. Go tests

The repository has two Go modules: WaTUI at the root and the bridge in `whatsapp-bridge/`. Run
both:

```bash
go vet ./... && go test -race -count=1 ./...
cd whatsapp-bridge && go vet ./... && go test -race -count=1 ./...
```

Before a pull request, also run `gofmt -l` on the files you changed. (A few older files aren't
gofmt-clean; leave them unless you are changing them.)

What the tests cover:

- **`internal/ui`** runs the real Bubble Tea model against the mock bridge over HTTP: it opens
  chats, presses keys and checks the rendered screen, including that every screen fits at
  80×24, 60×18 and 160×48. The harness is in `internal/ui/mock_test.go`:

  ```go
  func TestPriyasNewestMessageShows(t *testing.T) {
  	h := newHarness(t, 120, 34)  // a model wired to a fresh mock bridge
  	h.open("Priya Raman")        // open the chat (this also starts writing in it)
  	h.keys("esc")                // keys by name: "esc", "tab", "ctrl+k", "f", ...
  	assert.Contains(t, h.screen(), "Can you let Sam know?")
  }
  ```

  `h.typeText`, `h.footer`, `h.jidNamed` and `h.bridge` (the mock itself, to inject messages
  or change mutes) cover most other needs.
- **`internal/whatsapp`** tests the bridge client against small fake servers, including how it
  handles an older bridge.
- **`internal/mockbridge`** tests the mock, so the UI tests can trust it.
- **`whatsapp-bridge`** tests the bridge's handlers with an in-memory SQLite store
  (`newTestStore`) and a fake WhatsApp client (`fakeSender`), so a test can check exactly what
  would be sent, stored or refused.

To look at the screens the UI tests see, write them out and `cat` one in a true-colour terminal:

```bash
WATUI_SNAPSHOT_DIR=/tmp/watui-shots go test ./internal/ui -run TestRenderSnapshots
cat /tmp/watui-shots/02-direct-chat.ans
```

CI (`.github/workflows/test.yml`) runs both modules on Ubuntu and macOS and builds the Linux ARM
binaries, on every pull request and every push to `main`. Pushing a branch without a pull
request runs nothing.

## 2. By hand against the mock bridge

```bash
make demo
```

builds both, starts a mock on port 8089, runs WaTUI against it and stops the mock when you
quit. The mock sends a random message every 20 seconds and answers what you send to direct
chats.

For a quiet screen, and to keep your own `~/.watui/settings.json` (theme and so on) out of it,
run the two by hand with a throwaway `HOME`:

```bash
go build -o /tmp/wt/watui ./cmd/watui
go build -o /tmp/wt/mock-bridge ./cmd/mock-bridge
/tmp/wt/mock-bridge -addr 127.0.0.1:18931 -chatter 0 -auto-reply=false &
mkdir -p /tmp/wt/home
HOME=/tmp/wt/home WATUI_BRIDGE_URL=http://127.0.0.1:18931 /tmp/wt/watui
kill %1    # after you quit WaTUI
```

Build before you change `HOME`, so Go's caches stay where they are.

| Mock flag | Default | |
|-----------|---------|-|
| `-addr` | `127.0.0.1:8080` | Address to listen on |
| `-chatter` | `20s` | Time between random incoming messages; `0` turns them off |
| `-auto-reply` | `true` | Answer what you send to direct chats |
| `-empty` | `false` | Start with no chats |

Where to find things in the demo chats (`internal/mockbridge/seed.go`):

| Chat | Has |
|------|-----|
| Priya Raman | A photo, a quoted reply, and "Can you let Sam know?" as the newest message |
| Lucía Romero | A message forwarded many times |
| Mei Tanaka | A view-once photo |
| Weekend Hikers, Book Club | Muted on the "phone": always, and for 8 hours |
| Platform Team, Family | Groups: `@` in Platform Team lists Aisha Bello, Jonas Weber, Marcus Chen and +15550100150 |
| Status, Terminal Tips, Swift Parcel, Northwind Bank | Status updates, a channel and two businesses (filter `4`) |

The mock keeps everything in memory, so each start is fresh. While it runs you can ask it what it
has, as you would the real bridge:

```bash
curl -s http://127.0.0.1:18931/api/chats | python3 -m json.tool
curl -s "http://127.0.0.1:18931/api/messages?chat_jid=<jid>&limit=20" | python3 -m json.tool
curl -s http://127.0.0.1:18931/mock/sends | python3 -m json.tool
```

`/mock/sends` is the mock's own (the real bridge has no such endpoint): every text WaTUI asked it
to send, with the `mentions` that came with it, the JIDs that counted (`mentioned`) and the text
as WhatsApp would get it (`wire`, with `@<number>` for each mention).

## 3. Scripted terminal runs

`scripts/pty_drive.py` runs the real `watui` binary in a pseudo-terminal against the mock
bridge, presses keys, renders the screen with [pyte](https://github.com/selectel/pyte), and
checks both what the screen shows and what the bridge received. It catches what the Go tests
can't: the built binary, real terminal input (including a dropped file arriving as a bracketed
paste), and the whole trip to the bridge.

Set it up once (pyte is its only dependency):

```bash
python3 -m venv ~/.venvs/watui-pty
~/.venvs/watui-pty/bin/pip install pyte
```

Then, from the repository:

```bash
~/.venvs/watui-pty/bin/python -I scripts/pty_drive.py            # every scenario
~/.venvs/watui-pty/bin/python -I scripts/pty_drive.py forward    # just one
~/.venvs/watui-pty/bin/python -I scripts/pty_drive.py --list
```

```text
forward: Forward Priya's newest message to two chats, then hit the one-group limit.
  ok    the Forward box opens with the message
  ok    Sam is marked (1/5)
  ...
step screens: <temporary directory>/watui-pty-out-k2x9
all checks passed
```

It builds `watui` and `mock-bridge` from your checkout, and gives each scenario its own mock
bridge on a free port and its own throwaway `HOME`. The exit status is 1 if any check fails.
Every step's screen goes to `<out>/<scenario>-steps.txt`, which is the first place to look when
a check fails. It needs macOS or Linux.

| Option | |
|--------|-|
| `--size 100x30` | Terminal size, `COLSxROWS` (default `120x34`) |
| `--out DIR` | Where to write the step screens (default: a new temporary directory) |
| `--bin DIR` | Use `watui` and `mock-bridge` from `DIR` instead of building them, e.g. an older build to compare, or release binaries on a Linux ARM device (renamed to `watui` and `mock-bridge`) |

### Adding a scenario

A scenario is a function that takes a `Session`, presses keys and records checks. Add it to
`SCENARIOS` at the bottom of the script; its docstring is its description.

```python
def scenario_example(s):
    """One line saying what it does."""
    since = int(time.time()) - 1
    open_chat(s, "Priya Raman")                            # Ctrl+K, type the name, Enter
    shown = s.press("x: do it", b"x", until="text you expect")
    s.check("the screen shows it", "text you expect" in shown)
    mine = [m for chat, m in s.sent_since(since) if chat == "Priya Raman"]
    s.check("the bridge got it", any(m.get("text") == "..." for m in mine), mine)
```

- `s.press(label, keys, until=..., timeout=5, wait=0.6)` sends the keys, waits until `until`
  shows (or `wait` seconds without it), records the screen under `label` and returns it. Prefer
  `until`: fixed waits make a scenario slow or flaky.
- Keys are bytes as the terminal sends them: `CTRL_K`, `CTRL_U`, `TAB`, `ENTER`, `ESC`, `UP`,
  `DOWN`, `LEFT`, `RIGHT`, plain text like `b"f"`, and `paste("text")` for a bracketed paste.
- `s.text()` is the whole screen and `s.first_line()` the status bar.
- `s.messages(chat_name)` and `s.sent_since(unix_seconds)` read the mock bridge's API (message
  fields are those of `/api/messages`: `text`, `media_type`, `filename`, `forwarding_score`, ...).
  `s.get("/mock/sends")["sends"]` is what WaTUI asked the mock to send, mentions included (the
  `mention` scenario checks it).
- `s.home` is the throwaway `HOME`, for files the scenario needs (the `attach` scenario puts a
  photo there).
- Scenarios rely on the demo chats, so a change to `internal/mockbridge/seed.go` may need a
  change here.

## 4. Checking that a test can fail

A test that passes whatever the code does proves nothing. For a rule that matters, break it on
purpose and watch the test fail, then put the code back:

```bash
cd whatsapp-bridge
sed -i.bak 's/maxForwardChats = 5/maxForwardChats = 6/' forward.go   # allow 6 chats
go test -count=1 -run TestForwardLimits .                           # must FAIL
mv forward.go.bak forward.go                                        # or: git checkout -- forward.go
```

If the test still passes, it isn't checking the rule. The same works for the scripted runs: run
a scenario with `--bin` pointing at a build from before the feature, and it should fail.

## 5. Against real WhatsApp

The mock follows the API but can't fake WhatsApp itself: the forwarded and view-once flags
WhatsApp sets, real uploads and downloads (and re-uploads of old media), history sync, mutes set
on your phone, and what other people actually receive. Before a release, run the real pair:

```bash
cd whatsapp-bridge
CGO_ENABLED=0 go build -o watbridge . && ./watbridge   # scan the QR code once; data is kept in ./store
```

and, in a second terminal from the repository root:

```bash
CGO_ENABLED=0 go build -o watui ./cmd/watui && ./watui
```

Use your own "Message yourself" chat, or a second account, so you don't message people while
testing. Things worth trying for each release:

- Forward a message to yourself from the phone: WaTUI shows `[forwarded]`. Forward it from
  WaTUI with `f` to two chats, and check the phone shows it as forwarded.
- Send a photo with a caption (`a`) and see it arrive on the phone.
- Have someone send you a view-once photo: it shows `[view once]` and `d` refuses it.
- Mute a chat on the phone: no notification, and the side pane says it's muted within 30
  seconds.
- Reply to a message (pick it with `K`/`J`, press `Tab`, type, `Enter`) and check it's quoted on
  the phone.

Things to know:

- Run a `watui` and a `watbridge` from the same release, and restart `watbridge` after
  upgrading it. Most labels come from the bridge, so a new `watui` with an old bridge doesn't
  show them.
- Only messages received after you upgrade the bridge get new labels; the bridge doesn't keep
  the original messages to read them again. It keeps 48 hours of messages by default
  (`WATUI_BRIDGE_MESSAGE_RETENTION`).
- To see what the bridge stored, ask it directly:
  `curl -s "http://127.0.0.1:8080/api/messages?chat_jid=<jid>&limit=20"`.

## 6. Checking a release

Pushing a `v*` tag runs `.github/workflows/release.yml`, which publishes the Linux ARM binaries;
a tag with a `-` in it (`v0.7.2-rc.3`) becomes a pre-release. To check what was published:

```bash
mkdir /tmp/rel && cd /tmp/rel
gh release download v0.7.2 -R sanjeevik89/watui
shasum -a 256 -c SHA256SUMS-linux-arm.txt              # every binary: OK
go version -m watui-linux-arm64 | grep -E 'mod|vcs.revision'
```

`go version -m` shows the version and the commit a binary was built from (`watbridge` reports
`(devel)` as its version but has the commit). The binaries are stripped, but `grep -a -c` for a
message that only a new feature prints, such as
`grep -a -c "A forwarded message can go to one group at a time" watbridge-linux-arm64`, shows
that the feature is in.

## QR login tests

The QR login flow has its own tests in `internal/whatsapp/client_test.go`,
`internal/ui/model_test.go` and `internal/integration/integration_test.go`, run with the rest by
`go test ./...`. To run only those:

```bash
go test -v ./internal/whatsapp ./internal/ui ./internal/integration -run 'QR|Auth|Client_|Model_'
```

For trying the login by hand, see [QR_LOGIN_TEST.md](QR_LOGIN_TEST.md).
