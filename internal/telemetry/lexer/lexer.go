// Package lexer parses FortiOS-style CLI configuration ("config … / edit … /
// set … / next / end") with a state-function lexer (Rob Pike's pattern) and a
// recursive-descent parser.
//
// Each state function consumes input and returns the next state, so the
// lexer is an explicit finite-state machine with no regex and no nested
// conditionals. Tokens are collected synchronously into a slice (no
// goroutine to leak if the parser stops early). The parser is strict: an
// unterminated quote, a missing "end" or "next", or nesting deeper than
// MaxDepth is an error. Lenient parsers that guess are where parser
// differentials come from: two tools reading the same config differently.
package lexer

import (
	"fmt"
	"strings"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

// ErrSyntax wraps all parse errors.
const ErrSyntax = Error("lexer: syntax error")

// TokenType classifies tokens.
type TokenType int

// Token types.
const (
	TWord TokenType = iota
	TString
	TNewline
	TEOF
	TError
)

// Token is one lexeme.
type Token struct {
	Type TokenType
	Val  string
	Line int
}

type stateFn func(*lx) stateFn

type lx struct {
	in     string
	pos    int
	start  int
	line   int
	tokens []Token
}

func (l *lx) emit(t TokenType, v string) { l.tokens = append(l.tokens, Token{t, v, l.line}) }

// Lex tokenises input.
func Lex(input string) []Token {
	l := &lx{in: input, line: 1}
	for state := lexAny; state != nil; {
		state = state(l)
	}
	return l.tokens
}

func lexAny(l *lx) stateFn {
	for l.pos < len(l.in) {
		switch c := l.in[l.pos]; {
		case c == ' ' || c == '\t' || c == '\r':
			l.pos++
		case c == '\n':
			l.emit(TNewline, "")
			l.pos++
			l.line++
		case c == '#':
			for l.pos < len(l.in) && l.in[l.pos] != '\n' {
				l.pos++
			}
		case c == '"':
			return lexQuoted
		default:
			return lexWord
		}
	}
	l.emit(TEOF, "")
	return nil
}

func lexWord(l *lx) stateFn {
	l.start = l.pos
	for l.pos < len(l.in) && !strings.ContainsRune(" \t\r\n\"", rune(l.in[l.pos])) {
		l.pos++
	}
	l.emit(TWord, l.in[l.start:l.pos])
	return lexAny
}

func lexQuoted(l *lx) stateFn {
	l.pos++ // opening quote
	var b strings.Builder
	for l.pos < len(l.in) {
		c := l.in[l.pos]
		switch {
		case c == '\\' && l.pos+1 < len(l.in):
			b.WriteByte(l.in[l.pos+1])
			l.pos += 2
		case c == '"':
			l.pos++
			l.emit(TString, b.String())
			return lexAny
		case c == '\n':
			return l.fail("newline in quoted string")
		default:
			b.WriteByte(c)
			l.pos++
		}
	}
	return l.fail("unterminated quoted string")
}

func (l *lx) fail(msg string) stateFn {
	l.emit(TError, msg)
	l.emit(TEOF, "") // the parser can always peek safely
	return nil
}

// Block is a "config <path> … end" section.
type Block struct {
	Path     string
	Settings map[string][]string
	Entries  []*Entry
}

// Entry is an "edit <id> … next" item.
type Entry struct {
	ID       string
	Settings map[string][]string
	Children []*Block
}

// Parser turns tokens into blocks.
type Parser struct {
	toks     []Token
	i        int
	maxDepth int
}

// Parse lexes and parses a whole configuration.
func Parse(input string, maxDepth int) ([]*Block, error) {
	p := &Parser{toks: Lex(input), maxDepth: maxDepth}
	var out []*Block
	for {
		p.skipNewlines()
		t := p.peek()
		switch {
		case t.Type == TEOF:
			return out, nil
		case t.Type == TWord && t.Val == "config":
			b, err := p.block(1)
			if err != nil {
				return nil, err
			}
			out = append(out, b)
		default:
			return nil, p.errorf(t, "expected config")
		}
	}
}

func (p *Parser) peek() Token { return p.toks[p.i] }
func (p *Parser) next() Token { t := p.toks[p.i]; p.i++; return t }

func (p *Parser) skipNewlines() {
	for p.peek().Type == TNewline {
		p.i++
	}
}

func (p *Parser) errorf(t Token, format string, args ...any) error {
	if t.Type == TError {
		return fmt.Errorf("%w: line %d: %s", ErrSyntax, t.Line, t.Val)
	}
	return fmt.Errorf("%w: line %d: %s (got %q)", ErrSyntax, t.Line, fmt.Sprintf(format, args...), t.Val)
}

// rest reads values until end of line.
func (p *Parser) rest() ([]string, error) {
	var vals []string
	for {
		t := p.next()
		switch t.Type {
		case TWord, TString:
			vals = append(vals, t.Val)
		case TNewline, TEOF:
			if t.Type == TEOF {
				p.i--
			}
			return vals, nil
		default:
			return nil, p.errorf(t, "bad value")
		}
	}
}

func (p *Parser) set(dst map[string][]string) error {
	vals, err := p.rest()
	if err != nil {
		return err
	}
	if len(vals) == 0 {
		return p.errorf(p.peek(), "set needs a key")
	}
	dst[vals[0]] = vals[1:]
	return nil
}

func (p *Parser) block(depth int) (*Block, error) {
	if depth > p.maxDepth {
		return nil, p.errorf(p.peek(), "nesting deeper than %d", p.maxDepth)
	}
	p.next() // "config"
	path, err := p.rest()
	if err != nil || len(path) == 0 {
		return nil, p.errorf(p.peek(), "config needs a path")
	}
	b := &Block{Path: strings.Join(path, " "), Settings: map[string][]string{}}
	for {
		p.skipNewlines()
		t := p.next()
		switch {
		case t.Type == TWord && t.Val == "end":
			_, err := p.rest()
			return b, err
		case t.Type == TWord && t.Val == "set":
			if err := p.set(b.Settings); err != nil {
				return nil, err
			}
		case t.Type == TWord && t.Val == "edit":
			e, err := p.entry(depth)
			if err != nil {
				return nil, err
			}
			b.Entries = append(b.Entries, e)
		default:
			return nil, p.errorf(t, "expected set, edit or end in %q", b.Path)
		}
	}
}

func (p *Parser) entry(depth int) (*Entry, error) {
	id, err := p.rest()
	if err != nil || len(id) != 1 {
		return nil, p.errorf(p.peek(), "edit needs one id")
	}
	e := &Entry{ID: id[0], Settings: map[string][]string{}}
	for {
		p.skipNewlines()
		t := p.peek()
		switch {
		case t.Type == TWord && t.Val == "next":
			p.next()
			_, err := p.rest()
			return e, err
		case t.Type == TWord && t.Val == "set":
			p.next()
			if err := p.set(e.Settings); err != nil {
				return nil, err
			}
		case t.Type == TWord && t.Val == "config":
			c, err := p.block(depth + 1)
			if err != nil {
				return nil, err
			}
			e.Children = append(e.Children, c)
		default:
			return nil, p.errorf(t, "expected set, config or next in edit %s", e.ID)
		}
	}
}
