//go:build linux

package input

import (
	"context"
	"encoding/binary"
	"io"
	"log"
	"os"
	"time"
)

const (
	gpioKeysDevice = "/dev/input/event1"
	evKey          = 1
	keyHome        = 102 // Middle physical button (KEY_HOME)
)

// inputEvent matches 32-bit ARM Linux struct input_event (16 bytes).
type inputEvent struct {
	Sec   int32
	Usec  int32
	Type  uint16
	Code  uint16
	Value int32
}

// WatchRefreshButton listens for presses on the middle physical button (KEY_HOME)
// and sends a signal on the returned channel (debounced).
func WatchRefreshButton(ctx context.Context) <-chan struct{} {
	ch := make(chan struct{}, 1)
	go func() {
		defer close(ch)
		f, err := os.Open(gpioKeysDevice)
		if err != nil {
			log.Printf("button listener disabled (cannot open %s): %v", gpioKeysDevice, err)
			return
		}
		defer f.Close()

		go func() {
			<-ctx.Done()
			_ = f.Close()
		}()

		var ev inputEvent
		var lastTrigger time.Time
		log.Printf("Listening for manual refresh on %s (middle physical button)", gpioKeysDevice)

		for {
			if err := binary.Read(f, binary.LittleEndian, &ev); err != nil {
				if err == io.EOF || ctx.Err() != nil {
					return
				}
				log.Printf("button read error: %v", err)
				time.Sleep(time.Second)
				continue
			}
			if ev.Type == evKey && ev.Code == keyHome && ev.Value == 1 {
				if time.Since(lastTrigger) < 5*time.Second {
					continue
				}
				lastTrigger = time.Now()
				log.Printf("Manual refresh button pressed")
				select {
				case ch <- struct{}{}:
				default:
				}
			}
		}
	}()
	return ch
}
