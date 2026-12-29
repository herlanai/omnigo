package baseui

import "testing"

func TestReplacementRuneBudgetAndInvalidUTF8(t *testing.T) {
	b := NewTextBuffer("a界🙂z")
	b.Limit = 5
	b.Select(3, 1)
	b.Replace("β中\xff\xff⚡")
	if b.String() != "aβ中�z" || b.caret != 4 || !b.Undo() || b.String() != "a界🙂z" || b.anchor != 3 || b.caret != 1 {
		t.Fatal("budget or history", b.String(), b.caret)
	}
	b.Limit = 4
	b.Select(2, 2)
	snapshot := b.Snapshot()
	b.Replace("文")
	if !b.Snapshot().Same(snapshot) || b.String() != "a界🙂z" {
		t.Fatal("zero insertion allowance")
	}
	b.Select(1, 3)
	b.Replace("日𐐷")
	if b.String() != "a日𐐷z" || b.caret != 3 {
		t.Fatal("exact length replacement", b.String())
	}
}
