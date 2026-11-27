package pdfextract_test

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"strings"
	"testing"

	"github.com/r17v/axoloom/internal/pdfextract"
)

func buildSampleFlatePDF(title, contentStream string) []byte {
	var comp bytes.Buffer
	zw := zlib.NewWriter(&comp)
	_, _ = zw.Write([]byte(contentStream))
	_ = zw.Close()

	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.7\n")
	pdf.WriteString(fmt.Sprintf("1 0 obj << /Title (%s) >> endobj\n", title))
	pdf.WriteString("2 0 obj << /Type /Pages /Count 1 >> endobj\n")
	pdf.WriteString("3 0 obj << /Type /Page /Parent 2 0 R >> endobj\n")
	pdf.WriteString(fmt.Sprintf("4 0 obj << /Length %d /Filter /FlateDecode >>\nstream\n", comp.Len()))
	pdf.Write(comp.Bytes())
	pdf.WriteString("\nendstream\nendobj\n%%EOF\n")
	return pdf.Bytes()
}

func TestExtractFlatePDFAndMarkdown(t *testing.T) {
	raw := buildSampleFlatePDF(
		"Zero Trust Architecture Spec",
		"BT /F1 12 Tf 72 720 Td (Gateway validates JWT via `VerifyToken` before routing.) Tj T* [( Enforces ) -80 (strict SQL bounds.)] TJ ET",
	)

	title, pages, text, err := pdfextract.ExtractText(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if title != "Zero Trust Architecture Spec" {
		t.Fatalf("got title %q", title)
	}
	if pages != 1 {
		t.Fatalf("got pages=%d, want 1", pages)
	}
	if !strings.Contains(text, "VerifyToken") || !strings.Contains(text, "strict SQL bounds") {
		t.Fatalf("missing extracted PDF text: %q", text)
	}

	md := pdfextract.ExtractMarkdown(raw, "fallback.pdf")
	if !strings.Contains(md, "# Zero Trust Architecture Spec") {
		t.Fatalf("expected H1 title in markdown: %q", md)
	}
}
