package updater

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"
)

func TestIsNewerVersion(t *testing.T) {
	if !IsNewerVersion("v0.3.0", "v0.4.0") {
		t.Fatal("expected v0.4.0 > v0.3.0")
	}
	if !IsNewerVersion("0.3.0", "v0.3.1") {
		t.Fatal("expected v0.3.1 > 0.3.0")
	}
	if IsNewerVersion("v0.4.0", "v0.4.0") {
		t.Fatal("expected equal versions to be false")
	}
	if IsNewerVersion("v0.4.0", "v0.3.9") {
		t.Fatal("expected v0.3.9 < v0.4.0")
	}
}

func TestVerifySHA256Manifest(t *testing.T) {
	payload := []byte("alpine-static-go-binary")
	sum := sha256.Sum256(payload)
	digest := hex.EncodeToString(sum[:])

	manifest := fmt.Sprintf("deadbeef  other.tar.gz\n%s  bin/%s\n", digest, AssetName)
	if err := VerifySHA256Manifest(manifest, AssetName, payload); err != nil {
		t.Fatalf("expected valid manifest, got err: %v", err)
	}
	if err := VerifySHA256Manifest(manifest, AssetName, []byte("tampered")); err == nil {
		t.Fatal("expected tampered payload to fail verification")
	}
	if err := VerifySHA256Manifest("deadbeef  unrelated", AssetName, payload); err == nil {
		t.Fatal("expected missing entry to fail verification")
	}
}
