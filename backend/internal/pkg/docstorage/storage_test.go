package docstorage

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func isolate(t *testing.T) string {
	t.Helper()
	for _, key := range []string{"REGION", "BUCKET", "ACCESS_KEY_ID", "ACCESS_KEY_SECRET", "ENDPOINT", "SECURITY_TOKEN"} {
		t.Setenv("DEVHUB_OSS_"+key, "")
	}
	dir := t.TempDir()
	t.Setenv("DEVHUB_DOC_ASSETS_DIR", dir)
	return dir
}

func TestLocalObjectsAreImmutableAndRemainReadableAfterEnablingOSS(t *testing.T) {
	isolate(t)
	ctx := context.Background()
	key, value := "documents/ab/abc", []byte{0, 42, 255}
	for range 2 {
		if driver, err := Put(ctx, key, value, "application/octet-stream"); err != nil || driver != "local" {
			t.Fatalf("put = %s, %v", driver, err)
		}
	}
	if _, err := Put(ctx, key, []byte("changed"), "text/plain"); err == nil {
		t.Fatal("replaced existing object")
	}
	if _, err := Put(ctx, "../other", value, "text/plain"); err == nil {
		t.Fatal("accepted a path outside storage")
	}
	t.Setenv("DEVHUB_OSS_BUCKET", "private-assets")
	if _, err := Put(ctx, "other", value, "text/plain"); err == nil {
		t.Fatal("incomplete OSS configuration silently wrote to disk")
	}
	if got, err := Read(ctx, "local", key); err != nil || !bytes.Equal(got, value) {
		t.Fatalf("historic local object = %v, %v", got, err)
	}
}

func TestOSSPrivateRoundTripAndNoFallback(t *testing.T) {
	dir := isolate(t)
	const key = "documents/test"
	value := []byte{0, 127, 255}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "OSS4-HMAC-SHA256 ") {
			t.Error("request not signed by the OSS SDK")
		}
		if r.URL.Path != "/private-assets/"+key {
			http.Error(w, "denied", http.StatusForbidden)
			return
		}
		switch r.Method {
		case http.MethodPut:
			if r.Header.Get("X-Oss-Object-Acl") != "private" || r.Header.Get("X-Oss-Forbid-Overwrite") != "true" || r.Header.Get("Content-Type") != "image/png" {
				t.Error("object must be private, immutable and retain its image MIME")
			}
			if data, err := io.ReadAll(r.Body); err != nil || !bytes.Equal(data, value) {
				t.Errorf("upload = %v, %v", data, err)
			}
		case http.MethodGet:
			_, _ = w.Write(value)
		default:
			t.Errorf("unexpected method %s", r.Method)
		}
	}))
	defer server.Close()
	t.Setenv("DEVHUB_OSS_REGION", "cn-hangzhou")
	t.Setenv("DEVHUB_OSS_BUCKET", "private-assets")
	t.Setenv("DEVHUB_OSS_ACCESS_KEY_ID", "test-key")
	t.Setenv("DEVHUB_OSS_ACCESS_KEY_SECRET", "test-secret")
	t.Setenv("DEVHUB_OSS_ENDPOINT", server.URL)
	ctx := context.Background()
	driver, err := Put(ctx, key, value, "image/png")
	if err != nil || driver != "oss" {
		t.Fatalf("put = %s, %v", driver, err)
	}
	if got, err := Read(ctx, driver, key); err != nil || !bytes.Equal(got, value) {
		t.Fatalf("read = %v, %v", got, err)
	}
	if _, err := Put(ctx, "forbidden", value, "image/png"); err == nil {
		t.Fatal("OSS write failure ignored")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("unexpected local storage: %v, %v", entries, err)
	}
}
