package lexer

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

var ErrInvalidToken = errors.New("js/lexer: invalid token")

type Error struct {
	Span    Span
	Message string
}

func (problem *Error) Error() string {
	if problem == nil {
		return ErrInvalidToken.Error()
	}
	return fmt.Sprintf("%s at %d:%d", problem.Message, problem.Span.Start.Line, problem.Span.Start.Column)
}

func (problem *Error) Unwrap() error { return ErrInvalidToken }

type scanner struct {
	source             string
	offset             int
	line               uint32
	column             uint32
	templateFrames     []templateFrame
	tolerant           bool
	allowRegExp        bool
	parenHeaderStack   []bool
	pendingHeaderParen bool
	previousKind       Kind
}

type templateFrame struct {
	start      Position
	braceDepth uint32
}

func Lex(source string) ([]Token, error) {
	return lexInto(source, false, nil)
}

// LexInto tokenizes source into dst[:0], reusing its backing array when large
// enough. Callers that parse and discard the token slice can pool dst to avoid
// repeated multi-megabyte allocations.
func LexInto(source string, dst []Token) ([]Token, error) {
	return lexInto(source, false, dst)
}

// LexSurface tokenizes enough JavaScript structure to discover module
// specifiers without requiring the source to fit Strand's executable syntax
// subset. Unsupported punctuators and numeric forms remain opaque tokens.
func LexSurface(source string) ([]Token, error) {
	return lexInto(source, true, nil)
}

// ForEachSurfaceToken streams surface-lexed tokens without allocating a backing
// slice for the entire token stream. Iteration stops early when visit returns
// false.
func ForEachSurfaceToken(source string, visit func(Token) bool) error {
	if uint64(len(source)) > math.MaxUint32 {
		return &Error{Span: Span{Start: Position{Line: 1, Column: 1}}, Message: "source exceeds uint32 offsets"}
	}
	input := scanner{source: source, line: 1, column: 1, tolerant: true, allowRegExp: true}
	for {
		token, err := input.nextToken()
		if err != nil {
			return err
		}
		if token.Kind == EOF {
			return nil
		}
		if !visit(token) {
			return nil
		}
	}
}

func lexInto(source string, tolerant bool, dst []Token) ([]Token, error) {
	if uint64(len(source)) > math.MaxUint32 {
		return nil, &Error{Span: Span{Start: Position{Line: 1, Column: 1}}, Message: "source exceeds uint32 offsets"}
	}
	input := scanner{source: source, line: 1, column: 1, tolerant: tolerant, allowRegExp: true}
	need := len(source)/2 + 1
	var tokens []Token
	if cap(dst) >= need {
		tokens = dst[:0]
	} else {
		tokens = make([]Token, 0, need)
	}
	for {
		token, err := input.nextToken()
		if err != nil {
			return nil, err
		}
		tokens = append(tokens, token)
		if token.Kind == EOF {
			return tokens, nil
		}
	}
}

func (input *scanner) nextToken() (Token, error) {
	if err := input.skipTrivia(); err != nil {
		return Token{}, err
	}
	if input.offset == len(input.source) {
		if len(input.templateFrames) != 0 {
			frame := input.templateFrames[len(input.templateFrames)-1]
			return Token{}, input.problem(frame.start, "unterminated template substitution")
		}
		position := input.position()
		return Token{Kind: EOF, Span: Span{Start: position, End: position}}, nil
	}
	start := input.position()
	b := input.source[input.offset]
	var token Token
	var err error
	if b < utf8.RuneSelf {
		switch {
		case b == '}' && input.atTemplateBoundary():
			token, err = input.scanTemplateContinuation(start)
		case (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_' || b == '$':
			token = input.scanIdentifier(start)
		case b == '#':
			token, err = input.scanPrivateIdentifier(start)
		case (b >= '0' && b <= '9') || (b == '.' && input.offset+1 < len(input.source) && input.source[input.offset+1] >= '0' && input.source[input.offset+1] <= '9'):
			token, err = input.scanNumber(start)
		case b == '\'' || b == '"':
			token, err = input.scanString(start, rune(b))
		case b == '`':
			token, err = input.scanTemplate(start)
		case b == '/' && input.allowRegExp:
			token, err = input.scanRegExp(start)
		default:
			token, err = input.scanPunctuator(start)
		}
	} else {
		r, _ := input.peekRune()
		switch {
		case isIdentifierStart(r):
			token = input.scanIdentifier(start)
		case unicode.IsDigit(r):
			token, err = input.scanNumber(start)
		default:
			token, err = input.scanPunctuator(start)
		}
	}
	if err != nil {
		return Token{}, err
	}
	input.trackTemplateBrace(token.Kind)
	if token.Kind == RightParen {
		closedHeader := false
		if len(input.parenHeaderStack) != 0 {
			closedHeader = input.parenHeaderStack[len(input.parenHeaderStack)-1]
			input.parenHeaderStack = input.parenHeaderStack[:len(input.parenHeaderStack)-1]
		}
		input.allowRegExp = closedHeader
	} else {
		input.allowRegExp = !tokenEndsExpression(token.Kind)
	}
	switch {
	case token.Kind == If || token.Kind == While || token.Kind == For:
		input.pendingHeaderParen = input.previousKind != Dot && input.previousKind != OptionalChain
	case token.Kind == Identifier && token.Text == "await":
		// Preserve pendingHeaderParen for `for await (...)`.
	case token.Kind == LeftParen:
		input.parenHeaderStack = append(input.parenHeaderStack, input.pendingHeaderParen)
		input.pendingHeaderParen = false
	default:
		input.pendingHeaderParen = false
	}
	input.previousKind = token.Kind
	return token, nil
}

func tokenEndsExpression(kind Kind) bool {
	switch kind {
	case Identifier, Number, BigInt, String, PrivateIdentifier, TemplateTail, RegExp, True, False, Null, This,
		RightParen, RightBracket, RightBrace, PlusPlus, MinusMinus:
		return true
	default:
		return false
	}
}

func (input *scanner) atTemplateBoundary() bool {
	if len(input.templateFrames) == 0 {
		return false
	}
	return input.templateFrames[len(input.templateFrames)-1].braceDepth == 0
}

func (input *scanner) trackTemplateBrace(kind Kind) {
	if len(input.templateFrames) == 0 {
		return
	}
	frame := &input.templateFrames[len(input.templateFrames)-1]
	switch kind {
	case LeftBrace:
		frame.braceDepth++
	case RightBrace:
		if frame.braceDepth > 0 {
			frame.braceDepth--
		}
	}
}

func (input *scanner) position() Position {
	return Position{Offset: uint32(input.offset), Line: input.line, Column: input.column}
}

func (input *scanner) peekRune() (rune, int) {
	if input.offset >= len(input.source) {
		return 0, 0
	}
	r, width := utf8.DecodeRuneInString(input.source[input.offset:])
	return r, width
}

func (input *scanner) advance() (rune, error) {
	if input.offset >= len(input.source) {
		return 0, nil
	}
	r, width := utf8.DecodeRuneInString(input.source[input.offset:])
	if r == utf8.RuneError && width == 1 {
		start := input.position()
		return 0, input.problem(start, "invalid UTF-8")
	}
	input.offset += width
	if r == '\r' {
		if input.offset < len(input.source) && input.source[input.offset] == '\n' {
			input.offset++
		}
		input.line++
		input.column = 1
	} else if r == '\n' {
		input.line++
		input.column = 1
	} else {
		input.column++
	}
	return r, nil
}

func (input *scanner) problem(start Position, message string) error {
	return &Error{Span: Span{Start: start, End: input.position()}, Message: message}
}

func (input *scanner) skipTrivia() error {
	source := input.source
	n := len(source)
	for input.offset < n {
		b := source[input.offset]
		if b < utf8.RuneSelf {
			switch b {
			case ' ', '\t', '\f', '\v':
				input.offset++
				input.column++
				continue
			case '\n':
				input.offset++
				input.line++
				input.column = 1
				continue
			case '\r':
				input.offset++
				if input.offset < n && source[input.offset] == '\n' {
					input.offset++
				}
				input.line++
				input.column = 1
				continue
			case '/':
				if input.offset+1 >= n {
					return nil
				}
				next := source[input.offset+1]
				if next == '/' {
					input.offset += 2
					input.column += 2
					for input.offset < n {
						cb := source[input.offset]
						if cb == '\n' || cb == '\r' {
							break
						}
						if cb < utf8.RuneSelf {
							input.offset++
							input.column++
							continue
						}
						if _, err := input.advance(); err != nil {
							return err
						}
					}
					continue
				}
				if next == '*' {
					start := input.position()
					input.offset += 2
					input.column += 2
					closed := false
					for input.offset < n {
						cb := source[input.offset]
						if cb == '*' && input.offset+1 < n && source[input.offset+1] == '/' {
							input.offset += 2
							input.column += 2
							closed = true
							break
						}
						if cb < utf8.RuneSelf {
							if cb == '\n' {
								input.offset++
								input.line++
								input.column = 1
							} else if cb == '\r' {
								input.offset++
								if input.offset < n && source[input.offset] == '\n' {
									input.offset++
								}
								input.line++
								input.column = 1
							} else {
								input.offset++
								input.column++
							}
							continue
						}
						if _, err := input.advance(); err != nil {
							return err
						}
					}
					if !closed {
						return input.problem(start, "unterminated block comment")
					}
					continue
				}
				return nil
			default:
				return nil
			}
		}
		r, width := utf8.DecodeRuneInString(source[input.offset:])
		if r == utf8.RuneError && width == 1 {
			start := input.position()
			return input.problem(start, "invalid UTF-8")
		}
		if unicode.IsSpace(r) {
			if _, err := input.advance(); err != nil {
				return err
			}
			continue
		}
		return nil
	}
	return nil
}

func isIdentifierStart(r rune) bool {
	return r == '$' || r == '_' || unicode.IsLetter(r) || unicode.In(r, unicode.Nl)
}

func isIdentifierContinue(r rune) bool {
	return isIdentifierStart(r) || unicode.IsDigit(r) || unicode.In(r, unicode.Mn, unicode.Mc, unicode.Pc) || r == '\u200c' || r == '\u200d'
}

func (input *scanner) scanIdentifier(start Position) Token {
	source := input.source
	n := len(source)
	for input.offset < n {
		b := source[input.offset]
		if b < utf8.RuneSelf {
			if (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || b == '$' {
				input.offset++
				input.column++
				continue
			}
			break
		}
		r, _ := input.peekRune()
		if !isIdentifierContinue(r) {
			break
		}
		_, _ = input.advance()
	}
	lexeme := source[start.Offset:input.offset]
	kind := Identifier
	if len(lexeme) >= 2 && len(lexeme) <= 10 && lexeme[0] >= 'b' && lexeme[0] <= 'w' {
		if keyword, exists := keywords[lexeme]; exists {
			kind = keyword
		}
	}
	return Token{Kind: kind, Lexeme: lexeme, Text: lexeme, Span: Span{Start: start, End: input.position()}}
}

func (input *scanner) scanPrivateIdentifier(start Position) (Token, error) {
	_, _ = input.advance() // '#'
	if input.offset >= len(input.source) {
		if input.tolerant {
			return Token{Kind: Unknown, Lexeme: "#", Span: Span{Start: start, End: input.position()}}, nil
		}
		return Token{}, input.problem(start, "private identifier requires a name")
	}
	r, _ := input.peekRune()
	if !isIdentifierStart(r) {
		if input.tolerant {
			return Token{Kind: Unknown, Lexeme: "#", Span: Span{Start: start, End: input.position()}}, nil
		}
		return Token{}, input.problem(start, "private identifier requires a name")
	}
	nameStart := input.offset
	for input.offset < len(input.source) {
		r, _ = input.peekRune()
		if !isIdentifierContinue(r) {
			break
		}
		_, _ = input.advance()
	}
	return Token{
		Kind: PrivateIdentifier, Lexeme: input.source[start.Offset:input.offset],
		Text: input.source[nameStart:input.offset], Span: Span{Start: start, End: input.position()},
	}, nil
}

func (input *scanner) nextRuneIsDigit() bool {
	_, width := input.peekRune()
	if width == 0 || input.offset+width >= len(input.source) {
		return false
	}
	r, _ := utf8.DecodeRuneInString(input.source[input.offset+width:])
	return unicode.IsDigit(r)
}

func (input *scanner) scanNumber(start Position) (Token, error) {
	source := input.source
	n := len(source)
	if input.offset+1 < n && source[input.offset] == '0' {
		switch source[input.offset+1] {
		case 'x', 'X':
			return input.scanRadixNumber(start, 16, 2)
		case 'b', 'B':
			return input.scanRadixNumber(start, 2, 2)
		case 'o', 'O':
			return input.scanRadixNumber(start, 8, 2)
		}
	}
	seenDot := false
	if source[input.offset] == '.' {
		seenDot = true
		input.offset++
		input.column++
	}
	for input.offset < n {
		b := source[input.offset]
		if b < '0' || b > '9' {
			break
		}
		input.offset++
		input.column++
	}
	if !seenDot && input.offset < n && source[input.offset] == '.' {
		seenDot = true
		input.offset++
		input.column++
		for input.offset < n {
			b := source[input.offset]
			if b < '0' || b > '9' {
				break
			}
			input.offset++
			input.column++
		}
	}
	seenExponent := false
	if input.offset < n && (source[input.offset] == 'e' || source[input.offset] == 'E') {
		seenExponent = true
		input.offset++
		input.column++
		if input.offset < n && (source[input.offset] == '+' || source[input.offset] == '-') {
			input.offset++
			input.column++
		}
		digitStart := input.offset
		for input.offset < n {
			b := source[input.offset]
			if b < '0' || b > '9' {
				break
			}
			input.offset++
			input.column++
		}
		if digitStart == input.offset {
			return Token{}, input.problem(start, "malformed numeric exponent")
		}
	}
	if input.hasBigIntSuffix() {
		if seenDot || seenExponent {
			return Token{}, input.problem(start, "BigInt literal must be an integer")
		}
		input.offset++
		input.column++
		return Token{
			Kind: BigInt, Lexeme: source[start.Offset:input.offset],
			Text: source[start.Offset : input.offset-1], Span: Span{Start: start, End: input.position()},
		}, nil
	}
	if input.offset < n {
		b := source[input.offset]
		idStart := false
		if b < utf8.RuneSelf {
			idStart = (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_' || b == '$'
		} else {
			r, _ := input.peekRune()
			idStart = isIdentifierStart(r)
		}
		if idStart {
			if input.tolerant {
				for input.offset < n {
					r, _ := input.peekRune()
					if !isIdentifierContinue(r) && !unicode.IsDigit(r) {
						break
					}
					_, _ = input.advance()
				}
				return Token{Kind: Number, Lexeme: source[start.Offset:input.offset], Span: Span{Start: start, End: input.position()}}, nil
			}
			return Token{}, input.problem(start, "identifier cannot immediately follow a number")
		}
	}
	lexeme := source[start.Offset:input.offset]
	if !seenDot && !seenExponent && len(lexeme) <= 15 {
		var integer uint64
		for index := 0; index < len(lexeme); index++ {
			integer = integer*10 + uint64(lexeme[index]-'0')
		}
		return Token{Kind: Number, Lexeme: lexeme, Number: float64(integer), Span: Span{Start: start, End: input.position()}}, nil
	}
	value, err := strconv.ParseFloat(lexeme, 64)
	if err != nil {
		return Token{}, input.problem(start, "malformed number")
	}
	return Token{Kind: Number, Lexeme: lexeme, Number: value, Span: Span{Start: start, End: input.position()}}, nil
}

func (input *scanner) scanRadixNumber(start Position, base, prefix int) (Token, error) {
	for index := 0; index < prefix; index++ {
		_, _ = input.advance()
	}
	digitStart := input.offset
	for input.offset < len(input.source) {
		r, _ := input.peekRune()
		if digitValue(r) < 0 || digitValue(r) >= base {
			break
		}
		_, _ = input.advance()
	}
	if digitStart == input.offset {
		return Token{}, input.problem(start, "radix literal requires digits")
	}
	if input.hasBigIntSuffix() {
		_, _ = input.advance()
		return Token{
			Kind: BigInt, Lexeme: input.source[start.Offset:input.offset],
			Text: input.source[start.Offset : input.offset-1], Span: Span{Start: start, End: input.position()},
		}, nil
	}
	if input.offset < len(input.source) {
		r, _ := input.peekRune()
		if isIdentifierContinue(r) || unicode.IsDigit(r) {
			if input.tolerant {
				for input.offset < len(input.source) {
					r, _ = input.peekRune()
					if !isIdentifierContinue(r) && !unicode.IsDigit(r) {
						break
					}
					_, _ = input.advance()
				}
				return Token{Kind: Number, Lexeme: input.source[start.Offset:input.offset], Span: Span{Start: start, End: input.position()}}, nil
			}
			return Token{}, input.problem(start, "invalid radix digit")
		}
	}
	lexeme := input.source[start.Offset:input.offset]
	integer, err := strconv.ParseUint(lexeme[prefix:], base, 64)
	if err != nil {
		return Token{}, input.problem(start, "radix literal is out of range")
	}
	return Token{Kind: Number, Lexeme: lexeme, Number: float64(integer), Span: Span{Start: start, End: input.position()}}, nil
}

func (input *scanner) hasBigIntSuffix() bool {
	if input.offset >= len(input.source) || input.source[input.offset] != 'n' {
		return false
	}
	next := input.offset + 1
	if next >= len(input.source) {
		return true
	}
	r, _ := utf8.DecodeRuneInString(input.source[next:])
	return !isIdentifierContinue(r) && !unicode.IsDigit(r)
}

func digitValue(r rune) int {
	switch {
	case r >= '0' && r <= '9':
		return int(r - '0')
	case r >= 'a' && r <= 'f':
		return int(r-'a') + 10
	case r >= 'A' && r <= 'F':
		return int(r-'A') + 10
	default:
		return -1
	}
}

func (input *scanner) scanString(start Position, quote rune) (Token, error) {
	source := input.source
	n := len(source)
	input.offset++
	input.column++
	contentStart := input.offset
	quoteByte := byte(quote)
	var decoded strings.Builder
	hasEscapes := false
	for input.offset < n {
		b := source[input.offset]
		if b < utf8.RuneSelf {
			if b == quoteByte {
				contentEnd := input.offset
				input.offset++
				input.column++
				text := source[contentStart:contentEnd]
				if hasEscapes {
					text = decoded.String()
				}
				return Token{
					Kind:   String,
					Lexeme: source[start.Offset:input.offset],
					Text:   text,
					Span:   Span{Start: start, End: input.position()},
				}, nil
			}
			if b == '\n' || b == '\r' {
				return Token{}, input.problem(start, "unterminated string literal")
			}
			if b != '\\' {
				if hasEscapes {
					decoded.WriteByte(b)
				}
				input.offset++
				input.column++
				continue
			}
			if !hasEscapes {
				hasEscapes = true
				decoded.WriteString(source[contentStart:input.offset])
			}
			input.offset++
			input.column++
			escapeStart := input.position()
			escape, err := input.advance()
			if err != nil {
				return Token{}, err
			}
			switch escape {
			case '\n', '\r':
				// Line continuation contributes no character.
			case '\'', '"', '\\', '/':
				decoded.WriteRune(escape)
			case 'n':
				decoded.WriteByte('\n')
			case 'r':
				decoded.WriteByte('\r')
			case 't':
				decoded.WriteByte('\t')
			case 'b':
				decoded.WriteByte('\b')
			case 'f':
				decoded.WriteByte('\f')
			case 'v':
				decoded.WriteByte('\v')
			case '0':
				decoded.WriteByte(0)
			case 'x':
				value, err := input.consumeHex(escapeStart, 2)
				if err != nil {
					return Token{}, err
				}
				decoded.WriteRune(rune(value))
			case 'u':
				value, err := input.consumeUnicodeEscape(escapeStart)
				if err != nil {
					return Token{}, err
				}
				decoded.WriteRune(value)
			default:
				return Token{}, input.problem(escapeStart, fmt.Sprintf("unsupported escape \\%c", escape))
			}
			continue
		}
		r, err := input.advance()
		if err != nil {
			return Token{}, err
		}
		if hasEscapes {
			decoded.WriteRune(r)
		}
	}
	return Token{}, input.problem(start, "unterminated string literal")
}

func (input *scanner) scanTemplate(start Position) (Token, error) {
	input.offset++
	input.column++
	return input.scanTemplateChunk(start, true)
}

func (input *scanner) scanTemplateContinuation(start Position) (Token, error) {
	input.offset++
	input.column++
	return input.scanTemplateChunk(start, false)
}

func (input *scanner) scanTemplateChunk(start Position, first bool) (Token, error) {
	source := input.source
	n := len(source)
	contentStart := input.offset
	var decoded strings.Builder
	hasEscapes := false
	for input.offset < n {
		b := source[input.offset]
		if b == '$' && input.offset+1 < n && source[input.offset+1] == '{' {
			contentEnd := input.offset
			input.offset += 2
			input.column += 2
			kind := TemplateMiddle
			if first {
				kind = TemplateHead
				input.templateFrames = append(input.templateFrames, templateFrame{start: start})
			}
			text := source[contentStart:contentEnd]
			if hasEscapes {
				text = decoded.String()
			}
			return Token{
				Kind: kind, Lexeme: source[start.Offset:input.offset], Text: text,
				Span: Span{Start: start, End: input.position()},
			}, nil
		}
		if b == '`' {
			contentEnd := input.offset
			input.offset++
			input.column++
			kind := String
			if !first {
				kind = TemplateTail
				input.templateFrames = input.templateFrames[:len(input.templateFrames)-1]
			}
			text := source[contentStart:contentEnd]
			if hasEscapes {
				text = decoded.String()
			}
			return Token{Kind: kind, Lexeme: source[start.Offset:input.offset], Text: text, Span: Span{Start: start, End: input.position()}}, nil
		}
		if b != '\\' {
			if b == '\r' && !hasEscapes {
				hasEscapes = true
				decoded.WriteString(source[contentStart:input.offset])
			}
			r, err := input.advance()
			if err != nil {
				return Token{}, err
			}
			if hasEscapes {
				decoded.WriteRune(r)
			}
			continue
		}
		if !hasEscapes {
			hasEscapes = true
			decoded.WriteString(source[contentStart:input.offset])
		}
		input.offset++
		input.column++
		escapeStart := input.position()
		escape, err := input.advance()
		if err != nil {
			return Token{}, err
		}
		switch escape {
		case '\n', '\r':
		case '`', '\\', '$', '/', '\'', '"':
			decoded.WriteRune(escape)
		case 'n':
			decoded.WriteByte('\n')
		case 'r':
			decoded.WriteByte('\r')
		case 't':
			decoded.WriteByte('\t')
		case 'b':
			decoded.WriteByte('\b')
		case 'f':
			decoded.WriteByte('\f')
		case 'v':
			decoded.WriteByte('\v')
		case '0':
			decoded.WriteByte(0)
		case 'x':
			value, err := input.consumeHex(escapeStart, 2)
			if err != nil {
				return Token{}, err
			}
			decoded.WriteRune(rune(value))
		case 'u':
			value, err := input.consumeUnicodeEscape(escapeStart)
			if err != nil {
				return Token{}, err
			}
			decoded.WriteRune(value)
		default:
			return Token{}, input.problem(escapeStart, fmt.Sprintf("unsupported template escape \\%c", escape))
		}
	}
	message := "unterminated template literal"
	if !first {
		message = "unterminated template substitution"
	}
	return Token{}, input.problem(start, message)
}

func (input *scanner) scanRegExp(start Position) (Token, error) {
	_, _ = input.advance()
	patternStart := input.offset
	escaped := false
	inClass := false
	for input.offset < len(input.source) {
		r, err := input.advance()
		if err != nil {
			return Token{}, err
		}
		if r == '\n' || r == '\r' {
			return Token{}, input.problem(start, "unterminated regular expression literal")
		}
		if escaped {
			escaped = false
			continue
		}
		if r == '\\' {
			escaped = true
			continue
		}
		if r == '[' {
			inClass = true
			continue
		}
		if r == ']' {
			inClass = false
			continue
		}
		if r != '/' || inClass {
			continue
		}
		patternEnd := input.offset - 1
		flagsStart := input.offset
		for input.offset < len(input.source) {
			flag, _ := input.peekRune()
			if !unicode.IsLetter(flag) {
				break
			}
			_, _ = input.advance()
		}
		return Token{
			Kind: RegExp, Lexeme: input.source[start.Offset:input.offset],
			Text: input.source[patternStart:patternEnd], Flags: input.source[flagsStart:input.offset],
			Span: Span{Start: start, End: input.position()},
		}, nil
	}
	return Token{}, input.problem(start, "unterminated regular expression literal")
}

func (input *scanner) consumeHex(start Position, count int) (uint64, error) {
	var value uint64
	for index := 0; index < count; index++ {
		r, _ := input.peekRune()
		digit := digitValue(r)
		if digit < 0 || digit >= 16 {
			return 0, input.problem(start, "malformed hexadecimal escape")
		}
		_, _ = input.advance()
		value = value*16 + uint64(digit)
	}
	return value, nil
}

func (input *scanner) consumeUnicodeEscape(start Position) (rune, error) {
	if input.offset < len(input.source) && input.source[input.offset] == '{' {
		_, _ = input.advance()
		digits := 0
		var value uint64
		for input.offset < len(input.source) && input.source[input.offset] != '}' {
			r, _ := input.peekRune()
			digit := digitValue(r)
			if digit < 0 || digit >= 16 || digits == 6 {
				return 0, input.problem(start, "malformed Unicode escape")
			}
			_, _ = input.advance()
			value = value*16 + uint64(digit)
			digits++
		}
		if digits == 0 || input.offset >= len(input.source) || input.source[input.offset] != '}' || value > utf8.MaxRune || value >= 0xd800 && value <= 0xdfff {
			return 0, input.problem(start, "invalid Unicode code point")
		}
		_, _ = input.advance()
		return rune(value), nil
	}
	value, err := input.consumeHex(start, 4)
	if err != nil {
		return 0, err
	}
	if value >= 0xd800 && value <= 0xdfff {
		return 0, input.problem(start, "surrogate escape requires a code-point escape")
	}
	return rune(value), nil
}

func (input *scanner) scanPunctuator(start Position) (Token, error) {
	source := input.source
	off := input.offset
	n := len(source)
	var kind Kind
	var lexeme string
	var width int
	switch source[off] {
	case '(':
		kind, lexeme, width = LeftParen, "(", 1
	case ')':
		kind, lexeme, width = RightParen, ")", 1
	case '{':
		kind, lexeme, width = LeftBrace, "{", 1
	case '}':
		kind, lexeme, width = RightBrace, "}", 1
	case '[':
		kind, lexeme, width = LeftBracket, "[", 1
	case ']':
		kind, lexeme, width = RightBracket, "]", 1
	case ';':
		kind, lexeme, width = Semicolon, ";", 1
	case ',':
		kind, lexeme, width = Comma, ",", 1
	case ':':
		kind, lexeme, width = Colon, ":", 1
	case '~':
		kind, lexeme, width = Tilde, "~", 1
	case '.':
		if off+2 < n && source[off+1] == '.' && source[off+2] == '.' {
			kind, lexeme, width = Ellipsis, "...", 3
		} else {
			kind, lexeme, width = Dot, ".", 1
		}
	case '?':
		if off+1 < n {
			switch source[off+1] {
			case '?':
				if off+2 < n && source[off+2] == '=' {
					kind, lexeme, width = NullishAssign, "??=", 3
				} else {
					kind, lexeme, width = Nullish, "??", 2
				}
			case '.':
				// ECMAScript reserves ?. for optional chaining only when the dot is
				// not followed by a decimal digit. Minifiers rely on this distinction
				// for compact conditionals such as condition?.82:1.
				if !(off+2 < n && source[off+2] >= '0' && source[off+2] <= '9') {
					kind, lexeme, width = OptionalChain, "?.", 2
				} else {
					kind, lexeme, width = Question, "?", 1
				}
			default:
				kind, lexeme, width = Question, "?", 1
			}
		} else {
			kind, lexeme, width = Question, "?", 1
		}
	case '=':
		if off+1 < n {
			switch source[off+1] {
			case '=':
				if off+2 < n && source[off+2] == '=' {
					kind, lexeme, width = StrictEqual, "===", 3
				} else {
					kind, lexeme, width = EqualEqual, "==", 2
				}
			case '>':
				kind, lexeme, width = Arrow, "=>", 2
			default:
				kind, lexeme, width = Assign, "=", 1
			}
		} else {
			kind, lexeme, width = Assign, "=", 1
		}
	case '!':
		if off+1 < n && source[off+1] == '=' {
			if off+2 < n && source[off+2] == '=' {
				kind, lexeme, width = StrictNotEqual, "!==", 3
			} else {
				kind, lexeme, width = BangEqual, "!=", 2
			}
		} else {
			kind, lexeme, width = Bang, "!", 1
		}
	case '+':
		if off+1 < n {
			switch source[off+1] {
			case '+':
				kind, lexeme, width = PlusPlus, "++", 2
			case '=':
				kind, lexeme, width = PlusAssign, "+=", 2
			default:
				kind, lexeme, width = Plus, "+", 1
			}
		} else {
			kind, lexeme, width = Plus, "+", 1
		}
	case '-':
		if off+1 < n {
			switch source[off+1] {
			case '-':
				kind, lexeme, width = MinusMinus, "--", 2
			case '=':
				kind, lexeme, width = MinusAssign, "-=", 2
			default:
				kind, lexeme, width = Minus, "-", 1
			}
		} else {
			kind, lexeme, width = Minus, "-", 1
		}
	case '*':
		if off+1 < n {
			switch source[off+1] {
			case '*':
				if off+2 < n && source[off+2] == '=' {
					kind, lexeme, width = StarStarAssign, "**=", 3
				} else {
					kind, lexeme, width = StarStar, "**", 2
				}
			case '=':
				kind, lexeme, width = StarAssign, "*=", 2
			default:
				kind, lexeme, width = Star, "*", 1
			}
		} else {
			kind, lexeme, width = Star, "*", 1
		}
	case '/':
		if off+1 < n && source[off+1] == '=' {
			kind, lexeme, width = SlashAssign, "/=", 2
		} else {
			kind, lexeme, width = Slash, "/", 1
		}
	case '%':
		if off+1 < n && source[off+1] == '=' {
			kind, lexeme, width = PercentAssign, "%=", 2
		} else {
			kind, lexeme, width = Percent, "%", 1
		}
	case '<':
		if off+1 < n {
			switch source[off+1] {
			case '<':
				if off+2 < n && source[off+2] == '=' {
					kind, lexeme, width = ShiftLeftAssign, "<<=", 3
				} else {
					kind, lexeme, width = ShiftLeft, "<<", 2
				}
			case '=':
				kind, lexeme, width = LessEqual, "<=", 2
			default:
				kind, lexeme, width = Less, "<", 1
			}
		} else {
			kind, lexeme, width = Less, "<", 1
		}
	case '>':
		if off+1 < n {
			switch source[off+1] {
			case '>':
				if off+2 < n {
					switch source[off+2] {
					case '>':
						if off+3 < n && source[off+3] == '=' {
							kind, lexeme, width = UnsignedShiftRightAssign, ">>>=", 4
						} else {
							kind, lexeme, width = UnsignedShiftRight, ">>>", 3
						}
					case '=':
						kind, lexeme, width = ShiftRightAssign, ">>=", 3
					default:
						kind, lexeme, width = ShiftRight, ">>", 2
					}
				} else {
					kind, lexeme, width = ShiftRight, ">>", 2
				}
			case '=':
				kind, lexeme, width = GreaterEqual, ">=", 2
			default:
				kind, lexeme, width = Greater, ">", 1
			}
		} else {
			kind, lexeme, width = Greater, ">", 1
		}
	case '&':
		if off+1 < n {
			switch source[off+1] {
			case '&':
				if off+2 < n && source[off+2] == '=' {
					kind, lexeme, width = AndAndAssign, "&&=", 3
				} else {
					kind, lexeme, width = AndAnd, "&&", 2
				}
			case '=':
				kind, lexeme, width = AmpersandAssign, "&=", 2
			default:
				kind, lexeme, width = Ampersand, "&", 1
			}
		} else {
			kind, lexeme, width = Ampersand, "&", 1
		}
	case '|':
		if off+1 < n {
			switch source[off+1] {
			case '|':
				if off+2 < n && source[off+2] == '=' {
					kind, lexeme, width = OrOrAssign, "||=", 3
				} else {
					kind, lexeme, width = OrOr, "||", 2
				}
			case '=':
				kind, lexeme, width = PipeAssign, "|=", 2
			default:
				kind, lexeme, width = Pipe, "|", 1
			}
		} else {
			kind, lexeme, width = Pipe, "|", 1
		}
	case '^':
		if off+1 < n && source[off+1] == '=' {
			kind, lexeme, width = CaretAssign, "^=", 2
		} else {
			kind, lexeme, width = Caret, "^", 1
		}
	}
	if width != 0 {
		input.offset += width
		input.column += uint32(width)
		return Token{Kind: kind, Lexeme: lexeme, Span: Span{Start: start, End: input.position()}}, nil
	}
	r, err := input.advance()
	if err != nil {
		return Token{}, err
	}
	if input.tolerant {
		return Token{Kind: Unknown, Lexeme: string(r), Span: Span{Start: start, End: input.position()}}, nil
	}
	return Token{}, input.problem(start, fmt.Sprintf("unexpected character %q", r))
}
