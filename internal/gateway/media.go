package gateway

import (
	"bufio"
	"errors"
	"fmt"
	"github.com/go-chi/chi/v5"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var mediaName = regexp.MustCompile(`^[a-zA-Z0-9_-]+\.(m3u8|ts|m4s|mp4|aac)$`)
var contentName = regexp.MustCompile(`^sample-(vod-[12]|live-1)$`)
var manifestURI = regexp.MustCompile(`URI="([^"]+)"`)

func (s *Server) media(w http.ResponseWriter, r *http.Request) {
	content, file := chi.URLParam(r, "contentId"), chi.URLParam(r, "file")
	if !contentName.MatchString(content) || !mediaName.MatchString(file) {
		http.NotFound(w, r)
		return
	}
	query := r.URL.Query()
	query.Set("contentId", content)
	query.Set("file", file)
	query.Set("bootstrap", "false")
	query.Set("bootstrapLiveEdge", "false")
	query.Set("bootstrapMetadataProbe", "false")
	query.Del("liveGeneration")
	for _, key := range []string{"segmentStartMs", "segmentEndMs", "segmentProgramStart", "segmentProgramEnd"} {
		query.Del(key)
	}
	manifest, _ := os.ReadFile(filepath.Join(s.cfg.MediaDir, content, "index.m3u8"))
	hint := manifestHint(string(manifest), file)
	if metadataProbe(content, file, string(manifest)) {
		query.Set("bootstrapMetadataProbe", "true")
	}
	if file == "index.m3u8" || hint.listed {
		query.Set("bootstrap", "true")
	}
	if content == "sample-live-1" && bootstrapMedia(content, file, string(manifest)) {
		query.Set("bootstrapLiveEdge", "true")
	}
	if hint.listed {
		query.Set("segmentStartMs", strconv.FormatInt(hint.startMs, 10))
		query.Set("segmentEndMs", strconv.FormatInt(hint.endMs, 10))
		if !hint.programStart.IsZero() {
			query.Set("segmentProgramStart", hint.programStart.UTC().Format(time.RFC3339Nano))
			query.Set("segmentProgramEnd", hint.programEnd.UTC().Format(time.RFC3339Nano))
		}
	}
	if content == "sample-live-1" {
		generation, _ := os.ReadFile(filepath.Join(s.cfg.MediaDir, content, "generation.txt"))
		query.Set("liveGeneration", strings.TrimSpace(string(generation)))
	}
	reply, err := s.execute(r.Context(), r, "GET", "/internal/media-authorize?"+query.Encode(), nil)
	if err != nil {
		problem(w, 503, "AUTHORITY_UNAVAILABLE")
		return
	}
	if reply.Status != 200 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(int(reply.Status))
		_, _ = w.Write(reply.Body)
		return
	}
	if _, unavailable := s.fault(r.Context(), r, query.Get("partyId"), "media.unavailable"); unavailable {
		problem(w, 503, "MEDIA_UNAVAILABLE")
		return
	}
	path := filepath.Join(s.cfg.MediaDir, content, file)
	w.Header().Set("Cache-Control", "private, no-store")
	if strings.HasSuffix(file, ".m3u8") {
		raw, err := os.ReadFile(path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		manifest, err := rewriteManifest(string(raw), r.URL.RawQuery)
		if err != nil {
			problem(w, 503, "MEDIA_UNAVAILABLE")
			return
		}
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		_, _ = w.Write([]byte(manifest))
		return
	}
	if strings.HasSuffix(file, ".ts") {
		w.Header().Set("Content-Type", "video/mp2t")
	}
	if strings.HasSuffix(file, ".m4s") {
		w.Header().Set("Content-Type", "video/iso.segment")
	}
	http.ServeFile(w, r, path)
}
func rewriteManifest(raw, proof string) (string, error) {
	rewrite := func(target string) (string, error) {
		u, err := url.Parse(target)
		if err != nil || u.IsAbs() || u.Host != "" || !mediaName.MatchString(u.Path) || u.Fragment != "" {
			return "", errors.New("manifest must reference same-directory allowlisted media")
		}
		q, _ := url.ParseQuery(proof)
		for key, values := range u.Query() {
			if !q.Has(key) {
				q[key] = values
			}
		}
		if u.RawQuery == "" {
			return u.Path + "?" + proof, nil
		}
		return u.Path + "?" + q.Encode(), nil
	}
	scanner := bufio.NewScanner(strings.NewReader(raw))
	scanner.Buffer(make([]byte, 4096), 1<<20)
	var result strings.Builder
	for scanner.Scan() {
		line := scanner.Text()
		if line != "" && !strings.HasPrefix(line, "#") {
			changed, err := rewrite(line)
			if err != nil {
				return "", err
			}
			line = changed
		} else if strings.Contains(line, "URI=\"") {
			var rewriteErr error
			line = manifestURI.ReplaceAllStringFunc(line, func(match string) string {
				target := manifestURI.FindStringSubmatch(match)[1]
				changed, err := rewrite(target)
				if err != nil {
					rewriteErr = err
					return match
				}
				return fmt.Sprintf("URI=\"%s\"", changed)
			})
			if rewriteErr != nil {
				return "", rewriteErr
			}
		}
		result.WriteString(line)
		result.WriteByte('\n')
	}
	return result.String(), scanner.Err()
}
