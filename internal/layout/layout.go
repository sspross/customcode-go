package layout

import (
	"bytes"
	"encoding/json"
	"math"
	"slices"
)

const (
	TypePane        = "pane"
	TypeSplit       = "split"
	DirRow          = "row"
	DirCol          = "col"
	minimumChildren = 2
)

type Node struct {
	Type       string
	TerminalID int
	Minified   bool
	Dir        string
	Sizes      []float64
	Children   []*Node
}

type InvalidError struct {
	Reason string
}

func (e InvalidError) Error() string {
	return e.Reason
}

type storedPane struct {
	Type       string `json:"type"`
	TerminalID int    `json:"terminal_id"`
	Minified   bool   `json:"minified"`
}

type storedSplit struct {
	Type     string    `json:"type"`
	Dir      string    `json:"dir"`
	Sizes    []float64 `json:"sizes"`
	Children []*Node   `json:"children"`
}

func (n *Node) MarshalJSON() ([]byte, error) {
	if n.Type == TypePane {
		return json.Marshal(storedPane{Type: TypePane, TerminalID: n.TerminalID, Minified: n.Minified})
	}
	return json.Marshal(storedSplit{Type: TypeSplit, Dir: n.Dir, Sizes: n.Sizes, Children: n.Children})
}

func (n *Node) PaneIDs() []int {
	if n.Type == TypePane {
		return []int{n.TerminalID}
	}
	var ids []int
	for _, child := range n.Children {
		ids = append(ids, child.PaneIDs()...)
	}
	return ids
}

func Parse(raw []byte) (*Node, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, InvalidError{Reason: "a layout node is an object"}
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &fields); err != nil {
		return nil, InvalidError{Reason: "a layout node is an object"}
	}
	var nodeType string
	if err := json.Unmarshal(fields["type"], &nodeType); err != nil {
		nodeType = ""
	}
	switch nodeType {
	case TypePane:
		return parsePane(fields)
	case TypeSplit:
		return parseSplit(fields)
	}
	return nil, InvalidError{Reason: "a layout node needs the type pane or split"}
}

func parsePane(fields map[string]json.RawMessage) (*Node, error) {
	var terminalID int
	if err := json.Unmarshal(fields["terminal_id"], &terminalID); err != nil || isNull(fields["terminal_id"]) {
		return nil, InvalidError{Reason: "a pane needs an integer terminal_id"}
	}
	minified := false
	if rawMinified, sent := fields["minified"]; sent {
		if err := json.Unmarshal(rawMinified, &minified); err != nil || isNull(rawMinified) {
			return nil, InvalidError{Reason: "minified is true or false"}
		}
	}
	return &Node{Type: TypePane, TerminalID: terminalID, Minified: minified}, nil
}

func parseSplit(fields map[string]json.RawMessage) (*Node, error) {
	var dir string
	if err := json.Unmarshal(fields["dir"], &dir); err != nil || (dir != DirRow && dir != DirCol) {
		return nil, InvalidError{Reason: "a split needs the dir row or col"}
	}
	var sizes []float64
	if err := json.Unmarshal(fields["sizes"], &sizes); err != nil || isNull(fields["sizes"]) {
		return nil, InvalidError{Reason: "sizes is a list of numbers"}
	}
	var rawChildren []json.RawMessage
	if err := json.Unmarshal(fields["children"], &rawChildren); err != nil || isNull(fields["children"]) {
		return nil, InvalidError{Reason: "children is a list of layout nodes"}
	}
	children := make([]*Node, 0, len(rawChildren))
	for _, rawChild := range rawChildren {
		child, err := Parse(rawChild)
		if err != nil {
			return nil, err
		}
		children = append(children, child)
	}
	if len(children) < minimumChildren {
		return nil, InvalidError{Reason: "a split needs at least two children"}
	}
	if len(sizes) != len(children) {
		return nil, InvalidError{Reason: "sizes must have one entry per child"}
	}
	for _, size := range sizes {
		if size <= 0 || math.IsInf(size, 0) || math.IsNaN(size) {
			return nil, InvalidError{Reason: "sizes must be positive"}
		}
	}
	return &Node{Type: TypeSplit, Dir: dir, Sizes: sizes, Children: children}, nil
}

func isNull(raw json.RawMessage) bool {
	return len(raw) == 0 || string(bytes.TrimSpace(raw)) == "null"
}

func Reconcile(stored []byte, terminalIDs []int) *Node {
	if len(terminalIDs) == 0 {
		return nil
	}
	node, err := Parse(stored)
	if err != nil {
		node = nil
	}
	if node != nil {
		node = pruned(node, terminalIDs)
	}
	var present []int
	if node != nil {
		present = node.PaneIDs()
	}
	for _, terminalID := range terminalIDs {
		if slices.Contains(present, terminalID) {
			continue
		}
		node = withAppendedPane(node, terminalID)
	}
	return node
}

func pruned(node *Node, live []int) *Node {
	if node.Type == TypePane {
		if slices.Contains(live, node.TerminalID) {
			return node
		}
		return nil
	}
	var kept []*Node
	var keptSizes []float64
	for index, child := range node.Children {
		if survivor := pruned(child, live); survivor != nil {
			kept = append(kept, survivor)
			keptSizes = append(keptSizes, node.Sizes[index])
		}
	}
	switch len(kept) {
	case 0:
		return nil
	case 1:
		return kept[0]
	}
	sizes := node.Sizes
	if len(kept) != len(node.Children) {
		sizes = renormalised(keptSizes)
	}
	return &Node{Type: TypeSplit, Dir: node.Dir, Sizes: sizes, Children: kept}
}

func withAppendedPane(node *Node, terminalID int) *Node {
	pane := &Node{Type: TypePane, TerminalID: terminalID}
	if node == nil {
		return pane
	}
	children := []*Node{node, pane}
	if node.Type == TypeSplit && node.Dir == DirRow {
		children = append(slices.Clone(node.Children), pane)
	}
	return &Node{Type: TypeSplit, Dir: DirRow, Sizes: equalSizes(len(children)), Children: children}
}

func renormalised(sizes []float64) []float64 {
	total := 0.0
	for _, size := range sizes {
		total += size
	}
	if total <= 0 {
		return equalSizes(len(sizes))
	}
	shares := make([]float64, 0, len(sizes))
	for _, size := range sizes {
		shares = append(shares, size/total)
	}
	return shares
}

func equalSizes(count int) []float64 {
	sizes := make([]float64, 0, count)
	for range count {
		sizes = append(sizes, 1/float64(count))
	}
	return sizes
}
