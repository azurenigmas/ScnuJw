package agentcfg

import "bytes"

// StripJSONC strips // line comments, /* */ block comments, and trailing commas outside
// string literals so standard encoding/json can parse JSONC files such as opencode.jsonc.
func StripJSONC(input []byte) []byte {
	n := len(input)
	out := make([]byte, 0, n)
	inStr := false
	escaped := false

	for i := 0; i < n; i++ {
		c := input[i]
		if inStr {
			out = append(out, c)
			if escaped {
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}

		if c == '"' {
			inStr = true
			out = append(out, c)
			continue
		}

		if c == '/' && i+1 < n {
			next := input[i+1]
			if next == '/' {
				// Skip line comment until newline.
				i += 2
				for i < n && input[i] != '\n' {
					i++
				}
				if i < n && input[i] == '\n' {
					out = append(out, '\n')
				}
				continue
			}
			if next == '*' {
				// Skip block comment until */.
				i += 2
				for i+1 < n && !(input[i] == '*' && input[i+1] == '/') {
					if input[i] == '\n' {
						out = append(out, '\n')
					}
					i++
				}
				i++ // skip '/'
				continue
			}
		}

		out = append(out, c)
	}

	return stripTrailingCommas(out)
}

func stripTrailingCommas(input []byte) []byte {
	n := len(input)
	out := make([]byte, 0, n)
	inStr := false
	escaped := false

	for i := 0; i < n; i++ {
		c := input[i]
		if inStr {
			out = append(out, c)
			if escaped {
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		if c == '"' {
			inStr = true
			out = append(out, c)
			continue
		}
		if c == ',' {
			j := i + 1
			for j < n && isJSONWhitespace(input[j]) {
				j++
			}
			if j < n && (input[j] == '}' || input[j] == ']') {
				continue
			}
		}
		out = append(out, c)
	}
	return bytes.TrimSpace(out)
}

func hasJSONComments(input []byte) bool {
	inStr := false
	escaped := false
	for i := 0; i < len(input); i++ {
		c := input[i]
		if inStr {
			if escaped {
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		if c == '"' {
			inStr = true
			continue
		}
		if c == '/' && i+1 < len(input) && (input[i+1] == '/' || input[i+1] == '*') {
			return true
		}
	}
	return false
}

func isJSONWhitespace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r' || b == '\n'
}
