#!/usr/bin/env python3
"""Drive the real WaTUI in a pseudo-terminal against the mock bridge.

Each scenario starts its own mock bridge on a free port and runs the real
watui binary in a pseudo-terminal, with a throwaway HOME so your settings are
never touched. It presses keys, renders the screen with pyte, and checks both
what the screen shows and what the mock bridge received.

Setup, once (pyte is the only dependency):

    python3 -m venv ~/.venvs/watui-pty
    ~/.venvs/watui-pty/bin/pip install pyte

Run from anywhere (it builds watui and the mock bridge from this checkout):

    ~/.venvs/watui-pty/bin/python -I scripts/pty_drive.py            # every scenario
    ~/.venvs/watui-pty/bin/python -I scripts/pty_drive.py forward    # one scenario
    ~/.venvs/watui-pty/bin/python -I scripts/pty_drive.py --list

Every step's screen is written to <out>/<scenario>-steps.txt. The exit status
is 1 if a check fails. macOS and Linux only (it needs a pseudo-terminal).
See docs/TESTING.md for how to add a scenario.
"""
import argparse
import fcntl
import json
import os
import pty
import select
import shutil
import signal
import socket
import struct
import subprocess
import sys
import tempfile
import termios
import time
import urllib.parse
import urllib.request

try:
    import pyte
except ImportError:
    sys.exit("pty_drive.py needs pyte:\n"
             "  python3 -m venv ~/.venvs/watui-pty && ~/.venvs/watui-pty/bin/pip install pyte\n"
             "then run it with ~/.venvs/watui-pty/bin/python -I scripts/pty_drive.py")

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))

# Keys as the terminal sends them
CTRL_K, CTRL_U, TAB, ENTER, ESC = b"\x0b", b"\x15", b"\t", b"\r", b"\x1b"
UP, DOWN, RIGHT, LEFT = b"\x1b[A", b"\x1b[B", b"\x1b[C", b"\x1b[D"


def paste(text):
    """A bracketed paste, which is how a terminal delivers a dropped file."""
    return b"\x1b[200~" + text.encode() + b"\x1b[201~"


def free_port():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


class Session:
    """One mock bridge and one watui in a pseudo-terminal, with a throwaway HOME."""

    def __init__(self, name, bin_dir, out_dir, cols, rows):
        self.name = name
        self.checks = []
        self.pid = self.bridge = None
        self.home = tempfile.mkdtemp(prefix="watui-pty-home-")
        self.addr = "127.0.0.1:%d" % free_port()
        self.log = open(os.path.join(out_dir, name + "-steps.txt"), "w")
        try:
            self._start(bin_dir, cols, rows)
        except BaseException:
            self.close()
            raise

    def _start(self, bin_dir, cols, rows):
        # No random incoming messages or auto-replies: the screen only changes when we press keys
        self.bridge = subprocess.Popen(
            [os.path.join(bin_dir, "mock-bridge"), "-addr", self.addr, "-chatter", "0", "-auto-reply=false"],
            stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        self._wait_for_bridge()

        env = dict(os.environ, HOME=self.home, WATUI_BRIDGE_URL="http://" + self.addr, TERM="xterm-256color")
        self.pid, self.fd = pty.fork()
        if self.pid == 0:
            try:
                os.execve(os.path.join(bin_dir, "watui"), ["watui"], env)
            finally:
                os._exit(127)
        fcntl.ioctl(self.fd, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols, 0, 0))
        self.screen = pyte.Screen(cols, rows)
        self.stream = pyte.ByteStream(self.screen)
        if not self.wait_for("connected", 20):
            raise RuntimeError("watui never showed 'connected'")
        self.pump(1.5)  # it asks the terminal a few questions at start-up; let those time out
        self.record("start")

    def _wait_for_bridge(self):
        deadline = time.time() + 10
        while time.time() < deadline:
            if self.bridge.poll() is not None:
                raise RuntimeError("the mock bridge exited at start-up")
            try:
                self.get("/api/chats")
                return
            except OSError:
                time.sleep(0.1)
        raise RuntimeError("the mock bridge didn't answer on " + self.addr)

    # --- the terminal ---

    def pump(self, seconds):
        """Read watui's output into the screen for a while."""
        end = time.time() + seconds
        while time.time() < end:
            ready, _, _ = select.select([self.fd], [], [], 0.05)
            if ready:
                try:
                    self.stream.feed(os.read(self.fd, 65536))
                except OSError:
                    return

    def text(self):
        return "\n".join(line.rstrip() for line in self.screen.display)

    def wait_for(self, text, timeout=5.0):
        deadline = time.time() + timeout
        while time.time() < deadline:
            if text in self.text():
                return True
            self.pump(0.1)
        return text in self.text()

    def record(self, label):
        self.log.write("==== %s\n%s\n" % (label, self.text()))
        self.log.flush()

    def press(self, label, keys, until=None, timeout=5.0, wait=0.6):
        """Send keys, then wait for `until` to show (or `wait` seconds) and record the screen."""
        os.write(self.fd, keys)
        if until is None:
            self.pump(wait)
        elif self.wait_for(until, timeout):
            self.pump(0.2)  # let the rest of the frame land
        self.record(label)
        return self.text()

    def first_line(self):
        return self.screen.display[0]

    # --- the mock bridge ---

    def get(self, path):
        with urllib.request.urlopen("http://" + self.addr + path, timeout=5) as r:
            return json.load(r)

    def chat_jid(self, name):
        for chat in self.get("/api/chats")["chats"]:
            if chat["name"] == name:
                return chat["jid"]
        raise KeyError("no chat named %r on the mock bridge" % name)

    def messages(self, name):
        jid = urllib.parse.quote(self.chat_jid(name))
        return self.get("/api/messages?limit=500&chat_jid=" + jid)["messages"]

    def sent_since(self, since):
        """Your own messages stored since `since` (Unix seconds), as (chat name, message)."""
        found = []
        for chat in self.get("/api/chats")["chats"]:
            jid = urllib.parse.quote(chat["jid"])
            for m in self.get("/api/messages?limit=500&chat_jid=" + jid)["messages"]:
                if m.get("is_from_me") and m.get("timestamp", 0) >= since:
                    found.append((chat["name"], m))
        return found

    # --- results ---

    def check(self, label, ok, detail=""):
        self.checks.append((label, bool(ok), detail))

    def close(self):
        if self.pid:
            try:
                os.write(self.fd, b"q")
                self.pump(0.3)
            except Exception:
                pass
            try:
                os.kill(self.pid, signal.SIGTERM)
            except OSError:
                pass  # it had already quit
            os.waitpid(self.pid, 0)
            self.pid = None
        if self.bridge:
            self.bridge.terminate()
            self.bridge.wait()
            self.bridge = None
        self.log.close()
        shutil.rmtree(self.home, ignore_errors=True)


# --- scenarios: each gets a fresh mock bridge, seeded with the demo chats ---

def open_chat(s, name):
    s.press("Ctrl+K", CTRL_K, until="Search")
    s.press("type " + name, name.encode())
    s.press("open " + name, ENTER, wait=1.0)


def scenario_send(s):
    """Write in a chat and send a text message."""
    since = int(time.time()) - 1
    open_chat(s, "Priya Raman")
    s.press("Tab: write", TAB)
    s.press("type the message", b"Hello from the pty driver")
    s.press("Enter: send", ENTER, wait=1.5)
    shown = s.press("Esc: leave the box", ESC)
    mine = [m for name, m in s.sent_since(since) if name == "Priya Raman"]
    s.check("the bridge got the message", any(m.get("text") == "Hello from the pty driver" for m in mine),
            [m.get("text") for m in mine])
    s.check("the chat shows it", "Hello from the pty driver" in shown)


def scenario_attach(s):
    """Attach a photo by dropping its path, add a caption and send it."""
    photos = os.path.join(s.home, "My Photos")
    os.makedirs(photos)
    photo = os.path.join(photos, "sun set.jpg")
    with open(photo, "wb") as f:
        f.write(b"\xff\xd8\xff not a real jpeg, the mock doesn't look")

    open_chat(s, "Priya Raman")
    box = s.press("a: attach", b"a", until="Choose a file")
    s.check("the Attach box opens", "Choose a file" in box)
    s.press("drop the file", paste("'" + photo + "'"), wait=0.8)
    stage = s.press("Enter: choose it", ENTER, until="Send file")
    s.check("the caption step shows", "Send file" in stage)
    s.press("type a caption", b"From the pty driver")
    done = s.press("Enter: send", ENTER, until="Sent sun set.jpg", timeout=10)
    s.check("the flash says it was sent", "Sent sun set.jpg" in done)
    last = next((m for m in reversed(s.messages("Priya Raman")) if m.get("is_from_me")), {})
    s.check("the bridge got the photo with its caption",
            (last.get("media_type"), last.get("filename"), last.get("text"))
            == ("image", "sun set.jpg", "From the pty driver"),
            {k: last.get(k) for k in ("media_type", "filename", "text")})


def scenario_forward(s):
    """Forward Priya's newest message to two chats, then hit the one-group limit."""
    since = int(time.time()) - 1
    open_chat(s, "Priya Raman")
    box = s.press("f: forward", b"f", until="FORWARD")
    s.check("the Forward box opens with the message", "FORWARD" in box and "Can you let Sam know?" in box)
    s.press("filter Sam", b"Sam Okafor")
    marked = s.press("Tab: mark Sam", TAB, until="(1/5)")
    s.check("Sam is marked (1/5)", "(1/5)" in marked)
    s.press("Ctrl+U: clear the filter", CTRL_U)
    s.press("filter Mei", b"Mei Tanaka")
    marked = s.press("Tab: mark Mei", TAB, until="(2/5)")
    s.check("Mei is marked (2/5)", "(2/5)" in marked)
    done = s.press("Enter: send", ENTER, until="Forwarded to", timeout=10)
    s.check("the flash names both chats", "Forwarded to" in done and "Sam Okafor" in done and "Mei Tanaka" in done)
    copies = {name: m.get("forwarding_score", 0) for name, m in s.sent_since(since)}
    s.check("both copies reached the bridge as forwarded once", copies == {"Sam Okafor": 1, "Mei Tanaka": 1},
            copies)

    # Sam's copy was forwarded once, so it can go to one group at most
    open_chat(s, "Sam Okafor")
    box = s.press("f: forward the copy", b"f", until="FORWARD")
    s.check("the copy is labelled [forwarded]", "[forwarded] Can you let Sam know?" in box)
    s.press("filter Family", b"Family")
    s.press("Tab: mark Family", TAB)
    s.press("Ctrl+U: clear the filter", CTRL_U)
    s.press("filter Platform Team", b"Platform Team")
    refused = s.press("Tab: mark a second group", TAB, until="one group at a time")
    s.check("a second group is refused", "A forwarded message can go to one group at a time" in refused)
    s.press("Esc: close", ESC)
    s.check("Esc closes the box", "FORWARD" not in s.first_line())


def scenario_mention(s):
    """In Platform Team, pick Marcus from the @ list and send him a real mention."""
    open_chat(s, "Platform Team")
    s.press("Tab: write", TAB)
    listed = s.press("type Hi @", b"Hi @", until="Marcus Chen  +15550100102")
    s.check("@ lists the group's members, the first one picked",
            all(row in listed for row in ("▸ +15550100150", "Aisha Bello  +15550100105",
                                          "Jonas Weber  +15550100106", "Marcus Chen  +15550100102")))
    s.check("the footer shows the list's keys", "[Enter/Tab]: Mention" in listed)
    filtered = s.press("type mar", b"mar", until="▸ Marcus Chen")
    s.check("typing filters the list", "▸ Marcus Chen" in filtered and "Aisha Bello  +15550100105" not in filtered)
    inserted = s.press("Tab: insert Marcus", TAB, until="> Hi @Marcus Chen")
    s.check("Tab inserts the name and closes the list",
            "> Hi @Marcus Chen" in inserted and "[Enter/Tab]: Mention" not in inserted)
    s.press("type the rest", b"lunch?")
    shown = s.press("Enter: send", ENTER, until="Hi @Marcus Chen lunch?", timeout=5)
    sends = s.get("/mock/sends")["sends"]
    last = sends[-1] if sends else {}
    s.check("the bridge got a real mention of Marcus",
            last.get("mentions") == [{"jid": "15550100102@s.whatsapp.net", "name": "Marcus Chen"}]
            and last.get("wire") == "Hi @15550100102 lunch?", last)
    s.check("the chat shows the name", "Hi @Marcus Chen lunch?" in shown)


SCENARIOS = {
    "send": scenario_send,
    "attach": scenario_attach,
    "forward": scenario_forward,
    "mention": scenario_mention,
}


def build(bin_dir):
    env = dict(os.environ, CGO_ENABLED="0")
    for name, pkg in (("watui", "./cmd/watui"), ("mock-bridge", "./cmd/mock-bridge")):
        subprocess.run(["go", "build", "-o", os.path.join(bin_dir, name), pkg], cwd=ROOT, env=env, check=True)


def main():
    parser = argparse.ArgumentParser(description="Drive WaTUI in a pseudo-terminal against the mock bridge.")
    parser.add_argument("scenarios", nargs="*", metavar="scenario", help="scenarios to run (default: all)")
    parser.add_argument("--list", action="store_true", help="list the scenarios and exit")
    parser.add_argument("--size", default="120x34", help="terminal size as COLSxROWS (default 120x34)")
    parser.add_argument("--out", help="directory for the step screens (default: a new temporary directory)")
    parser.add_argument("--bin", help="use watui and mock-bridge from this directory instead of building them")
    args = parser.parse_args()

    if args.list:
        for name, fn in SCENARIOS.items():
            print("%-8s %s" % (name, fn.__doc__))
        return 0
    unknown = [n for n in args.scenarios if n not in SCENARIOS]
    if unknown:
        parser.error("unknown scenario %s (choose from %s)" % (", ".join(unknown), ", ".join(SCENARIOS)))
    cols, rows = (int(n) for n in args.size.lower().split("x"))
    out_dir = args.out or tempfile.mkdtemp(prefix="watui-pty-out-")
    os.makedirs(out_dir, exist_ok=True)

    built = None
    bin_dir = args.bin
    if not bin_dir:
        built = bin_dir = tempfile.mkdtemp(prefix="watui-pty-bin-")
        print("building watui and the mock bridge...")
        build(bin_dir)

    failed = 0
    try:
        for name in args.scenarios or list(SCENARIOS):
            print("\n%s: %s" % (name, SCENARIOS[name].__doc__))
            try:
                s = Session(name, bin_dir, out_dir, cols, rows)
            except Exception as e:
                print("  FAIL  couldn't start: %s" % e)
                failed += 1
                continue
            try:
                SCENARIOS[name](s)
            except Exception as e:  # report it as a failed check and go on to the next scenario
                s.check("ran to the end", False, repr(e))
            finally:
                s.close()
            for label, ok, detail in s.checks:
                print("  %s  %s%s" % ("ok  " if ok else "FAIL", label, "" if ok or detail == "" else ": %s" % (detail,)))
                failed += not ok
    finally:
        if built:
            shutil.rmtree(built, ignore_errors=True)

    print("\nstep screens: %s" % out_dir)
    print("all checks passed" if failed == 0 else "%d check(s) failed" % failed)
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
