package main

// Conservative policy based on Windows x64 benchmarks, run 47270201362.
// Only promote native-supported scanline EXRs in the measured large/many-
// channel region. Tiny/simple files retain the Go path, avoiding DLL startup
// cost. Tiled/multipart and newer compression modes already require Core.
// The cutoffs are conservative policy choices, not measured crossover points.
func preferEXRCore(h exrHeader,limit,mw,mh,requested int) bool {
	if h.Compression>3 {return true}
	if h.Compression<0||h.W<=0||h.H<=0||h.W>200000||h.H>200000 {return false}
	pixels:=int64(h.W)*int64(h.H)
	channels:=len(h.Channels)
	if pixels>=2000000&&channels>=8 {return true}
	if h.Compression==3&&pixels>=900000&&channels>=24 {return true}
	// A page with multiple requested AOVs was measured at 2K or above;
	// keep smaller requests on the existing path until further measurements.
	return false
}
