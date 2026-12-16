package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"cpa-codex-candy-eval/internal/eval"
)

func TestRememberAPISettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "CodexCandyEval", "api-settings.dat")
	settings, err := openAPISettings(path)
	if err != nil || !settings.view().Remember || settings.view().HasKey {
		t.Fatalf("unexpected defaults: %+v, %v", settings.view(), err)
	}
	config := eval.Config{Base: "https://example.invalid/v1", Key: "fixture-key-for-persistence-test", Model: "fixture-model", Lite: true}
	want := apiSettingsView{Base: config.Base, Model: config.Model, Lite: true, Remember: true, HasKey: true}
	if actual, err := settings.save(config, true); err != nil || actual != want {
		t.Fatalf("save = %+v, %v", actual, err)
	}
	disk, err := os.ReadFile(path)
	if err != nil || len(disk) == 0 || bytes.Contains(disk, []byte(config.Key)) {
		t.Fatal("expected local file with encrypted settings")
	}
	reopened, err := openAPISettings(path)
	if err != nil || reopened.view() != want {
		t.Fatalf("reopen = %+v, %v", reopened.view(), err)
	}
	request := eval.Config{Base: config.Base, Model: "updated-model"}
	if reopened.withKey(request).Key != config.Key {
		t.Fatal("matching Base URL did not reuse the stored key")
	}
	if reopened.withKey(eval.Config{Base: "https://other.example.invalid"}).Key != "" {
		t.Fatal("stored key was applied to another Base URL")
	}
	if _, err := reopened.save(request, true); err != nil {
		t.Fatal(err)
	}
	updated, err := openAPISettings(path)
	if err != nil || updated.view().Model != request.Model || updated.view().Lite || updated.withKey(request).Key != config.Key {
		t.Fatalf("updated configuration was not restored: %+v, %v", updated.view(), err)
	}
	if _, err := updated.save(config, false); err != nil {
		t.Fatal(err)
	}
	cleared, err := openAPISettings(path)
	if err != nil || cleared.view() != (apiSettingsView{}) || cleared.withKey(request).Key != "" {
		t.Fatalf("configuration was not cleared: %+v, %v", cleared.view(), err)
	}
}
