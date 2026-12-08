package gateway

import (
	"fmt"
	"testing"
)

func TestBootstrapUsesGeneratedManifestInsteadOfClientProof(t *testing.T) {
	manifest := "#EXTM3U\n#EXTINF:2,\nsegment-00000.ts\n#EXTINF:2,\nsegment-00001.ts\n"
	if !bootstrapMedia("sample-vod-1", "index.m3u8", manifest) || !bootstrapMedia("sample-vod-1", "segment-00000.ts", manifest) {
		t.Fatal("host cannot load metadata")
	}
	if bootstrapMedia("sample-vod-1", "segment-00001.ts", manifest) || bootstrapMedia("sample-vod-1", "other.ts", manifest) {
		t.Fatal("VOD preview exceeded first generated segment")
	}
	if !bootstrapMedia("sample-live-1", "segment-00001.ts", manifest) {
		t.Fatal("current live segment not bootstrappable")
	}
}

func TestLiveBootstrapAllowsOnlyCurrentMidpointMetadataProbe(t *testing.T) {
	manifest := "#EXTM3U\n"
	for i := 0; i < 20; i++ {
		manifest += fmt.Sprintf("#EXTINF:2,\nsegment-%d.ts\n", i)
	}
	if !metadataProbe("sample-live-1", "segment-9.ts", manifest) {
		t.Fatal("Shaka midpoint codec probe blocked")
	}
	if metadataProbe("sample-live-1", "segment-8.ts", manifest) || metadataProbe("sample-vod-1", "segment-9.ts", manifest) {
		t.Fatal("unbounded preview probe")
	}
}
