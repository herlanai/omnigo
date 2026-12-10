package baseui

import "testing"

func TestCodeBlockOptionalCopyIcon(t *testing.T) {
	source := "\tfirst\n\nlast\n"
	for _, icon := range []bool{false, true} {
		state := &CodeBlockState{}
		if icon {
			state.CopyIcon = menuTestIcon{}
		}
		copied := ""
		surface, _ := NewSurface(400, 220, NewTheme(false))
		defer surface.Close()
		block := CodeBlock("code", "Go", source, state, 0, func(value string) { copied = value })
		if err := surface.Mount(block); err != nil {
			t.Fatal(err)
		}
		button := surface.entries[surface.index["code/copy"]].element
		if button.label != "Copy" {
			t.Fatal("copy lost accessible label")
		}
		if icon {
			if button.text != "" || button.iconSource == nil {
				t.Fatal("icon action still shows a caption")
			}
			tooltip := false
			for _, control := range block.children[0].children {
				if control.id == "code/copy-tooltip" {
					tooltip = true
				}
			}
			if !tooltip {
				t.Fatal("missing icon tooltip")
			}
		} else if button.text != "Copy" {
			t.Fatal("default copy appearance changed")
		}
		if !surface.Focus("code/copy") {
			t.Fatal("copy action not focusable")
		}
		if err := surface.Key(KeyEvent{Key: "Enter"}); err != nil {
			t.Fatal(err)
		}
		if copied != source {
			t.Fatalf("copy changed source bytes: %q", copied)
		}
		copied = ""
		surface.Mount(CodeBlock("code", "Go", source, state, 0, func(value string) { copied = value }).Disabled(true))
		surface.Key(KeyEvent{Key: "Enter"})
		if copied != "" {
			t.Fatal("disabled code block copied")
		}
	}
}
