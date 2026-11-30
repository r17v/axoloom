package indexer

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type tsAliasRule struct {
	rootRel string // directory containing tsconfig.json ("" for repo root)
	baseURL string // normalized relative baseUrl from repo root
	prefix  string // alias prefix before "*" (or exact key if no "*")
	hasStar bool
	targets []string // target prefixes before "*"
}

type goModEntry struct {
	modPath string
	dirRel  string // "" for repo root, or e.g. "api"
}

// RepoImportResolver resolves local file imports across Go, TS/JS/Astro/Vue/Svelte, Python, Dart, C/C++, and PHP
// using zero-CGo Pure-Go manifest parsing (tsconfig.json, jsconfig.json, go.mod, pubspec.yaml).
type RepoImportResolver struct {
	project        string
	files          map[string]bool   // relSlash -> true
	filesLower     map[string]string // lower(relSlash) -> relSlash
	goPkgLeadFile  map[string]string // dirSlash -> primary non-test .go file relSlash
	tsAliases      []tsAliasRule
	goMods         []goModEntry
	dartPkgName    string
	dartPkgRootRel string
}

var (
	jsonLineCommentRe  = regexp.MustCompile(`(?m)^\s*//.*$`)
	jsonBlockCommentRe = regexp.MustCompile(`(?s)/\*.*?\*/`)
	jsonTrailingComma  = regexp.MustCompile(`,\s*([}\]])`)
	goModLineRe        = regexp.MustCompile(`(?m)^\s*module\s+(\S+)`)
	pubspecNameRe      = regexp.MustCompile(`(?m)^\s*name\s*:\s*([A-Za-z0-9_]+)`)
)

func NewRepoImportResolver(project, absRoot string) *RepoImportResolver {
	r := &RepoImportResolver{
		project:       project,
		files:         map[string]bool{},
		filesLower:    map[string]string{},
		goPkgLeadFile: map[string]string{},
	}

	goPkgFiles := map[string][]string{}
	_ = filepath.WalkDir(absRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			switch name {
			case ".git", ".axoloom", ".ua", ".understand-anything", "node_modules", "vendor", "dist", "build", ".next", "__pycache__", ".venv", "venv", "target":
				return filepath.SkipDir
			}
			if strings.HasPrefix(name, ".") && p != absRoot {
				return filepath.SkipDir
			}
			return nil
		}
		rel, rerr := filepath.Rel(absRoot, p)
		if rerr != nil {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		r.files[relSlash] = true
		r.filesLower[strings.ToLower(relSlash)] = relSlash

		base := d.Name()
		dirRel := path.Dir(relSlash)
		if dirRel == "." {
			dirRel = ""
		}
		depth := 0
		if dirRel != "" {
			depth = strings.Count(dirRel, "/") + 1
		}

		if strings.HasSuffix(strings.ToLower(base), ".go") && !strings.HasSuffix(strings.ToLower(base), "_test.go") {
			goPkgFiles[dirRel] = append(goPkgFiles[dirRel], relSlash)
		}

		// Parse repo manifests up to 2 directories deep (supports monorepos like api/, web/, ops/)
		if depth <= 2 {
			switch base {
			case "tsconfig.json", "jsconfig.json":
				r.loadTSConfig(p, dirRel)
			case "go.mod":
				r.loadGoMod(p, dirRel)
			case "pubspec.yaml":
				r.loadPubspec(p, dirRel)
			}
		}
		return nil
	})

	for dirRel, flist := range goPkgFiles {
		sort.Strings(flist)
		// Prefer file matching directory name (e.g. store/store.go) or first lexicographically
		dirBase := path.Base(dirRel)
		chosen := flist[0]
		for _, f := range flist {
			if strings.TrimSuffix(path.Base(f), ".go") == dirBase {
				chosen = f
				break
			}
		}
		r.goPkgLeadFile[dirRel] = chosen
	}

	// Sort goMods longest prefix first
	sort.Slice(r.goMods, func(i, j int) bool {
		return len(r.goMods[i].modPath) > len(r.goMods[j].modPath)
	})
	return r
}

func (r *RepoImportResolver) loadTSConfig(absPath, dirRel string) {
	raw, err := os.ReadFile(absPath)
	if err != nil || len(raw) > 256*1024 {
		return
	}
	cleaned := jsonBlockCommentRe.ReplaceAllString(string(raw), "")
	cleaned = jsonLineCommentRe.ReplaceAllString(cleaned, "")
	cleaned = jsonTrailingComma.ReplaceAllString(cleaned, "$1")
	var parsed struct {
		CompilerOptions struct {
			BaseURL string              `json:"baseUrl"`
			Paths   map[string][]string `json:"paths"`
		} `json:"compilerOptions"`
	}
	if err := json.Unmarshal([]byte(cleaned), &parsed); err != nil {
		return
	}
	baseRel := dirRel
	if b := strings.TrimSpace(parsed.CompilerOptions.BaseURL); b != "" && b != "." {
		baseRel = cleanJoin(dirRel, b)
	}
	for k, vals := range parsed.CompilerOptions.Paths {
		hasStar := strings.HasSuffix(k, "*")
		pref := strings.TrimSuffix(k, "*")
		var tgts []string
		for _, v := range vals {
			tgts = append(tgts, strings.TrimSuffix(strings.TrimPrefix(v, "./"), "*"))
		}
		if len(tgts) > 0 {
			r.tsAliases = append(r.tsAliases, tsAliasRule{
				rootRel: dirRel,
				baseURL: baseRel,
				prefix:  pref,
				hasStar: hasStar,
				targets: tgts,
			})
		}
	}
	if parsed.CompilerOptions.BaseURL != "" {
		r.tsAliases = append(r.tsAliases, tsAliasRule{
			rootRel: dirRel,
			baseURL: baseRel,
			prefix:  "",
			hasStar: true,
			targets: []string{""},
		})
	}
}

func (r *RepoImportResolver) loadGoMod(absPath, dirRel string) {
	raw, err := os.ReadFile(absPath)
	if err != nil || len(raw) > 64*1024 {
		return
	}
	if m := goModLineRe.FindSubmatch(raw); m != nil {
		mod := strings.Trim(string(m[1]), `"`)
		if mod != "" {
			r.goMods = append(r.goMods, goModEntry{modPath: mod, dirRel: dirRel})
		}
	}
}

func (r *RepoImportResolver) loadPubspec(absPath, dirRel string) {
	raw, err := os.ReadFile(absPath)
	if err != nil || len(raw) > 64*1024 {
		return
	}
	if m := pubspecNameRe.FindSubmatch(raw); m != nil && r.dartPkgName == "" {
		r.dartPkgName = string(m[1])
		r.dartPkgRootRel = dirRel
	}
}

func cleanJoin(a, b string) string {
	joined := path.Clean(strings.TrimLeft(a+"/"+b, "/"))
	if joined == "." {
		return ""
	}
	return joined
}

func (r *RepoImportResolver) fileNodeID(relSlash string) string {
	return fmt.Sprintf("file:%s:%s", r.project, relSlash)
}

func (r *RepoImportResolver) lookupFile(candidate string, exts []string) string {
	cand := path.Clean(strings.TrimLeft(candidate, "/"))
	if cand == "." || cand == "" || strings.HasPrefix(cand, "..") {
		return ""
	}
	if r.files[cand] {
		return cand
	}
	if hit, ok := r.filesLower[strings.ToLower(cand)]; ok {
		return hit
	}
	// Try swapping .js/.mjs import suffix to .ts/.tsx (ESM TypeScript convention)
	if strings.HasSuffix(cand, ".js") || strings.HasSuffix(cand, ".mjs") {
		stem := strings.TrimSuffix(strings.TrimSuffix(cand, ".js"), ".mjs")
		for _, ext := range []string{".ts", ".tsx", ".mts", ".js", ".jsx"} {
			if r.files[stem+ext] {
				return stem + ext
			}
		}
	}
	for _, ext := range exts {
		if r.files[cand+ext] {
			return cand + ext
		}
		if hit, ok := r.filesLower[strings.ToLower(cand+ext)]; ok {
			return hit
		}
	}
	return ""
}

var tsResolveExts = []string{
	".ts", ".tsx", ".js", ".jsx", ".mjs", ".astro", ".vue", ".svelte",
	"/index.ts", "/index.tsx", "/index.js", "/index.jsx", "/index.mjs",
}

func (r *RepoImportResolver) ResolveTSImport(fromRel, spec string) (string, string) {
	spec = strings.TrimSpace(spec)
	if q := strings.IndexAny(spec, "?#"); q >= 0 {
		spec = spec[:q]
	}
	if spec == "" {
		return "", ""
	}
	fromDir := path.Dir(fromRel)
	if fromDir == "." {
		fromDir = ""
	}
	if strings.HasPrefix(spec, ".") {
		if hit := r.lookupFile(cleanJoin(fromDir, spec), tsResolveExts); hit != "" {
			return hit, r.fileNodeID(hit)
		}
		return path.Base(spec), ""
	}
	// Check tsconfig/jsconfig alias rules matching this file's subtree first
	for _, rule := range r.tsAliases {
		if rule.rootRel != "" && fromDir != rule.rootRel && !strings.HasPrefix(fromDir, rule.rootRel+"/") {
			continue
		}
		var rest string
		matched := false
		if rule.hasStar && rule.prefix != "" && strings.HasPrefix(spec, rule.prefix) {
			rest = strings.TrimPrefix(spec, rule.prefix)
			matched = true
		} else if !rule.hasStar && spec == rule.prefix {
			matched = true
		} else if rule.prefix == "" && rule.baseURL != "" {
			rest = spec
			matched = true
		}
		if !matched {
			continue
		}
		for _, tgt := range rule.targets {
			cand := cleanJoin(rule.baseURL, tgt+rest)
			if hit := r.lookupFile(cand, tsResolveExts); hit != "" {
				return hit, r.fileNodeID(hit)
			}
		}
	}
	// Common fallback aliases (@/ and ~/) pointing to src/
	for _, pref := range []string{"@/", "~/"} {
		if strings.HasPrefix(spec, pref) {
			rest := strings.TrimPrefix(spec, pref)
			for _, base := range []string{"src", ""} {
				if hit := r.lookupFile(cleanJoin(base, rest), tsResolveExts); hit != "" {
					return hit, r.fileNodeID(hit)
				}
			}
		}
	}
	return path.Base(spec), ""
}

func (r *RepoImportResolver) ResolveGoImport(impPath string) (string, string) {
	for _, gm := range r.goMods {
		if impPath == gm.modPath || strings.HasPrefix(impPath, gm.modPath+"/") {
			sub := strings.TrimPrefix(strings.TrimPrefix(impPath, gm.modPath), "/")
			pkgDir := cleanJoin(gm.dirRel, sub)
			if lead, ok := r.goPkgLeadFile[pkgDir]; ok {
				return lead, r.fileNodeID(lead)
			}
		}
	}
	return path.Base(impPath), ""
}

var pyResolveExts = []string{".py", "/__init__.py"}

func (r *RepoImportResolver) ResolvePythonImport(fromRel, spec string) (string, string) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return "", ""
	}
	fromDir := path.Dir(fromRel)
	if fromDir == "." {
		fromDir = ""
	}
	if strings.HasPrefix(spec, ".") {
		dots := 0
		for dots < len(spec) && spec[dots] == '.' {
			dots++
		}
		base := fromDir
		for i := 1; i < dots && base != ""; i++ {
			base = path.Dir(base)
			if base == "." {
				base = ""
			}
		}
		rest := strings.ReplaceAll(spec[dots:], ".", "/")
		if hit := r.lookupFile(cleanJoin(base, rest), pyResolveExts); hit != "" {
			return hit, r.fileNodeID(hit)
		}
		return path.Base(rest), ""
	}
	asPath := strings.ReplaceAll(spec, ".", "/")
	for _, base := range []string{"", "src", "backend", "api", fromDir} {
		if hit := r.lookupFile(cleanJoin(base, asPath), pyResolveExts); hit != "" {
			return hit, r.fileNodeID(hit)
		}
	}
	return path.Base(asPath), ""
}

func (r *RepoImportResolver) ResolveDartImport(fromRel, spec string) (string, string) {
	spec = strings.TrimSpace(spec)
	if spec == "" || strings.HasPrefix(spec, "dart:") {
		return "", ""
	}
	if strings.HasPrefix(spec, "package:") {
		rest := strings.TrimPrefix(spec, "package:")
		if r.dartPkgName != "" && strings.HasPrefix(rest, r.dartPkgName+"/") {
			sub := strings.TrimPrefix(rest, r.dartPkgName+"/")
			cand := cleanJoin(cleanJoin(r.dartPkgRootRel, "lib"), sub)
			if hit := r.lookupFile(cand, []string{".dart"}); hit != "" {
				return hit, r.fileNodeID(hit)
			}
		}
		return path.Base(rest), ""
	}
	fromDir := path.Dir(fromRel)
	if fromDir == "." {
		fromDir = ""
	}
	if hit := r.lookupFile(cleanJoin(fromDir, spec), []string{".dart"}); hit != "" {
		return hit, r.fileNodeID(hit)
	}
	return path.Base(spec), ""
}

func (r *RepoImportResolver) ResolveLocalFileImport(fromRel, spec string, exts []string) (string, string) {
	spec = strings.TrimSpace(strings.ReplaceAll(spec, "\\", "/"))
	if spec == "" {
		return "", ""
	}
	fromDir := path.Dir(fromRel)
	if fromDir == "." {
		fromDir = ""
	}
	if hit := r.lookupFile(cleanJoin(fromDir, spec), exts); hit != "" {
		return hit, r.fileNodeID(hit)
	}
	if hit := r.lookupFile(spec, exts); hit != "" {
		return hit, r.fileNodeID(hit)
	}
	return path.Base(spec), ""
}
