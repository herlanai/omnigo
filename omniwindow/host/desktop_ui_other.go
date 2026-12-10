//go:build !darwin || (!arm64 && !amd64)

package host

import "github.com/herlanai/omnigo/omniwindow"

func OnUIThread() bool                          { return false }
func ActiveNativeWindow() uintptr               { return 0 }
func ConfigureDesktop(DesktopCallbacks) error   { return ErrUnsupported }
func SetApplicationMenu([]NativeMenuItem) error { return ErrUnsupported }
func SetDockMenu([]NativeMenuItem) error        { return ErrUnsupported }
func OpenDialogModal(omniwindow.FileDialogOptions) (omniwindow.FileDialogResult, error) {
	return omniwindow.FileDialogResult{}, ErrUnsupported
}
func SaveDialogModal(omniwindow.FileDialogOptions) (omniwindow.FileDialogResult, error) {
	return omniwindow.FileDialogResult{}, ErrUnsupported
}
func MessageDialogModal(omniwindow.MessageDialogOptions) (omniwindow.MessageDialogResult, error) {
	return omniwindow.MessageDialogResult{}, ErrUnsupported
}
