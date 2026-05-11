package finance

import (
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var amountCleaner = regexp.MustCompile(`[^0-9.\-()]`)

func ParseINRMinor(raw string) (int64, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return 0, errors.New("empty amount")
	}
	negative := strings.Contains(value, "(") && strings.Contains(value, ")")
	value = strings.ReplaceAll(value, ",", "")
	value = strings.ReplaceAll(value, "INR", "")
	value = strings.ReplaceAll(value, "Rs.", "")
	value = strings.ReplaceAll(value, "Rs", "")
	value = strings.ReplaceAll(value, "₹", "")
	value = amountCleaner.ReplaceAllString(value, "")
	value = strings.Trim(value, "()")
	if value == "" || value == "-" {
		return 0, errors.New("invalid amount")
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, err
	}
	if negative && parsed > 0 {
		parsed = -parsed
	}
	return int64(math.Round(parsed * 100)), nil
}

func FormatINRMinor(amount int64) string {
	sign := ""
	if amount < 0 {
		sign = "-"
		amount = -amount
	}
	rupees := amount / 100
	paise := amount % 100
	return sign + "INR " + formatIndianNumber(rupees) + "." + twoDigits(paise)
}

func AbsMinor(amount int64) int64 {
	if amount < 0 {
		return -amount
	}
	return amount
}

func formatIndianNumber(n int64) string {
	raw := strconv.FormatInt(n, 10)
	if len(raw) <= 3 {
		return raw
	}
	last := raw[len(raw)-3:]
	prefix := raw[:len(raw)-3]
	parts := []string{}
	for len(prefix) > 2 {
		parts = append([]string{prefix[len(prefix)-2:]}, parts...)
		prefix = prefix[:len(prefix)-2]
	}
	if prefix != "" {
		parts = append([]string{prefix}, parts...)
	}
	return strings.Join(parts, ",") + "," + last
}

func twoDigits(n int64) string {
	if n < 10 {
		return "0" + strconv.FormatInt(n, 10)
	}
	return strconv.FormatInt(n, 10)
}
