package scene

import (
	"html"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const hrefDecodeRounds = 32

// ResourcePolicy describes the links and images a host permits for one drawing.
// Nil scheme lists use the defaults. A non-nil list replaces the defaults for
// absolute URLs. Relative addresses are eligible while their resource is enabled.
// Nil LinkRel uses noopener. A pointer to an empty string omits the attribute.
type ResourcePolicy struct {
	DisableLinks, DisableImages bool
	LinkSchemes, ImageSchemes   []string
	LinkRel                     *string
}

// SafeHref applies the default link policy.
func SafeHref(raw string) string { return (ResourcePolicy{}).Link(raw) }

// Link returns a safe link or an empty string. The default schemes are HTTP,
// HTTPS, mailto, and tel.
func (p ResourcePolicy) Link(raw string) string {
	if p.DisableLinks || raw == "" {
		return ""
	}
	schemes := p.LinkSchemes
	if schemes == nil {
		schemes = []string{"http", "https", "mailto", "tel"}
	}
	return resourceURL(raw, schemes)
}

// Image returns a safe image reference or an empty string. The default schemes
// are HTTP and HTTPS. The renderer never fetches the resource.
func (p ResourcePolicy) Image(raw string) string {
	if p.DisableImages || raw == "" {
		return ""
	}
	schemes := p.ImageSchemes
	if schemes == nil {
		schemes = []string{"http", "https"}
	}
	return resourceURL(raw, schemes)
}

// ResolveLink filters the navigable Href. An internal note also retains its
// name in Note, for display or note lookup even when navigation is refused.
func (p ResourcePolicy) ResolveLink(style Style) Style {
	if p.DisableLinks {
		style.Href, style.Note = "", ""
		return style
	}
	if style.Internal && style.Note == "" {
		style.Note = decodeEntities(style.Href)
	}
	style.Href = p.Link(style.Href)
	return style
}

func resourceURL(raw string, schemes []string) string {
	href := decodeHrefEntities(strings.TrimSpace(raw))
	if !allowedHref(href, schemes) {
		return ""
	}
	parsed, err := url.Parse(href)
	if err != nil {
		return ""
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https":
		if parsed.Hostname() == "" {
			return ""
		}
	case "mailto", "tel":
		if _, rest, _ := strings.Cut(href, ":"); strings.HasPrefix(rest, "//") {
			return ""
		}
	}

	// Some hosts decode a link before opening it. Check those forms while
	// preserving the escapes in the returned URL, including %26 in queries.
	for probe, round := href, 0; round < hrefDecodeRounds; round++ {
		decoded := strings.TrimSpace(decodeEntities(html.UnescapeString(unescapeURL(probe))))
		if decoded == probe {
			return href
		}
		if !allowedHref(decoded, schemes) {
			return ""
		}
		probe = decoded
	}
	return ""
}

func decodeHrefEntities(href string) string {
	for range hrefDecodeRounds {
		decoded := strings.TrimSpace(decodeEntities(href))
		if decoded == href {
			return href
		}
		href = decoded
	}
	return ""
}

func allowedHref(href string, schemes []string) bool {
	if href == "" || strings.HasPrefix(href, "//") || strings.ContainsRune(href, '\\') || !utf8.ValidString(href) {
		return false
	}
	for _, r := range href {
		if !xmlChar(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return false
		}
	}
	at := strings.IndexAny(href, ":/?#")
	if at < 0 || href[at] != ':' {
		return true
	}
	scheme := href[:at]
	if !schemeName.MatchString(scheme) {
		return false
	}
	switch strings.ToLower(scheme) {
	case "javascript", "data", "vbscript":
		return false
	}
	for _, allowed := range schemes {
		if strings.EqualFold(allowed, scheme) {
			return true
		}
	}
	return false
}

var schemeName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*$`)
var percentEscapes = regexp.MustCompile(`(?:%[0-9A-Fa-f]{2})+`)

func unescapeURL(value string) string {
	if !strings.ContainsRune(value, '%') {
		return value
	}
	if decoded, err := url.PathUnescape(value); err == nil {
		return decoded
	}
	// A literal percent sign in a decoded URL can appear among other escapes.
	return percentEscapes.ReplaceAllStringFunc(value, func(part string) string {
		decoded, _ := url.PathUnescape(part)
		return decoded
	})
}
