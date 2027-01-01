//go:build android

package main

import (
	"image"
	"image/color"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"

	"golang.org/x/mobile/app"
	"golang.org/x/mobile/event/lifecycle"
	"golang.org/x/mobile/event/paint"
	"golang.org/x/mobile/event/size"
	"golang.org/x/mobile/exp/gl/glutil"
	"golang.org/x/mobile/geom"
	"golang.org/x/mobile/gl"
)

// The Android entry point. A cobra CLI needs a terminal, so the APK shows a
// short help screen. Run the CLI on a computer for real commands.

var (
	images  *glutil.Images
	textImg *glutil.Image
	imgW    int
	imgH    int
)

var helpLines = []string{
	"dnshe-tool " + version,
	"DNSHE Domain Hub API CLI",
	"",
	"This APK contains the Android",
	"entry point. The CLI runs in",
	"a terminal on a computer:",
	"",
	"  dnshe-tool --help",
	"  dnshe-tool auth login",
	"  dnshe-tool domains list",
	"",
	"Run the CLI from dnshe-tool.go.",
}

const (
	padX       = 16
	padY       = 16
	lineHeight = 18
	glyphW     = 7
	padPt      = 8
)

func buildTextImage() {
	maxLen := 0
	for _, l := range helpLines {
		if len(l) > maxLen {
			maxLen = len(l)
		}
	}
	imgW = maxLen*glyphW + 2*padX
	imgH = len(helpLines)*lineHeight + 2*padY

	textImg = images.NewImage(imgW, imgH)

	white := image.NewUniform(color.RGBA{230, 235, 245, 255})
	d := &font.Drawer{
		Dst:  textImg.RGBA,
		Src:  white,
		Face: basicfont.Face7x13,
	}
	for i, l := range helpLines {
		d.Dot = fixed.P(padX, padY+13+i*lineHeight)
		d.DrawString(l)
	}
	textImg.Upload()
}

func onStart(glctx gl.Context) {
	images = glutil.NewImages(glctx)
	buildTextImage()
}

func onStop(glctx gl.Context) {
	if textImg != nil {
		textImg.Release()
		textImg = nil
	}
	if images != nil {
		images.Release()
		images = nil
	}
}

func onPaint(glctx gl.Context, sz size.Event) {
	glctx.ClearColor(0.07, 0.08, 0.11, 1)
	glctx.Clear(gl.COLOR_BUFFER_BIT)

	if textImg == nil {
		return
	}

	availW := float32(sz.WidthPt) - 2*padPt
	availH := float32(sz.HeightPt) - 2*padPt
	if availW <= 0 || availH <= 0 {
		return
	}

	scaleW := availW / float32(imgW)
	scaleH := availH / float32(imgH)
	scale := scaleW
	if scaleH < scale {
		scale = scaleH
	}
	if scale > 2.5 {
		scale = 2.5
	}

	wPt := float32(imgW) * scale
	hPt := float32(imgH) * scale

	textImg.Draw(
		sz,
		geom.Point{X: geom.Pt(padPt), Y: geom.Pt(padPt)},
		geom.Point{X: geom.Pt(padPt + wPt), Y: geom.Pt(padPt)},
		geom.Point{X: geom.Pt(padPt), Y: geom.Pt(padPt + hPt)},
		textImg.RGBA.Bounds(),
	)
}

func main() {
	app.Main(func(a app.App) {
		var glctx gl.Context
		var sz size.Event

		for e := range a.Events() {
			switch e := a.Filter(e).(type) {
			case lifecycle.Event:
				switch e.Crosses(lifecycle.StageVisible) {
				case lifecycle.CrossOn:
					glctx, _ = e.DrawContext.(gl.Context)
					onStart(glctx)
					a.Send(paint.Event{})
				case lifecycle.CrossOff:
					onStop(glctx)
					glctx = nil
				}
			case size.Event:
				sz = e
			case paint.Event:
				if glctx == nil || e.External {
					continue
				}
				onPaint(glctx, sz)
				a.Publish()
				a.Send(paint.Event{})
			}
		}
	})
}
