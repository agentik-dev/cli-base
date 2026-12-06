package term

import (
	"math"
	"strings"
	"unicode/utf8"
)

// ShimmerOpts tunes the traveling character-highlight wave in Shimmer.
// Zero values select calm defaults (radius 5 cells, dwell 10 virtual cells,
// TokenAccent base tone).
type ShimmerOpts struct {
	Radius int   // 0 -> default (5 cells)
	Rest   int   // 0 -> default (10 virtual cells dwell margin)
	Base   Token // zero value TokenAccent
}

const (
	defaultShimmerRadius = 5
	defaultShimmerRest   = 10
)

type shimmerCluster struct {
	raw   string
	col   int
	width int
	space bool
}

type rgbTriplet struct{ r, g, b uint8 }

// Shimmer renders text with a smooth left-to-right C1 raised-cosine highlight
// wave driven by frame.
//
// When m's effective tier is ColorNone, !m.Redraw, m.Surface != Screen, or text
// has no visible ink (or already holds ANSI escapes), text is returned
// untouched with zero escape bytes. Across all tiers Visible(Shimmer(...)) ==
// text and Measure(Shimmer(...)) == Measure(text).
func Shimmer(text string, frame int, m Mode, opts ...ShimmerOpts) string {
	tier := m.EffectiveTier()
	if tier == ColorNone || !m.Redraw || m.Surface != Screen || text == "" {
		return text
	}
	if strings.Contains(text, "\033") {
		return text
	}

	clusters, totalCols, hasInk := segmentShimmer(text)
	if !hasInk || totalCols <= 0 {
		return text
	}

	var opt ShimmerOpts
	if len(opts) > 0 {
		opt = opts[0]
	}
	radius := opt.Radius
	if radius <= 0 {
		radius = defaultShimmerRadius
	}
	rest := opt.Rest
	if rest <= 0 {
		rest = defaultShimmerRest
	}

	leadIn := max(radius-1, 0)
	cycle := totalCols + radius + rest + leadIn
	u := frame % cycle
	if u < 0 {
		u += cycle
	}
	center := float64(u)
	if u >= totalCols+radius+rest {
		center = float64(u - cycle)
	}

	var b strings.Builder
	b.Grow(len(text) + 64)

	switch tier {
	case ColorTrue:
		baseRGB, peakRGB := shimmerRGBRamp(opt.Base)
		var cur rgbTriplet
		emitted := false
		for _, c := range clusters {
			if c.space {
				b.WriteString(c.raw)
				continue
			}
			pos := float64(c.col) + 0.5*float64(max(c.width-1, 0))
			t := shimmerBell(pos, center, float64(radius))
			rgb := lerpRGB(baseRGB, peakRGB, t)
			if !emitted || rgb != cur {
				b.WriteString(RGB(rgb.r, rgb.g, rgb.b))
				cur = rgb
				emitted = true
			}
			b.WriteString(c.raw)
		}
		if emitted {
			b.WriteString(Reset)
		}

	case Color256:
		ramp := shimmer256Ramp(opt.Base)
		var cur uint8
		emitted := false
		for _, c := range clusters {
			if c.space {
				b.WriteString(c.raw)
				continue
			}
			pos := float64(c.col) + 0.5*float64(max(c.width-1, 0))
			t := shimmerBell(pos, center, float64(radius))
			idx := int(math.Round(t * float64(len(ramp)-1)))
			idx = min(max(idx, 0), len(ramp)-1)
			code := ramp[idx]
			if !emitted || code != cur {
				b.WriteString(ANSI256(code))
				cur = code
				emitted = true
			}
			b.WriteString(c.raw)
		}
		if emitted {
			b.WriteString(Reset)
		}

	default: // Color16
		fg16 := shimmer16Base(opt.Base)
		curBucket := -1
		for _, c := range clusters {
			if c.space {
				b.WriteString(c.raw)
				continue
			}
			pos := float64(c.col) + 0.5*float64(max(c.width-1, 0))
			t := shimmerBell(pos, center, float64(radius))
			bucket := 0
			switch {
			case t >= 0.72:
				bucket = 2
			case t >= 0.28:
				bucket = 1
			}
			if bucket != curBucket {
				if curBucket != -1 {
					b.WriteString(Reset)
				}
				switch bucket {
				case 0:
					b.WriteString(Dim)
				case 1:
					b.WriteString(fg16)
				case 2:
					b.WriteString(fg16)
					b.WriteString(Bold)
				}
				curBucket = bucket
			}
			b.WriteString(c.raw)
		}
		if curBucket != -1 {
			b.WriteString(Reset)
		}
	}

	return b.String()
}

// segmentShimmer groups each base rune with any trailing zero-column combining
// marks so an SGR sequence is never inserted inside a grapheme cluster.
func segmentShimmer(s string) (clusters []shimmerCluster, totalCols int, hasInk bool) {
	clusters = make([]shimmerCluster, 0, len(s))
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		w := RuneColumns(r)
		end := i + size
		for end < len(s) {
			nr, nsize := utf8.DecodeRuneInString(s[end:])
			if RuneColumns(nr) != 0 {
				break
			}
			end += nsize
		}
		sp := end == i+1 && (s[i] == ' ' || s[i] == '\t')
		if !sp && w > 0 {
			hasInk = true
		}
		clusters = append(clusters, shimmerCluster{
			raw:   s[i:end],
			col:   totalCols,
			width: w,
			space: sp,
		})
		totalCols += w
		i = end
	}
	return clusters, totalCols, hasInk
}

func shimmerBell(pos, center, radius float64) float64 {
	dist := math.Abs(pos - center)
	if dist >= radius || radius <= 0 {
		return 0
	}
	return 0.5 * (1.0 + math.Cos(math.Pi*dist/radius))
}

func lerpRGB(a, b rgbTriplet, t float64) rgbTriplet {
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	lerp := func(x, y uint8) uint8 {
		v := float64(x) + (float64(y)-float64(x))*t
		return uint8(math.Round(min(max(v, 0), 255)))
	}
	return rgbTriplet{
		r: lerp(a.r, b.r),
		g: lerp(a.g, b.g),
		b: lerp(a.b, b.b),
	}
}

func shimmerRGBRamp(tok Token) (base, peak rgbTriplet) {
	switch tok {
	case TokenOK:
		return rgbTriplet{52, 185, 135}, rgbTriplet{220, 252, 238}
	case TokenWarn:
		return rgbTriplet{218, 162, 32}, rgbTriplet{254, 246, 210}
	case TokenBroken:
		return rgbTriplet{215, 95, 95}, rgbTriplet{254, 226, 226}
	case TokenUnknown:
		return rgbTriplet{168, 118, 220}, rgbTriplet{243, 230, 255}
	case TokenMuted, TokenRule:
		return rgbTriplet{130, 145, 165}, rgbTriplet{226, 236, 248}
	case TokenTitle:
		return rgbTriplet{190, 205, 222}, rgbTriplet{255, 255, 255}
	default:
		return rgbTriplet{104, 162, 198}, rgbTriplet{236, 250, 255}
	}
}

func shimmer256Ramp(tok Token) [5]uint8 {
	switch tok {
	case TokenOK:
		return [5]uint8{65, 72, 78, 121, 231}
	case TokenWarn:
		return [5]uint8{136, 178, 214, 221, 231}
	case TokenBroken:
		return [5]uint8{131, 167, 203, 217, 231}
	case TokenUnknown:
		return [5]uint8{133, 140, 177, 219, 231}
	case TokenMuted, TokenRule:
		return [5]uint8{242, 246, 250, 253, 255}
	case TokenTitle:
		return [5]uint8{250, 252, 253, 255, 231}
	default:
		return [5]uint8{244, 110, 117, 159, 231}
	}
}

func shimmer16Base(tok Token) string {
	switch tok {
	case TokenOK:
		return Green
	case TokenWarn:
		return Yellow
	case TokenBroken:
		return Red
	case TokenUnknown:
		return Magenta
	case TokenMuted, TokenRule:
		return Cyan
	default:
		return Cyan
	}
}
