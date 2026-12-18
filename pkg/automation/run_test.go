package automation

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

type testHID struct {
	closed  chan struct{}
	events  []string
	onEvent func()
}

func (t *testHID) event(value string) error {
	t.events = append(t.events, value)
	if t.onEvent != nil {
		t.onEvent()
	}
	return nil
}
func (t *testHID) SendScriptWheel(_ context.Context, y, x int8) error {
	return t.event(fmt.Sprintf("wheel %d %d", y, x))
}
func (t *testHID) Done() <-chan struct{} { return t.closed }
func (t *testHID) SendScriptPointer(x, y int32, b byte) error {
	return t.event(fmt.Sprintf("mouse %d %d %d", x, y, b))
}
func (t *testHID) SendKeypress(k byte, b bool) error { return t.event(fmt.Sprintf("key %d %t", k, b)) }

func TestScriptInputSequence(t *testing.T) {
	target := &testHID{}
	var printed string
	src := `function send(){mouse.click(screen.width-1, screen.height-1); keyboard.press("Ctrl+T");} send(); for (const c of "ab") keyboard.type(c); log("done");`
	err := Run(context.Background(), target, "test.js", src, "us", 1920, 1080, func(s string) { printed = s })
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"mouse 32767 32767 1", "mouse 32767 32767 0", "key 224 true", "key 23 true", "key 23 false", "key 224 false", "key 4 true", "key 4 false", "key 5 true", "key 5 false"}
	if !reflect.DeepEqual(target.events, want) || printed != "done" {
		t.Fatalf("events %v, log %q", target.events, printed)
	}
}
func TestProgramStops(t *testing.T) {
	for _, src := range []string{"while (true) {}", "sleep(60000)", WalkExample, TypeExample} {
		t.Run(src[:5], func(t *testing.T) {
			target := &testHID{closed: make(chan struct{})}
			done := make(chan error, 1)
			go func() { done <- Run(context.Background(), target, "stop.js", src, "us", 200, 100, func(string) {}) }()
			time.Sleep(40 * time.Millisecond)
			close(target.closed)
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) {
					t.Fatal(err)
				}
			case <-time.After(time.Second):
				t.Fatal("script kept running")
			}
		})
	}
}
func TestReleaseOnStop(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	target := &testHID{onEvent: cancel}
	err := Run(ctx, target, "cancel.js", `keyboard.press("Ctrl+T")`, "us", 100, 100, func(string) {})
	if !errors.Is(err, context.Canceled) || !reflect.DeepEqual(target.events, []string{"key 224 true", "key 224 false"}) {
		t.Fatal(target.events, err)
	}
}
func TestBadCoordinates(t *testing.T) {
	target := &testHID{}
	err := Run(context.Background(), target, "error.js", "mouse.move(200,0)", "us", 200, 100, func(string) {})
	if err == nil || !strings.Contains(err.Error(), "outside") || len(target.events) != 0 {
		t.Fatal(err, target.events)
	}
}
