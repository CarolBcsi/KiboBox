package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"strings"

	_ "golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	imageBackendID  = "image_static"
	minImageScale   = 0.1
	maxImageScale   = 10.0
	maxImageOffset  = 4.0
	imageClearRed   = 0x12
	imageClearGreen = 0x13
	imageClearBlue  = 0x18
	imageClearPixel = uint32(0xFF000000 | imageClearRed<<16 | imageClearGreen<<8 | imageClearBlue)
)

type imageViewTransform struct {
	Scale   float64
	OffsetX float64
	OffsetY float64
	FitMode string
}

func defaultImageTransform() imageViewTransform {
	return imageViewTransform{
		Scale:   1.0,
		OffsetX: 0.0,
		OffsetY: 0.0,
		FitMode: "cover",
	}
}

type imageMetaPayload struct {
	Backend       string   `json:"backend"`
	ModelPath     string   `json:"model_path"`
	Loaded        bool     `json:"loaded"`
	Motions       []string `json:"motions"`
	CurrentMotion string   `json:"current_motion"`
	PlayMode      string   `json:"play_mode"`
	Scale         float64  `json:"scale"`
	OffsetX       float64  `json:"offset_x"`
	OffsetY       float64  `json:"offset_y"`
	FitMode       string   `json:"fit_mode"`
	ImageWidth    int      `json:"image_width,omitempty"`
	ImageHeight   int      `json:"image_height,omitempty"`
	LastError     string   `json:"last_error"`
}

type imageControlCommand struct {
	Action  string   `json:"action"`
	Scale   *float64 `json:"scale"`
	OffsetX *float64 `json:"offset_x"`
	OffsetY *float64 `json:"offset_y"`
	FitMode *string  `json:"fit_mode"`
	Mode    *string  `json:"mode"`
}

func decodeStaticImage(path string) (image.Image, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, errors.New("engine: 静态图片路径为空")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("engine: 打开图片失败: %w", err)
	}
	defer f.Close()

	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("engine: 解码图片失败: %w", err)
	}
	b := img.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return nil, errors.New("engine: 图片尺寸无效")
	}
	return img, nil
}

func applyImageControlCommand(cmdJSON string, cur imageViewTransform) (imageViewTransform, error) {
	var cmd imageControlCommand
	if err := json.Unmarshal([]byte(cmdJSON), &cmd); err != nil {
		return cur, fmt.Errorf("engine: 控制指令 JSON 非法: %w", err)
	}
	next := cur
	switch strings.TrimSpace(cmd.Action) {
	case "set_transform":
		if cmd.Scale != nil {
			s := *cmd.Scale
			if math.IsNaN(s) || math.IsInf(s, 0) || s <= 0 {
				return cur, errors.New("engine: scale 必须为正有限值")
			}
			next.Scale = clampFloat(s, minImageScale, maxImageScale)
		}
		if cmd.OffsetX != nil {
			ox := *cmd.OffsetX
			if math.IsNaN(ox) || math.IsInf(ox, 0) {
				return cur, errors.New("engine: offset_x 必须为有限值")
			}
			next.OffsetX = clampFloat(ox, -maxImageOffset, maxImageOffset)
		}
		if cmd.OffsetY != nil {
			oy := *cmd.OffsetY
			if math.IsNaN(oy) || math.IsInf(oy, 0) {
				return cur, errors.New("engine: offset_y 必须为有限值")
			}
			next.OffsetY = clampFloat(oy, -maxImageOffset, maxImageOffset)
		}
		if cmd.FitMode != nil {
			fm, ok := parseImageFitMode(*cmd.FitMode)
			if !ok {
				return cur, errors.New("engine: fit_mode 仅支持 cover 或 contain")
			}
			next.FitMode = fm
		}
		return next, nil
	case "set_fit_mode":
		raw := ""
		if cmd.FitMode != nil {
			raw = *cmd.FitMode
		} else if cmd.Mode != nil {
			raw = *cmd.Mode
		}
		fm, ok := parseImageFitMode(raw)
		if !ok {
			return cur, errors.New("engine: fit_mode 仅支持 cover 或 contain")
		}
		next.FitMode = fm
		return next, nil
	case "reset_transform":
		return defaultImageTransform(), nil
	default:
		return cur, fmt.Errorf("engine: 静态图片后端不支持指令 %q", cmd.Action)
	}
}

func parseImageFitMode(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "cover":
		return "cover", true
	case "contain":
		return "contain", true
	default:
		return "", false
	}
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func computeImageDestRect(srcW, srcH, dstW, dstH int, view imageViewTransform) image.Rectangle {
	if srcW <= 0 || srcH <= 0 || dstW <= 0 || dstH <= 0 {
		return image.Rectangle{}
	}
	scaleX := float64(dstW) / float64(srcW)
	scaleY := float64(dstH) / float64(srcH)
	base := scaleX
	if view.FitMode == "contain" {
		if scaleY < base {
			base = scaleY
		}
	} else {
		if scaleY > base {
			base = scaleY
		}
	}
	userScale := view.Scale
	if math.IsNaN(userScale) || math.IsInf(userScale, 0) || userScale <= 0 {
		userScale = 1.0
	}
	userScale = clampFloat(userScale, minImageScale, maxImageScale)

	drawW := float64(srcW) * base * userScale
	drawH := float64(srcH) * base * userScale

	cx := float64(dstW)*0.5 + view.OffsetX*float64(dstW)*0.5
	cy := float64(dstH)*0.5 - view.OffsetY*float64(dstH)*0.5

	x0 := int(math.Round(cx - drawW*0.5))
	y0 := int(math.Round(cy - drawH*0.5))
	x1 := int(math.Round(cx + drawW*0.5))
	y1 := int(math.Round(cy + drawH*0.5))
	if x1 <= x0 {
		x1 = x0 + 1
	}
	if y1 <= y0 {
		y1 = y0 + 1
	}
	return image.Rect(x0, y0, x1, y1)
}

func composeImageToRGBA(src image.Image, dstW, dstH int, view imageViewTransform) *image.RGBA {
	canvas := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	bg := color.RGBA{R: imageClearRed, G: imageClearGreen, B: imageClearBlue, A: 255}
	for i := 0; i < len(canvas.Pix); i += 4 {
		canvas.Pix[i+0] = bg.R
		canvas.Pix[i+1] = bg.G
		canvas.Pix[i+2] = bg.B
		canvas.Pix[i+3] = bg.A
	}
	if src == nil || dstW <= 0 || dstH <= 0 {
		return canvas
	}
	sb := src.Bounds()
	dr := computeImageDestRect(sb.Dx(), sb.Dy(), dstW, dstH, view)
	if dr.Empty() {
		return canvas
	}
	xdraw.CatmullRom.Scale(canvas, dr, src, sb, xdraw.Over, nil)
	return canvas
}

func copyRGBAToDIB32(src *image.RGBA, dst []uint32) {
	if src == nil {
		for i := range dst {
			dst[i] = imageClearPixel
		}
		return
	}
	n := len(dst)
	pix := src.Pix
	if maxPix := len(pix) / 4; maxPix < n {
		n = maxPix
	}
	for i := 0; i < n; i++ {
		off := i * 4
		r := uint32(pix[off+0])
		g := uint32(pix[off+1])
		b := uint32(pix[off+2])
		dst[i] = 0xFF000000 | r<<16 | g<<8 | b
	}
}
