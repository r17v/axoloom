package clipper

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSSRFProtectionBlocksLoopbackAndPrivateIPs(t *testing.T) {
	blocked := []string{
		"http://127.0.0.1:7470/api/v1/meta",
		"http://localhost:8080/admin",
		"http://169.254.169.254/latest/meta-data/",
		"http://10.0.0.5/internal",
		"http://192.168.1.1/router",
		"file:///etc/passwd",
	}
	for _, u := range blocked {
		if _, err := FetchAndConvertURL(context.Background(), u); err == nil {
			t.Fatalf("expected SSRF guard to block %q, but it succeeded", u)
		}
	}
}

func TestConvertHTMLAndLocalTestFetch(t *testing.T) {
	sampleHTML := `<!doctype html>
<html>
<head>
  <title>Distributed Consensus Guide</title>
  <meta name="description" content="Practical notes on Raft log replication.">
</head>
<body>
  <nav> Navigation Noise </nav>
  <article>
    <h2>Leader Election</h2>
    <p>Nodes transition via <code>RequestVote</code> RPCs. Read <a href="/spec">the spec</a>.</p>
    <pre><code>func AppendEntries(term int) bool</code></pre>
  </article>
  <footer>Copyright</footer>
</body>
</html>`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(sampleHTML))
	}))
	defer srv.Close()

	res, err := fetchURLInternal(context.Background(), srv.URL+"/raft", true)
	if err != nil {
		t.Fatalf("fetchURLInternal failed: %v", err)
	}
	if res.Title != "Distributed Consensus Guide" {
		t.Fatalf("unexpected title: %q", res.Title)
	}
	if strings.Contains(res.Markdown, "Navigation Noise") || strings.Contains(res.Markdown, "Copyright") {
		t.Fatalf("expected nav and footer stripped, got:\n%s", res.Markdown)
	}
	for _, want := range []string{"## Leader Election", "`RequestVote`", "func AppendEntries(term int) bool", srv.URL + "/spec"} {
		if !strings.Contains(res.Markdown, want) {
			t.Fatalf("expected %q in converted Markdown:\n%s", want, res.Markdown)
		}
	}

	note := BuildVaultNoteMarkdown(res, "distributed-systems", []string{"raft"})
	if !strings.Contains(note, `project: "distributed-systems"`) || !strings.Contains(note, "source_url:") {
		t.Fatalf("unexpected frontmatter:\n%s", note)
	}
}
