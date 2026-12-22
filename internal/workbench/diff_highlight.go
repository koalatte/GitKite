package workbench

import (
	"path"
	"strings"
	"unicode"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui/textview"
)

type syntaxPalette struct {
	keyword, str, comment, number, typ, prefix gfx.Color
}

func syntaxColors(c *colors) syntaxPalette {
	if c == nil {
		return frostedColors.syntax
	}
	return c.syntax
}

type syntaxKind uint8

const (
	syntaxNone syntaxKind = iota
	syntaxHashComment
	syntaxSlashComment
	syntaxDashComment
	syntaxMarkup
)

func detectSyntax(filePath string) syntaxKind {
	ext := strings.ToLower(path.Ext(filePath))
	switch ext {
	case ".py", ".sh", ".bash", ".zsh", ".yml", ".yaml", ".toml", ".rb", ".conf", ".ini", ".gitignore", ".env":
		return syntaxHashComment
	case ".sql", ".lua":
		return syntaxDashComment
	case ".html", ".xml", ".svg", ".md":
		return syntaxMarkup
	case ".go", ".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs", ".java", ".kt", ".c", ".cc", ".cpp", ".h", ".hpp",
		".cs", ".rs", ".swift", ".json", ".css", ".scss", ".less", ".vue", ".php":
		return syntaxSlashComment
	default:
		base := strings.ToLower(path.Base(filePath))
		if base == "dockerfile" || base == "makefile" {
			return syntaxHashComment
		}
		return syntaxNone
	}
}

var codeKeywords = map[string]bool{
	"as": true, "async": true, "await": true, "break": true, "case": true, "catch": true, "chan": true,
	"class": true, "const": true, "continue": true, "def": true, "default": true, "defer": true, "elif": true,
	"else": true, "enum": true, "export": true, "extends": true, "fallthrough": true, "false": true,
	"finally": true, "fn": true, "for": true, "from": true, "func": true, "function": true, "go": true,
	"goto": true, "if": true, "impl": true, "implements": true, "import": true, "in": true, "interface": true,
	"is": true, "lambda": true, "let": true, "map": true, "match": true, "mod": true, "mut": true, "new": true,
	"nil": true, "none": true, "None": true, "not": true, "null": true, "package": true, "pass": true,
	"private": true, "protected": true, "pub": true, "public": true, "range": true, "readonly": true,
	"return": true, "select": true, "self": true, "static": true, "struct": true, "switch": true, "this": true,
	"throw": true, "trait": true, "true": true, "True": true, "False": true, "try": true, "type": true,
	"typeof": true, "undefined": true, "use": true, "var": true, "void": true, "while": true, "with": true,
	"yield": true, "and": true, "or": true, "except": true, "raise": true,
}

func appendSyntaxSpans(dst []textview.Span, text string, start int, kind syntaxKind, p syntaxPalette) []textview.Span {
	if kind == syntaxNone || start >= len(text) {
		return dst
	}
	n := len(text)
	for i := start; i < n; {
		b := text[i]
		// Line comments
		if kind == syntaxSlashComment && b == '/' && i+1 < n && text[i+1] == '/' {
			return append(dst, textview.Span{From: i, To: n, Color: p.comment, Italic: true})
		}
		if kind == syntaxHashComment && b == '#' {
			return append(dst, textview.Span{From: i, To: n, Color: p.comment, Italic: true})
		}
		if kind == syntaxDashComment && b == '-' && i+1 < n && text[i+1] == '-' {
			return append(dst, textview.Span{From: i, To: n, Color: p.comment, Italic: true})
		}
		// Block comments (single-line portion)
		if kind == syntaxSlashComment && b == '/' && i+1 < n && text[i+1] == '*' {
			end := strings.Index(text[i+2:], "*/")
			to := n
			if end >= 0 {
				to = i + 2 + end + 2
			}
			dst = append(dst, textview.Span{From: i, To: to, Color: p.comment, Italic: true})
			i = to
			continue
		}
		// Strings
		if b == '"' || b == '\'' || b == '`' {
			quote := b
			j := i + 1
			for j < n {
				if text[j] == '\\' && quote != '`' {
					j += 2
					continue
				}
				if text[j] == quote {
					j++
					break
				}
				j++
			}
			dst = append(dst, textview.Span{From: i, To: min(j, n), Color: p.str})
			i = j
			continue
		}
		// Numbers
		if b >= '0' && b <= '9' && (i == start || !isIdentPart(text[i-1])) {
			j := i + 1
			for j < n && (isIdentPart(text[j]) || text[j] == '.') {
				j++
			}
			dst = append(dst, textview.Span{From: i, To: j, Color: p.number})
			i = j
			continue
		}
		// Identifiers / keywords / PascalCase types
		if isIdentStart(b) {
			j := i + 1
			for j < n && isIdentPart(text[j]) {
				j++
			}
			word := text[i:j]
			if codeKeywords[word] {
				dst = append(dst, textview.Span{From: i, To: j, Color: p.keyword})
			} else if len(word) >= 2 && unicode.IsUpper(rune(word[0])) && hasLower(word) {
				dst = append(dst, textview.Span{From: i, To: j, Color: p.typ})
			}
			i = j
			continue
		}
		i++
	}
	return dst
}

func isIdentStart(b byte) bool {
	return b == '_' || b == '$' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isIdentPart(b byte) bool {
	return isIdentStart(b) || (b >= '0' && b <= '9')
}

func hasLower(s string) bool {
	for i := 1; i < len(s); i++ {
		if s[i] >= 'a' && s[i] <= 'z' {
			return true
		}
	}
	return false
}
