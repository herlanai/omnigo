package media

import (
	"testing"
	"time"
)

func TestCaptions(t *testing.T) {
	c, err := ParseCaptions("\ufeffWEBVTT\r\n\r\n00:00.000 --> 00:01.000 align:start\nA\n\n2\n00:00:00,500 --> 00:00:02,000\n字\n幕")
	if err != nil || c.At(500*time.Millisecond) != "A\n字\n幕" || c.At(time.Second) != "字\n幕" || c.At(2*time.Second) != "" {
		t.Fatal(c, err)
	}
	if _, err = ParseCaptions("00:02.000 --> 00:01.000\nx"); err == nil {
		t.Fatal("backwards cue")
	}
}

func TestPages(t *testing.T) {
	p, err := (Captions{{0, 3 * time.Second, "中文字幕\nhi go"}}).Pages(4, 1)
	if err != nil || len(p) != 4 || p[0].Text != "中文" || p[1].Text != "字幕" || p[2].Text != "hi" || p[3].Text != "go" || p[3].End != 3*time.Second {
		t.Fatal(p, err)
	}
}
