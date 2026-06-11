package ui

import (
	"sort"
	"strings"

	"github.com/ianaya89/etcdtl-tui/internal/etcd"
)

// treeNode is one segment in the key hierarchy built by splitting keys on "/".
// A node can be both a leaf (an actual key exists at its path) and a directory
// (other keys live beneath it).
type treeNode struct {
	name     string
	full     string
	isLeaf   bool
	kv       etcd.KV
	children map[string]*treeNode
}

func newTreeNode(name, full string) *treeNode {
	return &treeNode{name: name, full: full, children: map[string]*treeNode{}}
}

// buildTree assembles a hierarchy from a flat key set.
func buildTree(items []etcd.KV) *treeNode {
	root := newTreeNode("", "")
	for _, kv := range items {
		segs := strings.Split(strings.TrimPrefix(kv.Key, "/"), "/")
		cur := root
		path := ""
		for _, s := range segs {
			path += "/" + s
			child, ok := cur.children[s]
			if !ok {
				child = newTreeNode(s, path)
				cur.children[s] = child
			}
			cur = child
		}
		cur.isLeaf = true
		cur.kv = kv
	}
	return root
}

// flattenTree walks the tree depth-first, emitting a row per visible node.
// A directory's children are emitted only when its path is in expanded.
func flattenTree(root *treeNode, expanded map[string]bool) []keyRow {
	var out []keyRow
	var walk func(n *treeNode, depth int)
	walk = func(n *treeNode, depth int) {
		names := make([]string, 0, len(n.children))
		for name := range n.children {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			c := n.children[name]
			isDir := len(c.children) > 0
			row := keyRow{
				depth:    depth,
				isDir:    isDir,
				isLeaf:   c.isLeaf,
				full:     c.full,
				expanded: expanded[c.full],
				childN:   len(c.children),
			}
			if c.isLeaf {
				row.kv = c.kv
			} else {
				row.kv = etcd.KV{Key: c.full}
			}
			out = append(out, row)
			if isDir && expanded[c.full] {
				walk(c, depth+1)
			}
		}
	}
	walk(root, 0)
	return out
}
