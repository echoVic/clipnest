package main

import (
	"context"
	"errors"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/permissionflow"
	"github.com/egoist/mygo/plugins/updater"
	"log"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"time"
)

var panelChanged = mygo.NewEvent[PanelState]("clipnest:panel")

type PanelState struct {
	Session         uint64          `json:"session"`
	Entries         []Entry         `json:"entries"`
	Total           int             `json:"total"`
	Loading         bool            `json:"loading"`
	Paused          bool            `json:"paused"`
	Accessible      bool            `json:"accessible"`
	ClipboardAccess ClipboardAccess `json:"clipboardAccess"`
	Target          string          `json:"target"`
	Platform        string          `json:"platform"`
	Notice          string          `json:"notice"`
	Shortcut        string          `json:"shortcut"`
	Storage         StorageStatus   `json:"storage"`
	Version         string          `json:"version"`
	// Sequence counts the entries a running paste sequence has left; 0 when none runs.
	Sequence int `json:"sequence"`
	// Pinned keeps the panel up when it loses the keyboard and after a paste.
	Pinned          bool   `json:"pinned"`
	Fullscreen      bool   `json:"fullscreen"`
	View            string `json:"view"`
	ViewRequest     uint64 `json:"viewRequest"`
	StartView       string `json:"startView"`
	PhrasesShortcut string `json:"phrasesShortcut"`
}
type PasteResult struct {
	Copied  bool   `json:"copied"`
	Pasted  bool   `json:"pasted"`
	Message string `json:"message"`
}

// Desktop's fields are main-thread-only; persistence has its own locks.
type Desktop struct {
	h                          *History
	p                          *Phrases
	storage                    *Storage
	n                          *nativeBridge
	win                        *mygo.Window
	tray                       *mygo.Tray
	entries                    []Entry
	total                      int
	loading                    bool
	view                       *historyView
	cancelView                 context.CancelFunc
	session                    uint64
	target                     targetApp
	lastRevision               int64
	observedRevision           int64
	observedSource             targetApp
	sourceObserved             bool
	lastID                     string
	recent                     recentCopy
	sequence                   *pasteSequence
	clipboardAccess            ClipboardAccess
	preferences                *preferencesWindow
	appPicker                  *applicationPicker
	permission                 *permissionWindow
	appearanceInitialized      bool
	notice                     string
	shortcut                   string
	shortcutAccelerator        string
	shortcutPath               string
	shortcutNotice             string
	phrasesShortcut            string
	phrasesShortcutAccelerator string
	phrasesShortcutNotice      string
	phraseKeys                 phraseShortcutConfig
	phraseKeysActive           [3]bool
	deleteBoundPhrase          func(string) error
	winVNotice                 string
	data                       dataDirInfo
	winVRegistered             bool
	busy                       bool
	quitting                   bool
	// pinned keeps the panel up; hiding it unpins. handingOff marks the brief
	// hide that takes the keyboard from a pinned panel on macOS.
	pinned          bool
	handingOff      bool
	panelLayoutPath string
	panelSize       mygo.Size
	panelSizeDirty  bool
	panelSizeTimer  *time.Timer
	panelLayoutMu   sync.Mutex
	panelViewPath   string
	startView       string
	lastView        string
	currentView     string
	viewRequest     uint64
	panelViewDirty  bool
	panelViewTimer  *time.Timer
	panelViewMu     sync.Mutex
	fullscreen      bool
	restoreBounds   mygo.Rectangle
	placingPanel    bool
	stop            chan struct{}
}

func (d *Desktop) snapshot() PanelState {
	paused := d.h.IsPaused()
	summaries := make([]Entry, 0, len(d.entries))
	for _, e := range d.entries {
		summaries = append(summaries, e.summary())
	}
	view := d.currentView
	if !validPanelView(view) {
		view = resolveStartView(d.startView, d.lastView)
	}
	return PanelState{
		Session: d.session, Entries: summaries, Total: d.total, Loading: d.loading, Paused: paused, Accessible: d.n.Accessible(),
		ClipboardAccess: d.clipboardAccess,
		Target:          d.target.Name, Platform: runtime.GOOS, Notice: d.notice, Shortcut: d.shortcut,
		Storage: d.StorageStatus(), Version: applicationVersion(), Sequence: d.sequenceRemaining(),
		Pinned: d.pinned, Fullscreen: d.fullscreen,
		View: view, ViewRequest: d.viewRequest, StartView: normalizeStartView(d.startView), PhrasesShortcut: d.phrasesShortcut,
	}
}
func (d *Desktop) State() (s PanelState) { mygo.RunOnMain(func() { s = d.snapshot() }); return }

func (d *Desktop) SetActiveView(session uint64, view string) error {
	if !validPanelView(view) {
		return errors.New("无效的页面")
	}
	mygo.RunOnMain(func() {
		if session != d.session || d.quitting {
			return
		}
		d.currentView = view
		if d.lastView != view {
			d.lastView = view
			d.schedulePanelViewSave()
		}
	})
	return nil
}

func (d *Desktop) StorageStatus() StorageStatus { return d.storage.Status() }

// The disk work runs off the AppKit thread. Busy keeps capture and delivery
// from changing the clipboard while the stores switch writers.
func (d *Desktop) MigrateStorage() (StorageStatus, error) {
	started := false
	mygo.RunOnMain(func() {
		if !d.busy && !d.quitting {
			d.busy = true
			started = true
		}
	})
	if !started {
		return d.StorageStatus(), errors.New("正在处理其他操作，请稍后再试")
	}
	defer mygo.RunOnMain(func() {
		d.busy = false
		if d.win.IsVisible() {
			_ = panelChanged.Broadcast(d.reload())
		}
	})
	return d.storage.Migrate()
}

func (d *Desktop) Dismiss() {
	mygo.RunOnMain(func() {
		if !d.busy {
			d.hide()
			d.n.Activate(d.target)
		}
	})
}
func (d *Desktop) panelView(session uint64) (*historyView, error) {
	if session != d.session {
		return nil, errors.New("面板已更新，请重新选择")
	}
	if d.view == nil {
		return nil, errors.New("历史正在加载，请稍后再试")
	}
	return d.view, nil
}
func (d *Desktop) Page(session, revision uint64, q, kind string, offset, limit int) (HistoryPage, error) {
	var v *historyView
	var err error
	mygo.RunOnMain(func() { v, err = d.panelView(session) })
	if err != nil {
		return HistoryPage{}, err
	}
	return v.SearchPage(revision, q, kind, offset, limit)
}

func (d *Desktop) Search(session, revision uint64) error {
	var v *historyView
	var err error
	mygo.RunOnMain(func() { v, err = d.panelView(session) })
	if err != nil {
		return err
	}
	_, err = v.searchContext(revision)
	return err
}
func (d *Desktop) Detail(session uint64, id string) (Entry, error) {
	var v *historyView
	var err error
	mygo.RunOnMain(func() { v, err = d.panelView(session) })
	if err != nil {
		return Entry{}, err
	}
	return v.Detail(id)
}
func (d *Desktop) Permission() (ok bool) { mygo.RunOnMain(func() { ok = d.n.Accessible() }); return }

// guideAccessibility opens the Accessibility page of System Settings and
// shows permissionflow's panel with the app to drag into the list. Tests
// replace it so that they never touch System Settings.
var guideAccessibility = func(ctx context.Context, options permissionflow.GuideOptions) error {
	_, err := permissionflow.Guide(ctx, permissionflow.Accessibility, options)
	return err
}

// OpenPermission opens the system settings where the user grants Accessibility.
// Guide waits for the user to grant it, so it runs off the main thread; the
// panel keeps following System Settings on its own until it is done.
func (d *Desktop) OpenPermission() error {
	if runtime.GOOS != "darwin" {
		return errors.New("自动粘贴目前支持 macOS")
	}
	go func() {
		if err := guideAccessibility(context.Background(), permissionflow.GuideOptions{Name: "Clipnest"}); err != nil {
			log.Print(err)
		}
	}()
	return nil
}

const feedbackURL = "https://github.com/echoVic/clipnest/issues/new"

// CheckForUpdates opens the update window, which says when Clipnest is up to
// date or offers the new version.
func (d *Desktop) CheckForUpdates() { updater.CheckForUpdates() }

// OpenFeedback opens the GitHub issue page in the default browser and hides
// an unpinned panel so the browser keeps focus.
func (d *Desktop) OpenFeedback() error {
	if err := mygo.Shell.OpenExternal(feedbackURL); err != nil {
		return err
	}
	mygo.RunOnMain(func() {
		if d.win != nil && d.win.IsVisible() && !d.pinned {
			d.hide()
		}
	})
	return nil
}

// Quit stops Clipnest when no mutating operation is in progress.
func (d *Desktop) Quit() {
	mygo.RunOnMain(func() {
		if !d.busy && !d.quitting {
			mygo.App.Quit()
		}
	})
}
func (d *Desktop) Pause(paused bool) (s PanelState, err error) {
	mygo.RunOnMain(func() {
		if d.busy {
			err = errors.New("正在处理其他操作，请稍后再试")
			return
		}
		d.h.Pause(paused)
		d.lastRevision = d.n.Revision()
		s = d.snapshot()
	})
	if err != nil {
		return
	}
	err = d.h.Save()
	return
}
func (d *Desktop) Delete(session uint64, id string) (s PanelState, err error) {
	var v *historyView
	mygo.RunOnMain(func() { v, err = d.panelView(session) })
	if err == nil {
		err = v.Contains(id)
	}
	if err != nil {
		return s, err
	}
	return d.changeHistory(session, func() error {
		d.h.Remove(id)
		return d.h.Save()
	})
}
func (d *Desktop) Clear() (s PanelState, err error) {
	return d.changeHistory(0, func() error { d.h.Clear(); return d.h.Save() })
}

func (d *Desktop) SaveRetention(policy RetentionPolicy) (PanelState, error) {
	return d.changeHistory(0, func() error { return d.h.SetRetention(policy) })
}

func (d *Desktop) SetImageText(enabled bool) (PanelState, error) {
	return d.changeHistory(0, func() error { return d.h.SetImageText(enabled) })
}

func (d *Desktop) changeHistory(session uint64, change func() error) (s PanelState, err error) {
	return d.mutateHistory(session, change, true)
}

func (d *Desktop) mutateHistory(session uint64, change func() error, reload bool) (s PanelState, err error) {
	started := false
	mygo.RunOnMain(func() {
		if d.busy || d.quitting {
			err = errors.New("正在处理其他操作，请稍后")
			return
		}
		if session != 0 && session != d.session {
			err = errors.New("面板已更新，请重新选择")
			return
		}
		d.busy, started = true, true
	})
	if !started {
		return
	}
	err = change()
	mygo.RunOnMain(func() {
		d.busy = false
		if reload && err == nil && !d.quitting && d.win.IsVisible() {
			s = d.reload()
		} else {
			s = d.snapshot()
		}
	})
	return
}

func (d *Desktop) Choose(session uint64, id string, copyOnly bool) (PasteResult, error) {
	e, err := d.Detail(session, id)
	if err != nil {
		return PasteResult{}, err
	}
	return d.deliver(e, copyOnly, session)
}

// deliver copies e and, unless copyOnly, pastes it into the app the panel was
// opened from. Recording the clipboard revision keeps capture from re-adding it.
func (d *Desktop) deliver(e Entry, copyOnly bool, session uint64) (result PasteResult, err error) {
	return d.deliverTo(e, copyOnly, session, nil)
}

func (d *Desktop) deliverTo(e Entry, copyOnly bool, session uint64, shortcut *phrasePasteTarget) (result PasteResult, err error) {
	var target targetApp
	var revision int64
	started, pinned := false, false
	copyEntry := func() error {
		if err := writeClipboard(e); err != nil {
			return err
		}
		revision = d.n.Revision()
		d.lastRevision, d.lastID = revision, e.ID
		result.Copied = true
		return nil
	}
	mygo.RunOnMain(func() {
		if d.quitting || (shortcut == nil && (session != d.session || !d.win.IsVisible())) {
			err = errors.New("面板已更新，请重新选择")
			return
		}
		if d.busy {
			err = errors.New("正在粘贴，请稍后")
			return
		}
		if !copyOnly && runtime.GOOS == "darwin" && !d.n.Accessible() {
			err = errors.New("允许辅助功能后即可自动粘贴，也可以使用「仅复制」")
			return
		}
		if shortcut == nil {
			d.trackTarget()
			target = d.target
		} else {
			target = shortcut.target
			if d.phraseKeys.Slots[shortcut.slot-1] != shortcut.id || !d.phraseKeysActive[shortcut.slot-1] ||
				d.win.IsFocused() || d.n.Target() != target {
				err = errors.New("粘贴目标已改变")
				return
			}
		}
		if shortcut == nil {
			if err = copyEntry(); err != nil {
				return
			}
		}
		if copyOnly || !d.n.autoPaste() || target.PID == 0 {
			result.Message = "已复制，返回目标应用即可粘贴"
			return
		}
		d.busy = true
		started = true
		pinned = d.pinned
		if shortcut == nil {
			d.leavePanel(target)
		}
	})
	if err != nil || !started {
		return
	}
	// Release keys from the opening chord / number selection before injecting.
	// A foreground check immediately before posting avoids pasting into another app.
	deadline := time.Now().Add(900 * time.Millisecond)
	for time.Now().Before(deadline) {
		time.Sleep(30 * time.Millisecond)
		ready := false
		mygo.RunOnMain(func() {
			if d.quitting {
				return
			}
			// A pinned panel stays up; never post the paste to it.
			ready = d.n.ReadyToPaste(target) && !(pinned && d.win.IsFocused())
			if ready {
				if shortcut != nil {
					if err = copyEntry(); err != nil {
						return
					}
				} else if d.n.Revision() != revision {
					err = errors.New("剪贴板内容已更改，已取消粘贴")
					return
				}
				// A running sequence holds ⌘V; let this one through.
				if d.sequence != nil {
					d.sequence.release()
				}
				err = d.n.Paste(target)
				result.Pasted = err == nil
			}
		})
		if ready {
			break
		}
	}
	mygo.RunOnMain(func() {
		d.busy = false
		if err != nil {
			d.notice = err.Error()
		} else if !result.Copied {
			err = errors.New("粘贴目标已改变，或快捷键尚未松开")
			d.notice = err.Error()
		} else if !result.Pasted {
			d.notice = "内容已复制，未能自动粘贴。请返回原应用按 " + manualPasteHint() + "。"
		} else {
			d.notice = ""
		}
		if d.notice != "" && d.tray != nil {
			d.tray.SetToolTip("Clipnest · " + d.notice)
		}
	})
	if result.Pasted {
		result.Message = "已粘贴"
	} else {
		result.Message = "内容已复制，请在原应用手动粘贴"
	}
	return
}

func (d *Desktop) Phrases(q string) ([]Phrase, error)         { return d.p.List(q) }
func (d *Desktop) PhraseDetail(id string) (Phrase, error)     { return d.p.Get(id) }
func (d *Desktop) SavePhrase(id, text string) (Phrase, error) { return d.p.Save(id, text) }
func (d *Desktop) DeletePhrase(id string) error {
	if d.deleteBoundPhrase != nil {
		return d.deleteBoundPhrase(id)
	}
	return d.p.Delete(id)
}
func (d *Desktop) MovePhrase(id string, delta int) error { return d.p.Move(id, delta) }

// InsertPhrase pastes a phrase the way Choose pastes an entry. newEntry yields
// the ID capture would compute, so the write never lands in history.
func (d *Desktop) InsertPhrase(session uint64, id string, copyOnly bool) (PasteResult, error) {
	p, err := d.p.Get(id)
	if err != nil {
		return PasteResult{}, err
	}
	e, err := newEntry(p.Text, nil, "")
	if err != nil {
		return PasteResult{}, err
	}
	return d.deliver(e, copyOnly, session)
}

// CopyImageText copies an image's recognized text the way InsertPhrase copies
// a phrase, so the text does not become a history entry.
func (d *Desktop) CopyImageText(session uint64, id string) (PasteResult, error) {
	image, err := d.Detail(session, id)
	if err != nil {
		return PasteResult{}, err
	}
	e, err := imageTextCopy(image)
	if err != nil {
		return PasteResult{}, err
	}
	return d.deliver(e, true, session)
}

// OpenLink opens a link entry in the default browser, then hides the panel
// without reactivating the source app, so the browser keeps focus. A failure
// leaves the panel open to show the error.
func (d *Desktop) OpenLink(session uint64, id string) error {
	e, err := d.Detail(session, id)
	if err != nil {
		return err
	}
	target, err := linkTarget(e)
	if err != nil {
		return err
	}
	if err := mygo.Shell.OpenExternal(target); err != nil {
		return err
	}
	mygo.RunOnMain(func() {
		if session == d.session && d.win != nil && d.win.IsVisible() && !d.pinned {
			d.hide()
		}
	})
	return nil
}

// linkTarget re-checks the scheme rather than trusting the kind, so only an
// http(s) address ever reaches the system opener.
func linkTarget(e Entry) (string, error) {
	text := strings.TrimSpace(e.Text)
	u, err := url.Parse(text)
	if e.Kind != "link" || err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", errors.New("只有链接可以打开")
	}
	return text, nil
}
