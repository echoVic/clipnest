package main

import (
	"errors"
	"log"
	"os"
	"time"

	"github.com/egoist/mygo"
)

const (
	panelMinWidth      = 420
	panelMinHeight     = 380
	panelMaxDimension  = 16384
	panelLayoutFile    = "panel-layout.json"
	panelLayoutVersion = 1
	panelSizeSaveDelay = 400 * time.Millisecond
)

type panelLayout struct {
	Version int `json:"version"`
	Width   int `json:"width"`
	Height  int `json:"height"`
}

func defaultPanelSize() mygo.Size {
	return mygo.Size{Width: panelWidth, Height: panelHeight}
}

func normalizePanelSize(s mygo.Size) mygo.Size {
	if s.Width <= 0 || s.Height <= 0 {
		return defaultPanelSize()
	}
	return mygo.Size{
		Width:  min(max(s.Width, panelMinWidth), panelMaxDimension),
		Height: min(max(s.Height, panelMinHeight), panelMaxDimension),
	}
}

func loadPanelSize(path string) (mygo.Size, error) {
	var cfg panelLayout
	if err := decodePrivateJSON(path, &cfg); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return defaultPanelSize(), nil
		}
		return defaultPanelSize(), err
	}
	if cfg.Version != panelLayoutVersion ||
		cfg.Width < panelMinWidth || cfg.Width > panelMaxDimension ||
		cfg.Height < panelMinHeight || cfg.Height > panelMaxDimension {
		return defaultPanelSize(), errors.New("窗口尺寸配置无效")
	}
	return mygo.Size{Width: cfg.Width, Height: cfg.Height}, nil
}

func savePanelSize(path string, s mygo.Size) error {
	size := normalizePanelSize(s)
	return writePrivateJSON(path, panelLayout{
		Version: panelLayoutVersion,
		Width:   size.Width,
		Height:  size.Height,
	})
}

func panelBoundsFor(area mygo.Rectangle, preferred mygo.Size) mygo.Rectangle {
	size := normalizePanelSize(preferred)
	width, height := min(size.Width, area.Width), min(size.Height, area.Height)
	return mygo.Rectangle{
		X:      area.X + max(0, (area.Width-width)/2),
		Y:      area.Y + max(0, (area.Height-height)/3),
		Width:  width,
		Height: height,
	}
}

func clampBoundsToArea(bounds, area mygo.Rectangle, fallback mygo.Size) mygo.Rectangle {
	if bounds.Width <= 0 || bounds.Height <= 0 || area.Width <= 0 || area.Height <= 0 {
		return panelBoundsFor(area, fallback)
	}
	minW := min(panelMinWidth, area.Width)
	minH := min(panelMinHeight, area.Height)
	w := min(max(bounds.Width, minW), area.Width)
	h := min(max(bounds.Height, minH), area.Height)
	x := min(max(bounds.X, area.X), area.X+area.Width-w)
	y := min(max(bounds.Y, area.Y), area.Y+area.Height-h)
	return mygo.Rectangle{X: x, Y: y, Width: w, Height: h}
}

func (d *Desktop) effectivePanelSize() mygo.Size {
	return normalizePanelSize(d.panelSize)
}

func (d *Desktop) panelResized() {
	if d.quitting || d.placingPanel || d.fullscreen || d.win == nil || !d.win.IsVisible() {
		return
	}
	w, h := d.win.Size()
	if w < panelMinWidth || h < panelMinHeight {
		return
	}
	next := normalizePanelSize(mygo.Size{Width: w, Height: h})
	if next == d.panelSize {
		return
	}
	d.panelSize = next
	d.schedulePanelSizeSave()
}

func (d *Desktop) schedulePanelSizeSave() {
	if d.panelLayoutPath == "" {
		return
	}
	d.panelSizeDirty = true
	if d.panelSizeTimer != nil {
		d.panelSizeTimer.Reset(panelSizeSaveDelay)
		return
	}
	d.panelSizeTimer = time.AfterFunc(panelSizeSaveDelay, func() {
		mygo.RunOnMain(func() {
			if !d.panelSizeDirty || d.quitting || d.panelLayoutPath == "" {
				return
			}
			path := d.panelLayoutPath
			size := d.panelSize
			d.panelSizeDirty = false
			go func() {
				d.panelLayoutMu.Lock()
				defer d.panelLayoutMu.Unlock()
				if err := savePanelSize(path, size); err != nil {
					log.Print("窗口尺寸配置保存失败：", err)
				}
			}()
		})
	})
}

func (d *Desktop) flushPanelSize() {
	if d.panelSizeTimer != nil {
		d.panelSizeTimer.Stop()
		d.panelSizeTimer = nil
	}
	if !d.panelSizeDirty || d.panelLayoutPath == "" {
		return
	}
	d.panelSizeDirty = false
	d.panelLayoutMu.Lock()
	defer d.panelLayoutMu.Unlock()
	if err := savePanelSize(d.panelLayoutPath, d.panelSize); err != nil {
		log.Print("窗口尺寸配置保存失败：", err)
	}
}

func (d *Desktop) displayWorkArea(bounds mygo.Rectangle) mygo.Rectangle {
	area := mygo.Screen.DisplayMatching(bounds).WorkArea
	if area.Width <= 0 || area.Height <= 0 {
		area = mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint()).WorkArea
	}
	return area
}

// SetFullscreen expands the panel to fill the active display's work area or
// restores its previous bounds.
func (d *Desktop) SetFullscreen(session uint64, fullscreen bool) (s PanelState, err error) {
	mygo.RunOnMain(func() {
		if session != d.session || d.win == nil || !d.win.IsVisible() || d.quitting {
			err = errors.New("面板已更新，请重新选择")
			return
		}
		if fullscreen == d.fullscreen {
			s = d.snapshot()
			return
		}
		if fullscreen {
			current := d.win.Bounds()
			area := d.displayWorkArea(current)
			if area.Width <= 0 || area.Height <= 0 {
				err = errors.New("无法获取当前屏幕区域")
				return
			}
			d.restoreBounds = current
			d.fullscreen = true
			d.placingPanel = true
			d.win.SetResizable(false)
			d.n.setCornerRadius(d.win.NativeHandle(), 0)
			d.win.SetBounds(area)
			d.placingPanel = false
		} else {
			area := d.displayWorkArea(d.win.Bounds())
			restored := clampBoundsToArea(d.restoreBounds, area, d.effectivePanelSize())
			d.fullscreen = false
			d.restoreBounds = mygo.Rectangle{}
			d.placingPanel = true
			d.win.SetResizable(true)
			d.n.setCornerRadius(d.win.NativeHandle(), panelRadius)
			d.win.SetBounds(restored)
			d.placingPanel = false
		}
		s = d.snapshot()
	})
	return
}
