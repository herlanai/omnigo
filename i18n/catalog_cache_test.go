package i18n

import (
	"fmt"
	"math"
	"sync"
	"testing"

	"golang.org/x/text/language"
	"golang.org/x/text/message"
	"golang.org/x/text/number"
)

func TestCachedResolutionAndFallback(t *testing.T) {
	c, err := New("en-US", map[string]map[string]string{
		"de-CH": {"local": "Swiss"}, "de": {"local": "German", "parent": "Eltern"},
		"en-US": {"local": "US", "fallback": "{n, plural, one {# file} other {# files}}"},
		"en":    {"local": "English"}, "zh-Hant": {"local": "繁體"}, "zh-Hans": {"local": "简体"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, locale := range []string{"de", "de-CH", "de-AT", "DE-ch", "en-US", "en", "en-GB", "zh-Hans", "zh-Hant", "zh-TW", "zh-CN", "af", "und"} {
		tag := language.MustParse(locale)
		_, i, confidence := c.matcher.Match(tag)
		if confidence == language.No {
			i = 0
		}
		for range 2 {
			if got, err := c.Resolve(locale); err != nil || got != c.tags[i].String() {
				t.Errorf("%s resolved to %s, want %s (%v)", locale, got, c.tags[i], err)
			}
		}
	}
	if _, err := c.Resolve("--"); err == nil {
		t.Fatal("malformed locale accepted")
	}
	if got, err := c.Format("DE-ch", "parent", nil); err != nil || got != "Eltern" {
		t.Fatal(got, err)
	}
	if got, err := c.Format("de-CH", "fallback", map[string]any{"n": 1}); err != nil || got != "1 file" {
		t.Fatal(got, err)
	}
	if _, err := c.Format("de-CH", "missing", nil); err == nil {
		t.Fatal("accepted missing id")
	}
}

func TestCatalogConcurrentAliasesAndNumericFormats(t *testing.T) {
	raw := map[string]map[string]string{}
	for _, locale := range []string{"en", "de", "ar", "fa", "bn", "fr", "ja", "hi", "en-u-nu-arab", "zh-Hant"} {
		raw[locale] = map[string]string{"n": "{n, number}", "p": "{n, plural, =0 {none} one {# file} other {# files}}"}
	}
	c, err := New("en", raw)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for j := range 12 {
		wg.Go(func() {
			for k := range 100 {
				locale := fmt.Sprintf("en-x-cache-%d-%d", j, k)
				if got, err := c.Format(locale, "p", map[string]any{"n": k}); err != nil || (k == 0 && got != "none") || (k == 1 && got != "1 file") || (k > 1 && got != fmt.Sprintf("%d files", k)) {
					t.Errorf("%s: %s %v", locale, got, err)
					return
				}
			}
		})
	}
	wg.Wait()
	if len(c.aliases.entries) > 64 {
		t.Fatal("unbounded locale cache")
	}
	for _, locale := range c.Languages() {
		actual, err := c.Resolve(locale)
		if err != nil {
			t.Fatal(err)
		}
		p := message.NewPrinter(language.MustParse(actual))
		for _, n := range []float64{0, math.Copysign(0, -1), -1, 1, 12, 99, 102, 999, 1000, 0.3, 1e8} {
			got, err := c.Format(locale, "n", map[string]any{"n": n})
			if expected := p.Sprintf("%v", number.Decimal(n)); err != nil || got != expected {
				t.Errorf("%s %v: %q, want %q (%v)", locale, n, got, expected, err)
			}
		}
	}
}
