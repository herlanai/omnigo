package games

// Control describes an independently launchable native demo. IDs are shared
// by the catalog generator and the Studio window factory.
type Control struct {
	ID, Title, Symbol, Path, Description string
}

var Controls = []Control{
	{"game-control/physics", "刚体关卡编辑器", "gameui.PlacementEditor · rigid2d.World", "ui/placement.go", "拖动弹珠、挡板或接收槽，调整斜坡角度后试玩。通过场景 JSON 保存或导入关卡。"},
	{"game-control/navigation", "2D 碰撞与寻路", "game.CharacterBody2D · Area2D · AStarGrid2D", "space2d.go", "沿绿点走向终点，或向右冲刺测试闸门碰撞。点击地图内格增删墙体，聚焦地图后可用方向键移动。"},
	{"game-control/model", "3D 模型查看器", "gameui.Viewer", "ui/viewer.go", "加载 glTF 水晶模型，拖动旋转，使用按钮缩放和复位。"},
	{"game-control/stick", "虚拟摇杆与小地图", "gameui.Stick · MiniMap", "ui/controls.go", "拖动摇杆，观察方向数值和地图标记。松开后自动回中。"},
	{"game-control/sprite", "精灵动画", "gameui.Sprite · game.Clip", "ui/controls.go", "使用图集播放像素水晶动画，暂停后可逐帧检查。"},
	{"game-control/hud", "生命值与技能栏", "gameui.HealthBar · SkillBar", "ui/hud.go", "切换技能，观察生命值和冷却状态。可手动推进模拟时间。"},
	{"game-control/gear", "背包与装备", "gameui.Inventory", "ui/hud.go", "点击背包中的物品进行装备，再点击装备槽卸下。可查看模型资源列表。"},
	{"game-control/scene", "3D 场景编辑器", "gameui.SceneEditor", "ui/editor.go", "拖动水晶并旋转选中的物体，切换到 Play 试玩。"},
	{"game-control/tiles", "地块地图编辑器", "gameui.MapEditor", "ui/editor.go", "选择地块，拖动绘制、擦除或撤销。切换到 Scene 查看地面变化。"},
	{"game-control/play", "角色、音效与性能", "gameui.Profile · gameaudio.Mixer", "ui/hud.go", "用摇杆移动角色，跳跃时观察粒子、碰撞和性能采样。可开启空间音效。"},
	{"game-control/data", "关卡导入与导出", "gameui.Level", "ui/level.go", "导出当前场景和地图布局，编辑 JSON 后导入并切回场景检查。"},
	{"game-control/metal", "Metal 混合渲染", "gamegpu.Renderer", "gpu/game.go", "在 macOS 上启动 GPU 预览，观察共享网格实例和叠加的图集精灵。"},
}
