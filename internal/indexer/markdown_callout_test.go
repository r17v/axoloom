package indexer

import "testing"

func TestParseMarkdownNote_UppercaseCalloutNoPanic(t *testing.T) {
	content := `# Uji Callout

> [!WARNING] Judul Penting
> Baris peringatan satu.

> [!IMPORTANT]
> Baris wajib tanpa judul.

> [!caution] Catatan Hati-Hati
> Baris huruf kecil.
`
	_, _, guards := parseMarkdownNote("/tmp/vault/uji.md", "uji.md", "test-proj", content)
	if len(guards) != 3 {
		t.Fatalf("diharapkan 3 guardrail, dapat %d", len(guards))
	}
	want := []struct {
		title string
		body  string
	}{
		{title: "Judul Penting", body: "Baris peringatan satu."},
		{title: "IMPORTANT", body: "Baris wajib tanpa judul."},
		{title: "Catatan Hati-Hati", body: "Baris huruf kecil."},
	}
	for i, w := range want {
		if guards[i].Title != w.title {
			t.Errorf("guard[%d].Title = %q, ingin %q", i, guards[i].Title, w.title)
		}
		if guards[i].Body != w.body {
			t.Errorf("guard[%d].Body = %q, ingin %q", i, guards[i].Body, w.body)
		}
	}
}
