package er

import "strings"

type attributeRow [4]string

func (a attribute) row() attributeRow {
	return attributeRow{genericText(a.typeName), genericText(a.name), strings.Join(a.keys, ", "), a.comment}
}

func (r attributeRow) label() string {
	return strings.TrimRight(strings.Join(r[:], "\t"), "\t")
}

func genericText(text string) string {
	if strings.Count(text, "~") < 2 {
		return text
	}
	var output strings.Builder
	parts := strings.Split(text, ",")
	for i := 0; i < len(parts); i++ {
		if i > 0 {
			output.WriteByte(',')
		}
		part := parts[i]
		if i+1 < len(parts) && strings.Count(part, "~") == 1 && strings.Count(parts[i+1], "~") == 1 {
			i++
			part += "," + parts[i]
		}
		count := strings.Count(part, "~")
		first := 0
		if count%2 != 0 && strings.HasPrefix(part, "~") {
			output.WriteByte('~')
			count--
			first++
		}
		seen := 0
		for j := first; j < len(part); j++ {
			ch := part[j]
			if ch == '~' {
				if seen < count/2 {
					ch = '<'
				} else if seen >= count-count/2 {
					ch = '>'
				}
				seen++
			}
			output.WriteByte(ch)
		}
	}
	return output.String()
}
