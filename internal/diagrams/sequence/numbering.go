package sequence

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// Store hundredths so small steps stay exact across long sequences.
type numbering struct {
	next, step int64
	visible    bool
}

func (n *numbering) update(body sourcePart) error {
	switch {
	case body.text == "":
		n.visible = true
		return nil
	case strings.EqualFold(body.text, "off"):
		n.visible = false
		return nil
	}
	end := strings.IndexFunc(body.text, unicode.IsSpace)
	if end < 0 {
		end = len(body.text)
	}
	start, err := parseNumber(sourcePart{body.text[:end], body.at})
	if err != nil {
		return err
	}
	step := int64(100)
	if tail := body.suffix(end).trimmed(); tail.text != "" {
		step, err = parseNumber(tail)
		if err != nil {
			return err
		}
	}
	n.next, n.step, n.visible = start, step, true
	return nil
}

func (n *numbering) message(at position, always bool) (string, error) {
	var label string
	if n.visible || always {
		label = strconv.FormatInt(n.next/100, 10)
		if fraction := n.next % 100; fraction != 0 {
			label = strings.TrimSuffix(fmt.Sprintf("%s.%02d", label, fraction), "0")
		}
	}
	if n.next > math.MaxInt64-n.step {
		return "", at.semantic("Sequence message number exceeds the supported range.")
	}
	n.next += n.step
	return label, nil
}

func parseNumber(part sourcePart) (int64, error) {
	whole, fraction, decimal := strings.Cut(part.text, ".")
	if (decimal && fraction == "") || len(fraction) > 2 || strings.ContainsFunc(whole+fraction, func(r rune) bool {
		return r < '0' || r > '9'
	}) {
		return 0, part.at.syntax("Expected a number with at most two decimal places.")
	}
	value, err := strconv.ParseInt(whole+fraction+strings.Repeat("0", 2-len(fraction)), 10, 64)
	if err != nil {
		return 0, part.at.syntax("Sequence message number exceeds the supported range.")
	}
	return value, nil
}
