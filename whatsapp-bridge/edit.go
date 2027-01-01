package main

import (
    "encoding/json"
    "net/http"

    "go.mau.fi/whatsmeow"
)

// newEditHandler serves POST /api/edit.
// For now it returns 501 Not Implemented.
func newEditHandler(client *whatsmeow.Client, messageStore *MessageStore) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        if r.Method != http.MethodPost {
            http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
            return
        }
        var req EditMessageRequest
        if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
            http.Error(w, "Invalid request format", http.StatusBadRequest)
            return
        }
        if req.ChatJID == "" || req.MessageID == "" {
            http.Error(w, "chat_jid and message_id required", http.StatusBadRequest)
            return
        }

        // TODO: implement editing logic.
        w.Header().Set("Content-Type", "application/json")
        w.WriteHeader(http.StatusNotImplemented)
        json.NewEncoder(w).Encode(EditMessageResponse{Success: false, Message: "Edit not implemented yet"})
    }
}
