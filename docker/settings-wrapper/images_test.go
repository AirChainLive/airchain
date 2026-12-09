// SPDX-FileCopyrightText: 2026 airchain contributors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"testing"
)

func environment(vars map[string]string) func(string) string {
	return func(name string) string { return vars[name] }
}

// paths is a stat for tests in which every path exists: the ones listed are
// directories, every other path is a file.
func paths(t *testing.T, dirs ...string) func(string) (os.FileInfo, error) {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	return func(path string) (os.FileInfo, error) {
		if slices.Contains(dirs, path) {
			return os.Stat(dir)
		}
		return os.Stat(file)
	}
}

// nowhere is a stat for tests in which no path exists.
func nowhere(string) (os.FileInfo, error) { return nil, os.ErrNotExist }

// testNode is the node the mapping tests run as.
func testNode(t *testing.T, name string, dirs ...string) node {
	return node{
		name: name,
		seed: "c0ffee",
		nmos: 3212,
		env:  environment(map[string]string{"MXL_DOMAIN": "/mxl-domain"}),
		stat: paths(t, dirs...),
		dir:  t.TempDir(),
	}
}

// with returns a copy of values with one value replaced.
func with(values map[string]any, id string, value any) map[string]any {
	changed := map[string]any{}
	for key, existing := range values {
		changed[key] = existing
	}
	changed[id] = value
	return changed
}

// element returns the arguments of the element that starts with factory and
// carries property: the factory and the property=value arguments after it.
func element(t *testing.T, args []string, factory, property string) []string {
	t.Helper()
	for start, arg := range args {
		if arg != factory {
			continue
		}
		end := start + 1
		for end < len(args) && args[end] != "!" && strings.Contains(args[end], "=") {
			end++
		}
		if slices.Contains(args[start:end], property) {
			return args[start:end]
		}
	}
	t.Fatalf("no %s with %s in %q", factory, property, args)
	return nil
}

func TestEveryImageRunsTheDaemonAndStopsOnSIGINT(t *testing.T) {
	refs := []string{"example/test-pattern", "example/file-loop", "example/file-playlist", "example/file-record"}
	if len(images) != len(refs) {
		t.Errorf("%d images, want %d", len(images), len(refs))
	}
	for _, ref := range refs {
		img := images[ref]
		if img.stop != syscall.SIGINT {
			t.Errorf("%s stops on %s, want SIGINT", ref, signalName(img.stop))
		}
		if !reflect.DeepEqual(img.daemon, []string{"/usr/local/bin/nvnmosd", "--uds", daemonSocket}) || img.ready != daemonSocket {
			t.Errorf("%s runs daemon %q, ready at %q", ref, img.daemon, img.ready)
		}
	}
}

// Every NMOS element is named after its port, carries the group hint
// <node name>:<port id>, talks to the daemon, serves the node's NMOS APIs
// on the node's port and does not activate by itself.
func TestNMOSElement(t *testing.T) {
	n := testNode(t, "test-pattern")
	sink := nmosElement("nmossink", "video_out", "video/x-raw", "/mxl-domain", n)
	want := []string{
		"nmossink",
		"transport=mxl",
		"daemon-uri=unix:/tmp/nvnmosd.sock",
		"node-seed=c0ffee",
		"http-port=3212",
		"node-properties=properties,label=test-pattern",
		"sender-name=video_out",
		"label=video_out",
		"group-hint=test-pattern:video_out",
		"mxl-domain-path=/mxl-domain",
		"caps=video/x-raw",
	}
	if !reflect.DeepEqual(sink, want) {
		t.Errorf("nmossink = %q\nwant       %q", sink, want)
	}
	src := nmosElement("nmossrc", "audio_in", "audio/x-raw", "/mxl-domain", n)
	if !slices.Contains(src, "receiver-name=audio_in") || !slices.Contains(src, "group-hint=test-pattern:audio_in") {
		t.Errorf("nmossrc = %q", src)
	}
	for _, arg := range append(sink, src...) {
		if strings.HasPrefix(arg, "auto-activate") || strings.HasPrefix(arg, "mxl-flow-id") {
			t.Errorf("an element sets %s: a platform activates it, and stages its flow id", arg)
		}
	}
}

var testPatternValues = map[string]any{
	"width": 1280.0, "height": 720.0, "frame_rate": 59.94, "pattern": 18.0,
}

func TestTestPatternPipeline(t *testing.T) {
	next, refused, err := testPattern(testPatternValues, testNode(t, "test-pattern"))
	if err != nil || len(refused) > 0 {
		t.Fatalf("testPattern = %v, %v", refused, err)
	}
	if next.Args[0] != gstLaunch || next.Args[1] != "-e" || len(next.Env) != 0 || len(next.Files) != 0 {
		t.Errorf("launch = %q", next)
	}

	video := "video/x-raw,format=v210,width=1280,height=720,framerate=60000/1001"
	source := element(t, next.Args, "videotestsrc", "pattern=18")
	if !slices.Contains(source, "is-live=true") {
		t.Errorf("videotestsrc = %q", source)
	}
	if sink := element(t, next.Args, "nmossink", "sender-name=video_out"); !slices.Contains(sink, "caps="+video) {
		t.Errorf("video_out = %q, want caps %s", sink, video)
	}
	if !slices.Contains(next.Args, video) {
		t.Errorf("no capsfilter %s in %q", video, next.Args)
	}
	tone := element(t, next.Args, "audiotestsrc", "freq=1000")
	if !slices.Contains(tone, "wave=sine") || !slices.Contains(tone, "volume=0.125893") {
		t.Errorf("audiotestsrc = %q", tone)
	}
	if sink := element(t, next.Args, "nmossink", "sender-name=audio_out"); !slices.Contains(sink, "caps="+audioCaps) {
		t.Errorf("audio_out = %q", sink)
	}
	if !strings.Contains(strings.Join(next.Args, " "), audioCaps+" ! audioconvert ! queue ! nmossink") {
		t.Errorf("no audioconvert before audio_out in %q", next.Args)
	}
}

func TestTestPatternFrameRates(t *testing.T) {
	rates := map[float64]string{29.97: "30000/1001", 59.94: "60000/1001", 25: "25/1", 50: "50/1", 24: "24/1"}
	for value, want := range rates {
		next, refused, err := testPattern(with(testPatternValues, "frame_rate", value), testNode(t, "test-pattern"))
		if err != nil || len(refused) > 0 {
			t.Fatalf("frame_rate %v: %v, %v", value, refused, err)
		}
		if sink := element(t, next.Args, "nmossink", "sender-name=video_out"); !strings.HasSuffix(sink[len(sink)-1], "framerate="+want) {
			t.Errorf("frame_rate %v gives %q, want framerate=%s", value, sink[len(sink)-1], want)
		}
	}
	if _, refused, _ := testPattern(with(testPatternValues, "frame_rate", 30.0), testNode(t, "test-pattern")); refused["frame_rate"] == "" {
		t.Error("a frame rate with no exact rate is not refused")
	}
}

func TestEveryMappingNeedsItsDomain(t *testing.T) {
	values := map[string]map[string]any{
		"example/test-pattern":  testPatternValues,
		"example/file-loop":     fileLoopValues,
		"example/file-playlist": filePlaylistValues,
		"example/file-record":   fileRecordValues,
	}
	for ref, img := range images {
		n := testNode(t, "x", "/recordings")
		n.env = environment(nil)
		if _, refused, err := img.build(values[ref], n); err == nil || len(refused) > 0 {
			t.Errorf("%s without MXL_DOMAIN: %v, %v; want an error", ref, refused, err)
		}
	}
}

var fileLoopValues = map[string]any{
	"input_file": "/media/clip.mp4", "output_width": 1920.0, "output_height": 1080.0,
	"output_fps": 29.97, "loop_mode": "seek-to-zero",
}

func TestFileLoopPlayer(t *testing.T) {
	next, refused, err := fileLoop(fileLoopValues, testNode(t, "file-loop"))
	if err != nil || len(refused) > 0 {
		t.Fatalf("fileLoop = %v, %v", refused, err)
	}
	video := "video/x-raw,format=v210,width=1920,height=1080,framerate=30000/1001," +
		"colorimetry=bt709,pixel-aspect-ratio=1/1,interlace-mode=progressive"
	if len(next.Args) != 7 || next.Args[0] != filePlayer || next.Args[1] != "--caps" || next.Args[2] != video ||
		next.Args[3] != "--sink" || next.Args[5] != "--file" || next.Args[6] != "/media/clip.mp4" {
		t.Fatalf("args = %q", next.Args)
	}
	sink := next.Args[4]
	for _, part := range []string{
		"videoconvert ! queue ! nmossink",
		"sender-name=video_out",
		"group-hint=file-loop:video_out",
		"caps=" + video,
	} {
		if !strings.Contains(sink, part) {
			t.Errorf("sink %q holds no %q", sink, part)
		}
	}

	once, _, _ := fileLoop(with(fileLoopValues, "loop_mode", "once"), testNode(t, "file-loop"))
	if once.Args[len(once.Args)-1] != "--once" {
		t.Errorf("loop_mode once gives %q", once.Args)
	}
}

func TestFileLoopRefusesAFileItCannotFind(t *testing.T) {
	n := testNode(t, "file-loop")
	n.stat = nowhere
	_, refused, err := fileLoop(fileLoopValues, n)
	if err != nil || refused["input_file"] == "" {
		t.Errorf("fileLoop = %v, %v; want input_file refused", refused, err)
	}
	_, refused, _ = fileLoop(with(fileLoopValues, "input_file", "/media"), testNode(t, "file-loop", "/media"))
	if refused["input_file"] == "" {
		t.Error("a directory is taken as the input file")
	}
}

var filePlaylistValues = map[string]any{
	"playlist_file": "/media/playlist.json", "output_width": 1280.0, "output_height": 720.0,
	"output_fps": 25.0, "playlist_loop": true,
}

func TestFilePlaylistPlayer(t *testing.T) {
	next, refused, err := filePlaylist(filePlaylistValues, testNode(t, "file-playlist"))
	if err != nil || len(refused) > 0 {
		t.Fatalf("filePlaylist = %v, %v", refused, err)
	}
	if len(next.Args) != 7 || !strings.HasPrefix(next.Args[2], "video/x-raw,format=v210,width=1280,height=720,framerate=25/1,") ||
		next.Args[5] != "--playlist" || next.Args[6] != "/media/playlist.json" {
		t.Fatalf("args = %q", next.Args)
	}
	if !strings.Contains(next.Args[4], "group-hint=file-playlist:video_out") {
		t.Errorf("sink = %q", next.Args[4])
	}

	once, _, _ := filePlaylist(with(filePlaylistValues, "playlist_loop", false), testNode(t, "file-playlist"))
	if once.Args[len(once.Args)-1] != "--once" {
		t.Errorf("playlist_loop false gives %q, want --once", once.Args)
	}

	n := testNode(t, "file-playlist")
	n.stat = nowhere
	if _, refused, _ := filePlaylist(filePlaylistValues, n); refused["playlist_file"] == "" {
		t.Error("a missing playlist is not refused")
	}
}

var fileRecordValues = map[string]any{
	"output_file": "/recordings/output.mp4", "container_format": "mp4",
	"video_bitrate_kbps": 4000.0, "video_preset": "veryfast",
	"audio_bitrate_kbps": 192.0,
	"width":              1920.0, "height": 1080.0, "frame_rate": 59.94,
}

func TestFileRecordPipeline(t *testing.T) {
	next, refused, err := fileRecord(fileRecordValues, testNode(t, "file-record", "/recordings"))
	if err != nil || len(refused) > 0 {
		t.Fatalf("fileRecord = %v, %v", refused, err)
	}
	head := []string{gstLaunch, "-e", "mp4mux", "name=mux", "!", "filesink", "location=/recordings/output.mp4"}
	if !reflect.DeepEqual(next.Args[:len(head)], head) {
		t.Errorf("args start %q\nwant        %q", next.Args[:len(head)], head)
	}
	video := element(t, next.Args, "nmossrc", "receiver-name=video_in")
	if !slices.Contains(video, "caps=video/x-raw,format=v210,width=1920,height=1080,framerate=60000/1001") ||
		!slices.Contains(video, "group-hint=file-record:video_in") {
		t.Errorf("video_in = %q", video)
	}
	audio := element(t, next.Args, "nmossrc", "receiver-name=audio_in")
	if !slices.Contains(audio, "caps="+audioCaps) || !slices.Contains(audio, "group-hint=file-record:audio_in") {
		t.Errorf("audio_in = %q", audio)
	}
	encoder := element(t, next.Args, "x264enc", "bitrate=4000")
	if !slices.Contains(encoder, "speed-preset=veryfast") {
		t.Errorf("x264enc = %q", encoder)
	}
	element(t, next.Args, "avenc_aac", "bitrate=192000")

	mkv, _, _ := fileRecord(with(fileRecordValues, "container_format", "mkv"), testNode(t, "file-record", "/recordings"))
	if mkv.Args[2] != "matroskamux" {
		t.Errorf("container_format mkv gives %q", mkv.Args[2])
	}
}

func TestFileRecordRefusesAMissingDirectory(t *testing.T) {
	n := testNode(t, "file-record")
	n.stat = nowhere
	_, refused, err := fileRecord(fileRecordValues, n)
	if err != nil || !strings.Contains(refused["output_file"], "/recordings") {
		t.Errorf("fileRecord = %v, %v; want output_file refused", refused, err)
	}
}
