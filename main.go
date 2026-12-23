package main

import (
	"embed"
	"encoding/json"
	"flag"
	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	"github.com/egoist/mygo/plugins/updater"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

//go:embed web
var frontend embed.FS

func main() {
	webAddress := flag.String("web", "", "启动仅含示例数据的浏览器交互演示")
	dataDir := flag.String("data-dir", "", "历史与常用语的存储目录")
	restoreWinV := flag.Bool("restore-win-v", false, "把 Win+V 交还给系统后退出，卸载时运行")
	restartExplorerNow := flag.Bool(restartExplorerFlag, false, "重启资源管理器后退出，供 Win+V 开关使用")
	flag.Parse()
	if *restoreWinV {
		if err := turnOffWinV(systemWinV()); err != nil {
			log.Fatal(err)
		}
		return
	}
	if *restartExplorerNow {
		if err := restartExplorerHere(); err != nil {
			log.Fatal(err)
		}
		return
	}
	web, _ := fs.Sub(frontend, "web")
	if *webAddress != "" {
		host, _, err := net.SplitHostPort(*webAddress)
		if err != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
			log.Fatal("浏览器演示仅支持回环地址")
		}
		s := http.Server{Addr: *webAddress, ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Cache-Control", "no-store")
			if r.URL.Path == "/app-info.json" {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]string{"version": applicationVersion()})
				return
			}
			http.FileServer(http.FS(web)).ServeHTTP(w, r)
		})}
		log.Print("Clipnest 交互演示已启动（示例数据，不读取系统剪贴板）")
		log.Fatal(s.ListenAndServe())
		return
	}
	mygo.App.SetName("Clipnest")
	mygo.App.SetLanguages("zh-Hans")
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	if os.Getenv("MYGO_GENERATE") != "" {
		mygo.Bind(&Desktop{})
		if err := mygo.App.Run(); err != nil {
			log.Fatal(err)
		}
		return
	}
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	defaultDir, err := defaultDataDir()
	if err != nil {
		log.Fatal(err)
	}
	choice := chooseDataDir(*dataDir, defaultDir)
	data, err := openDataDir(choice, defaultDir)
	if err != nil {
		// The default directory and --data-dir fail as they always have; a
		// directory chosen in the preferences may be on a disk that isn't
		// connected, so Clipnest asks.
		if choice.fixed || samePath(choice.dir, defaultDir) {
			log.Fatal(err)
		}
		runDataDirUnavailable(choice.dir, err, defaultDir)
		return
	}
	defer data.unlock()
	dir, store := data.dir, data.store
	defer func() {
		if err := store.Close(); err != nil {
			log.Print("存储关闭失败：", err)
		}
	}()
	h := store.History
	shortcutPath := filepath.Join(dir, "shortcut.json")
	shortcutAccelerator, shortcutErr, phrasesShortcutAccelerator, phrasesShortcutErr := loadShortcutSettings(shortcutPath)
	panelLayoutPath := filepath.Join(dir, panelLayoutFile)
	panelSize, panelLayoutErr := loadPanelSize(panelLayoutPath)
	if panelLayoutErr != nil {
		log.Print("窗口尺寸配置读取失败：", panelLayoutErr)
	}
	panelViewPath := filepath.Join(dir, panelViewFile)
	panelViewCfg, panelViewErr := loadPanelViewConfig(panelViewPath)
	if panelViewErr != nil {
		log.Print("默认显示配置读取失败：", panelViewErr)
	}
	d := &Desktop{h: h, p: store.Phrases, storage: store, lastRevision: -2, stop: make(chan struct{}),
		shortcutPath: shortcutPath, shortcutAccelerator: shortcutAccelerator, phrasesShortcutAccelerator: phrasesShortcutAccelerator,
		panelLayoutPath: panelLayoutPath, panelSize: panelSize,
		panelViewPath: panelViewPath, startView: panelViewCfg.StartView, lastView: panelViewCfg.LastView,
		currentView: resolveStartView(panelViewCfg.StartView, panelViewCfg.LastView),
		data:        dataDirInfo{dir: dir, defaultDir: defaultDir, fixed: choice.fixed, notice: data.notice}}
	if phraseAccelerator(runtime.GOOS, 1) != "" {
		d.deleteBoundPhrase = d.deletePhraseAndShortcut
	}
	if shortcutErr != nil {
		log.Print("快捷键配置读取失败：", shortcutErr)
		d.shortcutNotice = shortcutConfigNotice(shortcutErr)
	}
	if phrasesShortcutErr != nil {
		log.Print("常用语快捷键配置读取失败：", phrasesShortcutErr)
		d.phrasesShortcutNotice = phrasesShortcutConfigNotice(phrasesShortcutErr)
	}
	mygo.Use(updater.New(updater.Options{Interval: 4 * time.Hour}))
	mygo.SetFrontend(web)
	mygo.Bind(d)
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnSecondInstance(func([]string, string) { d.openPanel() })
	mygo.App.OnActivate(func(bool) {
		if !d.permissionActive() && (d.preferences == nil || !d.preferences.win.IsVisible()) {
			d.openPanel()
		}
	})
	mygo.App.WhenReady(d.ready)
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		if d.quitting {
			return
		}
		d.quitting = true
		if d.sequence != nil {
			d.sequence.stop("")
		}
		d.cancelPermission()
		d.cancelExclusions()
		d.closeView()
		close(d.stop)
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		d.flushPanelSize()
		d.flushPanelView()
		if err := h.Save(); err != nil {
			log.Printf("saving history on quit: %v", err)
		}
		mygo.GlobalShortcut.UnregisterAll()
		if d.tray != nil {
			d.tray.Destroy()
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
