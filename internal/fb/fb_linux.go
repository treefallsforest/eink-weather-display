//go:build linux

package fb

import (
	"fmt"
	"image"
	"os"
	"syscall"
	"unsafe"
)

const (
	fbDevice    = "/dev/fb0"
	fbWidth     = 1404
	fbHeight    = 1872
	fbStridePix = 1408 // rM1 virtual width = 1408 px (2816 bytes/row at 16bpp)

	// MXCFB / FB ioctl codes
	fbioGetVScreenInfo   = 0x4600
	fbioPutVScreenInfo   = 0x4601
	fbActivateForce      = 128
	fbioBlank            = 0x4611
	fbBlankUnblank       = 0
	mxcfbSetAutoUpdate   = 0x4004462D
	mxcfbSetUpdateScheme = 0x40044632
	mxcfbSendUpdateV2    = 0x4048462E
	mxcfbSendUpdateV1    = 0x4040462E

	waveformModeGC16 = 2
	updateModeFull   = 1
	tempUseAmbient   = 0x1001
)

type mxcfbRect struct {
	Top    uint32
	Left   uint32
	Width  uint32
	Height uint32
}

type mxcfbAltBufferData struct {
	PhysAddr        uint32
	Width           uint32
	Height          uint32
	AltUpdateRegion mxcfbRect
}

type mxcfbUpdateDataV2 struct {
	UpdateRegion  mxcfbRect
	WaveformMode  uint32
	UpdateMode    uint32
	UpdateMarker  uint32
	Temp          int32
	Flags         uint32
	DitherMode    int32
	QuantBit      int32
	AltBufferData mxcfbAltBufferData
}

type mxcfbUpdateDataV1 struct {
	UpdateRegion  mxcfbRect
	WaveformMode  uint32
	UpdateMode    uint32
	UpdateMarker  uint32
	Temp          int32
	Flags         uint32
	AltBufferData mxcfbAltBufferData
}

// WriteImage writes a grayscale image to /dev/fb0 (RGB565) with the requested rotation
// (0, 90, 180, 270 degrees) and triggers a full GC16 e-Ink refresh.
//   - 0:   portrait 1404x1872, charging port at bottom
//   - 90:  landscape 1872x1404, charging port on left
//   - 180: portrait 1404x1872, charging port at top
//   - 270: landscape 1872x1404, charging port on right
func WriteImage(img *image.Gray, rotation int) error {
	f, err := os.OpenFile(fbDevice, os.O_RDWR, 0)
	if err != nil {
		return fmt.Errorf("open %s: %w", fbDevice, err)
	}
	defer f.Close()

	if err := initEPDC(f.Fd()); err != nil {
		return err
	}

	buf := make([]byte, fbStridePix*fbHeight*2)
	bounds := img.Bounds()
	imgW := bounds.Dx()
	imgH := bounds.Dy()

	for fy := 0; fy < fbHeight; fy++ {
		rowOff := fy * fbStridePix * 2
		for fx := 0; fx < fbWidth; fx++ {
			var srcX, srcY int
			switch rotation {
			case 90:
				srcX = (fbHeight - 1) - fy
				srcY = fx
			case 180:
				srcX = (fbWidth - 1) - fx
				srcY = (fbHeight - 1) - fy
			case 270:
				srcX = fy
				srcY = (fbWidth - 1) - fx
			default:
				srcX = fx
				srcY = fy
			}
			var g uint8 = 255
			if srcX >= 0 && srcX < imgW && srcY >= 0 && srcY < imgH {
				g = img.GrayAt(srcX, srcY).Y
			}
			// Grayscale -> RGB565
			r5 := uint16(g >> 3)
			g6 := uint16(g >> 2)
			b5 := uint16(g >> 3)
			px := (r5 << 11) | (g6 << 5) | b5
			idx := rowOff + fx*2
			buf[idx] = byte(px & 0xFF)
			buf[idx+1] = byte(px >> 8)
		}
	}

	if _, err := f.WriteAt(buf, 0); err != nil {
		return fmt.Errorf("write framebuffer: %w", err)
	}

	return refreshEPDC(f.Fd())
}

func initEPDC(fd uintptr) error {
	// Initialize EPDC hardware into portrait 1404x1872 (stride 1408) on cold boot even if default GUI hasn't run
	var vinfo [40]uint32
	_, _, eGet := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(fbioGetVScreenInfo), uintptr(unsafe.Pointer(&vinfo[0])))
	if eGet == 0 {
		vinfo[34] = 1               // fb_var_screeninfo.rotate = 1 (1404x1872, stride 1408)
		vinfo[21] |= fbActivateForce // fb_var_screeninfo.activate = FB_ACTIVATE_FORCE
		_, _, _ = syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(fbioPutVScreenInfo), uintptr(unsafe.Pointer(&vinfo[0])))
	}
	_, _, _ = syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(fbioBlank), uintptr(fbBlankUnblank))
	var autoMode uint32 = 0 // AUTO_UPDATE_MODE_REGION_MODE
	_, _, _ = syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(mxcfbSetAutoUpdate), uintptr(unsafe.Pointer(&autoMode)))
	var scheme uint32 = 2 // UPDATE_SCHEME_QUEUE_AND_MERGE
	_, _, _ = syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(mxcfbSetUpdateScheme), uintptr(unsafe.Pointer(&scheme)))
	return nil
}

func refreshEPDC(fd uintptr) error {
	region := mxcfbRect{
		Top:    0,
		Left:   0,
		Width:  fbWidth,
		Height: fbHeight,
	}

	v2 := mxcfbUpdateDataV2{
		UpdateRegion: region,
		WaveformMode: waveformModeGC16,
		UpdateMode:   updateModeFull,
		UpdateMarker: 1,
		Temp:         tempUseAmbient,
	}
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(mxcfbSendUpdateV2), uintptr(unsafe.Pointer(&v2)))
	if errno == 0 {
		return nil
	}

	v1 := mxcfbUpdateDataV1{
		UpdateRegion: region,
		WaveformMode: waveformModeGC16,
		UpdateMode:   updateModeFull,
		UpdateMarker: 1,
		Temp:         tempUseAmbient,
	}
	_, _, errno2 := syscall.Syscall(syscall.SYS_IOCTL, fd, uintptr(mxcfbSendUpdateV1), uintptr(unsafe.Pointer(&v1)))
	if errno2 == 0 {
		return nil
	}

	return fmt.Errorf("mxcfb ioctl failed (v2=%v, v1=%v)", errno, errno2)
}
