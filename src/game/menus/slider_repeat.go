package menus

import "time"

type sliderRepeat struct {
	key  int32
	next time.Time
}

// A held arrow belongs to the field on which the key went down. Navigation
// cancels the hold even if the user later returns to that same field.
func (h *sliderRepeat) poll(keys []int32, now time.Time, active, left, right bool, l, r int32) []int32 {
	if !active || left == right {
		*h = sliderRepeat{}
		return keys
	}
	key := l
	if right {
		key = r
	}
	if len(keys) > 0 {
		*h = sliderRepeat{}
		for _, k := range keys {
			if k != key {
				return keys
			}
		}
		h.key = key
		h.next = now.Add(310 * time.Millisecond)
		return keys
	}
	if key != h.key {
		*h = sliderRepeat{}
		return keys
	}
	for !now.Before(h.next) && len(keys) < 100 {
		keys = append(keys, key)
		h.next = h.next.Add(65 * time.Millisecond)
	}
	return keys
}
