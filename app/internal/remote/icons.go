package remote

import (
	"bytes"
	"hash/fnv"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"math"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/harvey-withington/uncli/app/internal/app"
)

// The app's icon says which PC it's from, for a phone with UNCLI installed
// from several: many home screens show no name under an icon. Each PC has a
// colour, from its name unless one is chosen, and a badge with its initial. Android's icon (the
// maskable one) is that colour all over, the face a little smaller on it.

// pcColours are dark enough for the white initial and apart enough to be
// told from each other at a glance.
var pcColours = map[string]color.NRGBA{
	"blue":   {0x1d, 0x4e, 0xd8, 0xff},
	"red":    {0xb9, 0x1c, 0x1c, 0xff},
	"green":  {0x15, 0x80, 0x3d, 0xff},
	"purple": {0x7e, 0x22, 0xce, 0xff},
	"orange": {0xc2, 0x41, 0x0c, 0xff},
	"teal":   {0x0f, 0x76, 0x6e, 0xff},
	"pink":   {0xbe, 0x18, 0x5d, 0xff},
	"slate":  {0x47, 0x55, 0x69, 0xff},
}

// colourFor is the colour chosen in Settings, else one from the PC's name.
func colourFor(machine, chosen string) string {
	if _, ok := pcColours[chosen]; ok {
		return chosen
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.ToLower(machine)))
	return app.IconColours[h.Sum32()%uint32(len(app.IconColours))]
}

const maskableIcon = "icon-maskable-512.png"

// iconPlace is where the badge goes on an icon, as shares of its width.
type iconPlace struct{ centre, radius float64 }

var (
	// Inside the circle Android may cut a maskable icon to (0.4 from its centre).
	onMaskable = iconPlace{centre: 0.69, radius: 0.13}
	onPlain    = iconPlace{centre: 0.79, radius: 0.2}
)

// pcIcon is the icon called name made the machine's own, in a colour. The maskable one
// is drawn afresh from the plain face, which has no background.
func pcIcon(files fs.FS, name, machine, colour string) ([]byte, error) {
	source, place := name, onPlain
	if name == maskableIcon {
		source, place = "icon-512.png", onMaskable
	}
	data, err := fs.ReadFile(files, source)
	if err != nil {
		return nil, err
	}
	face, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	size := face.Bounds().Dx()
	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	c := pcColours[colour]
	if name == maskableIcon {
		draw.Draw(out, out.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
		in := size * 13 / 100
		draw.CatmullRom.Scale(out, image.Rect(in, in, size-in, size-in), face, face.Bounds(), draw.Over, nil)
	} else {
		draw.Draw(out, out.Bounds(), face, face.Bounds().Min, draw.Src)
	}
	if err := badge(out, place, c, machine); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	err = png.Encode(&b, out)
	return b.Bytes(), err
}

// badge draws the machine's initial in a disc of its colour, ringed white.
func badge(out *image.NRGBA, at iconPlace, c color.NRGBA, machine string) error {
	size := float64(out.Bounds().Dx())
	centre, r := at.centre*size, at.radius*size
	disc := func(radius float64, c color.Color) {
		draw.DrawMask(out, out.Bounds(), image.NewUniform(c), image.Point{}, circle{centre, radius}, image.Point{}, draw.Over)
	}
	disc(r, color.White)
	disc(r*0.88, c)
	first, _ := utf8.DecodeRuneInString(machine)
	text := string(unicode.ToUpper(first))
	f, err := opentype.Parse(gobold.TTF)
	if err != nil {
		return err
	}
	ff, err := opentype.NewFace(f, &opentype.FaceOptions{Size: r * 1.4, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return err
	}
	defer ff.Close()
	box, _ := font.BoundString(ff, text)
	mid := fixed.Int26_6(centre * 64)
	d := font.Drawer{Dst: out, Src: image.White, Face: ff,
		Dot: fixed.Point26_6{X: mid - (box.Min.X+box.Max.X)/2, Y: mid - (box.Min.Y+box.Max.Y)/2}}
	d.DrawString(text)
	return nil
}

// circle is a mask: opaque within radius of (centre, centre), its edge
// smoothed over a pixel.
type circle struct{ centre, radius float64 }

func (circle) ColorModel() color.Model { return color.AlphaModel }
func (c circle) Bounds() image.Rectangle {
	return image.Rect(int(c.centre-c.radius)-1, int(c.centre-c.radius)-1, int(c.centre+c.radius)+2, int(c.centre+c.radius)+2)
}
func (c circle) At(x, y int) color.Color {
	dx, dy := float64(x)+0.5-c.centre, float64(y)+0.5-c.centre
	in := c.radius + 0.5 - math.Sqrt(dx*dx+dy*dy)
	return color.Alpha{A: uint8(255 * min(1, max(0, in)))}
}

// iconCache keeps the icons drawn: a PC has one name, or a few, and few colours.
type iconCache struct {
	mu   sync.Mutex
	kept map[string][]byte
}

func (c *iconCache) get(files fs.FS, name, machine, colour string) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	key := name + "/" + machine + "/" + colour
	if b, ok := c.kept[key]; ok {
		return b, nil
	}
	b, err := pcIcon(files, name, machine, colour)
	if err != nil {
		return nil, err
	}
	if c.kept == nil {
		c.kept = map[string][]byte{}
	}
	c.kept[key] = b
	return b, nil
}
