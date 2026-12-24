package main

import (
	"context"
	"testing"
	"time"

	waProto "go.mau.fi/whatsmeow/binary/proto"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
)

// slowGroups answers group-info requests only once released, like WhatsApp does
// when it never answers (as for status@broadcast).
type slowGroups struct {
	release chan struct{}
	calls   chan types.JID
	name    string
}

func newSlowGroups(name string) *slowGroups {
	return &slowGroups{release: make(chan struct{}), calls: make(chan types.JID, 8), name: name}
}

func (g *slowGroups) GetGroupInfo(ctx context.Context, jid types.JID) (*types.GroupInfo, error) {
	g.calls <- jid
	select {
	case <-g.release:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return &types.GroupInfo{JID: jid, GroupName: types.GroupName{Name: g.name}}, nil
}

func TestGroupSubjectNeverWaitsOnWhatsApp(t *testing.T) {
	s := newTestStore(t)
	s.names = newNameResolver(newFakeContacts())
	s.StoreChat(grp.String(), "", time.Now())
	src := newSlowGroups("Platform Team")

	start := time.Now()
	if got := groupSubject(s, src, grp, ""); got != "" {
		t.Fatalf("unknown group = %q, want no name yet", got)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("groupSubject waited %s for WhatsApp", elapsed)
	}
	select {
	case <-src.calls:
	case <-time.After(2 * time.Second):
		t.Fatal("the group was never looked up")
	}
	// A second message from the group doesn't ask again
	if got := groupSubject(s, src, grp, ""); got != "" {
		t.Fatalf("second call = %q", got)
	}

	close(src.release)
	deadline := time.Now().Add(2 * time.Second)
	for s.storedChatName(grp.String()) != "Platform Team" {
		if time.Now().After(deadline) {
			t.Fatalf("subject never stored: %q", s.storedChatName(grp.String()))
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := groupSubject(s, src, grp, ""); got != "Platform Team" {
		t.Errorf("after the lookup = %q", got)
	}
	select {
	case jid := <-src.calls:
		t.Errorf("looked up %s twice", jid)
	default:
	}
}

func TestGroupSubjectGivesUpOnASlowAnswer(t *testing.T) {
	old := groupLookupTimeout
	groupLookupTimeout = 50 * time.Millisecond
	t.Cleanup(func() { groupLookupTimeout = old })

	s := newTestStore(t)
	s.names = newNameResolver(newFakeContacts())
	s.StoreChat(grp.String(), "", time.Now())
	src := newSlowGroups("never arrives") // never released

	groupSubject(s, src, grp, "")
	<-src.calls
	time.Sleep(200 * time.Millisecond)
	if got := s.storedChatName(grp.String()); got != "" {
		t.Errorf("stored %q after the lookup timed out", got)
	}
}

func TestBroadcastChatsNeverAskForAGroupSubject(t *testing.T) {
	s := newTestStore(t)
	s.names = newNameResolver(newFakeContacts())
	src := newSlowGroups("x")

	list := types.NewJID("1700000000", types.BroadcastServer)
	for _, jid := range []types.JID{types.StatusBroadcastJID, list, pnPriya} {
		if got := groupSubject(s, src, jid, ""); got != "" {
			t.Errorf("groupSubject(%s) = %q", jid, got)
		}
	}
	time.Sleep(50 * time.Millisecond)
	select {
	case jid := <-src.calls:
		t.Errorf("asked WhatsApp for the group info of %s", jid)
	default:
	}
	if got := broadcastName(types.StatusBroadcastJID); got != "Status" {
		t.Errorf("status name = %q", got)
	}
	if got := broadcastName(list); got != "" {
		t.Errorf("broadcast list name = %q", got)
	}
}

// A status update is stored at once and named "Status", not after its poster.
// Before, it made the bridge ask WhatsApp for group info on status@broadcast and
// wait 75 seconds for an answer that never came, holding up every other message.
func TestStatusUpdateIsStoredWithoutWaiting(t *testing.T) {
	s := newTestStore(t)
	f := newFakeContacts()
	s.names = newNameResolver(f)

	evt := &events.Message{
		Info: types.MessageInfo{
			MessageSource: types.MessageSource{
				Chat:    types.StatusBroadcastJID,
				Sender:  lidPriya,
				IsGroup: true, // whatsmeow marks broadcast chats as groups
			},
			ID:        "STATUS1",
			PushName:  "Priya",
			Timestamp: time.Now(),
		},
		Message: &waProto.Message{Conversation: proto.String("Good morning")},
	}

	done := make(chan struct{})
	go func() {
		handleMessage(nil, s, evt, waLog.Noop)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("handleMessage blocked on a status update")
	}
	if got := s.storedChatName(types.StatusBroadcastJID.String()); got != "Status" {
		t.Errorf("status chat stored as %q", got)
	}
	var n int
	s.db.QueryRow("SELECT COUNT(*) FROM messages WHERE id = 'STATUS1'").Scan(&n)
	if n != 1 {
		t.Errorf("status message stored %d times", n)
	}
}
