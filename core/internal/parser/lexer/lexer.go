package lexer

import (
	"fmt"
	"unicode"
	"unicode/utf8"
)

// Position represents a position in the source text.
type Position struct {
	Line   int // 1-based
	Column int // 1-based (in bytes)
	Offset int // 0-based byte offset
}

// Span represents a range in the source text.
type Span struct {
	Start Position
	End   Position
}

// Trivia represents whitespace or comments between tokens.
type Trivia struct {
	Kind TriviaKind
	Text string
	Span Span
}

// TriviaKind represents the type of trivia.
type TriviaKind int

const (
	TriviaWhitespace TriviaKind = iota
	TriviaComment
	TriviaNewline
)

// Token represents a lexical token with optional trivia.
type Token struct {
	Type     TokenType
	Value    string // The actual text of the token
	Span     Span
	Leading  []Trivia // Trivia before the token
	Trailing []Trivia // Trivia after the token
}

// Lexer tokenizes indentation-sensitive source text into tokens.
type Lexer struct {
	source      string
	fileName    string
	offset      int // byte offset of current rune ch
	nextOffset  int // byte offset of next rune after ch
	line        int // 1-based line of current rune ch
	column      int // 1-based column of current rune ch
	ch          rune
	atEOF       bool
	atLineStart bool
	indentStack []int
	pending     []Token
}

// NewLexer creates a new lexer for the given source text.
func NewLexer(source, fileName string) *Lexer {
	l := &Lexer{
		source:      source,
		fileName:    fileName,
		line:        1,
		column:      0,
		atLineStart: true,
		indentStack: []int{0},
	}
	l.readChar()
	return l
}

// FileName returns the file name associated with this lexer.
func (l *Lexer) FileName() string {
	return l.fileName
}

// Source returns the full source string.
func (l *Lexer) Source() string {
	return l.source
}

// Slice returns the substring of source between byte offsets [start, end).
func (l *Lexer) Slice(start, end int) string {
	if start < 0 {
		start = 0
	}
	if end > len(l.source) {
		end = len(l.source)
	}
	if start >= end {
		return ""
	}
	return l.source[start:end]
}

// currentPos returns the Position of the current character.
func (l *Lexer) currentPos() Position {
	return Position{
		Line:   l.line,
		Column: l.column,
		Offset: l.offset,
	}
}

// readChar advances to the next rune in the source.
func (l *Lexer) readChar() {
	if l.nextOffset >= len(l.source) {
		l.offset = len(l.source)
		l.atEOF = true
		l.ch = 0
		return
	}

	if l.ch == '\n' {
		l.line++
		l.column = 0
	}

	l.offset = l.nextOffset
	r, size := utf8.DecodeRuneInString(l.source[l.offset:])
	l.ch = r
	l.nextOffset = l.offset + size
	l.column++
}

// peek returns the next rune without consuming it.
func (l *Lexer) peek() rune {
	if l.nextOffset >= len(l.source) {
		return 0
	}
	r, _ := utf8.DecodeRuneInString(l.source[l.nextOffset:])
	return r
}

// NextToken returns the next token from the source, emitting INDENT, DEDENT, and NEWLINE tokens.
func (l *Lexer) NextToken() Token {
	// Drain any queued tokens (e.g., multiple DEDENTs).
	if len(l.pending) > 0 {
		tok := l.pending[0]
		l.pending = l.pending[1:]
		return tok
	}

	// Handle start-of-line indentation, blank lines, and full-line comments.
	if l.atLineStart {
		if tok, ok := l.handleLineStart(); ok {
			return tok
		}
	}

	// Skip horizontal whitespace within a line.
	for !l.atEOF && (l.ch == ' ' || l.ch == '\t' || l.ch == '\r') {
		l.readChar()
	}

	// Skip inline comment up to newline or EOF.
	if !l.atEOF && l.ch == '#' {
		for !l.atEOF && l.ch != '\n' {
			l.readChar()
		}
	}

	// Handle EOF (flush remaining DEDENTs first).
	if l.atEOF || l.ch == 0 {
		return l.emitEOFTokens()
	}

	// Handle end of line.
	if l.ch == '\n' {
		startPos := l.currentPos()
		l.readChar()
		l.atLineStart = true
		return Token{
			Type:  TokenNewline,
			Value: "\n",
			Span:  Span{Start: startPos, End: l.currentPos()},
		}
	}

	startPos := l.currentPos()
	var tok Token
	tok.Span.Start = startPos

	switch l.ch {
	case '"':
		tok = l.readString('"')
	case '\'':
		// Only treat single quote as string if closed on the same line;
		// otherwise keep it as a single punctuation token so English contractions (e.g., don't) work.
		if l.hasClosingQuoteOnLine('\'') {
			tok = l.readString('\'')
		} else {
			tok.Type = TokenError
			tok.Value = "'"
			l.readChar()
		}
	case '{':
		tok.Type = TokenLeftBrace
		tok.Value = "{"
		l.readChar()
	case '}':
		tok.Type = TokenRightBrace
		tok.Value = "}"
		l.readChar()
	case '(':
		tok.Type = TokenLeftParen
		tok.Value = "("
		l.readChar()
	case ')':
		tok.Type = TokenRightParen
		tok.Value = ")"
		l.readChar()
	case '[':
		tok.Type = TokenLeftBracket
		tok.Value = "["
		l.readChar()
	case ']':
		tok.Type = TokenRightBracket
		tok.Value = "]"
		l.readChar()
	case '=':
		if l.peek() == '=' {
			tok.Type = TokenEqualsEquals
			tok.Value = "=="
			l.readChar()
			l.readChar()
		} else {
			tok.Type = TokenEquals
			tok.Value = "="
			l.readChar()
		}
	case ':':
		tok.Type = TokenColon
		tok.Value = ":"
		l.readChar()
	case '-':
		if l.peek() == '>' {
			tok.Type = TokenArrow
			tok.Value = "->"
			l.readChar()
			l.readChar()
		} else {
			tok.Type = TokenMinus
			tok.Value = "-"
			l.readChar()
		}
	case '+':
		tok.Type = TokenPlus
		tok.Value = "+"
		l.readChar()
	case '*':
		tok.Type = TokenAsterisk
		tok.Value = "*"
		l.readChar()
	case '/':
		tok.Type = TokenSlash
		tok.Value = "/"
		l.readChar()
	case '%':
		tok.Type = TokenPercent
		tok.Value = "%"
		l.readChar()
	case '<':
		if l.peek() == '=' {
			tok.Type = TokenLessEqual
			tok.Value = "<="
			l.readChar()
			l.readChar()
		} else {
			tok.Type = TokenLessThan
			tok.Value = "<"
			l.readChar()
		}
	case '>':
		if l.peek() == '=' {
			tok.Type = TokenGreaterEqual
			tok.Value = ">="
			l.readChar()
			l.readChar()
		} else {
			tok.Type = TokenGreaterThan
			tok.Value = ">"
			l.readChar()
		}
	case '!':
		if l.peek() == '=' {
			tok.Type = TokenNotEquals
			tok.Value = "!="
			l.readChar()
			l.readChar()
		} else {
			tok.Type = TokenNot
			tok.Value = "!"
			l.readChar()
		}
	case '&':
		if l.peek() == '&' {
			tok.Type = TokenAnd
			tok.Value = "&&"
			l.readChar()
			l.readChar()
		} else {
			tok.Type = TokenError
			tok.Value = "&"
			l.readChar()
		}
	case '|':
		if l.peek() == '|' {
			tok.Type = TokenOr
			tok.Value = "||"
			l.readChar()
			l.readChar()
		} else {
			tok.Type = TokenPipe
			tok.Value = "|"
			l.readChar()
		}
	case '.':
		tok.Type = TokenDot
		tok.Value = "."
		l.readChar()
	case ',':
		tok.Type = TokenComma
		tok.Value = ","
		l.readChar()
	case ';':
		tok.Type = TokenSemicolon
		tok.Value = ";"
		l.readChar()
	case '@':
		tok.Type = TokenAtSign
		tok.Value = "@"
		l.readChar()
	default:
		if unicode.IsDigit(l.ch) {
			tok = l.readNumber()
		} else if unicode.IsLetter(l.ch) || l.ch == '_' {
			tok = l.readIdentifier()
		} else {
			tok.Type = TokenError
			tok.Value = string(l.ch)
			l.readChar()
		}
	}

	tok.Span.End = l.currentPos()
	return tok
}

// handleLineStart skips blank/comment-only lines and computes INDENT/DEDENT tokens.
func (l *Lexer) handleLineStart() (Token, bool) {
	for {
		indent := 0
		lineStartPos := l.currentPos()

		for !l.atEOF && (l.ch == ' ' || l.ch == '\t' || l.ch == '\r') {
			if l.ch == '\t' {
				indent += 4
			} else if l.ch == ' ' {
				indent++
			}
			l.readChar()
		}

		// Blank line: skip without changing indentation.
		if !l.atEOF && l.ch == '\n' {
			l.readChar()
			continue
		}

		// Comment-only line: skip without changing indentation.
		if !l.atEOF && l.ch == '#' {
			for !l.atEOF && l.ch != '\n' {
				l.readChar()
			}
			if !l.atEOF && l.ch == '\n' {
				l.readChar()
			}
			continue
		}

		l.atLineStart = false

		// EOF: flush DEDENTs.
		if l.atEOF || l.ch == 0 {
			return l.emitEOFTokens(), true
		}

		currentIndent := l.indentStack[len(l.indentStack)-1]
		span := Span{Start: lineStartPos, End: l.currentPos()}

		if indent > currentIndent {
			l.indentStack = append(l.indentStack, indent)
			return Token{
				Type:  TokenIndent,
				Value: fmt.Sprintf("%d", indent),
				Span:  span,
			}, true
		}

		if indent < currentIndent {
			for len(l.indentStack) > 1 && l.indentStack[len(l.indentStack)-1] > indent {
				l.indentStack = l.indentStack[:len(l.indentStack)-1]
				l.pending = append(l.pending, Token{
					Type:  TokenDedent,
					Value: fmt.Sprintf("%d", indent),
					Span:  span,
				})
			}

			if l.indentStack[len(l.indentStack)-1] != indent {
				l.pending = append(l.pending, Token{
					Type:  TokenError,
					Value: fmt.Sprintf("inconsistent indentation: got %d spaces, expected %d", indent, l.indentStack[len(l.indentStack)-1]),
					Span:  span,
				})
			}

			tok := l.pending[0]
			l.pending = l.pending[1:]
			return tok, true
		}

		// Same indentation level: continue lexing the line.
		return Token{}, false
	}
}

func (l *Lexer) emitEOFTokens() Token {
	eofPos := l.currentPos()
	span := Span{Start: eofPos, End: eofPos}

	if len(l.indentStack) > 1 {
		for len(l.indentStack) > 1 {
			l.indentStack = l.indentStack[:len(l.indentStack)-1]
			l.pending = append(l.pending, Token{
				Type:  TokenDedent,
				Value: "0",
				Span:  span,
			})
		}
		l.pending = append(l.pending, Token{
			Type: TokenEOF,
			Span: span,
		})
		tok := l.pending[0]
		l.pending = l.pending[1:]
		return tok
	}

	return Token{
		Type: TokenEOF,
		Span: span,
	}
}

func (l *Lexer) hasClosingQuoteOnLine(quote rune) bool {
	for i := l.nextOffset; i < len(l.source); {
		r, size := utf8.DecodeRuneInString(l.source[i:])
		if r == '\n' {
			return false
		}
		if r == '\\' {
			i += size
			if i < len(l.source) {
				_, escSize := utf8.DecodeRuneInString(l.source[i:])
				i += escSize
			}
			continue
		}
		if r == quote {
			return true
		}
		i += size
	}
	return false
}

// readString reads a string literal.
func (l *Lexer) readString(quote rune) Token {
	startPos := l.currentPos()
	l.readChar() // Skip opening quote

	var str string
	for !l.atEOF && l.ch != quote && l.ch != '\n' {
		if l.ch == '\\' {
			l.readChar()
			switch l.ch {
			case 'n':
				str += "\n"
			case 't':
				str += "\t"
			case 'r':
				str += "\r"
			case '\\':
				str += "\\"
			case '"':
				str += "\""
			case '\'':
				str += "'"
			default:
				str += string(l.ch)
			}
		} else {
			str += string(l.ch)
		}
		l.readChar()
	}

	if !l.atEOF && l.ch == quote {
		l.readChar() // Skip closing quote
	}

	return Token{
		Type:  TokenString,
		Value: str,
		Span: Span{
			Start: startPos,
			End:   l.currentPos(),
		},
	}
}

// readNumber reads a number literal (including decimals).
func (l *Lexer) readNumber() Token {
	startPos := l.currentPos()
	startOffset := l.offset

	for !l.atEOF && unicode.IsDigit(l.ch) {
		l.readChar()
	}

	if !l.atEOF && l.ch == '.' && unicode.IsDigit(l.peek()) {
		l.readChar()
		for !l.atEOF && unicode.IsDigit(l.ch) {
			l.readChar()
		}
	}

	endOffset := l.offset
	return Token{
		Type:  TokenNumber,
		Value: l.source[startOffset:endOffset],
		Span: Span{
			Start: startPos,
			End:   l.currentPos(),
		},
	}
}

// readIdentifier reads an identifier or keyword.
func (l *Lexer) readIdentifier() Token {
	startPos := l.currentPos()
	startOffset := l.offset

	for !l.atEOF && (unicode.IsLetter(l.ch) || unicode.IsDigit(l.ch) || l.ch == '_') {
		l.readChar()
	}

	ident := l.source[startOffset:l.offset]
	tokenType := l.lookupKeyword(ident)

	return Token{
		Type:  tokenType,
		Value: ident,
		Span: Span{
			Start: startPos,
			End:   l.currentPos(),
		},
	}
}

// lookupKeyword checks if an identifier is a keyword.
func (l *Lexer) lookupKeyword(ident string) TokenType {
	switch ident {
	case "product":
		return TokenProduct
	case "vision":
		return TokenVision
	case "users":
		return TokenUsers
	case "constraints":
		return TokenConstraints
	case "feature":
		return TokenFeature
	case "story":
		return TokenStory
	case "requirement":
		return TokenRequirement
	case "acceptance":
		return TokenAcceptance
	case "architecture":
		return TokenArchitecture
	case "tests":
		return TokenTests
	case "implementation":
		return TokenImplementation
	case "release":
		return TokenRelease
	case "workflow":
		return TokenWorkflow
	case "stage":
		return TokenStage
	case "processor":
		return TokenProcessor
	case "processors":
		return TokenProcessors
	case "policy":
		return TokenPolicy
	case "depends":
		return TokenDepends
	case "fanout":
		return TokenFanout
	case "strategy":
		return TokenStrategy
	case "on":
		return TokenOn
	case "pipeline":
		return TokenPipeline
	case "gate":
		return TokenGate
	case "timeout":
		return TokenTimeout
	case "approvers":
		return TokenApprovers
	case "minimum":
		return TokenMinimum
	case "processor_manifest":
		return TokenProcessorManifest
	case "input":
		return TokenInput
	case "output":
		return TokenOutput
	case "capability":
		return TokenCapability
	case "capabilities":
		return TokenCapabilities
	case "version":
		return TokenVersion
	case "author":
		return TokenAuthor
	case "description":
		return TokenDescription
	case "contracts":
		return TokenContracts
	case "inference":
		return TokenInference
	case "true", "false":
		return TokenBoolean
	case "null":
		return TokenNull
	default:
		return TokenIdentifier
	}
}

// Tokenize tokenizes the entire source text.
func (l *Lexer) Tokenize() []Token {
	var tokens []Token

	for {
		tok := l.NextToken()
		tokens = append(tokens, tok)

		if tok.Type == TokenEOF || tok.Type == TokenError {
			break
		}
	}

	return tokens
}
