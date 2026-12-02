package games

import (
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"strings"
	"testing"
	"time"
)

func TestPlayableEndings(t *testing.T) {
	for _, tc := range []struct {
		name         string
		new          func() Session
		keys, ending string
	}{
		{"warehouse", warehouse, "cell/7 cell/12 cell/7 cell/8 cell/13", "货箱已归位"},
		{"lights", lights, "cell/0 cell/6 cell/11 cell/13", "全部熄灭"},
		{"defense", defense, "build wave build wave build wave wave build wave", "击退"},
		{"market", market, "buy buy buy buy next sell sell sell sell next buy buy buy buy next next next next next", "盈利目标达成"},
		{"duel", duel, "attack shield attack attack shield", "夺回"},
		{"golf", golf, "club/7 club/7 club/2", "进洞"},
		{"signal", signal, "visit/仓房 key battery visit/门厅 visit/塔顶 transmit", "救援成功"},
		{"maze", maze, "forward forward forward forward right forward forward forward forward", "已抵达"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := ui.NewSurface(720, 580, ui.NewTheme(false))
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			view := tc.new()
			mount := func() {
				t.Helper()
				if err := s.Mount(view()); err != nil {
					t.Fatal(err)
				}
			}
			mount()
			for _, key := range strings.Fields(tc.keys) {
				if !s.Focus(key) {
					t.Fatalf("unavailable: %s", key)
				}
				if err := s.Key(ui.KeyEvent{Key: "Enter"}); err != nil {
					t.Fatal(err)
				}
				mount()
			}
			for _, node := range s.Accessibility() {
				if node.ID == "score" && strings.Contains(node.Value, tc.ending) {
					return
				}
			}
			t.Fatalf("missing outcome %q", tc.ending)
		})
	}
}

func TestShootingOutcomes(t *testing.T) {
	for _, shoot := range []bool{true, false} {
		s := intercept{target: 2}
		for n := 0; n < 2400 && !s.done(); n++ {
			if shoot {
				s.lane = s.target
				s.fire()
			}
			s.step(time.Second / 60)
		}
		if !s.done() || shoot != (s.hits == 6) {
			t.Fatal(s)
		}
	}
}
