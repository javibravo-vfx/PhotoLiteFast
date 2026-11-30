package main

import "strings"

var colorKeys = []string{"ocio:colorspace", "ocio:ColorSpace", "oiio:ColorSpace", "oiio:colorspace", "ColorSpace", "COLORSPACE", "colorspace", "colorSpace", "color_space", "inputColorSpace", "nuke:colorspace", "nuke/colorspace", "nuke/input/colorspace", "exr/colorspace", "input/colorspace", "aces:colorspace"}

func colorTagKey(s string) bool {
	s = strings.ToLower(s)
	for _, k := range colorKeys {
		if s == strings.ToLower(k) {
			return true
		}
	}
	return false
}
func parseColorTag(s string) string {
	s = strings.ToLower(strings.Trim(s, "\x00 \t\r\n\""))
	s = strings.NewReplacer(" ", "", "-", "", "_", "", ".", "", ":", "").Replace(s)
	switch s {
	case "acescg", "acesacescg", "linap1", "linearap1", "ap1":
		return "ACEScg"
	case "aces20651", "acesaces20651", "linap0", "linearap0", "ap0":
		return "ACES2065-1"
	case "linearsrgb", "linearsrgbrec709", "linrec709", "linearrec709", "linearrec709(srgb)", "linearrec709srgb", "utilitylinearrec709(srgb)", "utilitylinearsrgb", "utilitylinearrec709", "linsrgb", "lin709", "linear709", "srgblinear", "rec709linear":
		return "Linear sRGB"
	}
	return ""
}
func resolveColor(tag, primaries string, aces bool, fallback string) (string, string) {
	if aces {
		return "ACES2065-1", "ACES flag"
	}
	if primaries != "" && !strings.HasPrefix(primaries, "Unknown") {
		if tag != "" && tag != primaries {
			return primaries, "Chromaticities (tag conflicts: " + tag + ")"
		}
		return primaries, "Chromaticities"
	}
	if tag != "" {
		return tag, "Color space tag"
	}
	if primaries != "" {
		return primaries, "Unrecognized primaries"
	}
	return fallback, "Assumed (no metadata)"
}
