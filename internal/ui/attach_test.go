package ui

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/sanjeevik89/watui/internal/config"
	"github.com/sanjeevik89/watui/internal/mockbridge"
	"github.com/sanjeevik89/watui/internal/whatsapp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// oldBridgeClient talks to the harness's mock through a watbridge 0.7.1 guard,
// which turns away any POST whose body isn't JSON.
func (h *harness) oldBridgeClient() *whatsapp.BridgeClient {
	mock := h.bridge.Handler()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "Forbidden: the body must be JSON (Content-Type: application/json)", http.StatusForbidden)
			return
		}
		mock.ServeHTTP(w, r)
	}))
	h.t.Cleanup(srv.Close)
	return whatsapp.NewBridgeClient(srv.URL)
}

// attachFolder is a folder to attach from: a photo, a document, a hidden file
// and a subfolder with a file in it.
func attachFolder(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write := func(name, body string) {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644))
	}
	write("beach.jpg", "a photo of the beach")
	write("notes.pdf", "some notes")
	write(".hidden", "secret")
	write("Trips/map.png", "a map")
	return dir
}

// press sends a key without running the command it returns, so a test can look
// at the frame while that command (an upload) is still to answer.
func (h *harness) pressOnly(k string) tea.Cmd {
	next, cmd := h.m.Update(key(k))
	h.m = next.(Model)
	return cmd
}

func TestAttachSendsAPhotoWithACaption(t *testing.T) {
	h := newHarness(t, 160, 34)
	dir := attachFolder(t)
	h.m.attachDir = dir
	h.open("Priya Raman")
	jid := h.m.activeChat
	assert.Contains(t, h.footer(), "[a]: Attach", "the chat's hints offer a")

	h.keys("a")
	require.True(t, h.m.attach.open)
	screen := h.screen()
	assert.Contains(t, screen, " Attach ")
	assert.Contains(t, screen, "ATTACH · Choose a file")
	assert.Contains(t, screen, "Trips/")
	assert.Contains(t, screen, "beach.jpg")
	assert.Contains(t, screen, "notes.pdf")
	assert.NotContains(t, screen, ".hidden", "hidden files stay hidden")
	assert.Less(t, strings.Index(screen, "Trips/"), strings.Index(screen, "beach.jpg"), "folders come first")
	assert.Contains(t, screen, "3 items")

	h.typeText("be")
	assert.Equal(t, []string{"beach.jpg"}, entryNames(h.m.attach.entries))
	h.keys("tab")
	assert.Equal(t, filepath.Join(dir, "beach.jpg"), expandTyped(h.m.attach.path.Value()), "Tab completes the name")
	h.keys("enter")
	require.Equal(t, attachCaption, h.m.attach.stage)
	screen = h.screen()
	assert.Contains(t, screen, " Send file ")
	assert.Contains(t, screen, "[photo] beach.jpg · 20 B")
	assert.Contains(t, screen, "to Priya Raman")
	assert.Contains(t, screen, "Sends as a photo · Tab: send as a document")
	assert.Contains(t, screen, "ATTACH · Add a caption")
	assert.Contains(t, h.footer(), "Photo / document")
	assert.Equal(t, dir, config.LoadSettings(h.m.settingsPath).AttachDir, "the folder is remembered")

	h.typeText("Look at this")
	cmd := h.pressOnly("enter")
	require.NotNil(t, cmd)
	assert.False(t, h.m.attach.open, "the box closes while the file uploads")
	assert.Contains(t, h.m.flash, "⬆ Sending beach.jpg (20 B)...")
	assert.Contains(t, h.screen(), "[uploading…]")
	assert.Len(t, h.m.uploads, 1)

	// A reload while it uploads keeps it on screen
	h.run(h.m.loadMessagesCmd(jid))
	assert.Contains(t, h.screen(), "[uploading…]")

	h.run(cmd)
	require.Equal(t, []mockbridge.SendFileRecord{{Recipient: jid, Filename: "beach.jpg", Caption: "Look at this", Size: 20}},
		h.bridge.SentFiles())
	assert.Equal(t, "✓ Sent beach.jpg", h.m.flash)
	assert.Empty(t, h.m.uploads)
	screen = h.screen()
	assert.NotContains(t, screen, "[uploading…]")
	assert.Contains(t, screen, "Look at this")
	msgs := h.m.messages[jid]
	last := msgs[len(msgs)-1]
	assert.Equal(t, "image", last.MediaType)
	assert.Equal(t, "beach.jpg", last.Filename)
	assert.False(t, strings.HasPrefix(last.ID, "upload_"), "the bridge's copy replaced the local one")
	assert.Equal(t, 1, strings.Count(screen, "Look at this"), "it shows once")

	h.keys("right")
	assert.Contains(t, h.footer(), "[a]: Attach", "the messages' hints offer a too")
}

func entryNames(entries []attachEntry) []string {
	var out []string
	for _, e := range entries {
		out = append(out, e.name)
	}
	return out
}

func TestAttachBrowsesFolders(t *testing.T) {
	h := newHarness(t, 120, 34)
	dir := attachFolder(t)
	h.m.attachDir = dir
	h.open("Priya Raman")
	h.keys("a")

	// Enter on a folder opens it; the typed path follows
	require.Equal(t, "Trips", h.m.attach.entries[0].name)
	h.keys("enter")
	assert.Equal(t, filepath.Join(dir, "Trips")+sep, expandTyped(h.m.attach.path.Value()))
	assert.Equal(t, []string{"map.png"}, entryNames(h.m.attach.entries))

	// A typed folder without its slash gets one
	h.m.attach.path.SetValue(dir)
	h.keys("enter")
	assert.True(t, strings.HasSuffix(h.m.attach.path.Value(), "/"))
	assert.Len(t, h.m.attach.entries, 3)

	// ↓ ↑ move the highlight; a leading "." shows hidden files
	h.keys("down", "down")
	assert.Equal(t, "notes.pdf", h.m.attach.entries[h.m.attach.selected].name)
	h.keys("up")
	assert.Equal(t, "beach.jpg", h.m.attach.entries[h.m.attach.selected].name)
	h.typeText(".")
	assert.Equal(t, []string{".hidden", "beach.jpg", "notes.pdf"}, entryNames(h.m.attach.entries),
		"the hidden file, then the names with a dot in them")

	// "contains" matches come after "starts with" ones
	h.m.attach.path.SetValue(dir + "/")
	h.typeText("a")
	assert.Equal(t, []string{"beach.jpg"}, entryNames(h.m.attach.entries), "no name starts with a, beach.jpg contains it")

	// Nothing there
	h.m.attach.path.SetValue(dir + "/nope/")
	h.typeText("x")
	assert.Contains(t, h.screen(), "No folder ")
	h.keys("enter")
	assert.Contains(t, h.screen(), "No file ")
	assert.Equal(t, attachPick, h.m.attach.stage)

	// Esc closes it
	h.keys("esc")
	assert.False(t, h.m.attach.open)
	assert.Empty(t, h.bridge.SentFiles())
}

func TestAttachPasteOrDropAPath(t *testing.T) {
	h := newHarness(t, 120, 34)
	dir := t.TempDir()
	path := filepath.Join(dir, "My Photos", "sun set.jpg")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte("sunset"), 0o644))
	h.open("Priya Raman")
	h.keys("a")

	// Terminals drop a file as its quoted or escaped path
	h.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("'" + path + "' "), Paste: true})
	assert.Equal(t, path, h.m.attach.path.Value(), "the paste replaces what was typed")
	h.keys("enter")
	require.Equal(t, attachCaption, h.m.attach.stage)
	assert.Equal(t, path, h.m.attach.file.path)
	assert.Equal(t, "image", h.m.attach.file.kind)
}

func TestCleanPastedPath(t *testing.T) {
	cases := map[string]string{
		"/tmp/a.jpg":                               "/tmp/a.jpg",
		"  /tmp/a.jpg\n":                           "/tmp/a.jpg",
		"'/Users/me/My Photos/a.jpg'":              "/Users/me/My Photos/a.jpg",
		`"/Users/me/My Photos/a.jpg"`:              "/Users/me/My Photos/a.jpg",
		"file:///Users/me/My%20Photos/a.jpg":       "/Users/me/My Photos/a.jpg",
		"file://localhost/tmp/a.jpg":               "/tmp/a.jpg",
		"/mnt/chromeos/MyFiles/Downloads/scan.pdf": "/mnt/chromeos/MyFiles/Downloads/scan.pdf",
	}
	if runtime.GOOS != "windows" {
		cases[`/Users/me/My\ Photos/it\'s.jpg`] = "/Users/me/My Photos/it's.jpg"
	}
	for in, want := range cases {
		assert.Equal(t, want, cleanPastedPath(in), "%q", in)
	}
}

func TestAttachRefusesWhatCantBeSent(t *testing.T) {
	h := newHarness(t, 120, 34)
	dir := t.TempDir()
	sparse := func(name string, size int64) string {
		p := filepath.Join(dir, name)
		f, err := os.Create(p)
		require.NoError(t, err)
		require.NoError(t, f.Truncate(size))
		require.NoError(t, f.Close())
		return p
	}
	empty := sparse("empty.txt", 0)
	huge := sparse("huge.zip", maxAttachBytes+1)
	big := sparse("long.mp4", largeVideoBytes+1)
	small := sparse("short.mp4", 1024)
	doc := sparse("plan.pdf", 2048)
	h.open("Priya Raman")
	h.keys("a")

	pick := func(path string) {
		h.t.Helper()
		h.m.attach.stage = attachPick
		h.m.attach.path.SetValue(path)
		h.keys("enter")
	}
	pick(empty)
	assert.Equal(t, "empty.txt is empty", h.m.attach.note)
	assert.Contains(t, h.screen(), "empty.txt is empty")
	pick(huge)
	assert.Equal(t, "huge.zip is larger than WhatsApp's 2 GB limit", h.m.attach.note)
	assert.Equal(t, attachPick, h.m.attach.stage)

	// A big video starts as a document; Tab sends it as a video after all
	pick(big)
	require.Equal(t, attachCaption, h.m.attach.stage)
	assert.True(t, h.m.attach.asDocument)
	assert.Contains(t, h.screen(), "Videos over 64 MB go as documents · Tab: send as a video")
	h.keys("tab")
	assert.False(t, h.m.attach.asDocument)
	assert.Contains(t, h.screen(), "Sends as a video · Tab: send as a document")

	// A small one starts as a video; Tab makes it a document
	h.keys("esc")
	assert.Equal(t, attachPick, h.m.attach.stage, "Esc goes back to choosing")
	pick(small)
	assert.False(t, h.m.attach.asDocument)
	h.keys("tab")
	assert.True(t, h.m.attach.asDocument)
	assert.Contains(t, h.screen(), "[document] short.mp4")
	assert.Contains(t, h.screen(), "Sends as a document, uncompressed · Tab: send as a video")

	// A document is only ever a document
	pick(doc)
	h.keys("tab")
	assert.False(t, h.m.attach.asDocument)
	assert.Contains(t, h.screen(), "Sends as a document")
	assert.NotContains(t, h.footer(), "Tab")
}

func TestAttachSendsAsADocument(t *testing.T) {
	h := newHarness(t, 120, 34)
	dir := attachFolder(t)
	h.m.attachDir = dir
	h.open("Marcus Chen")
	h.keys("a")
	h.m.attach.path.SetValue(filepath.Join(dir, "beach.jpg"))
	h.keys("enter", "tab", "enter")
	files := h.bridge.SentFiles()
	require.Len(t, files, 1)
	assert.True(t, files[0].AsDocument)
	assert.Equal(t, "", files[0].Caption)
	msgs := h.m.messages[h.m.activeChat]
	assert.Equal(t, "document", msgs[len(msgs)-1].MediaType)
}

func TestAttachAsAReply(t *testing.T) {
	h := newHarness(t, 120, 34)
	dir := attachFolder(t)
	h.m.attachDir = dir
	h.open("Priya Raman")
	jid := h.m.activeChat
	msgs := h.m.messages[jid]
	newest := msgs[len(msgs)-1]

	h.keys("K") // pick the newest message to reply to
	require.Equal(t, newest.ID, h.m.replyToID)
	h.keys("a")
	h.m.attach.path.SetValue(filepath.Join(dir, "notes.pdf"))
	h.keys("enter")
	assert.Contains(t, h.screen(), "to Priya Raman · ↪ Priya Raman:")

	cmd := h.pressOnly("enter")
	assert.Equal(t, "", h.m.replyToID, "the pick is used up")
	pending := h.m.messages[jid][len(h.m.messages[jid])-1]
	assert.True(t, pending.Uploading)
	assert.Equal(t, MessageBody(newest), pending.QuotedText, "it shows what it replies to while it uploads")
	h.run(cmd)

	files := h.bridge.SentFiles()
	require.Len(t, files, 1)
	assert.Equal(t, newest.ID, files[0].ReplyToID)
	last := h.m.messages[jid][len(h.m.messages[jid])-1]
	assert.NotEmpty(t, last.QuotedText)
	assert.Equal(t, "notes.pdf", last.Filename)
}

func TestAttachFailureSaysNotSent(t *testing.T) {
	h := newHarness(t, 120, 34)
	dir := attachFolder(t)
	h.m.attachDir = dir
	h.open("Priya Raman")
	jid := h.m.activeChat
	h.keys("a")
	h.m.attach.path.SetValue(filepath.Join(dir, "beach.jpg"))
	h.keys("enter")
	_ = h.pressOnly("enter") // the upload never runs
	pending := h.m.messages[jid][len(h.m.messages[jid])-1]
	require.True(t, pending.Uploading)

	h.send(fileSentMsg{localID: pending.ID, jid: jid, name: "beach.jpg", err: errors.New("Not connected to WhatsApp")})
	assert.Equal(t, "✗ Could not send beach.jpg: Not connected to WhatsApp", h.m.flash)
	failed := h.m.messages[jid][len(h.m.messages[jid])-1]
	assert.False(t, failed.Uploading)
	assert.Equal(t, "Not connected to WhatsApp", failed.SendError)
	screen := h.screen()
	assert.Contains(t, screen, "[not sent]")
	assert.NotContains(t, screen, "[uploading…]")
	assert.Empty(t, h.m.uploads)
	assert.Empty(t, h.bridge.SentFiles())
}

// A bridge from before /api/send-file turns the file away with a message that
// says what to do.
func TestAttachToAnOlderBridge(t *testing.T) {
	h := newHarness(t, 120, 34)
	dir := attachFolder(t)
	h.m.attachDir = dir
	h.open("Priya Raman")
	h.m.waClient = h.oldBridgeClient()
	h.keys("a")
	h.m.attach.path.SetValue(filepath.Join(dir, "notes.pdf"))
	h.keys("enter", "enter")
	assert.Equal(t, "✗ Could not send notes.pdf: this bridge can't receive files; update watbridge", h.m.flash)
	assert.Contains(t, h.screen(), "[not sent]")
}

func TestAttachIsRefusedWhereYouCantSend(t *testing.T) {
	h := newHarness(t, 160, 34)
	h.keys("4") // status updates and channels
	for name, note := range map[string]string{"Status": statusReadOnly, "Terminal Tips": channelReadOnly} {
		h.open(name)
		h.keys("a")
		assert.False(t, h.m.attach.open, name)
		assert.Equal(t, note, h.m.flash, name)
		assert.NotContains(t, h.footer(), "Attach", name)
	}

	offline := press(readyModel(t, 100, 30), "j", "a")
	assert.False(t, offline.attach.open)
	assert.Equal(t, "Sending files needs the bridge", offline.flash)
}

// a on a chat in the list opens that chat and attaches to it.
func TestAttachFromTheChatList(t *testing.T) {
	h := newHarness(t, 120, 34)
	h.open("Priya Raman")
	h.keys("j")
	want := h.m.visibleChats()[h.m.sidebar.selectedIdx].JID
	h.keys("a")
	assert.Equal(t, want, h.m.activeChat)
	assert.Equal(t, want, h.m.attach.chat)
}

func TestAttachHelpAndFit(t *testing.T) {
	h := newHarness(t, 120, 34)
	h.keys("?")
	assert.Contains(t, h.screen(), "attach a photo or file")

	for _, size := range [][2]int{{80, 24}, {60, 18}, {160, 48}} {
		w, hgt := size[0], size[1]
		h := newHarness(t, w, hgt)
		dir := attachFolder(t)
		h.m.attachDir = dir
		h.open("Platform Team")
		h.keys("a")
		screens := map[string]string{"pick": h.view()}
		h.m.attach.path.SetValue(filepath.Join(dir, "beach.jpg"))
		h.keys("enter")
		h.typeText(strings.Repeat("a long caption ", 10))
		screens["caption"] = h.view()
		h.m.attach.path.SetValue(filepath.Join(dir, "nope", "x"))
		h.m.attach.stage = attachPick
		h.typeText("y")
		screens["note"] = h.view()
		for name, view := range screens {
			lines := strings.Split(view, "\n")
			assert.Equal(t, hgt, len(lines), "%dx%d %s: frame height", w, hgt, name)
			for i, line := range lines {
				assert.LessOrEqual(t, ansi.StringWidth(line), w, "%dx%d %s: line %d too wide: %q", w, hgt, name, i, line)
			}
		}
	}
}

func TestFileSize(t *testing.T) {
	for n, want := range map[int64]string{
		0: "0 B", 512: "512 B", 1024: "1 KB", 1536: "1.5 KB", 340 << 10: "340 KB",
		2_200_000: "2.1 MB", 64 << 20: "64 MB", 2 << 30: "2 GB",
	} {
		assert.Equal(t, want, fileSize(n), "%d", n)
	}
}

func TestAttachKinds(t *testing.T) {
	for name, want := range map[string]string{
		"a.jpg": "image", "B.JPEG": "image", "c.png": "image", "d.gif": "image", "e.webp": "image",
		"f.mp4": "video", "g.ogg": "voice", "h.opus": "voice", "i.mp3": "audio", "j.m4a": "audio", "k.aac": "audio",
		"l.pdf": "document", "m.mov": "document", "README": "document",
	} {
		assert.Equal(t, want, attachKind(name), name)
	}
	assert.Equal(t, "audio", attachFile{kind: "voice"}.mediaType(false))
	assert.Equal(t, "document", attachFile{kind: "image"}.mediaType(true))
}
