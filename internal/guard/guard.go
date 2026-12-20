package guard

import (
	"bufio"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type Finding struct {
	Severity string `json:"severity"`
	Rule     string `json:"rule"`
	Path     string `json:"path"`
	Line     int    `json:"line"`
	Message  string `json:"message"`
}

type Report struct {
	ScannedFiles int       `json:"scanned_files"`
	OK           bool      `json:"ok"`
	Findings     []Finding `json:"findings"`
}

var (
	secretRules = []struct {
		name string
		re   *regexp.Regexp
	}{
		{"aws_access_key", regexp.MustCompile(`(?i)\b(AKIA|ASIA)[0-9A-Z]{16}\b`)},
		{"google_api_key", regexp.MustCompile(`\bAIza[0-9A-Za-z\-_]{35}\b`)},
		{"openai_or_anthropic_key", regexp.MustCompile(`\bsk-(?:proj-|ant-api03-)[0-9A-Za-z\-_]{32,}\b`)},
		{"github_token", regexp.MustCompile(`\b(?:ghp_[0-9A-Za-z]{36,}|github_pat_[0-9A-Za-z_]{50,})\b`)},
		{"stripe_secret_key", regexp.MustCompile(`\b[sr]k_live_[0-9A-Za-z]{20,}\b`)},
		{"slack_token", regexp.MustCompile(`\bxox[baprs]-[0-9A-Za-z-]{20,}\b`)},
		{"db_connection_uri", regexp.MustCompile(`(?i)\b(?:postgres(?:ql)?|mysql|mongodb(?:\+srv)?|redis)://[^:\s/]+:[^@\s]{6,}@`)},
		{"jwt_token", regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{15,}\.eyJ[A-Za-z0-9_-]{15,}\.[A-Za-z0-9_-]{15,}\b`)},
		{"private_key_pem", regexp.MustCompile(`-----BEGIN (?:RSA |EC |OPENSSH )?PRIVATE KEY-----`)},
	}

	workstationPathRe = regexp.MustCompile(`(?:/Users/[A-Za-z0-9._-]+/|/home/[A-Za-z0-9._-]+/)`)
	slopPhraseRe      = regexp.MustCompile(`(?i)\b(delve into|revolutionize|game-changer|seamless integration|tapestry of)\b`)
	outlineNoneRe     = regexp.MustCompile(`(?i)outline\s*:\s*(?:none|0)\s*;`)
)

func AuditPath(targetPath string, extraDenylist []string) (Report, error) {
	absTarget, err := filepath.Abs(targetPath)
	if err != nil {
		return Report{}, err
	}
	if resolved, rerr := filepath.EvalSymlinks(absTarget); rerr == nil {
		absTarget = resolved
	}

	terms := loadPrivateDenylist(extraDenylist)
	var findings []Finding
	scanned := 0

	err = filepath.WalkDir(absTarget, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			switch name {
			case ".git", ".axoloom", "node_modules", "vendor", "dist", "build", "target":
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		switch ext {
		case ".go", ".ts", ".tsx", ".js", ".jsx", ".py", ".dart", ".sql", ".md", ".css", ".html", ".json", ".yaml", ".yml", ".toml", ".sh":
		default:
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() > 1024*1024 {
			return nil
		}

		f, err := os.Open(path)
		if err != nil {
			return nil
		}
		defer f.Close()
		scanned++

		rel, relErr := filepath.Rel(absTarget, path)
		if relErr != nil || rel == "." {
			rel = filepath.Base(path)
		}
		isGuardSelf := strings.HasSuffix(filepath.ToSlash(rel), "internal/guard/guard.go") ||
			strings.HasSuffix(filepath.ToSlash(rel), "internal/packs/packs.go")

		scanner := bufio.NewScanner(f)
		scanner.Buffer(make([]byte, 64*1024), 1024*1024)
		lineNo := 0
		hasFocusVisible := false
		var outlineLines []int

		for scanner.Scan() {
			lineNo++
			line := scanner.Text()
			lower := strings.ToLower(line)

			for _, sr := range secretRules {
				if !isGuardSelf && sr.re.MatchString(line) {
					findings = append(findings, Finding{
						Severity: "HIGH",
						Rule:     sr.name,
						Path:     rel,
						Line:     lineNo,
						Message:  "Potential hardcoded secret/credential pattern detected (value redacted)",
					})
				}
			}

			if !isGuardSelf && workstationPathRe.MatchString(line) {
				findings = append(findings, Finding{
					Severity: "MEDIUM",
					Rule:     "hardcoded_user_path",
					Path:     rel,
					Line:     lineNo,
					Message:  "Hardcoded local user home path detected; use relative paths or $HOME",
				})
			}

			for _, term := range terms {
				if term != "" && strings.Contains(lower, term) {
					findings = append(findings, Finding{
						Severity: "HIGH",
						Rule:     "private_denylist_match",
						Path:     rel,
						Line:     lineNo,
						Message:  "Matched protected term from local private-denylist",
					})
				}
			}

			if ext == ".md" && !isGuardSelf && slopPhraseRe.MatchString(line) {
				findings = append(findings, Finding{
					Severity: "LOW",
					Rule:     "ai_slop_phrase",
					Path:     rel,
					Line:     lineNo,
					Message:  "Generic AI cliche phrase found in prose",
				})
			}

			if ext == ".css" {
				if strings.Contains(lower, ":focus-visible") {
					hasFocusVisible = true
				}
				if outlineNoneRe.MatchString(line) {
					outlineLines = append(outlineLines, lineNo)
				}
			}
		}

		if ext == ".css" && len(outlineLines) > 0 && !hasFocusVisible {
			findings = append(findings, Finding{
				Severity: "MEDIUM",
				Rule:     "missing_focus_visible",
				Path:     rel,
				Line:     outlineLines[0],
				Message:  "CSS removes focus outline without providing a :focus-visible replacement",
			})
		}

		return nil
	})

	return Report{
		ScannedFiles: scanned,
		OK:           len(findings) == 0,
		Findings:     findings,
	}, err
}

func loadPrivateDenylist(extra []string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		v := strings.ToLower(strings.TrimSpace(s))
		if len(v) >= 3 && !strings.HasPrefix(v, "#") && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	for _, e := range extra {
		add(e)
	}
	if home, err := os.UserHomeDir(); err == nil {
		p := filepath.Join(home, ".config", "axoloom", "private-denylist.txt")
		if raw, err := os.ReadFile(p); err == nil {
			for _, line := range strings.Split(string(raw), "\n") {
				add(line)
			}
		}
	}
	return out
}
