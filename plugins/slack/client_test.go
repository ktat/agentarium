// plugins/slack/client_test.go
package slack

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGetMessageAndErrorMapping(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/conversations.history", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer xoxp-tok" {
			t.Errorf("auth header = %q", r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"ok":true,"messages":[{"ts":"1.2","user":"U1","text":"hi"}]}`))
	})
	mux.HandleFunc("/users.info", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":false,"error":"invalid_auth"}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	apiBaseOverride = srv.URL
	defer func() { apiBaseOverride = "" }()

	c := &APIClient{Token: AccessToken("xoxp-tok"), HTTPClient: srv.Client()}

	msg, err := c.GetMessage(context.Background(), "C1", "1.2")
	if err != nil {
		t.Fatalf("GetMessage: %v", err)
	}
	if msg.Text != "hi" || msg.User != "U1" {
		t.Errorf("msg = %+v", msg)
	}

	if _, err := c.GetUser(context.Background(), "U1"); !errors.Is(err, ErrInvalidAuth) {
		t.Errorf("GetUser err = %v, want ErrInvalidAuth", err)
	}
}

func TestGetMessageFilesAndDownload(t *testing.T) {
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	defer srv.Close()
	mux.HandleFunc("/conversations.history", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true,"messages":[{"ts":"1.2","user":"U1","text":"hi","files":[{"id":"F1","name":"invoice.pdf","mimetype":"application/pdf","url_private_download":"` + srv.URL + `/dl/F1","size":3}]}]}`))
	})
	mux.HandleFunc("/dl/F1", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer xoxp-tok" {
			t.Errorf("auth header = %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/pdf")
		_, _ = w.Write([]byte("PDF"))
	})
	mux.HandleFunc("/dl/html", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<html>login</html>"))
	})
	apiBaseOverride = srv.URL
	defer func() { apiBaseOverride = "" }()
	c := &APIClient{Token: AccessToken("xoxp-tok"), HTTPClient: srv.Client()}
	ctx := context.Background()

	msg, err := c.GetMessage(ctx, "C1", "1.2")
	if err != nil {
		t.Fatalf("GetMessage: %v", err)
	}
	if len(msg.Files) != 1 || msg.Files[0].Name != "invoice.pdf" || msg.Files[0].ID != "F1" ||
		msg.Files[0].Mimetype != "application/pdf" || msg.Files[0].Size != 3 {
		t.Fatalf("files = %+v", msg.Files)
	}

	var buf bytes.Buffer
	n, err := c.DownloadFile(ctx, msg.Files[0], &buf, 1<<20)
	if err != nil || n != 3 || buf.String() != "PDF" {
		t.Errorf("DownloadFile = %d, %q, %v", n, buf.String(), err)
	}

	html := File{ID: "F2", Name: "x.pdf", URLPrivateDownload: srv.URL + "/dl/html"}
	if _, err := c.DownloadFile(ctx, html, io.Discard, 1<<20); !errors.Is(err, ErrMissingScope) {
		t.Errorf("html err = %v, want ErrMissingScope", err)
	}
	if _, err := c.DownloadFile(ctx, msg.Files[0], io.Discard, 2); !errors.Is(err, ErrFileTooLarge) {
		t.Errorf("too large err = %v, want ErrFileTooLarge", err)
	}
}

func TestDefaultUserScopesIncludeFilesRead(t *testing.T) {
	for _, s := range DefaultUserScopes {
		if s == "files:read" {
			return
		}
	}
	t.Errorf("DefaultUserScopes = %v, want files:read", DefaultUserScopes)
}
