package whatsapp

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// SendFileOptions are the choices for sending a file.
type SendFileOptions struct {
	Caption    string
	ReplyToID  string // a stored message of the same chat to quote
	AsDocument bool   // send a photo, video or audio file as a document
}

// SendFileResponse is the bridge's answer to /api/send-file: the new message's
// ID and when it was sent (Unix seconds).
type SendFileResponse struct {
	Success   bool   `json:"success"`
	Message   string `json:"message"`
	ID        string `json:"id,omitempty"`
	Timestamp int64  `json:"timestamp,omitempty"`
}

// ErrSendFileUnsupported means the bridge can't receive files: a watbridge from
// before /api/send-file.
var ErrSendFileUnsupported = errors.New("this bridge can't receive files; update watbridge")

// SendFileTimeout bounds one upload, which for a large file over a slow
// connection takes a while.
var SendFileTimeout = 30 * time.Minute

// SendLocalFile sends the file at path to recipient. Its bytes go to the bridge
// as the request body, so this works wherever the bridge runs.
func (bc *BridgeClient) SendLocalFile(recipient, path string, opts SendFileOptions) (SendFileResponse, error) {
	f, err := os.Open(path)
	if err != nil {
		return SendFileResponse{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return SendFileResponse{}, err
	}
	if info.IsDir() {
		return SendFileResponse{}, fmt.Errorf("%s is a folder", filepath.Base(path))
	}
	return bc.SendFileFrom(recipient, filepath.Base(path), f, info.Size(), opts)
}

// SendFileFrom sends size bytes read from body to recipient as filename.
func (bc *BridgeClient) SendFileFrom(recipient, filename string, body io.Reader, size int64, opts SendFileOptions) (SendFileResponse, error) {
	q := url.Values{"recipient": {recipient}, "filename": {filename}}
	if opts.Caption != "" {
		q.Set("caption", opts.Caption)
	}
	if opts.ReplyToID != "" {
		q.Set("reply_to_id", opts.ReplyToID)
	}
	if opts.AsDocument {
		q.Set("as", "document")
	}
	if size == 0 {
		// The HTTP client takes a zero length with a body as unknown and sends
		// it chunked; with no body the bridge sees, and refuses, an empty file
		body = http.NoBody
	}
	req, err := http.NewRequest(http.MethodPost, bc.baseURL+"/api/send-file?"+q.Encode(), body)
	if err != nil {
		return SendFileResponse{}, err
	}
	req.ContentLength = size
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err := (&http.Client{Timeout: SendFileTimeout}).Do(req)
	if err != nil {
		return SendFileResponse{}, fmt.Errorf("could not reach the bridge: %w", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))

	// An older bridge: no such path (404), or its guard turns away anything but
	// JSON before looking at the path (403 "the body must be JSON")
	if resp.StatusCode == http.StatusNotFound ||
		(resp.StatusCode == http.StatusForbidden && strings.Contains(string(data), "the body must be JSON")) {
		return SendFileResponse{}, ErrSendFileUnsupported
	}
	var out SendFileResponse
	if err := json.Unmarshal(data, &out); err != nil {
		text := strings.TrimSpace(string(data))
		if text == "" {
			text = resp.Status
		}
		return SendFileResponse{}, fmt.Errorf("the bridge answered %s", text)
	}
	if !out.Success {
		if out.Message == "" {
			out.Message = resp.Status
		}
		return out, errors.New(out.Message)
	}
	return out, nil
}
