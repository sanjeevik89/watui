package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The handler has no client here: a refused request must not reach it.
func TestSendRefusesReadOnlyChats(t *testing.T) {
	handler := newSendHandler(nil, nil)
	cases := map[string]string{
		"status@broadcast":              statusReadOnly,
		"120363000000000099@newsletter": channelReadOnly,
		"12345@broadcast":               broadcastNoLists,
	}
	for recipient, reason := range cases {
		for _, field := range []string{`"message":"hi"`, `"media_path":"/no/such/file"`} {
			body := `{"recipient":"` + recipient + `",` + field + `}`
			rec := httptest.NewRecorder()
			handler(rec, httptest.NewRequest(http.MethodPost, "/api/send", strings.NewReader(body)))
			if rec.Code != http.StatusForbidden {
				t.Errorf("%s: status = %d, want 403", body, rec.Code)
			}
			if !strings.Contains(rec.Body.String(), strings.Split(reason, "'")[0]) {
				t.Errorf("%s: body = %q, want reason %q", body, rec.Body.String(), reason)
			}
		}
	}
}

func TestRefusedRecipientAllowsChats(t *testing.T) {
	for _, recipient := range []string{"15550100101", "15550100101@s.whatsapp.net", "120363000000000001@g.us"} {
		if got := refusedRecipient(recipient); got != "" {
			t.Errorf("refusedRecipient(%s) = %q, want it allowed", recipient, got)
		}
	}
}
