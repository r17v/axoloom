package canvas

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Node struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	X       int    `json:"x"`
	Y       int    `json:"y"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	Color   string `json:"color,omitempty"`
	Text    string `json:"text,omitempty"`
	File    string `json:"file,omitempty"`
	Subpath string `json:"subpath,omitempty"`
	URL     string `json:"url,omitempty"`
	Label   string `json:"label,omitempty"`
}

type Edge struct {
	ID       string `json:"id"`
	FromNode string `json:"fromNode"`
	FromSide string `json:"fromSide,omitempty"`
	FromEnd  string `json:"fromEnd,omitempty"`
	ToNode   string `json:"toNode"`
	ToSide   string `json:"toSide,omitempty"`
	ToEnd    string `json:"toEnd,omitempty"`
	Color    string `json:"color,omitempty"`
	Label    string `json:"label,omitempty"`
}

type Board struct {
	Nodes []Node `json:"nodes"`
	Edges []Edge `json:"edges"`
}

type BoardSummary struct {
	Name      string `json:"name"`
	RelPath   string `json:"rel_path"`
	NodeCount int    `json:"node_count"`
	EdgeCount int    `json:"edge_count"`
}

func NewHexID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "a1b2c3d4e5f60718"
	}
	return hex.EncodeToString(b[:])
}

func DefaultStarterBoard(title, project string) Board {
	if strings.TrimSpace(title) == "" {
		title = "System Flow"
	}
	projLabel := strings.TrimSpace(project)
	if projLabel == "" {
		projLabel = "workspace"
	}
	idGroup := NewHexID()
	idIntent := NewHexID()
	idLogic := NewHexID()
	idData := NewHexID()
	e1 := NewHexID()
	e2 := NewHexID()

	return Board{
		Nodes: []Node{
			{
				ID:     idGroup,
				Type:   "group",
				X:      40,
				Y:      40,
				Width:  980,
				Height: 340,
				Label:  fmt.Sprintf("%s (%s)", title, projLabel),
				Color:  "5",
			},
			{
				ID:     idIntent,
				Type:   "text",
				X:      80,
				Y:      110,
				Width:  260,
				Height: 180,
				Color:  "4",
				Text:   fmt.Sprintf("## 1. Intent & Guardrails\n\nDefine business rules and constraints for **%s**.", title),
			},
			{
				ID:     idLogic,
				Type:   "text",
				X:      400,
				Y:      110,
				Width:  260,
				Height: 180,
				Color:  "5",
				Text:   "## 2. Entrypoint & Handler\n\nReference live functions in backticks (e.g. `HandleRequest`) to weave into the AI brain.",
			},
			{
				ID:     idData,
				Type:   "text",
				X:      720,
				Y:      110,
				Width:  260,
				Height: 180,
				Color:  "2",
				Text:   "## 3. SQL State & Tests\n\nTarget tables and verification gates.",
			},
		},
		Edges: []Edge{
			{
				ID:       e1,
				FromNode: idIntent,
				FromSide: "right",
				ToNode:   idLogic,
				ToSide:   "left",
				ToEnd:    "arrow",
				Label:    "governs",
			},
			{
				ID:       e2,
				FromNode: idLogic,
				FromSide: "right",
				ToNode:   idData,
				ToSide:   "left",
				ToEnd:    "arrow",
				Label:    "persists",
			},
		},
	}
}

// ValidateAndNormalize enforces JSON Canvas Spec 1.0 integrity rules.
func ValidateAndNormalize(b Board) (Board, error) {
	if b.Nodes == nil {
		b.Nodes = []Node{}
	}
	if b.Edges == nil {
		b.Edges = []Edge{}
	}

	seenIDs := map[string]bool{}
	validNodeIDs := map[string]bool{}

	for i := range b.Nodes {
		n := &b.Nodes[i]
		if strings.TrimSpace(n.ID) == "" || seenIDs[n.ID] {
			n.ID = NewHexID()
		}
		seenIDs[n.ID] = true
		validNodeIDs[n.ID] = true

		switch n.Type {
		case "text", "file", "link", "group":
		default:
			n.Type = "text"
		}
		if n.Width < 80 {
			n.Width = 260
		}
		if n.Height < 60 {
			n.Height = 140
		}
	}

	validEdges := make([]Edge, 0, len(b.Edges))
	for _, e := range b.Edges {
		if !validNodeIDs[e.FromNode] || !validNodeIDs[e.ToNode] {
			continue
		}
		if strings.TrimSpace(e.ID) == "" || seenIDs[e.ID] {
			e.ID = NewHexID()
		}
		seenIDs[e.ID] = true
		if e.FromSide == "" {
			e.FromSide = "right"
		}
		if e.ToSide == "" {
			e.ToSide = "left"
		}
		if e.ToEnd == "" {
			e.ToEnd = "arrow"
		}
		validEdges = append(validEdges, e)
	}
	b.Edges = validEdges
	return b, nil
}

func ListBoards(vaultRoot string) ([]BoardSummary, error) {
	absVault, err := filepath.Abs(vaultRoot)
	if err != nil {
		return nil, err
	}
	out := []BoardSummary{}
	_ = filepath.WalkDir(absVault, func(path string, d os.DirEntry, werr error) error {
		if werr != nil {
			return nil
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules" || d.Name() == "Arsip Handoff" {
				if path != absVault {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(d.Name()), ".canvas") {
			return nil
		}
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			return nil
		}
		var b Board
		_ = json.Unmarshal(raw, &b)
		rel, _ := filepath.Rel(absVault, path)
		out = append(out, BoardSummary{
			Name:      strings.TrimSuffix(d.Name(), filepath.Ext(d.Name())),
			RelPath:   filepath.ToSlash(rel),
			NodeCount: len(b.Nodes),
			EdgeCount: len(b.Edges),
		})
		return nil
	})
	return out, nil
}

func EncodeBoard(b Board) ([]byte, error) {
	norm, err := ValidateAndNormalize(b)
	if err != nil {
		return nil, err
	}
	encoded, err := json.MarshalIndent(norm, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(encoded, '\n'), nil
}
