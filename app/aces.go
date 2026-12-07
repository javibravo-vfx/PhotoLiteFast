package main

import (
	_ "embed"
	"math"
	"sync"
)

// Go implementation based on the ACES 1.0.3 SDR reference transforms
// (RRT, ODT.Academy.sRGB_100nits_dim, ODT.Academy.Rec709_100nits_dim).
// Source: https://github.com/ampas/aces-dev/tree/v1.3/transforms/ctl
// Copyright © 2015 Academy of Motion Picture Arts and Sciences (A.M.P.A.S.).
// See ACES-LICENSE.txt. This is an independent implementation; no endorsement.
// The tone curves use interpolated FP32 lookup tables for speed.
//
//go:embed ACES-LICENSE.txt
var acesLicense string

type toneSpline struct {
	low, high                     []float64
	x0, x1, x2, y0, y2, highSlope float64
}

func (s toneSpline) eval(x float64) float64 {
	if x <= s.x0 {
		return s.y0
	}
	if x >= s.x2 {
		return s.y2 * math.Pow(x/s.x2, s.highSlope)
	}
	c, a, b := s.low, s.x0, s.x1
	if x >= s.x1 {
		c, a, b = s.high, s.x1, s.x2
	}
	t := float64(len(c)-3) * math.Log(x/a) / math.Log(b/a)
	i := int(t)
	if i > len(c)-3 {
		i = len(c) - 3
	}
	t -= float64(i)
	// Quadratic uniform B-spline evaluated in log luminance.
	u := 1 - t
	return math.Pow(10, .5*u*u*c[i]+(.5+t-t*t)*c[i+1]+.5*t*t*c[i+2])
}

var rrtCurve = toneSpline{[]float64{-4, -4, -3.1573765773, -.4852499958, 1.8477324706, 1.8477324706}, []float64{-.7185482425, 2.0810307172, 3.6681241237, 4, 4, 4}, .18 / 32768, .18, .18 * 262144, .0001, 10000, 0}
var odtCurve = toneSpline{[]float64{-1.6989700043, -1.6989700043, -1.4779, -1.2291, -.8648, -.448, .00518, .4511080334, .9113744414, .9113744414}, []float64{.5154386965, .8470437783, 1.1358, 1.3802, 1.5197, 1.5985, 1.6467, 1.6746091357, 1.6878733390, 1.6878733390}, rrtCurve.eval(.18 * math.Exp2(-6.5)), 4.8, rrtCurve.eval(.18 * math.Exp2(6.5)), .02, 48, .04}

func acesTone(x float64) float64 { return (odtCurve.eval(rrtCurve.eval(x)) - .02) / 47.98 }

const acesLUTShift = 14
const acesLUTCount = 0x7f800000 >> acesLUTShift

var acesOnce sync.Once
var acesToneLUT, acesSurroundLUT [acesLUTCount + 1]float32

func initACES() {
	acesOnce.Do(func() {
		for i := 0; i <= acesLUTCount; i++ {
			x := float64(math.Float32frombits(uint32(i) << acesLUTShift))
			x = math.Min(65504, x)
			acesToneLUT[i] = float32(acesTone(x))
			acesSurroundLUT[i] = float32(math.Pow(math.Max(x, 1e-10), -.0189))
		}
	})
}
func acesLookup(v float64, table *[acesLUTCount + 1]float32) float64 {
	if !(v > 0) {
		return float64(table[0])
	}
	if v > 65504 {
		v = 65504
	}
	b := math.Float32bits(float32(v))
	i := b >> acesLUTShift
	t := float32(b&((1<<acesLUTShift)-1)) / float32(1<<acesLUTShift)
	return float64(table[i] + (table[i+1]-table[i])*t)
}
func toAP0(r, g, b float64, space string) (float64, float64, float64) {
	switch space {
	case "ACES2065-1":
		return r, g, b
	case "ACEScg", "ACEScg (assumed)":
		return .69545224*r + .14067870*g + .16386906*b, .04479456*r + .85967112*g + .09553432*b, -.00552588*r + .00402521*g + 1.00150067*b
	default: // Linear Rec.709 / sRGB D65 to AP0, Bradford D65 -> D60.
		return .43963298*r + .38298870*g + .17737832*b, .08977644*r + .81343943*g + .09678413*b, .01754117*r + .11154655*g + .87091228*b
	}
}
func ap1Y(r, g, b float64) float64      { return .2722287168*r + .6740817658*g + .0536895174*b }
func bounded(x, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, x)) }
func acesReference(r, g, b float64, space string) (float64, float64, float64) {
	r, g, b = toAP0(r, g, b, space)
	hi := math.Max(r, math.Max(g, b))
	lo := math.Min(r, math.Min(g, b))
	sat := (math.Max(hi, 1e-10) - math.Max(lo, 1e-10)) / math.Max(hi, .01)
	x := (sat - .4) / .2
	t := math.Max(1-math.Abs(x)*.5, 0)
	sh := .5 * (1 + math.Copysign(1-t*t, x))
	yc := (r + g + b + 1.75*math.Sqrt(math.Max(0, r*r+g*g+b*b-r*g-g*b-b*r))) / 3
	gain := .05 * sh
	if yc >= .16 {
		gain = 0
	} else if yc > .08*2/3 {
		gain *= .08/yc - .5
	}
	r *= 1 + gain
	g *= 1 + gain
	b *= 1 + gain
	// Red sweetener, compact-support cubic basis. Only evaluate hue in red sector.
	if sat > 0 && 2*r > g+b {
		hue := math.Abs(math.Atan2(math.Sqrt(3)*(g-b), 2*r-g-b) * 180 / math.Pi)
		u := hue / 33.75
		var weight float64
		if u < 1 {
			weight = 1 - 1.5*u*u + .75*u*u*u
		} else if u < 2 {
			v := 2 - u
			weight = .25 * v * v * v
		}
		r += weight * sat * (.03 - r) * .18
	}
	r, g, b = math.Max(0, r), math.Max(0, g), math.Max(0, b)
	r, g, b = bounded(1.4514393161*r-.2365107469*g-.2149285693*b, 0, 65504), bounded(-.0765537734*r+1.1762296998*g-.0996759264*b, 0, 65504), bounded(.0083161484*r-.0060324498*g+.9977163014*b, 0, 65504)
	y := ap1Y(r, g, b) * .04
	r, g, b = .96*r+y, .96*g+y, .96*b+y
	r, g, b = acesLookup(r, &acesToneLUT), acesLookup(g, &acesToneLUT), acesLookup(b, &acesToneLUT)
	// Dim surround compensation preserves xy chromaticity: scale by Y^.9811/Y.
	y = ap1Y(r, g, b)
	if y > 0 {
		f := acesLookup(y, &acesSurroundLUT)
		r *= f
		g *= f
		b *= f
	} else {
		r, g, b = 0, 0, 0
	}
	y = ap1Y(r, g, b) * .07
	r, g, b = .93*r+y, .93*g+y, .93*b+y
	// AP1 D60 -> Rec.709 D65 (Bradford CAT).
	return 1.70505099*r - .62179212*g - .08325887*b, -.13025642*r + 1.14080474*g - .01054832*b, -.02400336*r - .12896898*g + 1.15297234*b
}
