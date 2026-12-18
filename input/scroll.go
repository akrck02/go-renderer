package input

// PixelsPerScrollLine is how many layout pixels make a line of scroll, the unit of ScrollDelta and
// ScrollDeltaX: about a mouse wheel's notch, as browsers count it. A backend whose system scrolls
// by pixels (a browser's wheel, a touchpad's swipe) divides by it.
const PixelsPerScrollLine = 100

// AddScroll records scroll movement (called by the backend).
func (feed Feed) AddScroll(delta float64) { feed.state.ScrollDelta += delta }

// AddHorizontalScroll records sideways scroll movement (called by the backend).
func (feed Feed) AddHorizontalScroll(delta float64) { feed.state.ScrollDeltaX += delta }
