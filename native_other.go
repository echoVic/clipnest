//go:build !darwin && !windows

package main

import "errors"

type nativeBridge struct{}
type targetApp struct {
	PID      int
	Name     string
	BundleID string
}

var concealedFormats = []string(nil)

func openNative() (*nativeBridge, error)               { return &nativeBridge{}, nil }
func (*nativeBridge) Target() targetApp                { return targetApp{} }
func (*nativeBridge) Activate(targetApp) bool          { return false }
func (*nativeBridge) acquireForeground() func()        { return func() {} }
func (*nativeBridge) suspendAnimation(uintptr) func()  { return func() {} }
func (*nativeBridge) setCornerRadius(uintptr, float64) {}
func (*nativeBridge) Revision() int64                  { return -1 }
func (*nativeBridge) Empty() bool                      { return false }
func (*nativeBridge) ClipboardAccess() ClipboardAccess { return clipboardUnsupported }
func (*nativeBridge) Accessible() bool                 { return false }
func (*nativeBridge) autoPaste() bool                  { return false }
func (*nativeBridge) launchedAtLogin() bool            { return false }
func manualPasteHint() string                          { return "Ctrl+V" }
func (*nativeBridge) ReadyToPaste(targetApp) bool      { return false }
func (*nativeBridge) Application(string) (ExcludedApp, error) {
	return ExcludedApp{}, errors.New("排除应用仅适用于 macOS")
}
func (*nativeBridge) openApplicationPicker(uintptr) (*applicationPicker, error) {
	return nil, errors.New("排除应用仅适用于 macOS")
}
func (*nativeBridge) closeApplicationPicker(*applicationPicker) {}
func (*nativeBridge) Paste(targetApp) error {
	return errors.New("当前系统支持复制历史内容，请返回原应用手动粘贴")
}

// Without auto-paste there is no paste sequence.
func pasteAccelerator() string { return "" }
func (*nativeBridge) PasteHeld() error {
	return errors.New("当前系统不支持顺序粘贴")
}
