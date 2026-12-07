package main

import (
	"path/filepath"
	"sort"
	"strings"
)

// Only attributes describing the stored RGB encoding belong here.
// FilmLight viewing/working/camera input metadata and Nuke input transforms
// are pipeline history, not a declaration of the stored linear pixel space.
var colorKeys = []string{
	"colorInteropID", "colorInteropId", "colorinteropid",
	"ocio:colorspace", "ocio:ColorSpace", "oiio:ColorSpace", "oiio:colorspace",
	"aces:colorspace", "nuke:colorspace", "nuke/colorspace",
	"ColorSpace", "COLORSPACE", "colorspace", "colorSpace", "color_space",
	"exr/colorspace", "exr/ColorSpace", "exr/colorInteropID",
}

func colorTagKey(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, k := range colorKeys {
		if s == strings.ToLower(k) {
			return true
		}
	}
	return false
}

func parseColorTag(s string) string {
	s = strings.ToLower(strings.Trim(s, "\x00 \t\r\n\""))
	s = strings.NewReplacer(" ", "", "-", "", "_", "", ".", "", ":", "", "/", "").Replace(s)
	switch s {
	case "acescg", "acesacescg", "linap1", "linearap1", "ap1", "linap1scene", "aceslinearap1", "aceslinap1":
		return "ACEScg"
	case "aces20651", "acesaces20651", "linap0", "linearap0", "ap0", "linap0scene", "aceslinearap0", "aceslinap0":
		return "ACES2065-1"
	case "linearsrgb", "linearsrgbrec709", "linrec709", "linearrec709", "linearrec709(srgb)", "linearrec709srgb", "utilitylinearrec709(srgb)", "utilitylinearsrgb", "utilitylinearrec709", "linsrgb", "lin709", "linear709", "srgblinear", "rec709linear", "linrec709scene":
		return "Linear sRGB"
	}
	return ""
}

type colorClaim struct {
	space, source string
	rank          int
}
type colorMetadata struct {
	claims []colorClaim
	primaries string
	aces bool
}

func (m *colorMetadata) add(key, value string) {
	if !colorTagKey(key) {
		return
	}
	space := parseColorTag(value)
	if space == "" {
		return
	}
	key = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(key)), "exr/")
	rank := 20
	source := "Color space tag"
	if key == "colorinteropid" {
		rank = 40
		source = "colorInteropID"
	}
	m.claims = append(m.claims, colorClaim{space, source, rank})
}

func (m colorMetadata) resolve(fallback string) (string, string) {
	claims := append([]colorClaim(nil), m.claims...)
	knownPrimaries := m.primaries != "" && !strings.HasPrefix(m.primaries, "Unknown")
	if knownPrimaries {
		claims = append(claims, colorClaim{m.primaries, "Chromaticities", 30})
	}
	// A flag without a contradictory pixel-space declaration is valid AP0
	// evidence. A stale flag must not override AP1 chromaticities or an
	// explicit encoding tag. Expose every disagreement, never hide it.
	if m.aces {
		claims = append(claims, colorClaim{"ACES2065-1", "ACES flag", 10})
	}
	if len(claims) == 0 {
		if m.primaries != "" {
			return m.primaries, "Unrecognized primaries"
		}
		return fallback, "Assumed (no pixel color metadata)"
	}
	sort.Slice(claims, func(i, j int) bool {
		if claims[i].rank != claims[j].rank {
			return claims[i].rank > claims[j].rank
		}
		if claims[i].space != claims[j].space {
			return claims[i].space < claims[j].space
		}
		return claims[i].source < claims[j].source
	})
	top := claims[0]
	conflict := false
	tied := false
	details := []string{}
	seen := map[string]bool{}
	for _, c := range claims {
		if c.space != top.space {
			conflict = true
			if c.rank == top.rank {
				tied = true
			}
		}
		d := c.source + ": " + c.space
		if !seen[d] {
			details = append(details, d)
			seen[d] = true
		}
	}
	if tied {
		return fallback, "Conflict (equally ranked pixel tags; using " + fallback + "): " + strings.Join(details, "; ")
	}
	if conflict {
		return top.space, top.source + " (conflict; using " + top.space + "): " + strings.Join(details, "; ")
	}
	if m.primaries != "" && !knownPrimaries {
		return top.space, top.source + " (unrecognized chromaticities; using " + top.space + ")"
	}
	return top.space, top.source
}

func resolveColor(tag, primaries string, aces bool, fallback string) (string, string) {
	m := colorMetadata{primaries: primaries, aces: aces}
	m.add("colorspace", tag)
	return m.resolve(fallback)
}

func autoViewerLook() colorLook {
	k := defaultLook
	k.View = "Auto"
	return k
}

func isEXR(path string) bool {
	return strings.EqualFold(filepath.Ext(path), ".exr")
}

func displayViewForPath(path, view string) string {
	if view != "" && view != "Auto" {
		return view
	}
	if isEXR(path) || isFilmScan(path) {
		return "ACES Rec.709"
	}
	return "sRGB"
}

func formatLookIndex(path string) int {
	if isEXR(path) {
		return 1
	}
	if isFilmScan(path) {
		return 2
	}
	return 0
}

func resolvedLookForPath(path string, k colorLook) colorLook {
	k.View = displayViewForPath(path, k.View)
	return k
}
