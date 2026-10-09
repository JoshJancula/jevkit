package sdlc

import "unicode/utf8"

const (
	sdlcKeyUp = 256 + iota
	sdlcKeyDown
	sdlcKeyLeft
	sdlcKeyRight
	sdlcKeyEscape
	keyPageUp
	keyPageDown
)

// keyDecoder incrementally consumes terminal escape sequences. Callers decide
// how long to wait for a standalone Escape and which navigation keys to use.
type keyDecoder struct {
	state      byte
	sequence   []byte
	pending    byte
	hasPending bool
}

func (p *keyDecoder) feed(b byte) (int, bool) {
	switch p.state {
	case 0:
		if b == 0x1b {
			p.state = 1
			return 0, false
		}
		return int(b), true
	case 1:
		p.state = 0
		if b == '[' || b == 'O' {
			p.state = 2
			p.sequence = p.sequence[:0]
			return 0, false
		}
		p.pending, p.hasPending = b, true
		return sdlcKeyEscape, true
	case 2:
		if len(p.sequence) >= 32 {
			p.state = 0
			return 0, false
		}
		p.sequence = append(p.sequence, b)
		if b < '@' || b > '~' {
			return 0, false
		}
		p.state = 0
		switch b {
		case 'A':
			return sdlcKeyUp, true
		case 'B':
			return sdlcKeyDown, true
		case 'C':
			return sdlcKeyRight, true
		case 'D':
			return sdlcKeyLeft, true
		}
		switch string(p.sequence) {
		case "5~":
			return keyPageUp, true
		case "6~":
			return keyPageDown, true
		}
	}
	return 0, false
}

// editLine handles byte input while deleting whole UTF-8 runes. The byte limit
// bounds retained guidance even when a multibyte rune arrives in several reads.
func editLine(draft []byte, key, limit int) ([]byte, bool) {
	switch key {
	case 0x7f, 0x08:
		if len(draft) == 0 {
			return draft, false
		}
		_, size := utf8.DecodeLastRune(draft)
		return draft[:len(draft)-size], true
	case 0x15:
		return draft[:0], len(draft) > 0
	default:
		if key == '\t' {
			key = ' '
		}
		if key >= 0x20 && key <= 255 && len(draft) < limit {
			return append(draft, byte(key)), true
		}
	}
	return draft, false
}
