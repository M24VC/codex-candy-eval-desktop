package fingerprint

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/klauspost/compress/zstd"
)

const (
	ChallengeCount = 3
	dataSchema     = "lmfpd-data-v1"
	detectorSchema = "shared-detector-v2"
	detectorName   = "shared_detector.bin"
	maxBundleBytes = 16 << 20
	maxPartBytes   = 64 << 20
)

//go:embed data/shared_detector.bin
var detectorFile []byte

//go:embed data/models.json
var detectorModelsJSON []byte

//go:embed data/LICENSE
var License string

//go:embed data/enrollment-suite.json
var suiteJSON []byte

type Challenge struct {
	Instructions  string `json:"instructions,omitempty"`
	Prompt        string `json:"prompt"`
	ExpectedCount int    `json:"expected_count"`
}

var suite = func() []Challenge {
	var entries []struct {
		System        string `json:"system"`
		UserPrefix    string `json:"user_prefix"`
		Prompt        string `json:"prompt"`
		ExpectedCount int    `json:"expected_count"`
	}
	if err := json.Unmarshal(suiteJSON, &entries); err != nil {
		panic(fmt.Errorf("fingerprint: %w", err))
	}
	challenges := make([]Challenge, len(entries))
	for i, entry := range entries {
		prompt := entry.Prompt
		if entry.UserPrefix != "" {
			prompt = entry.UserPrefix + "\n\nFinal task:\n" + prompt
		}
		challenges[i] = Challenge{entry.System, prompt, entry.ExpectedCount}
	}
	return challenges
}()

func Challenges() [ChallengeCount]Challenge {
	var challenges [ChallengeCount]Challenge
	for i, index := range rand.Perm(len(suite))[:ChallengeCount] {
		challenges[i] = suite[index]
	}
	return challenges
}

type modelInfo struct {
	ID            string `json:"id"`
	DisplayName   string `json:"display_name"`
	Family        string `json:"family"`
	FamilyName    string `json:"family_name"`
	ResponseCount int    `json:"response_count"`
}

type modelBank struct {
	BuiltAt string      `json:"built_at"`
	Models  []modelInfo `json:"models"`
}

type bundleFile struct {
	Parts  []string `json:"parts"`
	Bytes  int64    `json:"bytes"`
	SHA256 string   `json:"sha256"`
}

type dataBundle struct {
	modelBank
	Schema         string                `json:"schema"`
	DetectorSchema string                `json:"detector_schema"`
	Files          map[string]bundleFile `json:"files"`
}

type Detector struct {
	bank     *modelBank
	detector *detector
	sha256   string
	source   string
}

func (d *Detector) BuiltAt() string {
	if d == nil || d.bank == nil {
		return ""
	}
	return d.bank.BuiltAt
}

type DataInfo struct {
	BuiltAt  string
	Revision string
	Models   int
	Source   string
	Checking bool
}

type UpdateResult struct {
	Info    DataInfo
	Updated bool
}

var (
	active      atomic.Pointer[Detector]
	cachePath   atomic.Value
	checking    atomic.Bool
	refreshLock sync.Mutex
)

func init() {
	d, err := newDetectorFromBytes(detectorFile, detectorModelsJSON, "bundled")
	if err != nil {
		panic(err)
	}
	active.Store(d)
}

func newDetectorFromBytes(detectorBytes, bankBytes []byte, source string) (*Detector, error) {
	det, err := decodeDetector(detectorBytes)
	if err != nil {
		return nil, fmt.Errorf("fingerprint: decode detector: %w", err)
	}
	var bank modelBank
	if err := json.Unmarshal(bankBytes, &bank); err != nil {
		return nil, fmt.Errorf("fingerprint: decode reference bank: %w", err)
	}
	matches := bank.Models != nil && det.schema == detectorSchema && bank.BuiltAt == det.bankBuiltAt &&
		len(bank.Models) == len(det.modelIDs) && len(det.responseCounts) == len(det.modelIDs)
	for i := 0; matches && i < len(bank.Models); i++ {
		matches = bank.Models[i].ID == det.modelIDs[i] && float64(bank.Models[i].ResponseCount) == det.responseCounts[i]
	}
	if !matches {
		return nil, errors.New("fingerprint: reference bank does not match the detector")
	}
	hash := sha256.Sum256(detectorBytes)
	return &Detector{bank: &bank, detector: det, sha256: hex.EncodeToString(hash[:]), source: source}, nil
}

// Init selects the cache file and activates a newer cached bank when one is available.
func Init(path string) {
	if path == "" {
		path = defaultCachePath()
	}
	if path == "" {
		return
	}
	cachePath.Store(path)
	cached, err := readCache(path)
	if err != nil {
		return
	}
	current := active.Load()
	if current == nil || isNewer(cached.bank.BuiltAt, current.bank.BuiltAt) {
		active.Store(cached)
	}
}

// Info returns the fingerprint bank currently used for attribution.
func Info() DataInfo {
	d := active.Load()
	if d == nil {
		return DataInfo{Checking: checking.Load()}
	}
	return DataInfo{
		BuiltAt:  d.bank.BuiltAt,
		Revision: "sha256:" + d.sha256,
		Models:   len(d.bank.Models),
		Source:   d.source,
		Checking: checking.Load(),
	}
}

// Refresh downloads the latest official bank, validates it and activates it. It is safe to call repeatedly.
func Refresh(ctx context.Context) (UpdateResult, error) {
	refreshLock.Lock()
	defer refreshLock.Unlock()
	if err := ctx.Err(); err != nil {
		return refreshResult(false), err
	}
	checking.Store(true)
	defer checking.Store(false)
	current := active.Load()
	var failures []string
	for _, source := range dataSources() {
		next, updated, err := refreshFrom(ctx, source, current)
		if err == nil {
			if updated {
				active.Store(next)
			}
			return refreshResult(updated), nil
		}
		failures = append(failures, source+" ("+err.Error()+")")
	}
	return refreshResult(false), fmt.Errorf("fingerprint update failed: %s", strings.Join(failures, ", "))
}

func refreshResult(updated bool) UpdateResult {
	info := Info()
	info.Checking = false
	return UpdateResult{Info: info, Updated: updated}
}

func refreshFrom(ctx context.Context, source string, current *Detector) (*Detector, bool, error) {
	bundleBytes, err := fetchBytes(ctx, source+"bundle.json", maxBundleBytes, 20*time.Second)
	if err != nil {
		return nil, false, err
	}
	var bundle dataBundle
	if err := json.Unmarshal(bundleBytes, &bundle); err != nil {
		return nil, false, err
	}
	if bundle.Schema != dataSchema || bundle.DetectorSchema != detectorSchema {
		return nil, false, fmt.Errorf("unsupported data schema %q/%q", bundle.Schema, bundle.DetectorSchema)
	}
	file, ok := bundle.Files[detectorName]
	if !ok || len(file.Parts) == 0 || len(file.SHA256) != 64 {
		return nil, false, errors.New("bundle does not list a valid shared_detector.bin")
	}
	if current != nil && strings.EqualFold(file.SHA256, current.sha256) {
		return current, false, nil
	}
	if current != nil && !isNewer(bundle.BuiltAt, current.bank.BuiltAt) {
		return current, false, nil
	}
	var compressed bytes.Buffer
	for _, part := range file.Parts {
		if part == "" || strings.ContainsAny(part, "/\\?#") {
			return nil, false, errors.New("invalid detector chunk name")
		}
		chunk, err := fetchBytes(ctx, source+"chunks/"+part, maxPartBytes, 120*time.Second)
		if err != nil {
			return nil, false, err
		}
		compressed.Write(chunk)
	}
	decoder, err := zstd.NewReader(nil, zstd.WithDecoderConcurrency(1))
	if err != nil {
		return nil, false, err
	}
	detectorBytes, err := decoder.DecodeAll(compressed.Bytes(), nil)
	decoder.Close()
	if err != nil {
		return nil, false, err
	}
	hash := sha256.Sum256(detectorBytes)
	if !strings.EqualFold(hex.EncodeToString(hash[:]), file.SHA256) {
		return nil, false, errors.New("detector checksum mismatch")
	}
	next, err := newDetectorFromBytes(detectorBytes, bundleBytes, "online")
	if err != nil {
		return nil, false, err
	}
	if path, ok := cachePath.Load().(string); ok && path != "" {
		_ = writeCache(path, bundleBytes, detectorBytes)
	}
	return next, true, nil
}

func dataSources() []string {
	raw := strings.TrimSpace(os.Getenv("CODEX_EVAL_FINGERPRINT_SOURCES"))
	if raw != "" {
		var sources []string
		for _, source := range strings.Split(raw, ",") {
			source = strings.TrimSpace(source)
			if source == "" {
				continue
			}
			if !strings.HasSuffix(source, "/") {
				source += "/"
			}
			sources = append(sources, source)
		}
		if len(sources) > 0 {
			return sources
		}
	}
	return []string{
		"https://lm.ikale.io/data/",
		"https://cdn.jsdmirror.com/npm/lmfpd-data@latest/",
	}
}

func fetchBytes(ctx context.Context, url string, limit int64, timeout time.Duration) ([]byte, error) {
	requestCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "CodexCandyEval-Desktop")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("response exceeds size limit")
	}
	return data, nil
}

func readCache(path string) (*Detector, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(data) < 4 {
		return nil, errors.New("truncated fingerprint cache")
	}
	length := int(binary.LittleEndian.Uint32(data[:4]))
	if length <= 0 || length > len(data)-4 {
		return nil, errors.New("invalid fingerprint cache header")
	}
	bundleBytes, detectorBytes := data[4:4+length], data[4+length:]
	var bundle dataBundle
	if err := json.Unmarshal(bundleBytes, &bundle); err != nil {
		return nil, err
	}
	if bundle.Schema != dataSchema || bundle.DetectorSchema != detectorSchema {
		return nil, errors.New("unsupported cached data schema")
	}
	file, ok := bundle.Files[detectorName]
	if !ok {
		return nil, errors.New("cached bundle has no detector")
	}
	hash := sha256.Sum256(detectorBytes)
	if !strings.EqualFold(hex.EncodeToString(hash[:]), file.SHA256) {
		return nil, errors.New("cached detector checksum mismatch")
	}
	return newDetectorFromBytes(detectorBytes, bundleBytes, "cache")
}

func writeCache(path string, bundleBytes, detectorBytes []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	content := make([]byte, 4, 4+len(bundleBytes)+len(detectorBytes))
	binary.LittleEndian.PutUint32(content, uint32(len(bundleBytes)))
	content = append(append(content, bundleBytes...), detectorBytes...)
	file, err := os.CreateTemp(dir, "fingerprint-*.tmp")
	if err != nil {
		return err
	}
	name := file.Name()
	defer os.Remove(name)
	_, writeErr := file.Write(content)
	if writeErr == nil {
		writeErr = file.Sync()
	}
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	return os.Rename(name, path)
}

func defaultCachePath() string {
	root, err := os.UserCacheDir()
	if err != nil || root == "" {
		return ""
	}
	return filepath.Join(root, "CodexCandyEval", "fingerprint-data.bin")
}

func isNewer(candidate, current string) bool {
	candidateTime, candidateErr := time.Parse(time.RFC3339Nano, candidate)
	currentTime, currentErr := time.Parse(time.RFC3339Nano, current)
	if candidateErr == nil && currentErr == nil {
		return candidateTime.After(currentTime)
	}
	return candidate > current
}
