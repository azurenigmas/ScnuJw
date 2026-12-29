package session

import (
	"html"
	"net/url"
	"regexp"
	"strings"
)

var (
	htmlTagRe      = regexp.MustCompile(`(?is)<script[^>]*>.*?</script>|<style[^>]*>.*?</style>|<[^>]+>`)
	htmlSpaceRe    = regexp.MustCompile(`\s+`)
	trRe           = regexp.MustCompile(`(?is)<tr\b[^>]*>(.*?)</tr>`)
	formRe         = regexp.MustCompile(`(?is)<form\b([^>]*)>(.*?)</form>`)
	inputRe        = regexp.MustCompile(`(?is)<input\b([^>]*)>`)
	anchorRe       = regexp.MustCompile(`(?is)<a\b([^>]*)>(.*?)</a>`)
	attrRe         = regexp.MustCompile(`(?i)([a-zA-Z_:][a-zA-Z0-9_.:-]*)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>` + "`" + `]+))`)
	clipboardTokRe = regexp.MustCompile(`(?is)id\s*=\s*["']?copytoclipboardtoken["']?[^>]*>(.*?)</`)
)

func parseAttrMap(raw string) map[string]string {
	out := make(map[string]string)
	for _, m := range attrRe.FindAllStringSubmatch(raw, -1) {
		k := strings.ToLower(m[1])
		v := m[2]
		if v == "" && m[3] != "" {
			v = m[3]
		}
		if v == "" && m[4] != "" {
			v = m[4]
		}
		out[k] = html.UnescapeString(v)
	}
	return out
}

func htmlPlainText(raw string) string {
	s := htmlTagRe.ReplaceAllString(raw, " ")
	s = html.UnescapeString(strings.ReplaceAll(s, "&nbsp;", " "))
	return strings.TrimSpace(htmlSpaceRe.ReplaceAllString(s, " "))
}

type htmlForm struct {
	Action string
	Method string
	Fields []kv
	Text   string
}

type kv struct {
	Key   string
	Value string
}

func extractForms(rawHTML, baseURL string) []htmlForm {
	var forms []htmlForm
	for _, m := range formRe.FindAllStringSubmatch(rawHTML, -1) {
		attrs := parseAttrMap(m[1])
		inner := m[2]
		action := attrs["action"]
		if action != "" {
			action = resolveURL(baseURL, action)
		}
		method := strings.ToLower(attrs["method"])
		if method == "" {
			method = "get"
		}
		var fields []kv
		for _, im := range inputRe.FindAllStringSubmatch(inner, -1) {
			ia := parseAttrMap(im[1])
			if name := ia["name"]; name != "" {
				fields = append(fields, kv{Key: name, Value: ia["value"]})
			}
		}
		forms = append(forms, htmlForm{
			Action: action,
			Method: method,
			Fields: fields,
			Text:   htmlPlainText(inner),
		})
	}
	return forms
}

func extractTableRows(rawHTML string) []struct {
	Raw  string
	Text string
} {
	var out []struct {
		Raw  string
		Text string
	}
	for _, m := range trRe.FindAllStringSubmatch(rawHTML, -1) {
		out = append(out, struct {
			Raw  string
			Text string
		}{Raw: m[1], Text: htmlPlainText(m[1])})
	}
	return out
}

func extractAnchorHref(rawHTML, baseURL string, match func(href, cls, text string) bool) string {
	for _, m := range anchorRe.FindAllStringSubmatch(rawHTML, -1) {
		attrs := parseAttrMap(m[1])
		href := attrs["href"]
		if href == "" {
			continue
		}
		if match(href, attrs["class"], htmlPlainText(m[2])) {
			return resolveURL(baseURL, href)
		}
	}
	return ""
}

func extractClipboardToken(rawHTML string) string {
	m := clipboardTokRe.FindStringSubmatch(rawHTML)
	if len(m) < 2 {
		return ""
	}
	return strings.TrimSpace(htmlPlainText(m[1]))
}

func resolveURL(baseURL, href string) string {
	href = strings.TrimSpace(href)
	if href == "" {
		return baseURL
	}
	if strings.HasPrefix(href, "https://") || strings.HasPrefix(href, "http://") {
		return upgradeToHTTPS(href)
	}
	if strings.HasPrefix(href, "//") {
		return "https:" + href
	}
	b, err := url.Parse(baseURL)
	if err != nil {
		return href
	}
	ref, err := url.Parse(href)
	if err != nil {
		return href
	}
	return upgradeToHTTPS(b.ResolveReference(ref).String())
}

func upgradeToHTTPS(raw string) string {
	if strings.HasPrefix(raw, "http://") && strings.Contains(raw, ".scnu.edu.cn") {
		return "https://" + strings.TrimPrefix(raw, "http://")
	}
	return raw
}
