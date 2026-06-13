package game

type PlayerSample struct {
	Time   float64
	Pos    Vec3
	Yaw    float32
	Pitch  float32
	Alive  bool
	Health int
}

type PlayerHistory struct {
	samples []PlayerSample
}

func NewPlayerHistory() PlayerHistory {
	return PlayerHistory{samples: make([]PlayerSample, 0, int(TickRate*HistorySeconds)+8)}
}

func (h *PlayerHistory) Add(sample PlayerSample) {
	h.samples = append(h.samples, sample)
	cutoff := sample.Time - HistorySeconds
	first := 0
	for first < len(h.samples) && h.samples[first].Time < cutoff {
		first++
	}
	if first > 0 {
		copy(h.samples, h.samples[first:])
		h.samples = h.samples[:len(h.samples)-first]
	}
}

func (h PlayerHistory) At(t float64) (PlayerSample, bool) {
	if len(h.samples) == 0 {
		return PlayerSample{}, false
	}
	if t <= h.samples[0].Time {
		return h.samples[0], true
	}
	last := h.samples[len(h.samples)-1]
	if t >= last.Time {
		return last, true
	}
	for i := 0; i < len(h.samples)-1; i++ {
		a := h.samples[i]
		b := h.samples[i+1]
		if t >= a.Time && t <= b.Time {
			span := b.Time - a.Time
			if span <= 0 {
				return a, true
			}
			alpha := float32((t - a.Time) / span)
			return PlayerSample{
				Time: t,
				Pos: Vec3{
					X: a.Pos.X + (b.Pos.X-a.Pos.X)*alpha,
					Y: a.Pos.Y + (b.Pos.Y-a.Pos.Y)*alpha,
					Z: a.Pos.Z + (b.Pos.Z-a.Pos.Z)*alpha,
				},
				Yaw:    a.Yaw + (b.Yaw-a.Yaw)*alpha,
				Pitch:  a.Pitch + (b.Pitch-a.Pitch)*alpha,
				Alive:  a.Alive && b.Alive,
				Health: a.Health,
			}, true
		}
	}
	return last, true
}
