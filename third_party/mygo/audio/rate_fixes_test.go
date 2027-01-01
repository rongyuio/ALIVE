package audio

import (
	"fmt"
	"math"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/wait"
)

// renderRate mixes n frames at the output's rate.
func renderRate(n, rate int) []float32 {
	out := make([]float32, n*channels)
	mixAtRate(out, rate)
	return out
}

func TestOutputRates(t *testing.T) {
	for _, tc := range []struct {
		rate int
		want []int
	}{
		{192000, []int{192000, 96000, 48000, 44100}},
		{176400, []int{176400, 88200, 44100, 48000}},
		{96000, []int{96000, 48000, 44100}},
		{88200, []int{88200, 44100, 48000}},
		{48000, []int{48000, 44100}},
		{44100, []int{44100, 48000}},
		{8000, []int{8000, 48000, 44100}},
	} {
		if got := outputRates(tc.rate); !slices.Equal(got, tc.want) {
			t.Errorf("outputRates(%d) = %v, want %v", tc.rate, got, tc.want)
		}
	}
}

func TestNullDeviceKeepsTimeAtRate(t *testing.T) {
	start := time.Date(2026, 10, 16, 12, 0, 0, 0, time.UTC)
	for _, rate := range []int{48000, 96000, 192000} {
		clock := start
		d := newNullDevice(false, rate)
		d.next = start
		d.now = func() time.Time { return clock }
		d.sleep = func(dt time.Duration) { clock = clock.Add(max(dt, 0)) }
		chunk := make([]float32, rate/100*channels) // 10 ms
		for range 10 {
			if err := d.write(chunk); err != nil {
				t.Fatal(err)
			}
		}
		if got := clock.Sub(start); got != 100*time.Millisecond {
			t.Errorf("at %d Hz: 100 ms of frames played in %v", rate, got)
		}
	}
}

func TestMixAt96kPassesThrough(t *testing.T) {
	setup(t)
	samples := sine(96000, 0.05, 1000, 3000)
	p := NewSound(96000, 2, samples).NewPlayer()
	p.Play()
	n := len(samples) / 2
	out := renderRate(n, 96000)
	for i := range out {
		if out[i] != samples[i] {
			t.Fatalf("frame %d channel %d = %v, want %v", i/2, i%2, out[i], samples[i])
		}
	}
	if got, want := p.Position(), frames(int64(n), 96000); got != want {
		t.Errorf("Position = %v, want %v", got, want)
	}
}

func TestMix192kTo96k(t *testing.T) {
	setup(t)
	p := NewSound(192000, 2, sine(192000, 0.25, 1000, 40000)).Play()
	n := 14400
	out := renderRate(n, 96000)
	seg := out[2*4800:] // 50 ms in, clear of startup
	for c, hz := range []int{1000, 40000} {
		db := hannDB(seg, 96000, c, hz)
		t.Logf("%d Hz: %.3f dB", hz, db)
		if math.Abs(db) > 0.1 {
			t.Errorf("%d Hz at 96 kHz plays at %+.3f dB", hz, db)
		}
	}
	// Neither channel leaks into the other.
	for _, tc := range []struct{ c, hz int }{{1, 1000}, {0, 40000}} {
		if db := hannDB(seg, 96000, tc.c, tc.hz); db > -80 {
			t.Errorf("channel %d has %d Hz at %.1f dB", tc.c, tc.hz, db)
		}
	}
	if got, want := p.Position(), frames(int64(n), 96000); (got - want).Abs() > time.Microsecond {
		t.Errorf("Position = %v, want %v", got, want)
	}
}

func TestMix192kTo96kRejectsAlias(t *testing.T) {
	setup(t)
	NewSound(192000, 2, sine(192000, 0.25, 1000, 50000)).Play()
	out := renderRate(14400, 96000)
	seg := out[2*4800:]
	if db := hannDB(seg, 96000, 0, 1000); math.Abs(db) > 0.1 {
		t.Errorf("1 kHz control at %+.3f dB", db)
	}
	db := hannDB(seg, 96000, 1, 46000)
	t.Logf("50 kHz alias at 46 kHz: %.3f dB", db)
	if db > -80 {
		t.Errorf("50 kHz aliases to 46 kHz at %.1f dB", db)
	}
}

func TestMix44kTo96k(t *testing.T) {
	setup(t)
	p := NewSound(44100, 2, sine(44100, 0.5, 1000, 19000)).Play()
	n := 28800 // 0.3 s at 96 kHz, inside the 0.5 s sound
	out := renderRate(n, 96000)
	seg := out[2*4800:]
	for c, hz := range []int{1000, 19000} {
		if db := hannDB(seg, 96000, c, hz); math.Abs(db) > 0.1 {
			t.Errorf("%d Hz at 96 kHz plays at %+.3f dB", hz, db)
		}
	}
	// The first image of 19 kHz is at 44.1 - 19 = 25.1 kHz.
	db := hannDB(seg, 96000, 1, 25100)
	t.Logf("44.1k->96k: 19 kHz image at 25.1 kHz: %.3f dB", db)
	if db > -80 {
		t.Errorf("19 kHz image at 25.1 kHz is %.1f dB", db)
	}
	if got, want := p.Position(), frames(int64(n), 96000); (got - want).Abs() > time.Microsecond {
		t.Errorf("Position = %v, want %v", got, want)
	}
}

func TestSpeedChangeAt96k(t *testing.T) {
	setup(t)
	p := NewSound(96000, 2, sine(96000, 1, 2000, 20000)).NewPlayer().SetSpeed(3)
	p.Play()
	if p.Speed() != 3 {
		t.Fatalf("Speed = %v", p.Speed())
	}
	out := renderRate(28800, 96000)
	seg := out[2*4800:]
	if db := hannDB(seg, 96000, 0, 6000); math.Abs(db) > 0.1 {
		t.Errorf("2 kHz at 3x (6 kHz) plays at %+.3f dB", db)
	}
	// 20 kHz at 3x is 60 kHz, which folds to 36 kHz at 96 kHz.
	db := hannDB(seg, 96000, 1, 36000)
	t.Logf("96k at 3x: 60 kHz alias at 36 kHz: %.3f dB", db)
	if db > -80 {
		t.Errorf("60 kHz aliases to 36 kHz at %.1f dB", db)
	}
}

func TestFramesAtOutputRates(t *testing.T) {
	for _, tc := range []struct{ src, out int }{
		{96000, 96000}, {44100, 96000}, {192000, 96000}, {48000, 192000},
		{96000, 192000}, {44100, 192000}, {192000, 192000},
	} {
		t.Run(fmt.Sprintf("%d_to_%d", tc.src, tc.out), func(t *testing.T) {
			setup(t)
			const secs = 0.25
			in := int(secs * float64(tc.src))
			want := int64(secs*float64(tc.out) + 0.5)
			p := NewSound(tc.src, 1, make([]float32, in)).Play()
			var got int64
			buf := make([]float32, 8*channels)
			mu.Lock()
			for {
				got += int64(len(buf) / channels)
				if !mixLocked(buf, tc.out) {
					break
				}
			}
			mu.Unlock()
			if d := got - want; d < -8 || d > 8 {
				t.Errorf("took %d output frames, want %d", got, want)
			}
			if pos := p.Position(); pos != frames(int64(in), tc.src) {
				t.Errorf("Position = %v, want %v", pos, frames(int64(in), tc.src))
			}
		})
	}
}

func TestRampsAtOutputRate(t *testing.T) {
	for _, rate := range []int{48000, 96000, 192000} {
		t.Run(fmt.Sprint(rate), func(t *testing.T) {
			setup(t)
			samples := make([]float32, 2*rate)
			for i := range samples {
				samples[i] = 0.5
			}
			p := NewSound(rate, 1, samples).Play()
			renderRate(10, rate)
			p.SetVolume(0.5)
			ramp := rampFramesAt(rate)
			if ramp != rate/200 {
				t.Fatalf("rampFramesAt(%d) = %d", rate, ramp)
			}
			out := renderRate(ramp+20, rate)
			if out[0] < 0.45 {
				t.Errorf("ramp starts at %v, want near 0.5", out[0])
			}
			if !near(out[2*(ramp+10)], 0.25) {
				t.Errorf("after the ramp at %d frames = %v, want 0.25", ramp, out[2*(ramp+10)])
			}
			if rate != sampleRate {
				// The old fixed 48 kHz ramp (240 frames) is too short here.
				if mid := out[2*(rampFrames+10)]; !(mid > 0.3) {
					t.Errorf("after %d frames at %d Hz = %v, ramp already over", rampFrames, rate, mid)
				}
			}
		})
	}
}

func TestSeekRampAtOutputRate(t *testing.T) {
	for _, rate := range []int{48000, 96000, 192000} {
		t.Run(fmt.Sprint(rate), func(t *testing.T) {
			setup(t)
			samples := make([]float32, 2*rate)
			for i := range samples {
				if i >= rate {
					samples[i] = -0.8
				} else {
					samples[i] = 0.8
				}
			}
			p := NewSound(rate, 1, samples).Play()
			before := renderRate(1000, rate)
			p.Seek(time.Second)
			ramp := rampFramesAt(rate)
			out := renderRate(ramp+20, rate)
			maxJump := 2 / float64(ramp)
			if jump := math.Abs(float64(out[0] - before[len(before)-channels])); jump > maxJump+1e-4 {
				t.Fatalf("seek boundary jump = %v, want <= %v", jump, maxJump)
			}
			for i := 1; i < len(out)/channels; i++ {
				jump := math.Abs(float64(out[i*channels] - out[(i-1)*channels]))
				if jump > maxJump+1e-4 {
					t.Fatalf("frame %d jump = %v, want <= %v", i, jump, maxJump)
				}
			}
			if got := out[(ramp+10)*channels]; !near(got, -0.8) {
				t.Fatalf("frame %d after seeking = %v, want -0.8", ramp+10, got)
			}
		})
	}
}

// A device that refuses the output's rate tries lower rates in order, and
// OutputRate says which one played; sound plays, so Err stays nil.
func TestOutputFallsBackToLowerRates(t *testing.T) {
	for _, tc := range []struct {
		voice, take int
		want        []int
	}{
		{192000, 96000, []int{192000, 96000}},
		{192000, 48000, []int{192000, 96000, 48000}},
		{96000, 44100, []int{96000, 48000, 44100}},
		{44100, 48000, []int{44100, 48000}},
	} {
		t.Run(fmt.Sprintf("voice_%d_took_%d", tc.voice, tc.take), func(t *testing.T) {
			setup(t)
			var attemptsMu sync.Mutex
			var attempts []int
			opened := make(chan int, 8)
			liveOutput(t, func(ahead time.Duration, rate int) (device, int, int, error) {
				attemptsMu.Lock()
				attempts = append(attempts, rate)
				attemptsMu.Unlock()
				if rate != tc.take {
					return nil, 0, 0, fmt.Errorf("the device refuses %d Hz", rate)
				}
				opened <- rate
				return pacedDevice{}, max(2, rate/100), rate, nil
			})
			p := NewSound(tc.voice, 1, make([]float32, tc.voice)).NewPlayer().SetLoop(true).SetPrimary(true)
			p.Play()
			defer p.Close()
			if got := wait.For(t, "the output to open", opened); got != tc.take {
				t.Errorf("opened at %d Hz, want %d", got, tc.take)
			}
			wait.Until(t, "OutputRate", func() bool { return OutputRate() == tc.take })
			attemptsMu.Lock()
			got := slices.Clone(attempts)
			attemptsMu.Unlock()
			if !slices.Equal(got, tc.want) {
				t.Errorf("opened at %v Hz, want %v", got, tc.want)
			}
			if err := Err(); err != nil {
				t.Errorf("Err = %v, want nil while sound plays", err)
			}
		})
	}
}

// The Web Audio output refuses rates above 96 kHz so the output falls back
// to a rate an AudioContext takes.
func TestOutputRatesStayWithinWebAudioLimit(t *testing.T) {
	rates := outputRates(192000)
	if len(rates) < 2 || rates[1] != 96000 {
		t.Fatalf("outputRates(192000) = %v, want 96 kHz next", rates)
	}
	for _, rate := range outputRates(192000)[1:] {
		if rate > 96000 {
			t.Errorf("fallback %d Hz exceeds Web Audio's 96 kHz limit", rate)
		}
	}
}
