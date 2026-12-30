//go:build !linux

package fb

import (
	"fmt"
	"image"
)

func WriteImage(img *image.Gray, rotation int) error {
	return fmt.Errorf("framebuffer writing is only supported on Linux EPDC devices; use -preview <file.png> on macOS")
}
