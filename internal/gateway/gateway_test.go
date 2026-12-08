package gateway

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	pb "github.com/adithya/watchparty/gen/watchparty/v1"
	"github.com/adithya/watchparty/internal/config"
	"google.golang.org/grpc"
)

type fakeCore struct {
	call func(*pb.ExecuteRequest) *pb.ExecuteResponse
}

func (f fakeCore) Execute(_ context.Context, r *pb.ExecuteRequest, _ ...grpc.CallOption) (*pb.ExecuteResponse, error) {
	return f.call(r), nil
}
func TestGatewayRequiresExactOriginOnCookieMutations(t *testing.T) {
	called := false
	s := New(config.Config{Origin: "http://localhost:8080"}, fakeCore{func(r *pb.ExecuteRequest) *pb.ExecuteResponse {
		called = true
		return &pb.ExecuteResponse{Status: 200, Body: []byte(`{}`)}
	}}, nil)
	req := httptest.NewRequest("POST", "/api/v1/parties", strings.NewReader(`{}`))
	req.Header.Set("Origin", "http://localhost.attacker.test:8080")
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)
	if w.Code != 403 || called {
		t.Fatalf("origin bypass: %d called=%v", w.Code, called)
	}
}
func TestMediaNeverReadsFileBeforeCoreAuthorization(t *testing.T) {
	directory := t.TempDir()
	if err := os.Mkdir(filepath.Join(directory, "sample-vod-1"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "sample-vod-1", "index.m3u8"), []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	s := New(config.Config{Origin: "http://localhost:8080", MediaDir: directory}, fakeCore{func(r *pb.ExecuteRequest) *pb.ExecuteResponse {
		if !strings.HasPrefix(r.Path, "/internal/media-authorize?") {
			t.Errorf("wrong authorization: %s", r.Path)
		}
		return &pb.ExecuteResponse{Status: 403, Body: []byte(`{"error":{"code":"STALE_DEVICE"}}`)}
	}}, nil)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/media/sample-vod-1/index.m3u8?partyId=p", nil))
	if w.Code != 403 || strings.Contains(w.Body.String(), "private") {
		t.Fatalf("unauthorized media: %d %s", w.Code, w.Body)
	}
}
func TestPublicGatewayDoesNotExposeCoreInternalRoutes(t *testing.T) {
	s := New(config.Config{}, fakeCore{func(r *pb.ExecuteRequest) *pb.ExecuteResponse { t.Fatal("internal route forwarded"); return nil }}, nil)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest("POST", "/internal/command", nil))
	if w.Code != 404 {
		t.Fatalf("internal route exposed: %d", w.Code)
	}
}
func TestManifestRewritesEverySegmentWithCurrentProof(t *testing.T) {
	query := "partyId=p&deviceEpoch=2"
	got, err := rewriteManifest("#EXTM3U\n#EXT-X-MAP:URI=\"init.mp4\"\nchunk.ts\n", query)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "init.mp4?"+query) || !strings.Contains(got, "chunk.ts?"+query) {
		t.Fatalf("proof missing: %s", got)
	}
	if _, err := rewriteManifest("#EXTM3U\nhttps://external.example/chunk.ts\n", query); err == nil {
		t.Fatal("external manifest URL accepted")
	}
}

func TestVersionedHealthAliasPreservesPublicContract(t *testing.T){
 s:=New(config.Config{},fakeCore{func(r *pb.ExecuteRequest)*pb.ExecuteResponse{if r.Path!="/health/ready"{return &pb.ExecuteResponse{Status:404}};return &pb.ExecuteResponse{Status:200,Body:[]byte(`{"status":"ready"}`)}}},nil)
 for _,path:=range []string{"/health/ready","/api/v1/health/ready"}{w:=httptest.NewRecorder();s.Handler().ServeHTTP(w,httptest.NewRequest("GET",path,nil));if w.Code!=200{t.Errorf("%s returned%d",path,w.Code)}}
}
