package rec

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	Len     = 321
	TextLen = 280
	HashLen = 16
	MaxID   = 99999999
	Genesis = "0000000000000000"

	DateLayout = "2006-01-02"
	DateLen    = 10

	idOff       = 1
	idLen       = 8
	dateOff     = 10
	salienceOff = 21
	hashOff     = 23
	textOff     = 40
)

var separators = [...]int{9, 20, 22, 39}

var (
	ErrTextEmpty     = errors.New("a memory needs text")
	ErrTextTooLong   = errors.New("a memory holds at most 280 bytes")
	ErrTextMultiline = errors.New("a memory is one line")
	ErrTextNotUTF8   = errors.New("a memory must be valid utf-8")
	ErrIDOutOfRange  = errors.New("id outside 0..99999999")
	ErrBadDate       = errors.New("date must be a real YYYY-MM-DD")
	ErrBadHash       = errors.New("hash must be 16 lowercase hex characters")
	ErrCorruptRecord = errors.New("corrupt record")
	ErrChainMismatch = errors.New("chain hash mismatch")
)

type Record struct {
	ID      int
	Date    string
	Salient bool
	Hash    string
	Text    string
}

func Offset(id int) int64 {
	return int64(id) * Len
}

func Encode(r Record, prev string) ([]byte, error) {
	if err := ValidHash(prev); err != nil {
		return nil, fmt.Errorf("predecessor hash %q: %w", prev, err)
	}

	buf, err := layout(r)
	if err != nil {
		return nil, err
	}

	copy(buf[hashOff:hashOff+HashLen], chain(prev, buf))

	return buf, nil
}

func Decode(b []byte) (Record, error) {
	if len(b) != Len {
		return Record{}, fmt.Errorf("%d bytes instead of %d: %w", len(b), Len, ErrCorruptRecord)
	}

	if b[0] != '#' || b[Len-1] != '\n' {
		return Record{}, fmt.Errorf("framing bytes: %w", ErrCorruptRecord)
	}

	for _, off := range separators {
		if b[off] != ' ' {
			return Record{}, fmt.Errorf("separator at offset %d: %w", off, ErrCorruptRecord)
		}
	}

	id, err := strconv.Atoi(string(b[idOff : idOff+idLen]))
	if err != nil || id < 0 || id > MaxID {
		return Record{}, fmt.Errorf("id field %q: %w", b[idOff:idOff+idLen], ErrCorruptRecord)
	}

	date := string(b[dateOff : dateOff+DateLen])
	if err := ValidDate(date); err != nil {
		return Record{}, fmt.Errorf("date field %q: %w", date, ErrCorruptRecord)
	}

	if b[salienceOff] != '0' && b[salienceOff] != '1' {
		return Record{}, fmt.Errorf("salience field %q: %w", b[salienceOff], ErrCorruptRecord)
	}

	hash := string(b[hashOff : hashOff+HashLen])
	if err := ValidHash(hash); err != nil {
		return Record{}, fmt.Errorf("hash field %q: %w", hash, ErrCorruptRecord)
	}

	text, err := ReadPadded(b[textOff : textOff+TextLen])
	if err != nil {
		return Record{}, fmt.Errorf("text field (%v): %w", err, ErrCorruptRecord)
	}

	return Record{ID: id, Date: date, Salient: b[salienceOff] == '1', Hash: hash, Text: text}, nil
}

func Verify(r Record, prev string) error {
	buf, err := Encode(r, prev)
	if err != nil {
		return fmt.Errorf("re-encoding #%d: %w", r.ID, err)
	}

	if string(buf[hashOff:hashOff+HashLen]) != r.Hash {
		return fmt.Errorf("#%d: %w", r.ID, ErrChainMismatch)
	}

	return nil
}

func ValidHash(h string) error {
	if len(h) != HashLen {
		return ErrBadHash
	}

	for i := range len(h) {
		c := h[i]

		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return ErrBadHash
		}
	}

	return nil
}

func ValidDate(d string) error {
	if len(d) != DateLen {
		return ErrBadDate
	}

	parsed, err := time.Parse(DateLayout, d)
	if err != nil || parsed.Format(DateLayout) != d {
		return ErrBadDate
	}

	return nil
}

func layout(r Record) ([]byte, error) {
	if r.ID < 0 || r.ID > MaxID {
		return nil, fmt.Errorf("id %d: %w", r.ID, ErrIDOutOfRange)
	}

	if err := ValidDate(r.Date); err != nil {
		return nil, fmt.Errorf("date %q: %w", r.Date, err)
	}

	text, err := CleanText(r.Text)
	if err != nil {
		return nil, err
	}

	buf := make([]byte, Len)
	for i := range buf {
		buf[i] = ' '
	}

	buf[0] = '#'

	copy(buf[idOff:], fmt.Sprintf("%0*d", idLen, r.ID))
	copy(buf[dateOff:], r.Date)

	buf[salienceOff] = salienceByte(r.Salient)

	copy(buf[textOff:], text)

	buf[Len-1] = '\n'

	return buf, nil
}

func CleanText(raw string) (string, error) {
	if !utf8.ValidString(raw) {
		return "", ErrTextNotUTF8
	}

	if strings.ContainsAny(raw, "\n\r") {
		return "", ErrTextMultiline
	}

	text := strings.TrimSpace(raw)
	if text == "" {
		return "", ErrTextEmpty
	}

	if len(text) > TextLen {
		return "", fmt.Errorf("%d bytes: %w", len(text), ErrTextTooLong)
	}

	return text, nil
}

func ReadPadded(field []byte) (string, error) {
	if !utf8.Valid(field) {
		return "", ErrTextNotUTF8
	}

	if strings.ContainsAny(string(field), "\n\r") {
		return "", ErrTextMultiline
	}

	text := strings.TrimRight(string(field), " ")
	if text == "" {
		return "", ErrTextEmpty
	}

	return text, nil
}

func chain(prev string, buf []byte) []byte {
	sum := sha256.New()
	sum.Write([]byte(prev))
	sum.Write(buf[idOff : salienceOff+1])
	sum.Write(buf[textOff : textOff+TextLen])

	digest := sum.Sum(nil)
	out := make([]byte, hex.EncodedLen(HashLen/2))

	hex.Encode(out, digest[:HashLen/2])

	return out
}

func salienceByte(salient bool) byte {
	if salient {
		return '1'
	}

	return '0'
}
