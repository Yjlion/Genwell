package tray

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/png"
	"os"
	"runtime"
	"time"

	"fyne.io/systray"
	"golang.org/x/image/draw"
)

// Start shows the icon, made from a PNG picture, until stop is called. file is
// where the icon may be kept, because Windows only loads it from a file.
func Start(picture []byte, file string, do Actions) (stop func(), err error) {
	b, err := ico(picture)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(file, b, 0o600); err != nil {
		return nil, err
	}
	ready := make(chan error, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread() // a window only gets messages on its own thread
		systray.SetOnTapped(func() { go do.Open() })
		systray.Run(func() {
			if err := systray.SetIconFromFilePath(file); err != nil {
				ready <- err
				return
			}
			systray.SetTooltip("Genwell")
			open := systray.AddMenuItem("Open Genwell", "")
			folder := systray.AddMenuItem("Open pictures folder", "")
			systray.AddSeparator()
			quit := systray.AddMenuItem("Quit", "")
			go func() {
				for {
					select {
					case <-open.ClickedCh:
						do.Open()
					case <-folder.ClickedCh:
						do.Folder()
					case <-quit.ClickedCh:
						do.Quit()
					case <-done:
						return
					}
				}
			}()
			ready <- nil
		}, nil)
	}()
	stop = func() {
		systray.Quit()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
	select {
	case err = <-ready:
	case <-time.After(5 * time.Second):
		err = errors.New("the tray did not answer")
	}
	if err != nil {
		stop()
		return nil, err
	}
	return stop, nil
}

// ico wraps a PNG picture, in the sizes a tray uses, in Windows' icon format.
func ico(picture []byte) ([]byte, error) {
	src, err := png.Decode(bytes.NewReader(picture))
	if err != nil {
		return nil, err
	}
	sizes := []int{16, 20, 24, 32, 48}
	var head, body bytes.Buffer
	_ = binary.Write(&head, binary.LittleEndian, []uint16{0, 1, uint16(len(sizes))})
	for _, n := range sizes {
		small := image.NewNRGBA(image.Rect(0, 0, n, n))
		draw.CatmullRom.Scale(small, small.Rect, src, src.Bounds(), draw.Src, nil)
		start := body.Len()
		if err := png.Encode(&body, small); err != nil {
			return nil, err
		}
		head.Write([]byte{byte(n), byte(n), 0, 0})
		_ = binary.Write(&head, binary.LittleEndian, []uint16{1, 32})
		_ = binary.Write(&head, binary.LittleEndian, []uint32{uint32(body.Len() - start), uint32(6 + 16*len(sizes) + start)})
	}
	return append(head.Bytes(), body.Bytes()...), nil
}
