package clipper

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/r17v/axoloom/internal/pdfextract"
)

type ClipResult struct {
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	SourceURL   string `json:"source_url"`
	Markdown    string `json:"markdown"`
}

var (
	stripTagPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script>`),
		regexp.MustCompile(`(?is)<style\b[^>]*>.*?</style>`),
		regexp.MustCompile(`(?is)<noscript\b[^>]*>.*?</noscript>`),
		regexp.MustCompile(`(?is)<svg\b[^>]*>.*?</svg>`),
		regexp.MustCompile(`(?is)<iframe\b[^>]*>.*?</iframe>`),
		regexp.MustCompile(`(?is)<nav\b[^>]*>.*?</nav>`),
		regexp.MustCompile(`(?is)<footer\b[^>]*>.*?</footer>`),
		regexp.MustCompile(`(?is)<aside\b[^>]*>.*?</aside>`),
		regexp.MustCompile(`(?is)<form\b[^>]*>.*?</form>`),
	}
	reComments    = regexp.MustCompile(`(?s)<!--.*?-->`)
	reArticle     = regexp.MustCompile(`(?is)<article\b[^>]*>(.*?)</article>`)
	reMain        = regexp.MustCompile(`(?is)<main\b[^>]*>(.*?)</main>`)
	reBody        = regexp.MustCompile(`(?is)<body\b[^>]*>(.*?)</body>`)
	reTitleTag    = regexp.MustCompile(`(?is)<title\b[^>]*>(.*?)</title>`)
	reMetaOGTitle = regexp.MustCompile(`(?is)<meta\b[^>]*property=["']og:title["'][^>]*content=["']([^"']+)["']`)
	reMetaDesc    = regexp.MustCompile(`(?is)<meta\b[^>]*name=["']description["'][^>]*content=["']([^"']+)["']`)

	rePreCode    = regexp.MustCompile(`(?is)<pre\b[^>]*>\s*(?:<code\b[^>]*>)?(.*?)(?:</code>)?\s*</pre>`)
	reInlineCode = regexp.MustCompile(`(?is)<code\b[^>]*>(.*?)</code>`)
	reHeading    = regexp.MustCompile(`(?is)<h([1-6])\b[^>]*>(.*?)</h[1-6]>`)
	reLink       = regexp.MustCompile(`(?is)<a\b[^>]*href=["']([^"']+)["'][^>]*>(.*?)</a>`)
	reStrong     = regexp.MustCompile(`(?is)<(?:strong|b)\b[^>]*>(.*?)</(?:strong|b)>`)
	reEm         = regexp.MustCompile(`(?is)<(?:em|i)\b[^>]*>(.*?)</(?:em|i)>`)
	reBlockquote = regexp.MustCompile(`(?is)<blockquote\b[^>]*>(.*?)</blockquote>`)
	reListItem   = regexp.MustCompile(`(?is)<li\b[^>]*>(.*?)</li>`)
	reParaBreak  = regexp.MustCompile(`(?is)</?(?:p|div|section|tr|ul|ol|table|header)\b[^>]*>`)
	reLineBreak  = regexp.MustCompile(`(?is)<br\s*/?>`)
	reAnyTag     = regexp.MustCompile(`(?s)<[^>]+>`)
	reMultiBlank = regexp.MustCompile(`\n{3,}`)
	reUnsafeSlug = regexp.MustCompile(`[^A-Za-z0-9 _-]+`)
)

func IsDisallowedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	return ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified()
}

func FetchAndConvertURL(ctx context.Context, rawURL string) (ClipResult, error) {
	return fetchURLInternal(ctx, rawURL, false)
}

func fetchURLInternal(ctx context.Context, rawURL string, allowLocalTest bool) (ClipResult, error) {
	parsed, err := validateRemoteURL(rawURL, allowLocalTest)
	if err != nil {
		return ClipResult{}, err
	}

	dialer := &net.Dialer{Timeout: 8 * time.Second}
	transport := &http.Transport{
		DialContext: func(dctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupIPAddr(dctx, host)
			if err != nil || len(ips) == 0 {
				return nil, fmt.Errorf("unable to resolve host %s", host)
			}
			for _, ipAddr := range ips {
				if !allowLocalTest && IsDisallowedIP(ipAddr.IP) {
					return nil, fmt.Errorf("blocked private or loopback address for SSRF safety")
				}
			}
			return dialer.DialContext(dctx, network, net.JoinHostPort(ips[0].IP.String(), port))
		},
	}

	client := &http.Client{
		Transport: transport,
		Timeout:   14 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("too many redirects")
			}
			_, rerr := validateRemoteURL(req.URL.String(), allowLocalTest)
			return rerr
		},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return ClipResult{}, err
	}
	req.Header.Set("User-Agent", "Axoloom-WebClipper/0.2 (+local-knowledge-vault)")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,text/plain;q=0.9")

	resp, err := client.Do(req)
	if err != nil {
		return ClipResult{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return ClipResult{}, fmt.Errorf("remote server returned HTTP %d", resp.StatusCode)
	}

	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
	if err != nil {
		return ClipResult{}, err
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if bytes.HasPrefix(bodyBytes, []byte("%PDF-")) || strings.Contains(ct, "application/pdf") {
		return ConvertPDFBytesToClip(bodyBytes, parsed.String())
	}
	return ConvertHTMLToMarkdown(string(bodyBytes), parsed.String()), nil
}

func ConvertPDFBytesToClip(rawPDF []byte, source string) (ClipResult, error) {
	title, pages, text, err := pdfextract.ExtractText(rawPDF)
	if err != nil {
		return ClipResult{}, err
	}
	if title == "" {
		if u, uerr := url.Parse(source); uerr == nil && u.Path != "" {
			base := strings.TrimSuffix(path.Base(u.Path), path.Ext(u.Path))
			if base != "" && base != "." && base != "/" {
				title = base
			}
		}
	}
	if title == "" {
		title = "Clipped PDF Document"
	}
	desc := fmt.Sprintf("Extracted from PDF (%d page(s))", pages)
	body := strings.TrimSpace(text)
	if body == "" {
		body = "(No selectable text layer found in PDF.)"
	}
	return ClipResult{
		Title:       title,
		Description: desc,
		SourceURL:   source,
		Markdown:    body,
	}, nil
}

func validateRemoteURL(rawURL string, allowLocalTest bool) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("invalid URL")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, fmt.Errorf("only http and https URLs are supported")
	}
	host := u.Hostname()
	if !allowLocalTest {
		lowerHost := strings.ToLower(host)
		if lowerHost == "localhost" || strings.HasSuffix(lowerHost, ".local") || strings.HasSuffix(lowerHost, ".internal") {
			return nil, fmt.Errorf("local hostnames are blocked for SSRF safety")
		}
		if ip := net.ParseIP(host); ip != nil && IsDisallowedIP(ip) {
			return nil, fmt.Errorf("private or loopback IPs are blocked for SSRF safety")
		}
	}
	return u, nil
}

func ConvertHTMLToMarkdown(rawHTML, sourceURL string) ClipResult {
	baseURL, _ := url.Parse(sourceURL)

	title := ""
	if m := reMetaOGTitle.FindStringSubmatch(rawHTML); len(m) > 1 {
		title = cleanInlineText(m[1])
	}
	if title == "" {
		if m := reTitleTag.FindStringSubmatch(rawHTML); len(m) > 1 {
			title = cleanInlineText(m[1])
		}
	}
	if title == "" && baseURL != nil {
		title = baseURL.Hostname()
	}
	if title == "" {
		title = "Clipped Article"
	}

	desc := ""
	if m := reMetaDesc.FindStringSubmatch(rawHTML); len(m) > 1 {
		desc = cleanInlineText(m[1])
	}

	cleaned := reComments.ReplaceAllString(rawHTML, "")
	for _, pat := range stripTagPatterns {
		cleaned = pat.ReplaceAllString(cleaned, "\n")
	}

	focusHTML := cleaned
	if m := reArticle.FindStringSubmatch(cleaned); len(m) > 1 && len(strings.TrimSpace(m[1])) > 120 {
		focusHTML = m[1]
	} else if m := reMain.FindStringSubmatch(cleaned); len(m) > 1 && len(strings.TrimSpace(m[1])) > 120 {
		focusHTML = m[1]
	} else if m := reBody.FindStringSubmatch(cleaned); len(m) > 1 {
		focusHTML = m[1]
	}

	// Preserve code blocks using placeholders before stripping general HTML tags
	var codeBlocks []string
	focusHTML = rePreCode.ReplaceAllStringFunc(focusHTML, func(match string) string {
		sub := rePreCode.FindStringSubmatch(match)
		inner := ""
		if len(sub) > 1 {
			inner = html.UnescapeString(reAnyTag.ReplaceAllString(sub[1], ""))
		}
		idx := len(codeBlocks)
		codeBlocks = append(codeBlocks, "\n```\n"+strings.TrimSpace(inner)+"\n```\n")
		return fmt.Sprintf("\n@@AXLCODEBLOCK_%d@@\n", idx)
	})

	focusHTML = reInlineCode.ReplaceAllStringFunc(focusHTML, func(match string) string {
		sub := reInlineCode.FindStringSubmatch(match)
		if len(sub) > 1 {
			txt := strings.TrimSpace(html.UnescapeString(reAnyTag.ReplaceAllString(sub[1], "")))
			if txt != "" {
				return "`" + txt + "`"
			}
		}
		return ""
	})

	focusHTML = reHeading.ReplaceAllStringFunc(focusHTML, func(match string) string {
		sub := reHeading.FindStringSubmatch(match)
		if len(sub) > 2 {
			lvl := len(sub[1])
			if sub[1] >= "1" && sub[1] <= "6" {
				lvl = int(sub[1][0] - '0')
			}
			txt := cleanInlineText(sub[2])
			if txt != "" {
				return "\n\n" + strings.Repeat("#", lvl) + " " + txt + "\n\n"
			}
		}
		return ""
	})

	focusHTML = reLink.ReplaceAllStringFunc(focusHTML, func(match string) string {
		sub := reLink.FindStringSubmatch(match)
		if len(sub) > 2 {
			href := strings.TrimSpace(html.UnescapeString(sub[1]))
			txt := cleanInlineText(sub[2])
			if txt == "" {
				return ""
			}
			if strings.HasPrefix(strings.ToLower(href), "javascript:") || href == "#" {
				return txt
			}
			if baseURL != nil {
				if relU, err := url.Parse(href); err == nil {
					href = baseURL.ResolveReference(relU).String()
				}
			}
			return fmt.Sprintf("[%s](%s)", txt, href)
		}
		return ""
	})

	focusHTML = reStrong.ReplaceAllStringFunc(focusHTML, func(m string) string {
		sub := reStrong.FindStringSubmatch(m)
		if len(sub) > 1 {
			t := cleanInlineText(sub[1])
			if t != "" {
				return "**" + t + "**"
			}
		}
		return ""
	})
	focusHTML = reEm.ReplaceAllStringFunc(focusHTML, func(m string) string {
		sub := reEm.FindStringSubmatch(m)
		if len(sub) > 1 {
			t := cleanInlineText(sub[1])
			if t != "" {
				return "*" + t + "*"
			}
		}
		return ""
	})
	focusHTML = reBlockquote.ReplaceAllStringFunc(focusHTML, func(m string) string {
		sub := reBlockquote.FindStringSubmatch(m)
		if len(sub) > 1 {
			t := cleanInlineText(sub[1])
			if t != "" {
				return "\n\n> " + t + "\n\n"
			}
		}
		return ""
	})
	focusHTML = reListItem.ReplaceAllStringFunc(focusHTML, func(m string) string {
		sub := reListItem.FindStringSubmatch(m)
		if len(sub) > 1 {
			t := cleanInlineText(sub[1])
			if t != "" {
				return "\n- " + t
			}
		}
		return ""
	})

	focusHTML = reLineBreak.ReplaceAllString(focusHTML, "\n")
	focusHTML = reParaBreak.ReplaceAllString(focusHTML, "\n\n")
	plain := html.UnescapeString(reAnyTag.ReplaceAllString(focusHTML, ""))

	lines := strings.Split(plain, "\n")
	outLines := make([]string, 0, len(lines))
	for _, l := range lines {
		outLines = append(outLines, strings.TrimRight(l, " \t\r"))
	}
	md := strings.TrimSpace(strings.Join(outLines, "\n"))
	md = reMultiBlank.ReplaceAllString(md, "\n\n")

	for idx, block := range codeBlocks {
		md = strings.ReplaceAll(md, fmt.Sprintf("@@AXLCODEBLOCK_%d@@", idx), block)
	}
	md = strings.TrimSpace(reMultiBlank.ReplaceAllString(md, "\n\n"))

	return ClipResult{
		Title:       title,
		Description: desc,
		SourceURL:   sourceURL,
		Markdown:    md,
	}
}

func BuildVaultNoteMarkdown(res ClipResult, project string, tags []string) string {
	cleanTitle := strings.ReplaceAll(res.Title, `"`, `'`)
	clippedAt := time.Now().UTC().Format(time.RFC3339)

	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString(fmt.Sprintf("title: %q\n", cleanTitle))
	if strings.TrimSpace(project) != "" {
		b.WriteString(fmt.Sprintf("project: %q\n", strings.TrimSpace(project)))
	}
	if strings.TrimSpace(res.SourceURL) != "" {
		b.WriteString(fmt.Sprintf("source_url: %q\n", strings.TrimSpace(res.SourceURL)))
	}
	b.WriteString(fmt.Sprintf("clipped_at: %q\n", clippedAt))
	b.WriteString("tags:\n  - web-clip\n")
	for _, tg := range tags {
		tg = strings.TrimSpace(tg)
		if tg != "" && tg != "web-clip" {
			b.WriteString("  - " + tg + "\n")
		}
	}
	b.WriteString("---\n\n")
	b.WriteString("# " + res.Title + "\n\n")
	if strings.TrimSpace(res.SourceURL) != "" {
		b.WriteString(fmt.Sprintf("Source: [%s](%s)\n\n", res.SourceURL, res.SourceURL))
	}
	if strings.TrimSpace(res.Description) != "" {
		b.WriteString("> " + res.Description + "\n\n")
	}
	b.WriteString(res.Markdown + "\n")
	return b.String()
}

func SafeFilenameFromTitle(title string) string {
	cleaned := strings.TrimSpace(reUnsafeSlug.ReplaceAllString(title, " "))
	cleaned = strings.Join(strings.Fields(cleaned), " ")
	if len(cleaned) > 72 {
		cleaned = strings.TrimSpace(cleaned[:72])
	}
	if cleaned == "" {
		cleaned = "Clipped Note " + time.Now().UTC().Format("20060102-150405")
	}
	return cleaned + ".md"
}

func cleanInlineText(s string) string {
	plain := html.UnescapeString(reAnyTag.ReplaceAllString(s, " "))
	return strings.Join(strings.Fields(plain), " ")
}
