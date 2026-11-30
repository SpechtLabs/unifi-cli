package main

import (
	"strings"
	"testing"
	"time"
)

func TestCompletePrefix(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		data []byte
		want int
	}{
		{name: "empty", data: nil, want: 0},
		{name: "ascii", data: []byte("abc"), want: 3},
		{name: "whole character", data: []byte("a█"), want: 4},
		{name: "one byte of three", data: []byte("a█")[:2], want: 1},
		{name: "two bytes of three", data: []byte("a█")[:3], want: 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := completePrefix(tc.data); got != tc.want {
				t.Errorf("completePrefix(%q) = %d, want %d", tc.data, got, tc.want)
			}
		})
	}
}

func TestCompactCapsIdleGaps(t *testing.T) {
	t.Parallel()

	recording := &cast{}
	recording.emit("a")
	recording.advance(time.Second)
	recording.emit("b")
	recording.advance(10 * time.Second)
	recording.emit("c")
	recording.advance(500 * time.Millisecond)
	recording.emit("d")

	want := []time.Duration{0, time.Second, time.Second + maxIdle, time.Second + maxIdle + 500*time.Millisecond}

	compacted := recording.compact()
	if len(compacted) != len(want) {
		t.Fatalf("compact() returned %d events, want %d", len(compacted), len(want))
	}

	for index, current := range compacted {
		if current.at != want[index] {
			t.Errorf("event %d is at %s, want %s", index, current.at, want[index])
		}
	}
}

func TestCheckContent(t *testing.T) {
	t.Parallel()

	const colored = "\x1b[38;2;71;151;255m❯\x1b[0m unifi clients get\r\n"

	cases := []struct {
		name    string
		stream  string
		length  time.Duration
		wantErr string
	}{
		{name: "clean", stream: colored + "192.168.1.1 203.0.113.42 v10.0.160\r\n", length: 20 * time.Second},
		{name: "too long", stream: colored, length: time.Minute, wantErr: "outside"},
		{name: "no color", stream: "plain\r\n", length: 20 * time.Second, wantErr: "no color"},
		{name: "home directory", stream: colored + "/Users/somebody/.config\r\n", length: 20 * time.Second, wantErr: "/Users/"},
		{name: "public address", stream: colored + "8.8.8.8\r\n", length: 20 * time.Second, wantErr: "8.8.8.8"},
		{name: "styled public address", stream: colored + "\x1b[1m8.8.8.8\x1b[m\r\n", length: 20 * time.Second, wantErr: "8.8.8.8"},
		{name: "alternate screen left open", stream: colored + enterAltScreen, length: 20 * time.Second, wantErr: "alternate screen"},
		{name: "alternate screen restored", stream: colored + enterAltScreen + "x" + leaveAltScreen, length: 20 * time.Second},
		{name: "foreign window title", stream: colored + "\x1b]0;me@my-laptop: ~\x07", length: 20 * time.Second, wantErr: "window title"},
		{name: "own window title", stream: colored + "\x1b]0;UniFi Network · Default\x07", length: 20 * time.Second},
		{name: "broken character", stream: colored + "�", length: 20 * time.Second, wantErr: "broken character"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := checkContent("test", header{}, tc.stream, tc.length, "")

			switch {
			case tc.wantErr == "" && err != nil:
				t.Errorf("checkContent() failed: %s", err.Error())
			case tc.wantErr != "" && err == nil:
				t.Errorf("checkContent() passed, want an error mentioning %q", tc.wantErr)
			case tc.wantErr != "" && !strings.Contains(err.Error(), tc.wantErr):
				t.Errorf("checkContent() = %q, want it to mention %q", err.Error(), tc.wantErr)
			}
		})
	}
}
