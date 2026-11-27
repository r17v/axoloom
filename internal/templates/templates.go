package templates

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Template struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Content     string `json:"content"`
	Source      string `json:"source"`
}

func ListTemplates(vaultRoot string) []Template {
	out := []Template{
		{
			ID:          "project-index",
			Name:        "Project Index & Guardrails",
			Description: "Canonical project hub with permanent AI guardrails, architecture links, and core symbols.",
			Source:      "builtin",
			Content: `---
title: "{{title}}"
project: "{{project}}"
status: Active
created: {{date}}
tags:
  - index
  - architecture
---

# {{title}}

Canonical hub and context lock entry for **{{project}}**.

> [!important] Permanent Project Guardrails ({{project}})
> 1. Lock context strictly onto ` + "`{{project}}`" + ` before modifying schemas or endpoints.
> 2. Inspect blast radius on shared handlers and verify runtime output before completion.

## Core Entrypoints & Persistence
- Entrypoint: ` + "`cmd/`" + `
- Primary Tables: ` + "`users`" + `

## Linked Specifications
- [[Architecture Overview]]
`,
		},
		{
			ID:          "feature-spec",
			Name:        "Feature Blueprint & Blast Plan",
			Description: "Token-lean implementation brief linking user intent directly to endpoints, functions, SQL tables, and tests.",
			Source:      "builtin",
			Content: `---
title: "{{title}}"
project: "{{project}}"
status: In Progress
created: {{date}}
tags:
  - spec
  - feature
---

# {{title}}

## Problem & User Goal
Describe the exact behavior change in 2-3 sentences.

## Affected Codebase Symbols
- HTTP Route: ` + "`POST /api/v1/resource`" + `
- Handler / Function: ` + "`HandleResource`" + `
- SQL Tables: ` + "`resources`" + `

## Verification Gate
- [ ] Unit & integration tests pass quietly
- [ ] Live runtime response verified
`,
		},
		{
			ID:          "bug-rca",
			Name:        "Bug Root-Cause & Regression Spec",
			Description: "Structured root-cause diagnosis so AI agents fix the real cause instead of patching symptoms.",
			Source:      "builtin",
			Content: `---
title: "{{title}}"
project: "{{project}}"
status: Investigating
created: {{date}}
tags:
  - bug
  - rca
---

# {{title}}

## Observed Symptom
Exact error message or failing input.

## Root Cause in Live AST
- Failing Symbol: ` + "`TargetFunction`" + `
- Callers Impacted: check via ` + "`axoloom_blast_radius`" + `

## Surgical Fix & Regression Test
1. Minimal code change:
2. Regression test file:
`,
		},
		{
			ID:          "adr",
			Name:        "Architecture Decision Record (ADR)",
			Description: "Records why an architectural choice was made and which alternatives are permanently rejected.",
			Source:      "builtin",
			Content: `---
title: "{{title}}"
project: "{{project}}"
status: Accepted
created: {{date}}
tags:
  - adr
  - decision
---

# {{title}}

> [!warning] Standing Architectural Constraint
> Do not re-introduce the rejected alternatives listed below without superseding this ADR.

## Context
Why this decision was required on {{date}}.

## Chosen Decision
Exact pattern, dependency, or schema adopted.

## Rejected Alternatives
- Option B: rejected due to operational or complexity cost.
`,
		},
		{
			ID:          "handoff-log",
			Name:        "Session Handoff & Next Step",
			Description: "Conflict-free checkpoint preserving exact state and next actions across devices and agents.",
			Source:      "builtin",
			Content: `## {{datetime}} ({{project}})

- **Completed:**
  - 
- **Verified Runtime Scope:**
  - 
- **Next Immediate Step:**
  - 
`,
		},
	}

	if strings.TrimSpace(vaultRoot) != "" {
		for _, dirName := range []string{"Templates", "templates"} {
			tDir := filepath.Join(vaultRoot, dirName)
			entries, err := os.ReadDir(tDir)
			if err != nil {
				continue
			}
			for _, e := range entries {
				if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".md") {
					continue
				}
				raw, rerr := os.ReadFile(filepath.Join(tDir, e.Name()))
				if rerr != nil {
					continue
				}
				base := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
				out = append(out, Template{
					ID:          "vault:" + base,
					Name:        base,
					Description: "Custom vault template from " + dirName + "/" + e.Name(),
					Content:     string(raw),
					Source:      "vault",
				})
			}
		}
	}

	return out
}

func Render(content, title, project string) string {
	now := time.Now()
	if strings.TrimSpace(title) == "" {
		title = "Untitled Note"
	}
	if strings.TrimSpace(project) == "" {
		project = "general"
	}
	r := strings.NewReplacer(
		"{{title}}", strings.TrimSpace(title),
		"{{project}}", strings.TrimSpace(project),
		"{{date}}", now.Format("2006-01-02"),
		"{{datetime}}", now.Format("2006-01-02 15:04"),
	)
	return r.Replace(content)
}
