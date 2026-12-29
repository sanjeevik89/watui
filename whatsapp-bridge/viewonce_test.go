package main

import (
	"context"
	"errors"
	"testing"
	"time"

	waProto "go.mau.fi/whatsmeow/binary/proto"
	"google.golang.org/protobuf/proto"
)

func TestViewOnceIsRecognisedInEveryWrapper(t *testing.T) {
	image := &waProto.Message{ImageMessage: &waProto.ImageMessage{}}
	wrapped := &waProto.FutureProofMessage{Message: image}
	for name, raw := range map[string]*waProto.Message{
		"v1":        {ViewOnceMessage: wrapped},
		"v2":        {ViewOnceMessageV2: wrapped},
		"extension": {ViewOnceMessageV2Extension: wrapped},
		"ephemeral": {EphemeralMessage: &waProto.FutureProofMessage{Message: &waProto.Message{ViewOnceMessageV2: wrapped}}},
		"flag":      {ImageMessage: &waProto.ImageMessage{ViewOnce: proto.Bool(true)}},
	} {
		if !isViewOnce(unwrapSynced(raw)) {
			t.Errorf("%s: not recognised as view once", name)
		}
	}
	if isViewOnce(unwrapSynced(image)) {
		t.Error("an ordinary image is not view once")
	}
}

func TestViewOnceMediaIsListedButNotDownloaded(t *testing.T) {
	s := newTestStore(t)
	chat := "15550100101@s.whatsapp.net"
	if err := s.StoreChat(chat, "", time.Now()); err != nil { // messages belong to a stored chat
		t.Fatal(err)
	}
	store := func() {
		if err := s.StoreMessage("v1", chat, "15550100101", "", time.Now(), false,
			"image", "a.jpg", "", nil, nil, nil, 0); err != nil {
			t.Fatal(err)
		}
	}
	store()
	if err := s.SetViewOnce("v1", chat); err != nil {
		t.Fatal(err)
	}
	store() // a redelivery keeps the mark

	msgs, err := s.ListMessages(chat, 10)
	if err != nil || len(msgs) != 1 || !msgs[0].ViewOnce {
		t.Fatalf("messages = %+v, %v; want one view-once message", msgs, err)
	}
	d := &mediaDownloader{store: s, dir: t.TempDir()} // no client: none is needed
	if _, err := d.Download(context.Background(), "v1", chat); !errors.Is(err, errViewOnce) {
		t.Fatalf("Download error = %v, want errViewOnce", err)
	}
}
