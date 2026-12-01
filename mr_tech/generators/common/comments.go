package common

import "unicode/utf8"

// RemoveComments returns a copy of src with // line comments and /* block comments */ removed.
// It preserves comment markers that occur inside quoted or raw string literals.
func RemoveComments(src []byte) []byte {
	out := make([]byte, 0, len(src))
	i := 0
	n := len(src)
	for i < n {
		c := src[i]
		switch {
		case c == '"':
			i = copyQuoted(src, i, out, '"')
		case c == '`':
			i = copyRawString(src, i, out)
		case c == '\'':
			i = copyQuoted(src, i, out, '\'')
		case c == '/' && i+1 < n && src[i+1] == '/':
			for i < n && src[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < n && src[i+1] == '*':
			i += 2
			for i+1 < n && !(src[i] == '*' && src[i+1] == '/') {
				i++
			}
			if i+1 < n {
				i += 2
			} else {
				i = n
			}
			out = append(out, ' ')
		default:
			// Avanza di un intero code point UTF-8,
			// copiando i suoi byte originali.
			_, size := utf8.DecodeRune(src[i:])
			if size == 0 {
				size = 1
			}
			out = append(out, src[i:i+size]...)
			i += size
		}
	}
	return out
}

// copyQuoted copies a quoted byte sequence from src into out, preserving escaped bytes, and returns the next index.
func copyQuoted(src []byte, i int, out []byte, quote byte) int {
	n := len(src)
	out = append(out, src[i])
	i++
	for i < n {
		out = append(out, src[i])
		if src[i] == '\\' && i+1 < n {
			i++
			out = append(out, src[i])
		} else if src[i] == quote {
			i++
			break
		}
		i++
	}
	return i
}

// copyRawString copies a raw string literal from src starting at i into out and returns the index after it.
// It stops after the closing backquote or at the end of src.
func copyRawString(src []byte, i int, out []byte) int {
	n := len(src)
	out = append(out, src[i])
	i++
	for i < n {
		out = append(out, src[i])
		if src[i] == '`' {
			i++
			break
		}

		i++
	}
	return i
}
