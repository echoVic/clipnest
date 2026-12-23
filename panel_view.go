package main

import (
	"errors"
	"log"
	"os"
	"time"

	"github.com/egoist/mygo"
)

const (
	panelViewFile      = "panel-view.json"
	panelViewVersion   = 1
	panelViewSaveDelay = 200 * time.Millisecond

	startViewHistory = "history"
	startViewPhrases = "phrases"
	startViewLast    = "last"
)

type panelViewConfig struct {
	Version   int    `json:"version"`
	StartView string `json:"startView"`
	LastView  string `json:"lastView,omitempty"`
}

func validStartView(v string) bool {
	return v == startViewHistory || v == startViewPhrases || v == startViewLast
}

func validPanelView(v string) bool {
	return v == startViewHistory || v == startViewPhrases
}

func normalizeStartView(v string) string {
	if validStartView(v) {
		return v
	}
	return startViewHistory
}

func normalizePanelView(v string) string {
	if validPanelView(v) {
		return v
	}
	return startViewHistory
}

func defaultPanelViewConfig() panelViewConfig {
	return panelViewConfig{
		Version:   panelViewVersion,
		StartView: startViewHistory,
		LastView:  startViewHistory,
	}
}

func resolveStartView(startView, lastView string) string {
	switch normalizeStartView(startView) {
	case startViewPhrases:
		return startViewPhrases
	case startViewLast:
		return normalizePanelView(lastView)
	default:
		return startViewHistory
	}
}

func loadPanelViewConfig(path string) (panelViewConfig, error) {
	var cfg panelViewConfig
	if err := decodePrivateJSON(path, &cfg); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return defaultPanelViewConfig(), nil
		}
		return defaultPanelViewConfig(), err
	}
	if cfg.Version != panelViewVersion || !validStartView(cfg.StartView) || (cfg.LastView != "" && !validPanelView(cfg.LastView)) {
		return defaultPanelViewConfig(), errors.New("默认显示配置无效")
	}
	cfg.LastView = normalizePanelView(cfg.LastView)
	return cfg, nil
}

func savePanelViewConfig(path string, cfg panelViewConfig) error {
	if !validStartView(cfg.StartView) {
		return errors.New("无效的默认显示设置")
	}
	if cfg.LastView != "" && !validPanelView(cfg.LastView) {
		return errors.New("无效的页面设置")
	}
	return writePrivateJSON(path, panelViewConfig{
		Version:   panelViewVersion,
		StartView: cfg.StartView,
		LastView:  normalizePanelView(cfg.LastView),
	})
}

func (d *Desktop) schedulePanelViewSave() {
	if d.panelViewPath == "" {
		return
	}
	d.panelViewDirty = true
	if d.panelViewTimer != nil {
		d.panelViewTimer.Reset(panelViewSaveDelay)
		return
	}
	d.panelViewTimer = time.AfterFunc(panelViewSaveDelay, func() {
		mygo.RunOnMain(func() {
			if !d.panelViewDirty || d.quitting || d.panelViewPath == "" {
				return
			}
			path := d.panelViewPath
			cfg := panelViewConfig{
				Version:   panelViewVersion,
				StartView: normalizeStartView(d.startView),
				LastView:  normalizePanelView(d.lastView),
			}
			d.panelViewDirty = false
			go func() {
				d.panelViewMu.Lock()
				defer d.panelViewMu.Unlock()
				if err := savePanelViewConfig(path, cfg); err != nil {
					log.Print("默认显示配置保存失败：", err)
				}
			}()
		})
	})
}

func (d *Desktop) flushPanelView() {
	if d.panelViewTimer != nil {
		d.panelViewTimer.Stop()
		d.panelViewTimer = nil
	}
	if !d.panelViewDirty || d.panelViewPath == "" {
		return
	}
	d.panelViewDirty = false
	cfg := panelViewConfig{
		Version:   panelViewVersion,
		StartView: normalizeStartView(d.startView),
		LastView:  normalizePanelView(d.lastView),
	}
	d.panelViewMu.Lock()
	defer d.panelViewMu.Unlock()
	if err := savePanelViewConfig(d.panelViewPath, cfg); err != nil {
		log.Print("默认显示配置保存失败：", err)
	}
}
