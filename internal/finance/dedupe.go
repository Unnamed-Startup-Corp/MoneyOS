package finance

import (
	"crypto/sha1"
	"encoding/hex"
	"strconv"
	"strings"

	"moneyos/internal/domain"
)

func DedupeKey(item domain.ParsedItem) string {
	if item.Kind != domain.ItemKindTransaction {
		return ""
	}
	parts := []string{
		item.Date,
		strconv.FormatInt(item.AmountMinor, 10),
		MerchantKey(item.Merchant),
		compact(item.Description),
	}
	raw := strings.Join(parts, "|")
	sum := sha1.Sum([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func compact(value string) string {
	value = strings.ToLower(value)
	var b strings.Builder
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	result := b.String()
	if len(result) > 48 {
		return result[:48]
	}
	return result
}
