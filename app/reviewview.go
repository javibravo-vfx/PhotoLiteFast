package main

// Session-only policy. A manual hide applies to the current image, not the next one.
type reviewVisibility struct {
	auto, show bool
	generation uint64
}

func newReviewVisibility() reviewVisibility      { return reviewVisibility{auto: true} }
func (v *reviewVisibility) open()                { v.generation++; v.show = v.auto }
func (v *reviewVisibility) hide()                { v.generation++; v.show = false }
func (v *reviewVisibility) toggle()              { v.generation++; v.show = !v.show }
func (v *reviewVisibility) toggleAuto()          { v.auto = !v.auto; v.open() }
func (v reviewVisibility) accepts(g uint64) bool { return v.show && v.generation == g }
func (v reviewVisibility) visible(editing bool, d *reviewDoc) bool {
	return editing || (v.show && d != nil && len(d.Marks) != 0)
}
