package mail

import (
	"sort"
	"strings"
)

// normaliseLanguageTag returns the BCP 47 (RFC 5646) canonical case of tag, and false when tag is
// not a well-formed language tag.
//
// Case-normalised, so a catalogue keyed on "mk" is not missed by a caller who passed "MK": the
// language in lower case, a script in title case, a region in upper case, everything else in
// lower case. Ill-formed input ("mk_MK", "macedonian" at ten letters, "not a tag") is refused here,
// where the caller's own mistake is still visible, rather than becoming a catalogue lookup that
// finds nothing and a [TemplateNotFoundError] naming a locale nobody asked for.
//
// This is the grammar only. Java's Locale.forLanguageTag silently drops a malformed tail ("en-US"
// followed by garbage keeps "en-US"); here any malformed subtag refuses the whole tag.
func normaliseLanguageTag(tag string) (string, bool) {
	parts := strings.Split(tag, "-")
	if !isAlpha(parts[0], 2, 8) {
		return "", false
	}
	out := []string{strings.ToLower(parts[0])}
	i := 1

	// Up to three extended-language subtags, which only follow a 2-3 letter language.
	for n := 0; n < 3 && i < len(parts) && len(parts[0]) <= 3 && isAlpha(parts[i], 3, 3); n++ {
		out = append(out, strings.ToLower(parts[i]))
		i++
	}
	if i < len(parts) && isAlpha(parts[i], 4, 4) {
		out = append(out, strings.ToUpper(parts[i][:1])+strings.ToLower(parts[i][1:]))
		i++
	}
	if i < len(parts) && (isAlpha(parts[i], 2, 2) || isDigits(parts[i], 3, 3)) {
		out = append(out, strings.ToUpper(parts[i]))
		i++
	}
	for i < len(parts) && isVariant(parts[i]) {
		out = append(out, strings.ToLower(parts[i]))
		i++
	}

	extensions := map[string]string{}
	for i < len(parts) && len(parts[i]) == 1 && isAlnum(parts[i], 1, 1) && !strings.EqualFold(parts[i], "x") {
		singleton := strings.ToLower(parts[i])
		j := i + 1
		for j < len(parts) && isAlnum(parts[j], 2, 8) {
			j++
		}
		if j == i+1 {
			return "", false // a singleton with nothing after it
		}
		if _, repeated := extensions[singleton]; repeated {
			return "", false
		}
		extensions[singleton] = strings.ToLower(strings.Join(parts[i:j], "-"))
		i = j
	}
	keys := make([]string, 0, len(extensions))
	for k := range extensions {
		keys = append(keys, k)
	}
	sort.Strings(keys) // Locale.toLanguageTag writes extensions in singleton order
	for _, k := range keys {
		out = append(out, extensions[k])
	}

	if i < len(parts) && strings.EqualFold(parts[i], "x") {
		j := i + 1
		for j < len(parts) && isAlnum(parts[j], 1, 8) {
			j++
		}
		if j == i+1 {
			return "", false
		}
		out = append(out, strings.ToLower(strings.Join(parts[i:j], "-")))
		i = j
	}
	if i != len(parts) {
		return "", false
	}
	return strings.Join(out, "-"), true
}

func isVariant(s string) bool {
	return isAlnum(s, 5, 8) || (len(s) == 4 && isDigitByte(s[0]) && isAlnum(s, 4, 4))
}

func isAlpha(s string, minLen, maxLen int) bool  { return inRange(s, minLen, maxLen, isAlphaByte) }
func isDigits(s string, minLen, maxLen int) bool { return inRange(s, minLen, maxLen, isDigitByte) }
func isAlnum(s string, minLen, maxLen int) bool {
	return inRange(s, minLen, maxLen, func(b byte) bool { return isAlphaByte(b) || isDigitByte(b) })
}

func inRange(s string, minLen, maxLen int, ok func(byte) bool) bool {
	if len(s) < minLen || len(s) > maxLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !ok(s[i]) {
			return false
		}
	}
	return true
}

func isAlphaByte(b byte) bool { return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') }
func isDigitByte(b byte) bool { return b >= '0' && b <= '9' }
