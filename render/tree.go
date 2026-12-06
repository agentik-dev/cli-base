package render

import (
	"strings"

	"github.com/agentik-dev/cli-base/term"
)

// TreeNode represents one step in a hierarchical execution tree.
type TreeNode struct {
	State    term.State
	Label    string
	Detail   string
	Duration string
	Live     bool
	Closed   bool
	Children []TreeNode
}

// RenderTree renders nodes as a hierarchical tree routed through
// term.Glyphs.For(m). Active Live leaf nodes spin and shimmer on Screen when
// m.Redraw is true; Unknown and Closed nodes never spin or shimmer.
func RenderTree(nodes []TreeNode, m term.Mode, width, spin int) []string {
	if len(nodes) == 0 {
		return nil
	}
	if width <= 0 {
		width = term.DefaultWidth
	}
	g := term.Glyphs.For(m)
	var out []string
	renderTreeLevel(&out, nodes, "", 0, g, m, width, spin)
	return out
}

func renderTreeLevel(out *[]string, nodes []TreeNode, stemPrefix string, depth int, g term.GlyphSet, m term.Mode, width, spin int) {
	for i, node := range nodes {
		last := i == len(nodes)-1
		var prefix string
		var childStem string
		if depth > 0 {
			conn := g.TreeBranch
			stem := g.TreeStem
			if last {
				conn = g.TreeLast
				stem = "  "
			}
			prefix = stemPrefix + term.PaintToken(m, term.TokenRule, conn) + " "
			childStem = stemPrefix + term.PaintToken(m, term.TokenRule, stem) + " "
		}
		*out = append(*out, renderTreeLine(node, prefix, g, m, width, spin))
		if len(node.Children) > 0 {
			renderTreeLevel(out, node.Children, childStem, depth+1, g, m, width, spin)
		}
	}
}

func renderTreeLine(node TreeNode, prefix string, g term.GlyphSet, m term.Mode, width, spin int) string {
	isLiveLeaf := node.Live && !node.Closed && node.State != term.Unknown && len(node.Children) == 0
	liveAnim := isLiveLeaf && m.Redraw && m.Surface == term.Screen

	var mark string
	switch {
	case node.Closed:
		mark = term.PaintToken(m, term.TokenMuted, g.Mark(node.State))
	case liveAnim && len(g.Spinner) > 0:
		mark = term.SpinFrame(m, spin)
	default:
		mark = term.Paint(m.Color, node.State.ColorAttr(m), g.Mark(node.State))
	}

	prefixW := term.Measure(prefix)
	markW := term.Measure(mark)
	leadW := prefixW + markW + 1

	label := node.Label
	detail := node.Detail
	dur := node.Duration
	durW := term.Measure(dur)
	durPainted := ElapsedBadge(m, dur, false)

	if m.Surface == term.Screen {
		avail := width - leadW
		if dur != "" {
			avail -= durW + 2
		}
		if avail < 1 {
			avail = 1
		}
		lw := term.Measure(label)
		dw := term.Measure(detail)
		if detail != "" {
			if lw+2+dw > avail {
				rem := avail - lw - 2
				if rem >= 4 {
					detail = CutHead(detail, rem)
				} else {
					detail = ""
					if lw > avail {
						label = CutHead(label, avail)
					}
				}
			}
		} else if lw > avail {
			label = CutHead(label, avail)
		}
	}

	var body string
	switch {
	case node.Closed:
		body = term.PaintToken(m, term.TokenMuted, label)
		if detail != "" {
			body += "  " + term.PaintToken(m, term.TokenMuted, detail)
		}
	case liveAnim:
		if detail != "" {
			body = term.Shimmer(label, spin, m) + "  " + term.PaintToken(m, term.TokenMuted, detail)
		} else {
			body = term.Shimmer(label, spin, m)
		}
	default:
		body = label
		if detail != "" {
			body += "  " + term.PaintToken(m, term.TokenMuted, detail)
		}
	}

	left := prefix + mark + " " + body
	if dur == "" {
		return strings.TrimRight(left, " ")
	}
	if m.Surface == term.Screen {
		if gap := width - term.Measure(left) - durW; gap >= 2 {
			return strings.TrimRight(left+strings.Repeat(" ", gap)+durPainted, " ")
		}
	}
	return strings.TrimRight(left+"  "+durPainted, " ")
}
