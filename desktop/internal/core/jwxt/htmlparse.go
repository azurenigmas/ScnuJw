package jwxt

import (
	"html"
	"strings"
	"unicode"
)

// htmlNode is a minimal pure-stdlib HTML DOM node used to parse 正方教务 HTML pages
// without adding external dependencies beyond go.mod.
type htmlNode struct {
	Tag      string // lower-case element tag, or "" for text node
	Text     string // non-empty for text nodes
	Attrs    map[string]string
	Parent   *htmlNode
	Children []*htmlNode
}

var voidTags = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true,
	"hr": true, "img": true, "input": true, "link": true, "meta": true,
	"param": true, "source": true, "track": true, "wbr": true,
}

var rawTextTags = map[string]bool{
	"script": true, "style": true, "textarea": true,
}

// parseHTML builds a lightweight DOM tree from raw HTML using only the standard library.
func parseHTML(src string) *htmlNode {
	root := &htmlNode{Tag: "#root"}
	cur := root
	n := len(src)
	i := 0

	appendText := func(t string) {
		if t == "" {
			return
		}
		cur.Children = append(cur.Children, &htmlNode{Text: html.UnescapeString(t), Parent: cur})
	}

	for i < n {
		lt := strings.IndexByte(src[i:], '<')
		if lt < 0 {
			appendText(src[i:])
			break
		}
		if lt > 0 {
			appendText(src[i : i+lt])
		}
		i += lt

		// Comment
		if strings.HasPrefix(src[i:], "<!--") {
			end := strings.Index(src[i+4:], "-->")
			if end < 0 {
				break
			}
			i += 4 + end + 3
			continue
		}
		// DOCTYPE or processing instruction
		if strings.HasPrefix(src[i:], "<!") || strings.HasPrefix(src[i:], "<?") {
			gt := strings.IndexByte(src[i:], '>')
			if gt < 0 {
				break
			}
			i += gt + 1
			continue
		}
		// Closing tag
		if strings.HasPrefix(src[i:], "</") {
			gt := strings.IndexByte(src[i:], '>')
			if gt < 0 {
				break
			}
			tag := strings.ToLower(strings.TrimSpace(src[i+2 : i+gt]))
			if sp := strings.IndexFunc(tag, unicode.IsSpace); sp >= 0 {
				tag = tag[:sp]
			}
			// Walk up to find matching open tag.
			p := cur
			for p != nil && p != root {
				if p.Tag == tag {
					cur = p.Parent
					break
				}
				p = p.Parent
			}
			i += gt + 1
			continue
		}

		// Opening tag
		j := i + 1
		for j < n && isTagNameChar(src[j]) {
			j++
		}
		if j == i+1 {
			appendText("<")
			i++
			continue
		}
		tag := strings.ToLower(src[i+1 : j])
		attrs, endPos, selfClosing := parseAttrs(src, j)
		node := &htmlNode{Tag: tag, Attrs: attrs, Parent: cur}
		cur.Children = append(cur.Children, node)
		i = endPos

		if rawTextTags[tag] && !selfClosing {
			closeNeedle := "</" + tag
			lowerTail := strings.ToLower(src[i:])
			idx := strings.Index(lowerTail, closeNeedle)
			if idx < 0 {
				if i < n {
					node.Children = append(node.Children, &htmlNode{Text: html.UnescapeString(src[i:]), Parent: node})
				}
				break
			}
			raw := src[i : i+idx]
			if tag == "textarea" {
				raw = html.UnescapeString(raw)
			}
			node.Children = append(node.Children, &htmlNode{Text: raw, Parent: node})
			gt := strings.IndexByte(src[i+idx:], '>')
			if gt < 0 {
				break
			}
			i = i + idx + gt + 1
			continue
		}

		if !selfClosing && !voidTags[tag] {
			cur = node
		}
	}
	return root
}

func isTagNameChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '-' || b == '_' || b == ':'
}

func parseAttrs(src string, i int) (map[string]string, int, bool) {
	attrs := make(map[string]string)
	n := len(src)
	selfClosing := false
	for i < n {
		for i < n && (src[i] == ' ' || src[i] == '\t' || src[i] == '\n' || src[i] == '\r' || src[i] == '\f') {
			i++
		}
		if i >= n {
			break
		}
		if src[i] == '>' {
			return attrs, i + 1, selfClosing
		}
		if src[i] == '/' {
			if i+1 < n && src[i+1] == '>' {
				return attrs, i + 2, true
			}
			selfClosing = true
			i++
			continue
		}
		start := i
		for i < n && src[i] != '=' && src[i] != '>' && src[i] != '/' && !isASCIIWhitespace(src[i]) {
			i++
		}
		name := strings.ToLower(src[start:i])
		for i < n && isASCIIWhitespace(src[i]) {
			i++
		}
		val := ""
		if i < n && src[i] == '=' {
			i++
			for i < n && isASCIIWhitespace(src[i]) {
				i++
			}
			if i < n && (src[i] == '"' || src[i] == '\'') {
				q := src[i]
				i++
				vStart := i
				for i < n && src[i] != q {
					i++
				}
				val = html.UnescapeString(src[vStart:i])
				if i < n {
					i++
				}
			} else {
				vStart := i
				for i < n && src[i] != '>' && !isASCIIWhitespace(src[i]) {
					i++
				}
				val = html.UnescapeString(src[vStart:i])
			}
		}
		if name != "" {
			if _, exists := attrs[name]; !exists {
				attrs[name] = val
			}
		}
	}
	return attrs, n, selfClosing
}

func isASCIIWhitespace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f'
}

func (n *htmlNode) attr(name string) string {
	if n == nil || n.Attrs == nil {
		return ""
	}
	return n.Attrs[strings.ToLower(name)]
}

func (n *htmlNode) hasAttr(name string) bool {
	if n == nil || n.Attrs == nil {
		return false
	}
	_, ok := n.Attrs[strings.ToLower(name)]
	return ok
}

func (n *htmlNode) hasClass(cls string) bool {
	for _, c := range strings.Fields(n.attr("class")) {
		if c == cls {
			return true
		}
	}
	return false
}

func (n *htmlNode) text() string {
	if n == nil {
		return ""
	}
	var sb strings.Builder
	var walk func(*htmlNode)
	walk = func(x *htmlNode) {
		if x.Tag == "" {
			sb.WriteString(x.Text)
			return
		}
		if x.Tag == "script" || x.Tag == "style" {
			return
		}
		for _, ch := range x.Children {
			walk(ch)
		}
		if x.Tag == "br" || x.Tag == "p" || x.Tag == "div" || x.Tag == "li" || x.Tag == "tr" || x.Tag == "td" || x.Tag == "th" {
			sb.WriteByte(' ')
		}
	}
	walk(n)
	return strings.TrimSpace(whitespaceRe.ReplaceAllString(strings.ReplaceAll(sb.String(), "\u00a0", " "), " "))
}

func (n *htmlNode) findAll(pred func(*htmlNode) bool) []*htmlNode {
	var out []*htmlNode
	var walk func(*htmlNode)
	walk = func(x *htmlNode) {
		if x == nil {
			return
		}
		if x.Tag != "" && x.Tag != "#root" && pred(x) {
			out = append(out, x)
		}
		for _, ch := range x.Children {
			walk(ch)
		}
	}
	walk(n)
	return out
}

func (n *htmlNode) findFirst(pred func(*htmlNode) bool) *htmlNode {
	var found *htmlNode
	var walk func(*htmlNode)
	walk = func(x *htmlNode) {
		if x == nil || found != nil {
			return
		}
		if x.Tag != "" && x.Tag != "#root" && pred(x) {
			found = x
			return
		}
		for _, ch := range x.Children {
			walk(ch)
		}
	}
	walk(n)
	return found
}

func unescapeBasicHTML(s string) string {
	return html.UnescapeString(s)
}
