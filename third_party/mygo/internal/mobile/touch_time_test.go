package mobile

import (
	"testing"

	"github.com/egoist/mygo/internal/mobile/wire"
	"github.com/egoist/mygo/internal/platform"
)

func TestMobilePointerEventsCarryHostTimestamps(t *testing.T) {
	handler := &surfaceEvents{}
	s := newSurface(&window{h: handler})
	phases := [...]string{"down", "move", "up"}
	timestamps := [...]float64{12.5, 12.55, 12.6}
	for i := range phases {
		s.touch(&wire.TouchEvent{Pointer: 1, Phase: phases[i], Kind: "touch", Time: timestamps[i]})
	}
	if len(handler.events) != 8 {
		t.Fatalf("unexpected touch events: %+v", handler.events)
	}
	want := [...]struct {
		index int
		kind  platform.SurfaceEventKind
		phase int
	}{
		{0, platform.TouchDown, 0},
		{2, platform.PointerDown, 0},
		{3, platform.TouchMove, 1},
		{4, platform.PointerMove, 1},
		{5, platform.TouchUp, 2},
		{6, platform.PointerUp, 2},
	}
	for _, w := range want {
		event := handler.events[w.index]
		ts := timestamps[w.phase]
		if event.Kind != w.kind || event.TouchTime != ts || event.Time != ts*1000 {
			t.Fatalf("%s (%d) lost native event time: %+v", phases[w.phase], w.kind, event)
		}
	}
}
