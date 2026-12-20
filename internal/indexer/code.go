package indexer

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/r17v/axoloom/internal/store"
)

var (
	tsSymbolRe      = regexp.MustCompile(`^(?:export\s+)?(?:default\s+)?(?:declare\s+)?(?:abstract\s+)?(?:async\s+)?(function|class|interface|type|enum|const)\s+([A-Za-z_][A-Za-z0-9_]*)`)
	tsArrowFnRe     = regexp.MustCompile(`^(?:export\s+)?const\s+([A-Za-z_][A-Za-z0-9_]*)\s*(?::[^=]+)?=\s*(?:async\s*)?(?:\([^)]*\)|[A-Za-z_][A-Za-z0-9_]*)\s*=>`)
	tsMethodRe      = regexp.MustCompile(`^(?:(?:public|private|protected|static|readonly|override|async)\s+)*([A-Za-z_][A-Za-z0-9_]*)\s*(?:<[^>]+>)?\s*\(`)
	tsDecoratorEpRe = regexp.MustCompile(`^@(Controller|Get|Post|Put|Patch|Delete)\(\s*['"` + "`" + `]?([^'"` + "`" + `)]*)['"` + "`" + `]?\s*\)`)
	tsImportRe      = regexp.MustCompile(`from\s+['"]([^'"]+)['"]`)
	pySymbolRe      = regexp.MustCompile(`^(?:async\s+)?(def|class)\s+([A-Za-z_][A-Za-z0-9_]*)`)
	pyDecoratorEpRe = regexp.MustCompile(`^@[A-Za-z0-9_.]+\.(get|post|put|patch|delete)\(\s*['"]([^'"]+)['"]`)
	dartClassRe     = regexp.MustCompile(`^(?:abstract\s+|sealed\s+|base\s+|final\s+|mixin\s+)?(class|mixin|enum)\s+([A-Za-z_][A-Za-z0-9_]*)`)
	dartMethodRe    = regexp.MustCompile(`^(?:@override\s+)?(?:static\s+)?(?:Future<[^>]+>|Stream<[^>]+>|Widget|[A-Za-z_][A-Za-z0-9_<>?]*)\s+([a-z_][A-Za-z0-9_]*)\s*\(`)
	prismaModelRe   = regexp.MustCompile(`^(model|enum)\s+([A-Za-z_][A-Za-z0-9_]*)\s*\{`)
	prismaMapRe     = regexp.MustCompile(`@@map\(\s*"([^"]+)"\s*\)`)
	ormTableDefRe   = regexp.MustCompile(`(?:(?:pgTable|mysqlTable|sqliteTable|@Entity)\s*\(|__tablename__\s*=)\s*['"` + "`" + `]([A-Za-z0-9_]{2,})['"` + "`" + `]`)
	sqlTableRe      = regexp.MustCompile(`(?i)CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?([A-Za-z0-9_."]+)`)
	sqlQueryRefRe   = regexp.MustCompile(`(?i)\b(?:FROM|JOIN|INTO|UPDATE)\s+["` + "`" + `]?([a-zA-Z_][a-zA-Z0-9_]{2,})["` + "`" + `]?`)
	apiRouteDefRe   = regexp.MustCompile(`(?:HandleFunc|Get|Post|Put|Delete|Patch|get|post|put|delete|patch)\(\s*["'` + "`" + `](?:(?:GET|POST|PUT|DELETE|PATCH)\s+)?(/[A-Za-z0-9_./:{}-]{2,})["'` + "`" + `]`)
	apiClientRe     = regexp.MustCompile(`(?:fetch|apiJSON|axios\.(?:get|post|put|delete|patch))\(\s*["'` + "`" + `](/[A-Za-z0-9_./-]{2,})`)
	callExprRe      = regexp.MustCompile(`\b([A-Za-z_][A-Za-z0-9_]{2,})\s*\(`)
	jsxComponentRe  = regexp.MustCompile(`<([A-Z][A-Za-z0-9_]{2,})(?:[\s/>])`)
	phpSymbolRe     = regexp.MustCompile(`^(?:(?:final|abstract|readonly)\s+)?(?:(class|interface|trait|enum)\s+([A-Za-z_][A-Za-z0-9_]*)|(?:(?:public|protected|private|static|final)\s+)*function\s+&?\s*([A-Za-z_][A-Za-z0-9_]*)\s*\()`)
	rustSymbolRe    = regexp.MustCompile(`^(?:pub(?:\([^)]*\))?\s+)?(?:async\s+)?(?:unsafe\s+)?(?:(struct|enum|trait|type|mod)\s+([A-Za-z_][A-Za-z0-9_]*)|fn\s+([A-Za-z_][A-Za-z0-9_]*)\s*(?:<|\())`)
	swiftSymbolRe   = regexp.MustCompile(`^(?:(?:public|private|fileprivate|internal|open|final|indirect|override|static|class|mutating)\s+)*(?:(class|struct|enum|protocol|actor|extension)\s+([A-Za-z_][A-Za-z0-9_]*)|func\s+([A-Za-z_][A-Za-z0-9_]*)\s*(?:<|\())`)
	jvmSymbolRe     = regexp.MustCompile(`^(?:(?:public|private|protected|internal|abstract|final|open|sealed|data|static|suspend|override|inline)\s+)*(?:(class|interface|enum|object|record)\s+([A-Za-z_][A-Za-z0-9_]*)|fun\s+([A-Za-z_][A-Za-z0-9_]*)\s*(?:<|\())`)
	javaMethodRe    = regexp.MustCompile(`^(?:(?:public|private|protected|static|final|abstract|synchronized|native|default)\s+)+(?:<[^>]+>\s+)?[A-Za-z_][A-Za-z0-9_<>,?\[\].]*\s+([A-Za-z_][A-Za-z0-9_]*)\s*\(`)
	rubySymbolRe    = regexp.MustCompile(`^(?:(class|module)\s+([A-Z][A-Za-z0-9_:]*)|def\s+(?:self\.)?([A-Za-z_][A-Za-z0-9_!?]*))`)
	csSymbolRe      = regexp.MustCompile(`^(?:(?:public|private|protected|internal|static|abstract|sealed|partial|readonly|async|override|virtual)\s+)*(?:(class|struct|interface|record|enum)\s+([A-Za-z_][A-Za-z0-9_]*)|[A-Za-z_][A-Za-z0-9_<>,?\[\]\s]*\s+([A-Za-z_][A-Za-z0-9_]*)\s*\()`)
	csRouteAttrRe   = regexp.MustCompile(`^\[(?:Route|HttpGet|HttpPost|HttpPut|HttpDelete|HttpPatch)\(\s*"([^"]+)"\s*\)\]`)
	ccppSymbolRe    = regexp.MustCompile(`^(?:(?:template\s*<[^>]+>\s*)?(?:class|struct|enum(?:\s+class)?|namespace)\s+([A-Za-z_][A-Za-z0-9_]*)|(?:(?:static|inline|virtual|extern|constexpr|unsigned|signed|const)\s+)*[A-Za-z_][A-Za-z0-9_:*&<>]*\s+([A-Za-z_][A-Za-z0-9_:]*)\s*\([^;]*\)\s*(?:const\s*)?\{?)`)
	ccppIncludeRe   = regexp.MustCompile(`^#include\s+"([^"]+)"`)
	tfBlockRe       = regexp.MustCompile(`^(resource|data|module|variable|output)\s+"([^"]+)"(?:\s+"([^"]+)")?`)
	tsRequireRe     = regexp.MustCompile(`require\(\s*['"]([^'"]+)['"]\s*\)`)
	pyImportRe      = regexp.MustCompile(`^(?:from\s+([A-Za-z0-9_.]+)\s+import|import\s+([A-Za-z0-9_.]+))`)
	dartImportRe    = regexp.MustCompile(`^(?:import|export|part)\s+['"]([^'"]+)['"]`)
	genericImportRe = regexp.MustCompile(`^(?:import|use|using|require|require_once|include|include_once)\s+["']?([A-Za-z0-9_./\\:@-]+)["']?`)
)

var sqlStopwords = map[string]bool{
	"select": true, "where": true, "values": true, "set": true, "null": true,
	"stdin": true, "stdout": true, "dual": true, "json_each": true, "unnest": true,
	"lateral": true, "only": true, "table": true, "index": true, "exists": true,
	"the": true, "this": true, "that": true, "file": true, "disk": true, "memory": true,
	"cache": true, "user": true, "server": true, "client": true, "config": true,
}

var callStopwords = map[string]bool{
	"if": true, "for": true, "while": true, "switch": true, "catch": true, "return": true,
	"sizeof": true, "typeof": true, "delete": true, "await": true, "import": true, "require": true,
	"function": true, "class": true, "super": true, "new": true, "String": true, "Number": true,
	"Boolean": true, "Array": true, "Object": true, "Promise": true, "Error": true, "Map": true, "Set": true,
	"print": true, "len": true, "range": true, "str": true, "int": true, "float": true, "dict": true, "list": true,
}

func IndexCodeRepo(st *store.Store, repoRoot string) (int, error) {
	absRoot, err := filepath.Abs(repoRoot)
	if err != nil {
		return 0, err
	}
	project := filepath.Base(absRoot)
	resolver := NewRepoImportResolver(project, absRoot)
	indexed := 0

	err = filepath.WalkDir(absRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			switch name {
			case ".git", ".axoloom", ".ua", ".understand-anything", "node_modules", "vendor", "dist", "build", ".next", "__pycache__", ".venv", "venv", "target":
				return filepath.SkipDir
			}
			if strings.HasPrefix(name, ".") && path != absRoot {
				return filepath.SkipDir
			}
			return nil
		}

		ext := strings.ToLower(filepath.Ext(d.Name()))
		switch ext {
		case ".go", ".ts", ".tsx", ".js", ".jsx", ".mjs", ".astro", ".vue", ".svelte", ".py", ".dart", ".sql", ".prisma", ".php", ".rs", ".swift", ".kt", ".java", ".rb", ".cs", ".c", ".h", ".cpp", ".cc", ".hpp", ".tf":
		default:
			return nil
		}

		info, err := d.Info()
		if err != nil || info.Size() > 2*1024*1024 {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		sum := sha256Hex(raw) + ":v5"
		if prev, ok := st.FileHash(path); ok && prev == sum {
			return nil
		}

		rel, _ := filepath.Rel(absRoot, path)
		relSlash := filepath.ToSlash(rel)

		var nodes []store.Node
		var edges []store.Edge
		if ext == ".go" {
			nodes, edges = parseGoAST(project, path, relSlash, raw, resolver)
		} else {
			nodes, edges = parseDeepLightweight(project, path, relSlash, ext, string(raw), resolver)
		}

		if err := st.ReplaceFileIndex(path, "code:"+project, sum, nodes, edges, nil); err != nil {
			return err
		}
		indexed++
		return nil
	})
	if err != nil {
		return indexed, err
	}

	return indexed, nil
}

func parseGoAST(project, absPath, relSlash string, src []byte, resolver *RepoImportResolver) ([]store.Node, []store.Edge) {
	fileID := fmt.Sprintf("file:%s:%s", project, relSlash)
	linesCount := strings.Count(string(src), "\n") + 1
	nodes := []store.Node{{
		ID:        fileID,
		Kind:      "file",
		Name:      filepath.Base(absPath),
		Title:     relSlash,
		Project:   project,
		Path:      absPath,
		LineStart: 1,
		LineEnd:   linesCount,
		Summary:   "Go source file " + relSlash,
	}}
	var edges []store.Edge
	seenEndpoints := map[string]bool{}

	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, absPath, src, parser.ParseComments)
	if err != nil {
		return nodes, edges
	}

	for _, imp := range f.Imports {
		impPath := strings.Trim(imp.Path.Value, `"`)
		pos := fset.Position(imp.Pos())
		dstName, dstID := filepath.Base(impPath), ""
		if resolver != nil {
			dstName, dstID = resolver.ResolveGoImport(impPath)
		}
		edges = append(edges, store.Edge{
			SrcID:   fileID,
			DstName: dstName,
			DstID:   dstID,
			Rel:     "imports",
			Path:    absPath,
			Line:    pos.Line,
			Weight:  0.60,
		})
	}

	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			start := fset.Position(d.Pos()).Line
			end := fset.Position(d.End()).Line
			span := end - start
			complexity := "simple"
			if span > 85 {
				complexity = "complex"
			} else if span > 35 {
				complexity = "moderate"
			}

			name := d.Name.Name
			sig := "func " + name
			if d.Recv != nil && len(d.Recv.List) > 0 {
				recv := exprTypeName(d.Recv.List[0].Type)
				if recv != "" {
					sig = fmt.Sprintf("method (%s) %s", recv, name)
				}
			}
			doc := ""
			if d.Doc != nil {
				doc = firstSentence(d.Doc.Text())
			}
			fnID := fmt.Sprintf("fn:%s:%s:%s:%d", project, relSlash, name, start)
			nodes = append(nodes, store.Node{
				ID:         fnID,
				Kind:       "function",
				Name:       name,
				Title:      sig,
				Project:    project,
				Path:       absPath,
				LineStart:  start,
				LineEnd:    end,
				Summary:    strings.TrimSpace(sig + " " + doc),
				Complexity: complexity,
			})

			if d.Body != nil {
				seenCalls := map[string]bool{}
				seenTables := map[string]bool{}
				ast.Inspect(d.Body, func(n ast.Node) bool {
					switch x := n.(type) {
					case *ast.CallExpr:
						callee := calleeName(x.Fun)
						line := fset.Position(x.Pos()).Line
						if callee != "" && !isBuiltinGoFunc(callee) {
							key := fmt.Sprintf("%s:%d", callee, line)
							if !seenCalls[key] {
								seenCalls[key] = true
								edges = append(edges, store.Edge{
									SrcID:   fnID,
									DstName: callee,
									Rel:     "calls",
									Path:    absPath,
									Line:    line,
									Weight:  0.74,
								})
							}
						}
						// Detect HTTP route registration e.g. mux.HandleFunc("GET /api/v1/graph", s.handleGraph)
						if len(x.Args) >= 1 {
							if lit, ok := x.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
								val := strings.Trim(lit.Value, `"`+"`")
								if route := extractRoutePath(val); route != "" {
									epID := fmt.Sprintf("endpoint:%s:%s", project, route)
									if !seenEndpoints[epID] {
										seenEndpoints[epID] = true
										nodes = append(nodes, store.Node{
											ID:        epID,
											Kind:      "endpoint",
											Name:      route,
											Title:     "HTTP " + val,
											Project:   project,
											Path:      absPath,
											LineStart: line,
											LineEnd:   line,
											Summary:   fmt.Sprintf("HTTP endpoint %s registered in %s", val, relSlash),
										})
									}
									edges = append(edges, store.Edge{
										SrcID:   fnID,
										DstName: route,
										DstID:   epID,
										Rel:     "provides_endpoint",
										Path:    absPath,
										Line:    line,
										Weight:  0.90,
									})
									if len(x.Args) >= 2 {
										if handlerName := calleeName(x.Args[1]); handlerName != "" {
											edges = append(edges, store.Edge{
												SrcID:   epID,
												DstName: handlerName,
												Rel:     "calls",
												Path:    absPath,
												Line:    line,
												Weight:  0.90,
											})
										}
									}
								}
							}
						}
					case *ast.BasicLit:
						if x.Kind == token.STRING {
							litText := strings.Trim(x.Value, `"`+"`")
							if looksLikeSQLStatement(litText) {
								line := fset.Position(x.Pos()).Line
								for _, tbl := range extractSQLTables(litText) {
									if !seenTables[tbl] {
										seenTables[tbl] = true
										edges = append(edges, store.Edge{
											SrcID:   fnID,
											DstName: tbl,
											Rel:     "queries_table",
											Path:    absPath,
											Line:    line,
											Weight:  0.92,
										})
									}
								}
							}
						}
					}
					return true
				})
			}

		case *ast.GenDecl:
			if d.Tok != token.TYPE {
				continue
			}
			for _, spec := range d.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				start := fset.Position(ts.Pos()).Line
				end := fset.Position(ts.End()).Line
				typeID := fmt.Sprintf("type:%s:%s:%s:%d", project, relSlash, ts.Name.Name, start)
				nodes = append(nodes, store.Node{
					ID:        typeID,
					Kind:      "type",
					Name:      ts.Name.Name,
					Title:     "type " + ts.Name.Name,
					Project:   project,
					Path:      absPath,
					LineStart: start,
					LineEnd:   end,
					Summary:   "Go type " + ts.Name.Name + " in " + relSlash,
				})
			}
		}
	}

	return nodes, edges
}

func parseDeepLightweight(project, absPath, relSlash, ext, content string, resolver *RepoImportResolver) ([]store.Node, []store.Edge) {
	fileID := fmt.Sprintf("file:%s:%s", project, relSlash)
	lines := strings.Split(content, "\n")
	complexity := "simple"
	if len(lines) > 450 {
		complexity = "complex"
	} else if len(lines) > 180 {
		complexity = "moderate"
	}

	nodes := []store.Node{{
		ID:         fileID,
		Kind:       "file",
		Name:       filepath.Base(absPath),
		Title:      relSlash,
		Project:    project,
		Path:       absPath,
		LineStart:  1,
		LineEnd:    len(lines),
		Summary:    fmt.Sprintf("Source file %s (%d lines)", relSlash, len(lines)),
		Complexity: complexity,
	}}
	var edges []store.Edge

	currentScopeID := fileID
	seenScopeEdges := map[string]bool{}
	seenEndpoints := map[string]bool{}
	seenTables := map[string]bool{}

	braceDepth := 0
	activeClassName := ""
	classBraceDepth := -1
	controllerPrefix := ""
	pendingDecoratorRoute := ""

	pyClassName := ""
	pyClassIndent := -1

	prismaModelIdx := -1
	prismaModelName := ""

	isComponentFile := ext == ".astro" || ext == ".vue" || ext == ".svelte"
	inAstroFrontmatter := false
	astroFrontmatterClosed := false
	inScriptBlock := false

	// File-based routing detection for Astro / Next.js / SvelteKit / Nuxt pages & API routes
	if pageRoute := inferFileBasedRoute(relSlash, ext); pageRoute != "" {
		epID := fmt.Sprintf("endpoint:%s:%s", project, pageRoute)
		seenEndpoints[epID] = true
		nodes = append(nodes, store.Node{
			ID:        epID,
			Kind:      "endpoint",
			Name:      pageRoute,
			Title:     "ROUTE " + pageRoute,
			Project:   project,
			Path:      absPath,
			LineStart: 1,
			LineEnd:   len(lines),
			Summary:   fmt.Sprintf("File-based route %s served by %s", pageRoute, relSlash),
		})
		edges = append(edges, store.Edge{
			SrcID:   fileID,
			DstName: pageRoute,
			DstID:   epID,
			Rel:     "provides_endpoint",
			Path:    absPath,
			Line:    1,
			Weight:  0.90,
		})
	}
	if isComponentFile {
		compName := strings.TrimSuffix(filepath.Base(absPath), ext)
		if len(compName) >= 2 && compName[0] >= 'A' && compName[0] <= 'Z' {
			symID := fmt.Sprintf("type:%s:%s:%s:1", project, relSlash, compName)
			nodes = append(nodes, store.Node{
				ID:        symID,
				Kind:      "type",
				Name:      compName,
				Title:     "component " + compName,
				Project:   project,
				Path:      absPath,
				LineStart: 1,
				LineEnd:   len(lines),
				Summary:   fmt.Sprintf("UI component %s (%s) in %s", compName, ext, relSlash),
			})
			currentScopeID = symID
		}
	}

	for idx, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "//") || (strings.HasPrefix(line, "--") && ext == ".sql") || (strings.HasPrefix(line, "#") && (ext == ".py" || ext == ".rb")) {
			continue
		}
		ln := idx + 1

		// Track Astro frontmatter (`---`) and Vue/Svelte/Astro `<script>` blocks
		if ext == ".astro" && !astroFrontmatterClosed && line == "---" {
			if !inAstroFrontmatter && idx < 5 {
				inAstroFrontmatter = true
				continue
			} else if inAstroFrontmatter {
				inAstroFrontmatter = false
				astroFrontmatterClosed = true
				continue
			}
		}
		if isComponentFile {
			lowLine := strings.ToLower(line)
			if strings.HasPrefix(lowLine, "<script") && !strings.Contains(lowLine, "</script>") {
				inScriptBlock = true
				continue
			}
			if strings.Contains(lowLine, "</script>") {
				inScriptBlock = false
				continue
			}
		}

		indentCols := leadingIndentWidth(rawLine)
		isTopLevel := indentCols == 0 && braceDepth == 0
		parseAsTS := ext == ".ts" || ext == ".tsx" || ext == ".js" || ext == ".jsx" || ext == ".mjs" || (isComponentFile && (inAstroFrontmatter || inScriptBlock))

		if parseAsTS {
			if dm := tsDecoratorEpRe.FindStringSubmatch(line); dm != nil {
				if dm[1] == "Controller" {
					controllerPrefix = "/" + strings.Trim(dm[2], "/")
				} else {
					sub := strings.Trim(dm[2], "/")
					fullRoute := controllerPrefix
					if sub != "" {
						fullRoute = strings.TrimRight(controllerPrefix, "/") + "/" + sub
					}
					if !strings.HasPrefix(fullRoute, "/") {
						fullRoute = "/" + fullRoute
					}
					pendingDecoratorRoute = fullRoute
				}
			}

			if isTopLevel {
				if am := tsArrowFnRe.FindStringSubmatch(line); am != nil {
					symID := fmt.Sprintf("function:%s:%s:%s:%d", project, relSlash, am[1], ln)
					nodes = append(nodes, store.Node{
						ID:        symID,
						Kind:      "function",
						Name:      am[1],
						Title:     "const " + am[1] + " =>",
						Project:   project,
						Path:      absPath,
						LineStart: ln,
						LineEnd:   ln,
						Summary:   fmt.Sprintf("Function component/hook %s in %s", am[1], relSlash),
					})
					currentScopeID = symID
				} else if m := tsSymbolRe.FindStringSubmatch(line); m != nil {
					kind := "function"
					if m[1] == "class" || m[1] == "interface" || m[1] == "type" || m[1] == "enum" {
						kind = "type"
					}
					if m[1] == "const" && !strings.Contains(line, "=>") && !strings.HasPrefix(m[2], "use") {
						// Skip plain non-hook constants to avoid symbol noise
					} else {
						symID := fmt.Sprintf("%s:%s:%s:%s:%d", kind, project, relSlash, m[2], ln)
						nodes = append(nodes, store.Node{
							ID:        symID,
							Kind:      kind,
							Name:      m[2],
							Title:     m[1] + " " + m[2],
							Project:   project,
							Path:      absPath,
							LineStart: ln,
							LineEnd:   ln,
							Summary:   fmt.Sprintf("%s %s in %s", m[1], m[2], relSlash),
						})
						currentScopeID = symID
						if m[1] == "class" {
							activeClassName = m[2]
							classBraceDepth = braceDepth
						}
					}
				}
			} else if activeClassName != "" && braceDepth == classBraceDepth+1 {
				if mm := tsMethodRe.FindStringSubmatch(line); mm != nil {
					mName := mm[1]
					if !callStopwords[mName] && mName != "constructor" {
						symID := fmt.Sprintf("function:%s:%s:%s.%s:%d", project, relSlash, activeClassName, mName, ln)
						nodes = append(nodes, store.Node{
							ID:        symID,
							Kind:      "function",
							Name:      mName,
							Title:     fmt.Sprintf("method %s.%s", activeClassName, mName),
							Project:   project,
							Path:      absPath,
							LineStart: ln,
							LineEnd:   ln,
							Summary:   fmt.Sprintf("Method %s.%s in %s", activeClassName, mName, relSlash),
						})
						currentScopeID = symID
						if pendingDecoratorRoute != "" {
							epID := fmt.Sprintf("endpoint:%s:%s", project, pendingDecoratorRoute)
							if !seenEndpoints[epID] {
								seenEndpoints[epID] = true
								nodes = append(nodes, store.Node{
									ID:        epID,
									Kind:      "endpoint",
									Name:      pendingDecoratorRoute,
									Title:     "HTTP " + pendingDecoratorRoute,
									Project:   project,
									Path:      absPath,
									LineStart: ln,
									LineEnd:   ln,
									Summary:   fmt.Sprintf("Controller route %s handled by %s.%s", pendingDecoratorRoute, activeClassName, mName),
								})
							}
							edges = append(edges, store.Edge{
								SrcID:   symID,
								DstName: pendingDecoratorRoute,
								DstID:   epID,
								Rel:     "provides_endpoint",
								Path:    absPath,
								Line:    ln,
								Weight:  0.92,
							})
							pendingDecoratorRoute = ""
						}
					}
				}
			}

			if im := tsImportRe.FindStringSubmatch(line); im != nil {
				dstName, dstID := filepath.Base(im[1]), ""
				if resolver != nil {
					dstName, dstID = resolver.ResolveTSImport(relSlash, im[1])
				}
				edges = append(edges, store.Edge{
					SrcID:   fileID,
					DstName: dstName,
					DstID:   dstID,
					Rel:     "imports",
					Path:    absPath,
					Line:    ln,
					Weight:  0.65,
				})
			}
			if rm := tsRequireRe.FindStringSubmatch(line); rm != nil {
				dstName, dstID := filepath.Base(rm[1]), ""
				if resolver != nil {
					dstName, dstID = resolver.ResolveTSImport(relSlash, rm[1])
				}
				edges = append(edges, store.Edge{
					SrcID:   fileID,
					DstName: dstName,
					DstID:   dstID,
					Rel:     "imports",
					Path:    absPath,
					Line:    ln,
					Weight:  0.65,
				})
			}
		}

		// Template component tags (<Header, <AppointmentForm) for Astro/Vue/Svelte/TSX/JSX
		if (isComponentFile && !inAstroFrontmatter && !inScriptBlock) || ext == ".tsx" || ext == ".jsx" {
			for _, jm := range jsxComponentRe.FindAllStringSubmatch(line, 4) {
				comp := jm[1]
				k := currentScopeID + "|comp|" + comp
				if !seenScopeEdges[k] {
					seenScopeEdges[k] = true
					edges = append(edges, store.Edge{
						SrcID:   currentScopeID,
						DstName: comp,
						Rel:     "calls",
						Path:    absPath,
						Line:    ln,
						Weight:  0.72,
					})
				}
			}
		}

		switch ext {
		case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".astro", ".vue", ".svelte":
			// Handled above via parseAsTS and template component scan

		case ".py":
			if pim := pyImportRe.FindStringSubmatch(line); pim != nil {
				spec := pim[1]
				if spec == "" {
					spec = pim[2]
				}
				dstName, dstID := filepath.Base(strings.ReplaceAll(spec, ".", "/")), ""
				if resolver != nil {
					dstName, dstID = resolver.ResolvePythonImport(relSlash, spec)
				}
				edges = append(edges, store.Edge{
					SrcID:   fileID,
					DstName: dstName,
					DstID:   dstID,
					Rel:     "imports",
					Path:    absPath,
					Line:    ln,
					Weight:  0.65,
				})
			}
			if pm := pyDecoratorEpRe.FindStringSubmatch(line); pm != nil {
				pendingDecoratorRoute = pm[2]
			}
			if pyClassName != "" && indentCols <= pyClassIndent && !strings.HasPrefix(line, "@") {
				pyClassName = ""
				pyClassIndent = -1
			}
			if m := pySymbolRe.FindStringSubmatch(line); m != nil {
				if m[1] == "class" {
					pyClassName = m[2]
					pyClassIndent = indentCols
					symID := fmt.Sprintf("type:%s:%s:%s:%d", project, relSlash, m[2], ln)
					nodes = append(nodes, store.Node{
						ID:        symID,
						Kind:      "type",
						Name:      m[2],
						Title:     "class " + m[2],
						Project:   project,
						Path:      absPath,
						LineStart: ln,
						LineEnd:   ln,
						Summary:   fmt.Sprintf("Python class %s in %s", m[2], relSlash),
					})
					currentScopeID = symID
				} else {
					title := "def " + m[2]
					qual := m[2]
					if pyClassName != "" && indentCols > pyClassIndent {
						title = fmt.Sprintf("method %s.%s", pyClassName, m[2])
						qual = pyClassName + "." + m[2]
					}
					symID := fmt.Sprintf("function:%s:%s:%s:%d", project, relSlash, qual, ln)
					nodes = append(nodes, store.Node{
						ID:        symID,
						Kind:      "function",
						Name:      m[2],
						Title:     title,
						Project:   project,
						Path:      absPath,
						LineStart: ln,
						LineEnd:   ln,
						Summary:   fmt.Sprintf("Python %s in %s", title, relSlash),
					})
					currentScopeID = symID
					if pendingDecoratorRoute != "" {
						epID := fmt.Sprintf("endpoint:%s:%s", project, pendingDecoratorRoute)
						if !seenEndpoints[epID] {
							seenEndpoints[epID] = true
							nodes = append(nodes, store.Node{
								ID:        epID,
								Kind:      "endpoint",
								Name:      pendingDecoratorRoute,
								Title:     "HTTP " + pendingDecoratorRoute,
								Project:   project,
								Path:      absPath,
								LineStart: ln,
								LineEnd:   ln,
								Summary:   fmt.Sprintf("FastAPI/Flask endpoint %s in %s", pendingDecoratorRoute, relSlash),
							})
						}
						edges = append(edges, store.Edge{
							SrcID:   symID,
							DstName: pendingDecoratorRoute,
							DstID:   epID,
							Rel:     "provides_endpoint",
							Path:    absPath,
							Line:    ln,
							Weight:  0.92,
						})
						pendingDecoratorRoute = ""
					}
				}
			}

		case ".dart":
			if dim := dartImportRe.FindStringSubmatch(line); dim != nil {
				dstName, dstID := filepath.Base(dim[1]), ""
				if resolver != nil {
					dstName, dstID = resolver.ResolveDartImport(relSlash, dim[1])
				}
				if dstName != "" {
					edges = append(edges, store.Edge{
						SrcID:   fileID,
						DstName: dstName,
						DstID:   dstID,
						Rel:     "imports",
						Path:    absPath,
						Line:    ln,
						Weight:  0.65,
					})
				}
			}
			if m := dartClassRe.FindStringSubmatch(line); m != nil {
				symID := fmt.Sprintf("type:%s:%s:%s:%d", project, relSlash, m[2], ln)
				nodes = append(nodes, store.Node{
					ID:        symID,
					Kind:      "type",
					Name:      m[2],
					Title:     m[1] + " " + m[2],
					Project:   project,
					Path:      absPath,
					LineStart: ln,
					LineEnd:   ln,
					Summary:   fmt.Sprintf("Dart %s %s in %s", m[1], m[2], relSlash),
				})
				currentScopeID = symID
				activeClassName = m[2]
				classBraceDepth = braceDepth
			} else if activeClassName != "" && braceDepth == classBraceDepth+1 {
				if dm := dartMethodRe.FindStringSubmatch(line); dm != nil && !callStopwords[dm[1]] {
					symID := fmt.Sprintf("function:%s:%s:%s.%s:%d", project, relSlash, activeClassName, dm[1], ln)
					nodes = append(nodes, store.Node{
						ID:        symID,
						Kind:      "function",
						Name:      dm[1],
						Title:     fmt.Sprintf("method %s.%s", activeClassName, dm[1]),
						Project:   project,
						Path:      absPath,
						LineStart: ln,
						LineEnd:   ln,
						Summary:   fmt.Sprintf("Flutter/Dart method %s.%s in %s", activeClassName, dm[1], relSlash),
					})
					currentScopeID = symID
				}
			}

		case ".prisma":
			if pm := prismaModelRe.FindStringSubmatch(line); pm != nil {
				kind := "table"
				if pm[1] == "enum" {
					kind = "type"
				}
				prismaModelName = pm[2]
				prismaModelIdx = len(nodes)
				nodes = append(nodes, store.Node{
					ID:        fmt.Sprintf("%s:%s:%s:%s:%d", kind, project, relSlash, pm[2], ln),
					Kind:      kind,
					Name:      pm[2],
					Title:     "prisma " + pm[1] + " " + pm[2],
					Project:   project,
					Path:      absPath,
					LineStart: ln,
					LineEnd:   ln,
					Summary:   fmt.Sprintf("Prisma %s %s in %s", pm[1], pm[2], relSlash),
				})
			} else if prismaModelIdx >= 0 && prismaModelIdx < len(nodes) {
				if mm := prismaMapRe.FindStringSubmatch(line); mm != nil && mm[1] != "" {
					mapped := mm[1]
					if !seenTables[mapped] {
						seenTables[mapped] = true
						nodes = append(nodes, store.Node{
							ID:        fmt.Sprintf("table:%s:%s:%s:%d", project, relSlash, mapped, ln),
							Kind:      "table",
							Name:      mapped,
							Title:     "table " + mapped + " (" + prismaModelName + ")",
							Project:   project,
							Path:      absPath,
							LineStart: ln,
							LineEnd:   ln,
							Summary:   fmt.Sprintf("SQL table %s mapped from Prisma model %s", mapped, prismaModelName),
						})
					}
				}
				if line == "}" {
					nodes[prismaModelIdx].LineEnd = ln
					prismaModelIdx = -1
				}
			}

		case ".sql":
			for _, sm := range sqlTableRe.FindAllStringSubmatch(line, -1) {
				tbl := strings.Trim(sm[1], `"`)
				if dot := strings.LastIndex(tbl, "."); dot >= 0 {
					tbl = tbl[dot+1:]
				}
				if !seenTables[tbl] {
					seenTables[tbl] = true
					nodes = append(nodes, store.Node{
						ID:        fmt.Sprintf("table:%s:%s:%s:%d", project, relSlash, tbl, ln),
						Kind:      "table",
						Name:      tbl,
						Title:     "table " + tbl,
						Project:   project,
						Path:      absPath,
						LineStart: ln,
						LineEnd:   ln,
						Summary:   fmt.Sprintf("SQL table %s defined in %s", tbl, relSlash),
					})
				}
			}

		case ".php":
			if pm := phpSymbolRe.FindStringSubmatch(line); pm != nil {
				kind, name, title := "function", pm[3], "function "+pm[3]
				if pm[1] != "" {
					kind, name, title = "type", pm[2], pm[1]+" "+pm[2]
				}
				if name != "" {
					symID := fmt.Sprintf("%s:%s:%s:%s:%d", kind, project, relSlash, name, ln)
					nodes = append(nodes, store.Node{
						ID:        symID,
						Kind:      kind,
						Name:      name,
						Title:     title,
						Project:   project,
						Path:      absPath,
						LineStart: ln,
						LineEnd:   ln,
						Summary:   fmt.Sprintf("PHP %s in %s", title, relSlash),
					})
					currentScopeID = symID
				}
			} else if im := genericImportRe.FindStringSubmatch(line); im != nil {
				edges = append(edges, store.Edge{SrcID: fileID, DstName: filepath.Base(strings.ReplaceAll(im[1], "\\", "/")), Rel: "imports", Path: absPath, Line: ln, Weight: 0.60})
			}

		case ".rs":
			if rm := rustSymbolRe.FindStringSubmatch(line); rm != nil {
				kind, name, title := "function", rm[3], "fn "+rm[3]
				if rm[1] != "" {
					kind, name, title = "type", rm[2], rm[1]+" "+rm[2]
				}
				if name != "" {
					symID := fmt.Sprintf("%s:%s:%s:%s:%d", kind, project, relSlash, name, ln)
					nodes = append(nodes, store.Node{
						ID:        symID,
						Kind:      kind,
						Name:      name,
						Title:     title,
						Project:   project,
						Path:      absPath,
						LineStart: ln,
						LineEnd:   ln,
						Summary:   fmt.Sprintf("Rust %s in %s", title, relSlash),
					})
					currentScopeID = symID
				}
			}

		case ".swift":
			if sm := swiftSymbolRe.FindStringSubmatch(line); sm != nil {
				kind, name, title := "function", sm[3], "func "+sm[3]
				if sm[1] != "" {
					kind, name, title = "type", sm[2], sm[1]+" "+sm[2]
				}
				if name != "" {
					symID := fmt.Sprintf("%s:%s:%s:%s:%d", kind, project, relSlash, name, ln)
					nodes = append(nodes, store.Node{
						ID:        symID,
						Kind:      kind,
						Name:      name,
						Title:     title,
						Project:   project,
						Path:      absPath,
						LineStart: ln,
						LineEnd:   ln,
						Summary:   fmt.Sprintf("Swift %s in %s", title, relSlash),
					})
					currentScopeID = symID
				}
			}

		case ".kt", ".java":
			if jm := jvmSymbolRe.FindStringSubmatch(line); jm != nil {
				kind, name, title := "function", jm[3], "fun "+jm[3]
				if jm[1] != "" {
					kind, name, title = "type", jm[2], jm[1]+" "+jm[2]
				}
				if name != "" {
					symID := fmt.Sprintf("%s:%s:%s:%s:%d", kind, project, relSlash, name, ln)
					nodes = append(nodes, store.Node{
						ID:        symID,
						Kind:      kind,
						Name:      name,
						Title:     title,
						Project:   project,
						Path:      absPath,
						LineStart: ln,
						LineEnd:   ln,
						Summary:   fmt.Sprintf("%s %s in %s", strings.TrimPrefix(ext, "."), title, relSlash),
					})
					currentScopeID = symID
				}
			} else if ext == ".java" {
				if jmm := javaMethodRe.FindStringSubmatch(line); jmm != nil && !callStopwords[jmm[1]] {
					name := jmm[1]
					symID := fmt.Sprintf("function:%s:%s:%s:%d", project, relSlash, name, ln)
					nodes = append(nodes, store.Node{
						ID:        symID,
						Kind:      "function",
						Name:      name,
						Title:     "method " + name,
						Project:   project,
						Path:      absPath,
						LineStart: ln,
						LineEnd:   ln,
						Summary:   fmt.Sprintf("java method %s in %s", name, relSlash),
					})
					currentScopeID = symID
				}
			}

		case ".rb":
			if rbm := rubySymbolRe.FindStringSubmatch(line); rbm != nil {
				kind, name, title := "function", rbm[3], "def "+rbm[3]
				if rbm[1] != "" {
					kind, name, title = "type", rbm[2], rbm[1]+" "+rbm[2]
				}
				if name != "" {
					symID := fmt.Sprintf("%s:%s:%s:%s:%d", kind, project, relSlash, name, ln)
					nodes = append(nodes, store.Node{
						ID:        symID,
						Kind:      kind,
						Name:      name,
						Title:     title,
						Project:   project,
						Path:      absPath,
						LineStart: ln,
						LineEnd:   ln,
						Summary:   fmt.Sprintf("Ruby %s in %s", title, relSlash),
					})
					currentScopeID = symID
				}
			}

		case ".cs":
			if rm := csRouteAttrRe.FindStringSubmatch(line); rm != nil {
				route := "/" + strings.TrimLeft(rm[1], "/")
				epID := fmt.Sprintf("endpoint:%s:%s", project, route)
				if !seenEndpoints[epID] {
					seenEndpoints[epID] = true
					nodes = append(nodes, store.Node{
						ID:        epID,
						Kind:      "endpoint",
						Name:      route,
						Title:     "HTTP " + route,
						Project:   project,
						Path:      absPath,
						LineStart: ln,
						LineEnd:   ln,
						Summary:   fmt.Sprintf("ASP.NET route %s in %s", route, relSlash),
					})
					edges = append(edges, store.Edge{SrcID: currentScopeID, DstName: route, DstID: epID, Rel: "provides_endpoint", Path: absPath, Line: ln, Weight: 0.90})
				}
			} else if csm := csSymbolRe.FindStringSubmatch(line); csm != nil {
				kind, name, title := "function", csm[3], "method "+csm[3]
				if csm[1] != "" {
					kind, name, title = "type", csm[2], csm[1]+" "+csm[2]
				}
				if name != "" && !callStopwords[name] {
					symID := fmt.Sprintf("%s:%s:%s:%s:%d", kind, project, relSlash, name, ln)
					nodes = append(nodes, store.Node{
						ID:        symID,
						Kind:      kind,
						Name:      name,
						Title:     title,
						Project:   project,
						Path:      absPath,
						LineStart: ln,
						LineEnd:   ln,
						Summary:   fmt.Sprintf("C# %s in %s", title, relSlash),
					})
					currentScopeID = symID
				}
			}

		case ".c", ".h", ".cpp", ".cc", ".hpp":
			if inc := ccppIncludeRe.FindStringSubmatch(line); inc != nil {
				dstName, dstID := filepath.Base(inc[1]), ""
				if resolver != nil {
					dstName, dstID = resolver.ResolveLocalFileImport(relSlash, inc[1], []string{".h", ".hpp"})
				}
				edges = append(edges, store.Edge{SrcID: fileID, DstName: dstName, DstID: dstID, Rel: "imports", Path: absPath, Line: ln, Weight: 0.65})
			} else if cm := ccppSymbolRe.FindStringSubmatch(line); cm != nil {
				kind, name, title := "function", cm[2], "func "+cm[2]
				if cm[1] != "" {
					kind, name, title = "type", cm[1], "type "+cm[1]
				}
				if idx := strings.LastIndex(name, "::"); idx >= 0 {
					name = name[idx+2:]
				}
				if name != "" && !callStopwords[name] {
					symID := fmt.Sprintf("%s:%s:%s:%s:%d", kind, project, relSlash, name, ln)
					nodes = append(nodes, store.Node{
						ID:        symID,
						Kind:      kind,
						Name:      name,
						Title:     title,
						Project:   project,
						Path:      absPath,
						LineStart: ln,
						LineEnd:   ln,
						Summary:   fmt.Sprintf("C/C++ %s in %s", title, relSlash),
					})
					currentScopeID = symID
				}
			}

		case ".tf":
			if tfm := tfBlockRe.FindStringSubmatch(line); tfm != nil {
				bKind := tfm[1]
				name := tfm[2]
				if tfm[3] != "" {
					name = tfm[2] + "." + tfm[3]
				}
				kind := "type"
				if bKind == "module" {
					kind = "function"
				}
				symID := fmt.Sprintf("%s:%s:%s:%s:%d", kind, project, relSlash, name, ln)
				nodes = append(nodes, store.Node{
					ID:        symID,
					Kind:      kind,
					Name:      name,
					Title:     bKind + " " + name,
					Project:   project,
					Path:      absPath,
					LineStart: ln,
					LineEnd:   ln,
					Summary:   fmt.Sprintf("Terraform %s %s in %s", bKind, name, relSlash),
				})
				currentScopeID = symID
			}
		}

		// Detect ORM table declarations in TS/JS/Python (Drizzle pgTable/sqliteTable, SQLAlchemy __tablename__, TypeORM @Entity)
		if ext != ".sql" && ext != ".prisma" {
			for _, om := range ormTableDefRe.FindAllStringSubmatch(line, -1) {
				tbl := om[1]
				if tbl != "" && !seenTables[tbl] {
					seenTables[tbl] = true
					nodes = append(nodes, store.Node{
						ID:        fmt.Sprintf("table:%s:%s:%s:%d", project, relSlash, tbl, ln),
						Kind:      "table",
						Name:      tbl,
						Title:     "ORM table " + tbl,
						Project:   project,
						Path:      absPath,
						LineStart: ln,
						LineEnd:   ln,
						Summary:   fmt.Sprintf("ORM table %s declared in %s", tbl, relSlash),
					})
				}
			}
		}

		// Update brace depth after inspecting current line
		if parseAsTS || ext == ".dart" {
			braceDepth += countBraceDelta(line)
			if braceDepth < 0 {
				braceDepth = 0
			}
			if activeClassName != "" && braceDepth <= classBraceDepth {
				activeClassName = ""
				classBraceDepth = -1
				controllerPrefix = ""
			}
		}

		// Cross-stack crawling for non-SQL source files: API calls, route defs, SQL table refs, and symbol calls
		if ext != ".sql" {
			for _, rm := range apiClientRe.FindAllStringSubmatch(line, -1) {
				route := normalizeAPIRoute(rm[1])
				if route != "" {
					k := currentScopeID + "|epcall|" + route
					if !seenScopeEdges[k] {
						seenScopeEdges[k] = true
						edges = append(edges, store.Edge{
							SrcID:   currentScopeID,
							DstName: route,
							Rel:     "calls_endpoint",
							Path:    absPath,
							Line:    ln,
							Weight:  0.90,
						})
					}
				}
			}

			for _, rd := range apiRouteDefRe.FindAllStringSubmatch(line, -1) {
				route := normalizeAPIRoute(rd[1])
				if route != "" {
					epID := fmt.Sprintf("endpoint:%s:%s", project, route)
					if !seenEndpoints[epID] {
						seenEndpoints[epID] = true
						nodes = append(nodes, store.Node{
							ID:        epID,
							Kind:      "endpoint",
							Name:      route,
							Title:     "HTTP " + route,
							Project:   project,
							Path:      absPath,
							LineStart: ln,
							LineEnd:   ln,
							Summary:   fmt.Sprintf("HTTP endpoint %s in %s", route, relSlash),
						})
					}
					edges = append(edges, store.Edge{
						SrcID:   currentScopeID,
						DstName: route,
						DstID:   epID,
						Rel:     "provides_endpoint",
						Path:    absPath,
						Line:    ln,
						Weight:  0.90,
					})
				}
			}

			if looksLikeSQLStatement(line) {
				for _, tbl := range extractSQLTables(line) {
					k := currentScopeID + "|sql|" + tbl
					if !seenScopeEdges[k] {
						seenScopeEdges[k] = true
						edges = append(edges, store.Edge{
							SrcID:   currentScopeID,
							DstName: tbl,
							Rel:     "queries_table",
							Path:    absPath,
							Line:    ln,
							Weight:  0.92,
						})
					}
				}
			}

			for _, cm := range callExprRe.FindAllStringSubmatch(line, 4) {
				callee := cm[1]
				if callStopwords[callee] || len(callee) < 4 {
					continue
				}
				k := currentScopeID + "|call|" + callee
				if !seenScopeEdges[k] {
					seenScopeEdges[k] = true
					edges = append(edges, store.Edge{
						SrcID:   currentScopeID,
						DstName: callee,
						Rel:     "calls",
						Path:    absPath,
						Line:    ln,
						Weight:  0.70,
					})
				}
			}
		}
	}

	// Compute real multi-line block end lines for all non-Go functions, methods, classes, and types
	// so axoloom_read_symbol and axoloom_explore deliver full function bodies instead of 1-line headers.
	for i := range nodes {
		if (nodes[i].Kind == "function" || nodes[i].Kind == "type") && nodes[i].LineStart >= 1 && nodes[i].LineEnd <= nodes[i].LineStart {
			nodes[i].LineEnd = computeSymbolBlockEnd(lines, nodes[i].LineStart-1, ext)
		}
	}
	return nodes, edges
}

// computeSymbolBlockEnd estimates the closing 1-based line number of a function, method,
// class, or type declaration across brace, indentation (Python), keyword (Ruby), and SQL languages.
func computeSymbolBlockEnd(lines []string, startIdx int, ext string) int {
	n := len(lines)
	if startIdx < 0 || startIdx >= n {
		return startIdx + 1
	}
	maxIdx := startIdx + 400
	if maxIdx >= n {
		maxIdx = n - 1
	}

	switch ext {
	case ".py":
		baseIndent := leadingIndentWidth(lines[startIdx])
		lastBody := startIdx
		for i := startIdx + 1; i <= maxIdx; i++ {
			trimmed := strings.TrimSpace(lines[i])
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			if leadingIndentWidth(lines[i]) <= baseIndent {
				break
			}
			lastBody = i
		}
		return lastBody + 1

	case ".rb":
		depth := 1
		for i := startIdx + 1; i <= maxIdx; i++ {
			trimmed := strings.TrimSpace(lines[i])
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			if strings.HasPrefix(trimmed, "def ") || strings.HasPrefix(trimmed, "class ") ||
				strings.HasPrefix(trimmed, "module ") || strings.HasPrefix(trimmed, "if ") ||
				strings.HasPrefix(trimmed, "unless ") || strings.HasPrefix(trimmed, "case ") ||
				strings.HasPrefix(trimmed, "begin") || strings.HasSuffix(trimmed, " do") ||
				strings.Contains(trimmed, " do |") {
				depth++
			}
			if trimmed == "end" || strings.HasPrefix(trimmed, "end ") || strings.HasPrefix(trimmed, "end#") {
				depth--
				if depth <= 0 {
					return i + 1
				}
			}
		}
		return startIdx + 1

	case ".sql":
		for i := startIdx; i <= maxIdx; i++ {
			if strings.Contains(lines[i], ";") {
				return i + 1
			}
		}
		return startIdx + 1
	}

	// Brace-delimited languages (TS, JS, TSX, JSX, Dart, Rust, PHP, Java, Kotlin, Swift, C#, C/C++, Vue, Svelte, Astro, Terraform, Prisma)
	braceDepth := 0
	parenDepth := 0
	openedBrace := false
	inBlockComment := false
	inTemplate := false
	var templateExprDepths []int

	for i := startIdx; i <= maxIdx; i++ {
		raw := lines[i]
		inSingle := false
		inDouble := false
		escaped := false

		for j := 0; j < len(raw); j++ {
			ch := raw[j]
			if escaped {
				escaped = false
				continue
			}
			if inBlockComment {
				if ch == '*' && j+1 < len(raw) && raw[j+1] == '/' {
					inBlockComment = false
					j++
				}
				continue
			}
			if inSingle {
				if ch == '\\' {
					escaped = true
				} else if ch == '\'' {
					inSingle = false
				}
				continue
			}
			if inDouble {
				if ch == '\\' {
					escaped = true
				} else if ch == '"' {
					inDouble = false
				}
				continue
			}
			if inTemplate {
				if ch == '\\' {
					escaped = true
				} else if ch == '$' && j+1 < len(raw) && raw[j+1] == '{' {
					// Enter nested `${...}` expression inside template literal (e.g. nested sql`...`)
					templateExprDepths = append(templateExprDepths, braceDepth)
					braceDepth++
					inTemplate = false
					j++
				} else if ch == '`' {
					inTemplate = false
				}
				continue
			}
			if ch == '/' && j+1 < len(raw) {
				if raw[j+1] == '/' {
					break
				}
				if raw[j+1] == '*' {
					inBlockComment = true
					j++
					continue
				}
			}
			switch ch {
			case '\'':
				inSingle = true
			case '"':
				inDouble = true
			case '`':
				inTemplate = true
			case '(':
				parenDepth++
			case ')':
				if parenDepth > 0 {
					parenDepth--
				}
			case '{':
				braceDepth++
				openedBrace = true
			case '}':
				if braceDepth > 0 {
					braceDepth--
				}
				if len(templateExprDepths) > 0 && braceDepth == templateExprDepths[len(templateExprDepths)-1] {
					templateExprDepths = templateExprDepths[:len(templateExprDepths)-1]
					inTemplate = true
				}
			}
		}

		trimmed := strings.TrimSpace(raw)
		// Single-line or multi-line non-brace statement (e.g. `export type X = A | B;` or `const f = (x) => x + 1;`)
		if !openedBrace && parenDepth == 0 && strings.HasSuffix(trimmed, ";") {
			return i + 1
		}
		// Ignore type-annotation braces inside multi-line signatures like `): Promise<{\n  ok: boolean;\n}> {`
		if openedBrace && braceDepth == 0 && parenDepth == 0 {
			if strings.HasSuffix(trimmed, ">") || strings.HasSuffix(trimmed, "|") || strings.HasSuffix(trimmed, "&") || strings.HasSuffix(trimmed, ",") {
				openedBrace = false
				continue
			}
			return i + 1
		}
	}
	return startIdx + 1
}

func inferFileBasedRoute(relSlash, ext string) string {
	switch ext {
	case ".astro", ".ts", ".tsx", ".js", ".jsx", ".mjs", ".svelte", ".vue":
	default:
		return ""
	}
	lower := strings.ToLower(relSlash)
	idx := strings.Index(lower, "src/pages/")
	prefixLen := len("src/pages/")
	if idx < 0 {
		idx = strings.Index(lower, "pages/")
		prefixLen = len("pages/")
		if idx != 0 {
			return ""
		}
	}
	sub := relSlash[idx+prefixLen:]
	// Skip non-route partials prefixed with underscore
	for _, seg := range strings.Split(sub, "/") {
		if strings.HasPrefix(seg, "_") {
			return ""
		}
	}
	route := strings.TrimSuffix(sub, ext)
	route = strings.TrimSuffix(route, "/index")
	if route == "index" || route == "" {
		return "/"
	}
	return "/" + strings.TrimLeft(route, "/")
}

func extractRoutePath(val string) string {
	val = strings.TrimSpace(val)
	if idx := strings.Index(val, " /"); idx > 0 {
		val = strings.TrimSpace(val[idx+1:])
	}
	if !strings.HasPrefix(val, "/api/") && !strings.HasPrefix(val, "/webhooks/") && !strings.HasPrefix(val, "/v1/") {
		return ""
	}
	return normalizeAPIRoute(val)
}

func normalizeAPIRoute(raw string) string {
	if q := strings.IndexAny(raw, "?#"); q >= 0 {
		raw = raw[:q]
	}
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "/api/") && !strings.HasPrefix(raw, "/webhooks/") && !strings.HasPrefix(raw, "/v1/") {
		return ""
	}
	if len(raw) > 1 {
		raw = strings.TrimRight(raw, "/")
	}
	return raw
}

func looksLikeSQLStatement(s string) bool {
	u := strings.ToUpper(s)
	return strings.Contains(u, "SELECT ") || strings.Contains(u, "INSERT INTO ") ||
		strings.Contains(u, "UPDATE ") || strings.Contains(u, "DELETE FROM ")
}

func extractSQLTables(s string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range sqlQueryRefRe.FindAllStringSubmatch(s, -1) {
		tbl := strings.ToLower(strings.TrimSpace(m[1]))
		if sqlStopwords[tbl] || seen[tbl] || len(tbl) < 3 {
			continue
		}
		seen[tbl] = true
		out = append(out, tbl)
	}
	return out
}

func exprTypeName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return exprTypeName(t.X)
	case *ast.IndexExpr:
		return exprTypeName(t.X)
	}
	return ""
}

func calleeName(e ast.Expr) string {
	switch fn := e.(type) {
	case *ast.Ident:
		return fn.Name
	case *ast.SelectorExpr:
		return fn.Sel.Name
	}
	return ""
}

func isBuiltinGoFunc(name string) bool {
	switch name {
	case "len", "cap", "make", "new", "append", "copy", "delete", "close", "panic", "recover", "print", "println", "Errorf", "Sprintf", "Printf", "Println":
		return true
	}
	return false
}

func firstSentence(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	if idx := strings.Index(s, ". "); idx > 0 && idx < 180 {
		return s[:idx+1]
	}
	if len(s) > 180 {
		return s[:180] + "..."
	}
	return s
}

func leadingIndentWidth(raw string) int {
	w := 0
	for i := 0; i < len(raw); i++ {
		if raw[i] == ' ' {
			w++
		} else if raw[i] == '\t' {
			w += 4
		} else {
			break
		}
	}
	return w
}

func countBraceDelta(line string) int {
	delta := 0
	inQuote := byte(0)
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if inQuote != 0 {
			if ch == '\\' {
				i++
				continue
			}
			if ch == inQuote {
				inQuote = 0
			}
			continue
		}
		if ch == '/' && i+1 < len(line) && line[i+1] == '/' {
			break
		}
		if ch == '\'' || ch == '"' || ch == '`' {
			inQuote = ch
			continue
		}
		if ch == '{' {
			delta++
		} else if ch == '}' {
			delta--
		}
	}
	return delta
}
