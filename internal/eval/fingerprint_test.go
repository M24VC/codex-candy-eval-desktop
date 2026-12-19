package eval

import "testing"

func TestFingerprintAliases(t *testing.T) {
	if !fingerprintMatches("gpt-6.1-sol", "gpt-6-astra") {
		t.Fatal("gpt-6.1-sol should match gpt-6-astra")
	}
	if !fingerprintMatches("deepseek-flash", "deepseek-v4.1-flash-1017") ||
		!fingerprintMatches("deepseek-flash", "deepseek-v4.1-flash-1214") {
		t.Fatal("deepseek-flash should match both enrolled flash snapshots")
	}
	if fingerprintMatches("deepseek-v4.1-flash-1017", "deepseek-v4.1-flash-1214") {
		t.Fatal("distinct flash snapshots should not be treated as identical")
	}
	if !fingerprintMatches("provider/gpt-6.2-sol", "gpt-6.2-sol") {
		t.Fatal("provider prefixes should be ignored")
	}
}
