package fingerprint

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/klauspost/compress/zstd"
)

func TestEmbeddedInfo(t *testing.T) {
	info := Info()
	if info.BuiltAt != "2026-12-18T17:45:14.810Z" || info.Models != 84 {
		t.Fatalf("unexpected embedded info: %+v", info)
	}
	if info.Revision != "sha256:fcb574e118f6ed1a5d60594284125d9fa9c69ff1dc286b7b94fd7bf162646fd2" {
		t.Fatalf("unexpected revision: %s", info.Revision)
	}
}

func TestCacheRoundTripAndInit(t *testing.T) {
	current := active.Load()
	previousCache, _ := cachePath.Load().(string)
	defer func() {
		active.Store(current)
		if previousCache != "" {
			cachePath.Store(previousCache)
		}
	}()

	var bundle dataBundle
	if err := json.Unmarshal(detectorModelsJSON, &bundle.modelBank); err != nil {
		t.Fatal(err)
	}
	bundle.Schema, bundle.DetectorSchema = dataSchema, detectorSchema
	hash := sha256.Sum256(detectorFile)
	bundle.Files = map[string]bundleFile{detectorName: {Parts: []string{"a", "b"}, SHA256: hex.EncodeToString(hash[:])}}
	bundleBytes, err := json.Marshal(bundle)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "fingerprint.bin")
	if err := writeCache(path, bundleBytes, detectorFile); err != nil {
		t.Fatal(err)
	}
	if err := writeCache(path, bundleBytes, detectorFile); err != nil {
		t.Fatalf("replace cache: %v", err)
	}
	cached, err := readCache(path)
	if err != nil || cached.sha256 != active.Load().sha256 || cached.bank.BuiltAt != current.bank.BuiltAt {
		t.Fatalf("readCache = %+v, %v", cached, err)
	}

	olderBank := *current.bank
	olderBank.BuiltAt = "2026-12-01T00:00:00Z"
	active.Store(&Detector{bank: &olderBank, detector: current.detector, sha256: "old", source: "bundled"})
	Init(path)
	if info := Info(); info.Source != "cache" || info.BuiltAt != current.bank.BuiltAt {
		t.Fatalf("Init did not activate the cache: %+v", info)
	}
}

func TestRefreshFromOfficialBundle(t *testing.T) {
	current := active.Load()
	previousCache, _ := cachePath.Load().(string)
	defer func() {
		active.Store(current)
		if previousCache != "" {
			cachePath.Store(previousCache)
		}
	}()

	var compressed bytes.Buffer
	writer, err := zstd.NewWriter(&compressed, zstd.WithEncoderConcurrency(1))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write(detectorFile); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	encoded := compressed.Bytes()
	mid := len(encoded) / 2
	parts := [][]byte{encoded[:mid], encoded[mid:]}

	var bundle dataBundle
	if err := json.Unmarshal(detectorModelsJSON, &bundle.modelBank); err != nil {
		t.Fatal(err)
	}
	bundle.Schema, bundle.DetectorSchema = dataSchema, detectorSchema
	hash := sha256.Sum256(detectorFile)
	bundle.Files = map[string]bundleFile{detectorName: {
		Parts: []string{"part.0.zst", "part.1.zst"}, Bytes: int64(len(encoded)), SHA256: hex.EncodeToString(hash[:]),
	}}
	bundleBytes, err := json.Marshal(bundle)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bundle.json":
			_, _ = w.Write(bundleBytes)
		case "/chunks/part.0.zst":
			_, _ = w.Write(parts[0])
		case "/chunks/part.1.zst":
			_, _ = w.Write(parts[1])
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv("CODEX_EVAL_FINGERPRINT_SOURCES", server.URL)

	olderBank := *current.bank
	olderBank.BuiltAt = "2026-12-01T00:00:00Z"
	active.Store(&Detector{bank: &olderBank, detector: current.detector, sha256: "old", source: "bundled"})
	path := filepath.Join(t.TempDir(), "fingerprint.bin")
	cachePath.Store(path)

	result, err := Refresh(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !result.Updated || result.Info.Source != "online" || result.Info.BuiltAt != current.bank.BuiltAt || result.Info.Checking {
		t.Fatalf("unexpected refresh result: %+v", result)
	}
	if _, err := readCache(path); err != nil {
		t.Fatalf("refresh did not write a usable cache: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	again, err := Refresh(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if again.Updated {
		t.Fatalf("same detector should not report an update: %+v", again)
	}
}
