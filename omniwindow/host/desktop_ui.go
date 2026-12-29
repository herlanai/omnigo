package host

// NativeMenuItem is a UI-thread command description. Menus own their native
// resources; callbacks are never invoked after replacement/shutdown.
type NativeMenuItem struct {
	Label, Subtitle, Tooltip, Accelerator, Role string
	Disabled, Checked, Separator                bool
	Children                                    []NativeMenuItem
	Action                                      func()
}
type DesktopCallbacks struct {
	OpenFiles func([]string)
	OpenFile  func(string)
	OpenURL   func(string)
	CanQuit   func() bool
	Quit      func()
}
