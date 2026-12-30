package air

import "strings"

// Interpolation is what the Interpolate directives of an action add to an element at one tick, as Ikemen GO's
// Animation.UpdateInterpolation computes it (anim.go:855-920).
type Interpolation struct {
	// OffsetX and OffsetY are added to the element's offset as Ikemen GO holds it: the X of a frame written with
	// the H flip is negated there (anim.go:75-86), and so is the difference computed here.
	OffsetX float64 `json:"offsetX"`
	OffsetY float64 `json:"offsetY"`
	// ScaleX and ScaleY are added to the element's scale (a frame that writes none has 1).
	ScaleX float64 `json:"scaleX"`
	ScaleY float64 `json:"scaleY"`
	// Angle is added to the element's angle, in degrees.
	Angle float64 `json:"angle"`
	// Blended is true when the element has a blend, and SrcAlpha and DstAlpha are then its alphas (0 to 255) at this
	// tick: the element's own, moved toward the next one's when the action interpolates its blend. Without a blend
	// they are 255 and 0 and nothing is blended.
	Blended  bool    `json:"blended"`
	SrcAlpha float64 `json:"srcAlpha"`
	DstAlpha float64 `json:"dstAlpha"`
}

// Interpolate gives what the Interpolate directives of a add to the element of the action that is drawn, at tick
// ticks of that element (0 at its first tick). From element d to the next one n (d+1, or LoopStart after the last
// element), a property that has n in its list moves from d's value to n's by ticks divided by the time of d; nothing moves for
// an element whose time is not above 0 (a held element, which lasts for ever, or one of no time, which the engine
// does not show) or at tick 0. The sums are made in single precision, as Ikemen GO makes them: a host cuts an alpha to
// a whole number, and 9.999999 is not 10. An element out of range gives the zero Interpolation with no blend.
func Interpolate(a Animation, element, ticks int) Interpolation {
	out := Interpolation{SrcAlpha: 255}
	if element < 0 || element >= len(a.Frames) {
		return out
	}
	cur := a.Frames[element]
	src, dst, blended := cur.Alphas()
	if blended {
		out.Blended, out.SrcAlpha, out.DstAlpha = true, float64(src), float64(dst)
	}
	next := element + 1
	if element >= len(a.Frames)-1 {
		next = a.LoopStart
	}
	if next < 0 || next >= len(a.Frames) || cur.Time <= 0 {
		return out
	}
	progress := float32(ticks) / float32(cur.Time)
	if progress <= 0 {
		return out
	}
	nx := a.Frames[next]
	if contains(a.InterpolateOffset, next) {
		out.OffsetX = float64(float32(nx.offsetX()-cur.offsetX()) * progress)
		out.OffsetY = float64(float32(nx.offsetY()-cur.offsetY()) * progress)
	}
	if contains(a.InterpolateScale, next) {
		out.ScaleX = towards(cur.scaleX(), nx.scaleX(), progress)
		out.ScaleY = towards(cur.scaleY(), nx.scaleY(), progress)
	}
	if contains(a.InterpolateAngle, next) {
		out.Angle = towards(cur.angle(), nx.angle(), progress)
	}
	if blended && contains(a.InterpolateBlend, next) {
		nsrc, ndst, _ := nx.Alphas()
		out.SrcAlpha = float64(float32(src) + float32(nsrc-src)*progress)
		out.DstAlpha = float64(float32(dst) + float32(ndst-dst)*progress)
	}
	return out
}

// towards is the part of the way from one value to another that progress makes.
func towards(from, to float64, progress float32) float64 {
	return float64((float32(to) - float32(from)) * progress)
}

func contains(list []int, value int) bool {
	for _, v := range list {
		if v == value {
			return true
		}
	}
	return false
}

func (f Frame) offsetX() int {
	if strings.ContainsAny(string(f.Flip), "Hh") {
		return -f.X
	}
	return f.X
}

func (f Frame) offsetY() int {
	if strings.ContainsAny(string(f.Flip), "Vv") {
		return -f.Y
	}
	return f.Y
}

func (f Frame) scaleX() float64 { return floatOr(f.XScale, 1) }
func (f Frame) scaleY() float64 { return floatOr(f.YScale, 1) }
func (f Frame) angle() float64  { return floatOr(f.Angle, 0) }

func floatOr(value *float64, fallback float64) float64 {
	if value == nil {
		return fallback
	}
	return *value
}

// Alphas reads the Blend field as Ikemen GO does (anim.go:96-160): blended is false for a frame with none (or one it
// does not understand); otherwise src and dst are the alphas, 0 to 255, the add with alpha "AS128D128" having 128 and 128,
// a plain "A" 255 and 255, "A1" 255 and 128, "S" a subtraction at 255 and 255.
func (f Frame) Alphas() (src, dst int, blended bool) {
	text := strings.TrimSpace(string(f.Blend))
	if text == "" {
		return 255, 0, false
	}
	if i := strings.IndexAny(text, "ASas"); i >= 0 {
		text = text[i:]
	}
	a := strings.ToLower(text)
	switch {
	case a == "a1":
		return 255, 128, true
	case strings.HasPrefix(a, "sas"):
		src, dst = alphaNumbers(a, 3, 255, 255)
		return src, dst, true
	case strings.HasPrefix(a, "sa"):
		return 255, 255, true
	case strings.HasPrefix(a, "as"):
		src, dst = alphaNumbers(a, 2, 255, 0)
		return src, dst, true
	case strings.HasPrefix(a, "ss"):
		src, dst = alphaNumbers(a, 2, 255, 255)
		return src, dst, true
	case a[0] == 'a', a[0] == 's':
		return 255, 255, true
	}
	return 255, 0, false
}

// alphaNumbers reads "<src>d<dst>" from position start of a (anim.go parseAlphaNumbers): a number is
// clamped to 255 after its low 14 bits are kept, and a missing part keeps its default.
func alphaNumbers(a string, start int, defSrc, defDst int) (src, dst int) {
	src, dst = defSrc, defDst
	i := start
	n := 0
	for ; i < len(a) && a[i] >= '0' && a[i] <= '9'; i++ {
		n = n*10 + int(a[i]-'0')
		n &= 0x3fffffff
	}
	n &= 0x3fff
	src = min(n, 255)
	if i < len(a) && a[i] == 'd' {
		i++
		if i < len(a) && a[i] >= '0' && a[i] <= '9' {
			n = 0
			for ; i < len(a) && a[i] >= '0' && a[i] <= '9'; i++ {
				n = n*10 + int(a[i]-'0')
				n &= 0x3fffffff
			}
			dst = min(n&0x3fff, 255)
		}
	}
	return src, dst
}
