package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
)

// SaveImage exports the original PNG for an entry in the panel's snapshot.
// It returns false without an error when the user cancels the save dialog.
func (d *Desktop) SaveImage(session uint64, id string) (bool, error) {
	var view *historyView
	var parent *mygo.Window
	var err error
	mygo.RunOnMain(func() {
		if d.quitting || d.win == nil || !d.win.IsVisible() {
			err = errors.New("面板已更新，请重新选择")
			return
		}
		if d.busy {
			err = errors.New("正在处理其他操作，请稍后再试")
			return
		}
		view, err = d.panelView(session)
		if err == nil {
			parent = d.win
			// The save dialog takes focus. Keep the panel and its snapshot open.
			d.busy = true
		}
	})
	if err != nil || parent == nil {
		return false, err
	}
	defer mygo.RunOnMain(func() { d.busy = false })
	e, err := view.Detail(id)
	if err != nil {
		return false, err
	}
	return saveImage(e, parent, mygo.Dialog.Save)
}

func saveImage(e Entry, parent *mygo.Window, choosePath func(mygo.SaveDialogOptions) (string, error)) (bool, error) {
	if e.Kind != "image" || len(e.Image) == 0 {
		return false, errors.New("只有图片可以另存为 PNG")
	}
	dir, _ := mygo.App.Path(mygo.PathDownloads)
	name := "Clipnest-" + time.UnixMilli(e.Created).Format("20060102-150405") + ".png"
	path, err := choosePath(mygo.SaveDialogOptions{
		Parent: parent, Title: "图片另存为", ButtonLabel: "保存",
		DefaultPath: filepath.Join(dir, name), CreateDirectories: true,
		Filters: []mygo.FileFilter{{Name: "PNG 图片", Extensions: []string{"png"}}},
	})
	if err != nil {
		return false, fmt.Errorf("无法打开图片保存窗口：%w", err)
	}
	if path == "" {
		return false, nil
	}
	if err := writeImageFile(path, e.Image); err != nil {
		return false, fmt.Errorf("图片保存失败：%w", err)
	}
	return true, nil
}

// Stage next to the destination so a failed write leaves an existing file intact.
func writeImageFile(path string, image []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".clipnest-image-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(image); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
