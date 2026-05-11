package finance

import (
	"regexp"
	"strings"
)

var (
	upPrefix       = regexp.MustCompile(`(?i)\b(upi|imps|neft|rtgs|pos|ecom|debit card|credit card|vps|ach|nach|autopay|mandate)\b[/:\- ]*`)
	refPattern     = regexp.MustCompile(`(?i)\b(ref|rrn|utr|txn|transaction|order|id)[:/\- ]*[a-z0-9]+`)
	longDigitBlock = regexp.MustCompile(`\b\d{5,}\b`)
	spacePattern   = regexp.MustCompile(`\s+`)
)

func NormalizeMerchant(description string) string {
	value := strings.TrimSpace(description)
	if value == "" {
		return "Unknown"
	}
	value = strings.ReplaceAll(value, "_", " ")
	value = strings.ReplaceAll(value, "*", " ")
	value = strings.ReplaceAll(value, ".", " ")
	value = upPrefix.ReplaceAllString(value, "")
	value = refPattern.ReplaceAllString(value, "")
	value = longDigitBlock.ReplaceAllString(value, "")
	value = strings.Trim(value, "-/ ")
	value = spacePattern.ReplaceAllString(value, " ")
	value = strings.TrimSpace(value)
	if value == "" {
		return "Unknown"
	}
	lower := strings.ToLower(value)
	switch {
	case strings.Contains(lower, "swiggy"):
		return "Swiggy"
	case strings.Contains(lower, "zomato"):
		return "Zomato"
	case strings.Contains(lower, "amazon"):
		return "Amazon"
	case strings.Contains(lower, "flipkart"):
		return "Flipkart"
	case strings.Contains(lower, "uber"):
		return "Uber"
	case strings.Contains(lower, "ola"):
		return "Ola"
	case strings.Contains(lower, "netflix"):
		return "Netflix"
	case strings.Contains(lower, "spotify"):
		return "Spotify"
	case strings.Contains(lower, "zerodha"):
		return "Zerodha"
	case strings.Contains(lower, "groww"):
		return "Groww"
	default:
		return titleWords(value)
	}
}

func MerchantKey(merchant string) string {
	return strings.ToLower(spacePattern.ReplaceAllString(strings.TrimSpace(merchant), " "))
}

func titleWords(value string) string {
	words := strings.Fields(strings.ToLower(value))
	for i, word := range words {
		if len(word) == 0 {
			continue
		}
		words[i] = strings.ToUpper(word[:1]) + word[1:]
	}
	return strings.Join(words, " ")
}
