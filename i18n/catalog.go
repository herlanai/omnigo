package i18n

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"sort"
	"strings"
	"sync"

	"golang.org/x/text/language"
)

type Catalog struct {
	locales  map[string]*catalogLocale
	resolved map[string]*catalogLocale
	tags     []language.Tag
	matcher  language.Matcher
	aliases  *localeAliases
}

type catalogLocale struct {
	tag         language.Tag
	name        string
	messages    map[string][]segment
	fallback    []*catalogLocale
	latinDigits func() bool
}

// Only non-canonical lookup strings need synchronization. Keep the cache
// bounded even when a service receives a different locale on every request.
type localeAliases struct {
	sync.RWMutex
	entries map[string]*catalogLocale
}

// Load reads JSON/ARB catalogs named by BCP47 tag. It rejects malformed messages
// before returning an immutable catalog, suitable for sharing between windows.
func Load(fsys fs.FS, dir, source string) (*Catalog, error) {
	files, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, err
	}
	raw := map[string]map[string]string{}
	for _, file := range files {
		if file.IsDir() || (!strings.HasSuffix(file.Name(), ".json") && !strings.HasSuffix(file.Name(), ".arb")) {
			continue
		}
		b, err := fs.ReadFile(fsys, path.Join(dir, file.Name()))
		if err != nil {
			return nil, err
		}
		if len(b) > 8<<20 {
			return nil, fmt.Errorf("i18n: catalog too large")
		}
		locale := strings.TrimSuffix(file.Name(), path.Ext(file.Name()))
		if _, ok := raw[locale]; ok {
			return nil, fmt.Errorf("i18n: duplicate catalog %s", locale)
		}
		msgs, err := decode(b, locale)
		if err != nil {
			return nil, err
		}
		raw[locale] = msgs
	}
	return New(source, raw)
}
func decode(data []byte, locale string) (map[string]string, error) {
	return decodeCatalog(data, locale, nil)
}

// A diagnostic consumer can continue after semantic errors in an otherwise
// readable JSON object. Runtime loading passes nil and remains fail-fast.
func decodeCatalog(data []byte, locale string, issue func(string, int, error)) (result map[string]string, err error) {
	d := json.NewDecoder(bytes.NewReader(data))
	location := nextJSONToken(data, 0)
	var lines sourceLines
	line := func() int {
		if lines == nil {
			lines = indexLines(data)
		}
		return lines.at(location)
	}
	defer func() {
		if err == nil {
			return
		}
		var syntax *json.SyntaxError
		if errors.As(err, &syntax) {
			// Decoder mixes Token and Decode calls; its SyntaxError offset is
			// not necessarily absolute in that mode. Validate the original
			// document to locate the byte independently of token consumption.
			var document json.RawMessage
			if validation := json.Unmarshal(data, &document); errors.As(validation, &syntax) {
				location = syntax.Offset - 1
			}
		} else if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) {
			location = int64(len(data))
		}
		err = &catalogLocationError{cause: err, line: line()}
	}()
	token, err := d.Token()
	if err != nil || token != json.Delim('{') {
		return nil, fmt.Errorf("i18n: catalog must be object")
	}
	out := map[string]string{}
	seen := map[string]bool{}
	for d.More() {
		location = nextJSONToken(data, d.InputOffset())
		token, err := d.Token()
		if err != nil {
			return nil, err
		}
		key := token.(string)
		duplicate := seen[key]
		seen[key] = true
		var raw json.RawMessage
		if err = d.Decode(&raw); err != nil {
			return nil, err
		}
		if duplicate {
			problem := fmt.Errorf("i18n: duplicate key %s", key)
			if issue == nil {
				return nil, problem
			}
			issue(key, line(), problem)
			continue
		}
		if strings.HasPrefix(key, "@") {
			if key == "@@locale" {
				var s string
				if err = json.Unmarshal(raw, &s); err != nil || s != locale {
					problem := fmt.Errorf("i18n: ARB locale does not match file")
					if issue == nil {
						return nil, problem
					}
					issue(key, line(), problem)
				}
			}
			continue
		}
		var value string
		if err = json.Unmarshal(raw, &value); err != nil {
			problem := fmt.Errorf("i18n: %s must be string", key)
			if issue == nil {
				return nil, problem
			}
			issue(key, line(), problem)
			continue
		}
		out[key] = value
	}
	if _, err = d.Token(); err != nil {
		return nil, err
	}
	location = nextJSONToken(data, d.InputOffset())
	if _, err = d.Token(); err != io.EOF {
		return nil, fmt.Errorf("i18n: trailing catalog data")
	}
	return out, nil
}
func New(source string, raw map[string]map[string]string) (*Catalog, error) {
	tag, err := language.Parse(source)
	if err != nil {
		return nil, err
	}
	c := &Catalog{locales: map[string]*catalogLocale{}, aliases: &localeAliases{entries: map[string]*catalogLocale{}}}
	names := make([]string, 0, len(raw))
	for name := range raw {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		t, err := language.Parse(name)
		if err != nil {
			return nil, err
		}
		key := t.String()
		if _, ok := c.locales[key]; ok {
			return nil, fmt.Errorf("i18n: duplicate normalized locale %s", key)
		}
		messages := map[string][]segment{}
		for id, text := range raw[name] {
			if id == "" || strings.HasPrefix(id, "@") {
				return nil, fmt.Errorf("i18n: invalid message id")
			}
			compiled, err := compile(text)
			if err != nil {
				return nil, fmt.Errorf("%s/%s: %w", key, id, err)
			}
			messages[id] = compiled
		}
		c.locales[key] = &catalogLocale{tag: t, name: key, messages: messages, latinDigits: sync.OnceValue(func() bool { return usesLatinDigits(t) })}
	}
	base := c.locales[tag.String()]
	if base == nil {
		return nil, fmt.Errorf("i18n: source catalog missing")
	}
	c.tags = append(c.tags, tag)
	for _, name := range names {
		t, _ := language.Parse(name)
		if t != tag {
			c.tags = append(c.tags, t)
		}
	}
	c.matcher = language.NewMatcher(c.tags)
	// Match even exact spellings once. Language matching can prefer the
	// source region when both it and its base language are installed.
	c.resolved = make(map[string]*catalogLocale, len(c.tags))
	for _, tag := range c.tags {
		c.resolved[tag.String()] = c.match(tag)
	}
	// Each message uses the language of the catalog that actually supplied
	// it, including plural rules and number formatting after fallback.
	for _, l := range c.locales {
		haveSource := l == base
		for t := l.tag; t != language.Und && t.Parent() != t; {
			t = t.Parent()
			if parent := c.locales[t.String()]; parent != nil && parent != l {
				l.fallback = append(l.fallback, parent)
				haveSource = haveSource || parent == base
			}
		}
		if !haveSource {
			l.fallback = append(l.fallback, base)
		}
	}
	return c, nil
}
func (c *Catalog) Languages() []string {
	out := make([]string, len(c.tags))
	for i, t := range c.tags {
		out[i] = t.String()
	}
	return out
}
func (c *Catalog) Resolve(locale string) (string, error) {
	l, err := c.resolve(locale)
	if err != nil {
		return "", err
	}
	return l.name, nil
}
func (c *Catalog) resolve(locale string) (*catalogLocale, error) {
	if l := c.resolved[locale]; l != nil {
		return l, nil
	}
	c.aliases.RLock()
	l := c.aliases.entries[locale]
	c.aliases.RUnlock()
	if l != nil {
		return l, nil
	}
	t, err := language.Parse(locale)
	if err != nil {
		return nil, err
	}
	l = c.match(t)
	if len(locale) <= 128 {
		c.aliases.Lock()
		if len(c.aliases.entries) < 64 {
			c.aliases.entries[strings.Clone(locale)] = l
		}
		c.aliases.Unlock()
	}
	return l, nil
}

func (c *Catalog) match(t language.Tag) *catalogLocale {
	_, index, confidence := c.matcher.Match(t)
	if confidence == language.No {
		index = 0
	}
	return c.locales[c.tags[index].String()]
}
func (c *Catalog) Format(locale, id string, args map[string]any) (string, error) {
	l, err := c.resolve(locale)
	if err != nil {
		return "", err
	}
	nodes, ok := l.messages[id]
	if !ok {
		for _, parent := range l.fallback {
			if nodes, ok = parent.messages[id]; ok {
				l = parent
				break
			}
		}
		if !ok {
			return "", fmt.Errorf("i18n: unknown message %q", id)
		}
	}
	if len(nodes) == 1 && nodes[0].kind == "" {
		return nodes[0].text, nil
	}
	var out strings.Builder
	if err := render(nodes, l, args, nil, &out); err != nil {
		return "", err
	}
	return out.String(), nil
}

// Translator belongs to one UI goroutine. Switch language through dispatch when
// called by a worker; listeners execute synchronously on the caller's UI thread.
type Translator struct {
	catalog   *Catalog
	locale    string
	listeners map[uint64]func()
	next      uint64
}

func (c *Catalog) Translator(locale string) (*Translator, error) {
	s, err := c.Resolve(locale)
	if err != nil {
		return nil, err
	}
	return &Translator{catalog: c, locale: s, listeners: map[uint64]func(){}}, nil
}
func (t *Translator) Language() string { return t.locale }
func (t *Translator) Text(id string, args map[string]any) (string, error) {
	return t.catalog.Format(t.locale, id, args)
}
func (t *Translator) SetLanguage(locale string) error {
	s, err := t.catalog.Resolve(locale)
	if err != nil {
		return err
	}
	if s == t.locale {
		return nil
	}
	t.locale = s
	ids := make([]uint64, 0, len(t.listeners))
	for id := range t.listeners {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		if fn := t.listeners[id]; fn != nil {
			fn()
		}
	}
	return nil
}
func (t *Translator) Subscribe(fn func()) func() {
	if fn == nil {
		return func() {}
	}
	t.next++
	id := t.next
	t.listeners[id] = fn
	return func() { delete(t.listeners, id) }
}
func (t *Translator) RTL() bool {
	tag, _ := language.Parse(t.locale)
	script, _ := tag.Script()
	switch script.String() {
	case "Arab", "Hebr", "Thaa", "Nkoo", "Adlm", "Syrc":
		return true
	}
	return false
}
