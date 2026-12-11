package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"github.com/herlanai/omnigo/examples/studio/games"
	"strings"
)

//go:embed catalog-extra.json
var catalogExtra []byte

type record map[string]any

func catalog() error {
	var reference struct {
		Catalog []record `json:"catalog"`
	}
	var status, advanced struct {
		Controls []record `json:"controls"`
	}
	var baseline struct {
		Plugins []string `json:"plugins"`
	}
	var plugins struct {
		Plugins []record `json:"plugins"`
	}
	for _, r := range []struct {
		path  string
		value any
	}{
		{"docs/compatibility/controls/reference.json", &reference}, {"docs/compatibility/controls/status.json", &status},
		{"docs/compatibility/reference.json", &baseline}, {"omniui/plugins/status.json", &plugins}, {"docs/compatibility/controls/advanced.json", &advanced},
	} {
		if err := readJSON(r.path, r.value); err != nil {
			return err
		}
	}
	entries := []record{}
	for _, c := range reference.Catalog {
		for _, s := range status.Controls {
			if s["id"] == c["id"] {
				for k, v := range s {
					c[k] = v
				}
				break
			}
		}
		c["kind"] = "control"
		entries = append(entries, c)
	}
	for _, c := range advanced.Controls {
		c["group"] = "advanced"
		c["kind"] = "control"
		entries = append(entries, c)
	}
	for _, id := range baseline.Plugins {
		var plugin record
		for _, p := range plugins.Plugins {
			if p["id"] == id {
				plugin = p
				break
			}
		}
		if plugin == nil {
			return fmt.Errorf("missing plugin audit: %s", id)
		}
		plugin["id"] = "plugin/" + id
		plugin["group"] = "plugins"
		plugin["kind"] = "plugin"
		plugin["description"] = "已实现：" + joinItems(plugin["implemented"]) + "。尚缺：" + joinItems(plugin["remaining"])
		if id == "game" || id == "scene3d" {
			plugin["group"] = "games"
			plugin["description"] = "沿三条轨道接住水晶，在落点偏远时扩展接球板。"
			plugin["title"] = "接水晶 · 2D"
			plugin["genre"] = "动作街机"
			if id == "scene3d" {
				plugin["title"] = "接水晶 · 3D"
				plugin["genre"] = "透视动作"
				plugin["description"] = "在三条轨道上接水晶，或打开 Game Lab 编辑场景、绘制地块和试玩关卡。"
			}
		}
		entries = append(entries, plugin)
	}
	for _, c := range games.Controls {
		entries = append(entries, record{"id": c.ID, "title": c.Title, "group": "game-controls", "kind": "control", "description": c.Description, "symbol": c.Symbol, "status": "partial", "implementation": "omniui/plugins/game/" + c.Path})
	}
	for _, g := range games.Library {
		entries = append(entries, record{"id": g.ID, "title": g.Title, "group": "games", "genre": g.Genre, "description": g.Rules, "kind": "game", "status": "playable", "implementation": "examples/studio/games"})
	}
	var extra []record
	if err := json.Unmarshal(catalogExtra, &extra); err != nil {
		return err
	}
	entries = append(entries, extra...)
	return writeJSON("examples/studio/internal/catalog/catalog.json", entries)
}
func joinItems(value any) string {
	items, _ := value.([]any)
	s := make([]string, len(items))
	for i, v := range items {
		s[i], _ = v.(string)
	}
	return strings.Join(s, "；")
}
