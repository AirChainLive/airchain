// SPDX-FileCopyrightText: 2026 airchain contributors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// Every image runs a GStreamer pipeline whose MXL ends are the nmossink and
// nmossrc elements of NvNmos. Each element is one manifest port: a Sender
// for an output, a Receiver for an input. The elements talk to nvnmosd, the
// NMOS daemon of NvNmos, which serves the node's NMOS APIs while the
// pipeline runs. The wrapper starts nvnmosd before it serves the settings
// endpoint, and stops it last.
const (
	daemonSocket = "/tmp/nvnmosd.sock"
	gstLaunch    = "/usr/bin/gst-launch-1.0"
	filePlayer   = "/usr/local/bin/file-player"
)

var nvnmosd = []string{"/usr/local/bin/nvnmosd", "--uds", daemonSocket}

// images holds the mapping for each reference image, keyed by the
// metadata.ref of its manifest in catalog/example/.
//
// A mapping reads two things. The settings come from the settings endpoint.
// The Domain path comes from the runtime, in the container's environment.
// No flow id reaches a mapping: the platform stages each one over IS-05.
//
// gst-launch-1.0 -e and the file player end their streams, close their MXL
// writers and finish their output files on SIGINT.
var images = map[string]image{
	"example/test-pattern":  {build: testPattern, stop: syscall.SIGINT, daemon: nvnmosd, ready: daemonSocket},
	"example/file-loop":     {build: fileLoop, stop: syscall.SIGINT, daemon: nvnmosd, ready: daemonSocket},
	"example/file-playlist": {build: filePlaylist, stop: syscall.SIGINT, daemon: nvnmosd, ready: daemonSocket},
	"example/file-record":   {build: fileRecord, stop: syscall.SIGINT, daemon: nvnmosd, ready: daemonSocket},
}

// audioCaps is the one audio format of the images: MXL's audio/float32, at
// the rate and channel count the manifests' audio ports state.
const audioCaps = "audio/x-raw,format=F32LE,rate=48000,channels=2"

// videoCaps is MXL's video/v210 at a raster and a rate.
func videoCaps(width, height int, rate rational) string {
	return fmt.Sprintf("video/x-raw,format=v210,width=%d,height=%d,framerate=%s", width, height, rate)
}

// nmosElement returns an nmossink (factory "nmossink", for an output) or an
// nmossrc (for an input) for one manifest port, as gst-launch-1.0 arguments.
// The element's name in the node is the port id, and its group hint is
// <node name>:<port id> (node-manifest.md section 6.3). It does not
// activate by itself: the platform activates it over IS-05. caps is the one
// format the Sender writes or the Receiver accepts.
func nmosElement(factory, port, caps, domain string, n node) []string {
	side := "sender-name"
	if factory == "nmossrc" {
		side = "receiver-name"
	}
	return []string{
		factory,
		"transport=mxl",
		"daemon-uri=unix:" + daemonSocket,
		"node-seed=" + n.seed,
		"http-port=" + strconv.Itoa(n.nmos),
		"node-properties=properties,label=" + n.name,
		side + "=" + port,
		"label=" + port,
		"group-hint=" + n.name + ":" + port,
		"mxl-domain-path=" + domain,
		"caps=" + caps,
	}
}

// domainOf returns the Domain path the runtime gives the node.
func domainOf(n node) (string, error) {
	domain := n.env("MXL_DOMAIN")
	if domain == "" {
		return "", errors.New("MXL_DOMAIN must be set (path of the MXL domain directory)")
	}
	return domain, nil
}

// testPattern maps the test-pattern settings to a pipeline of videotestsrc
// and audiotestsrc into two nmossink elements, video_out and audio_out.
//
//	width, height, frame_rate   the raster and rate of video_out
//	pattern                     videotestsrc pattern, by number
//
// The audio is a 1 kHz sine at -18 dBFS on both channels.
func testPattern(values map[string]any, n node) (launch, map[string]string, error) {
	rate, known := frameRates[number(values, "frame_rate")]
	if !known {
		return launch{}, map[string]string{"frame_rate": "no exact rate is known for this value"}, nil
	}
	domain, err := domainOf(n)
	if err != nil {
		return launch{}, nil, err
	}
	video := videoCaps(int(number(values, "width")), int(number(values, "height")), rate)

	args := []string{gstLaunch, "-e",
		"videotestsrc", "is-live=true", "pattern=" + whole(values, "pattern"),
		"!", "videoconvert", "!", video, "!", "queue", "!"}
	args = append(args, nmosElement("nmossink", "video_out", video, domain, n)...)
	// The audioconvert lets the audio renegotiate when an activation puts
	// the MXL writer in place: the writer takes the channel positions of
	// the activated flow, which differ from those audiotestsrc chose.
	args = append(args,
		"audiotestsrc", "is-live=true", "wave=sine", "freq=1000", "volume=0.125893",
		"!", audioCaps, "!", "audioconvert", "!", "queue", "!")
	args = append(args, nmosElement("nmossink", "audio_out", audioCaps, domain, n)...)
	return launch{Args: args}, nil, nil
}

// fileLoop maps the file-loop settings to the file player with one file.
//
//	input_file                     --file
//	output_width, output_height,   the raster and rate the player converts
//	output_fps                     to, and the format of video_out
//	loop_mode                      seek-to-zero: play the file again when it
//	                               ends; once: play it once, with --once
func fileLoop(values map[string]any, n node) (launch, map[string]string, error) {
	input := text(values, "input_file")
	refused := map[string]string{}
	if info, err := n.stat(input); err != nil || info.IsDir() {
		refused["input_file"] = "no such file in the container"
	}
	args, err := playerArgs(values, n, refused)
	if err != nil || len(refused) > 0 {
		return launch{}, refused, err
	}
	args = append(args, "--file", input)
	if text(values, "loop_mode") == "once" {
		args = append(args, "--once")
	}
	return launch{Args: args}, nil, nil
}

// filePlaylist maps the file-playlist settings to the file player with a
// playlist.
//
//	playlist_file                  --playlist
//	output_width, output_height,   as for file-loop
//	output_fps
//	playlist_loop                  false: play the playlist once, with --once
func filePlaylist(values map[string]any, n node) (launch, map[string]string, error) {
	playlist := text(values, "playlist_file")
	refused := map[string]string{}
	if info, err := n.stat(playlist); err != nil || info.IsDir() {
		refused["playlist_file"] = "no such file in the container"
	}
	args, err := playerArgs(values, n, refused)
	if err != nil || len(refused) > 0 {
		return launch{}, refused, err
	}
	args = append(args, "--playlist", playlist)
	if loop, _ := values["playlist_loop"].(bool); !loop {
		args = append(args, "--once")
	}
	return launch{Args: args}, nil, nil
}

// playerArgs returns the file player's command line up to its source: the
// output format, which the player converts to, and the output's sink, the
// nmossink of video_out. It adds to refused the settings it cannot apply.
func playerArgs(values map[string]any, n node, refused map[string]string) ([]string, error) {
	rate, known := frameRates[number(values, "output_fps")]
	if !known {
		refused["output_fps"] = "no exact rate is known for this value"
		return nil, nil
	}
	domain, err := domainOf(n)
	if err != nil {
		return nil, err
	}
	// The player hands its output pipeline frames decoded from files, so the
	// format states the colorimetry, the pixel aspect ratio and the
	// interlace mode too: the output then has one format, whatever the file.
	video := videoCaps(int(number(values, "output_width")), int(number(values, "output_height")), rate) +
		",colorimetry=bt709,pixel-aspect-ratio=1/1,interlace-mode=progressive"
	// The videoconvert lets the video renegotiate when an activation puts
	// the MXL writer in place, as the audioconvert of test-pattern does.
	sink := append([]string{"videoconvert", "!", "queue", "!"}, nmosElement("nmossink", "video_out", video, domain, n)...)
	return []string{filePlayer, "--caps", video, "--sink", strings.Join(sink, " ")}, nil
}

// fileRecord maps the file-record settings to a pipeline of two nmossrc
// elements, video_in and audio_in, into H.264 and AAC encoders, a muxer and
// a file. The video is 4:2:0 for x264, which most players need.
//
//	output_file          filesink location; its directory must exist
//	container_format     mp4mux or matroskamux
//	video_bitrate_kbps   x264enc bitrate, in kbit/s
//	video_preset         x264enc speed-preset
//	audio_bitrate_kbps   avenc_aac bitrate, in bit/s
//	width, height,       the one video format video_in accepts
//	frame_rate
func fileRecord(values map[string]any, n node) (launch, map[string]string, error) {
	refused := map[string]string{}
	output := text(values, "output_file")
	if info, err := n.stat(filepath.Dir(output)); err != nil || !info.IsDir() {
		refused["output_file"] = "the directory " + filepath.Dir(output) + " does not exist in the container"
	}
	rate, known := frameRates[number(values, "frame_rate")]
	if !known {
		refused["frame_rate"] = "no exact rate is known for this value"
	}
	if len(refused) > 0 {
		return launch{}, refused, nil
	}
	domain, err := domainOf(n)
	if err != nil {
		return launch{}, nil, err
	}
	muxers := map[string]string{"mp4": "mp4mux", "mkv": "matroskamux"}
	video := videoCaps(int(number(values, "width")), int(number(values, "height")), rate)

	args := []string{gstLaunch, "-e",
		muxers[text(values, "container_format")], "name=mux", "!", "filesink", "location=" + output}
	args = append(args, nmosElement("nmossrc", "video_in", video, domain, n)...)
	args = append(args,
		"!", "queue", "!", "videoconvert", "!", "video/x-raw,format=I420",
		"!", "x264enc", "tune=zerolatency", "speed-preset="+text(values, "video_preset"),
		"bitrate="+whole(values, "video_bitrate_kbps"), "key-int-max=60",
		"!", "h264parse", "!", "queue", "!", "mux.")
	args = append(args, nmosElement("nmossrc", "audio_in", audioCaps, domain, n)...)
	args = append(args,
		"!", "queue", "!", "audioconvert", "!", "audioresample",
		"!", "avenc_aac", "bitrate="+strconv.Itoa(int(number(values, "audio_bitrate_kbps"))*1000),
		"!", "aacparse", "!", "queue", "!", "mux.")
	return launch{Args: args}, nil, nil
}

type rational struct {
	Numerator   int `json:"numerator"`
	Denominator int `json:"denominator"`
}

func (r rational) String() string {
	return fmt.Sprintf("%d/%d", r.Numerator, r.Denominator)
}

// frameRates gives the exact rate for each frame rate a manifest offers.
var frameRates = map[float64]rational{
	24:    {24, 1},
	25:    {25, 1},
	29.97: {30000, 1001},
	50:    {50, 1},
	59.94: {60000, 1001},
}

// The values a mapping reads have passed validation, so each has the type
// its setting declares.

func number(values map[string]any, id string) float64 {
	value, _ := values[id].(float64)
	return value
}

func whole(values map[string]any, id string) string {
	return strconv.Itoa(int(number(values, id)))
}

func text(values map[string]any, id string) string {
	value, _ := values[id].(string)
	return value
}
