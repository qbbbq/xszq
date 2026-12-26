package cards

type Quality uint8

const (
	Green Quality = iota + 1
	Purple
	Orange
	Veteran
	Legend
	Red
	Blue
	Supreme
)

func (q Quality) ShowFace() bool {
	return q >= Purple && q <= Supreme
}

type Version struct {
	ID, Player uint64
	Code       string
	Quality    Quality
}

func CanAdd(existing []Version, v Version) bool {
	if v.ID == 0 || v.Player == 0 || v.Code == "" || v.Quality < Green || v.Quality > Supreme {
		return false
	}
	for _, other := range existing {
		if other.ID == v.ID {
			return false
		}
		if other.Player == v.Player && other.Code == v.Code {
			return false
		}
	}
	return true
}
