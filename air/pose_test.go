package air

import (
	"bytes"
	"strings"
	"testing"
)

const poseAir = `[Begin Action 200]
Clsn2Default: 1
 Clsn2[0] = -12, 0, 12, -70
Clsn1: 1
 Clsn1[0] = 8, -62, 46, -48
Pose3D: kick_light, 0, 2
Pose3D: kick_light, 2, 3
0,1, 0,0, 3
Loopstart
POSE3D :  Kick Light , 9 , -1 ; trailing comment
`

func parsePose(t *testing.T, text string) []Animation {
	t.Helper()
	animations, err := Parse(strings.NewReader(text))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return animations
}

func TestParse_PoseFrames_MixWithSpriteFrames(t *testing.T) {
	frames := parsePose(t, poseAir)[0].Frames
	if len(frames) != 4 {
		t.Fatalf("expected 4 frames, got %d", len(frames))
	}
	first := frames[0]
	if first.Pose == nil || *first.Pose != (Pose3D{Clip: "kick_light", Tick: 0}) || first.Time != 2 {
		t.Fatalf("unexpected first frame %+v", first)
	}
	if !first.IsBlank() || first.Group != -1 || first.Image != -1 || first.Flip != FlipNone || first.Blend != "" {
		t.Fatalf("a pose frame must be blank with no flip/blend: %+v", first)
	}
	if len(first.Clsn1) != 1 || len(first.Clsn2) != 1 {
		t.Fatalf("first frame: want its own Clsn1 and the default Clsn2, got %+v", first)
	}
	if len(frames[1].Clsn1) != 0 || len(frames[1].Clsn2) != 1 {
		t.Fatalf("bare Clsn1 must not reach the second frame: %+v", frames[1])
	}
	if frames[2].Pose != nil || frames[2].Group != 0 || frames[2].Image != 1 || frames[2].Time != 3 {
		t.Fatalf("sprite frame altered: %+v", frames[2])
	}
	last := frames[3]
	if last.Pose == nil || last.Pose.Clip != "Kick Light" || last.Pose.Tick != 9 || last.Time != -1 {
		t.Fatalf("keyword case, blanks and clip case: %+v", last)
	}
	if got := parsePose(t, poseAir)[0].LoopStart; got != 3 {
		t.Fatalf("Loopstart must count the pose frames before it: got %d", got)
	}
}

func TestParse_PoseLineInvalid_ReturnsError(t *testing.T) {
	for name, line := range map[string]string{
		"two fields":       "Pose3D: clip, 1",
		"four fields":      "Pose3D: clip, 1, 2, 3",
		"non-integer tick": "Pose3D: clip, x, 2",
		"negative tick":    "Pose3D: clip, -1, 2",
		"non-integer time": "Pose3D: clip, 1, two",
		"zero duration":    "Pose3D: clip, 1, 0",
		"duration -2":      "Pose3D: clip, 1, -2",
		"empty clip":       "Pose3D:  , 1, 2",
	} {
		_, err := Parse(strings.NewReader("[Begin Action 1]\n" + line + "\n"))
		if err == nil || !strings.Contains(err.Error(), "line 2") {
			t.Errorf("%s: expected an error naming line 2, got %v", name, err)
		}
	}
}

func TestParse_PoseLikeKeywordWithoutColon_StillIgnored(t *testing.T) {
	animations := parsePose(t, "[Begin Action 1]\nPose3Dx 1, 2, 3\n0,0, 0,0, 1\n")
	if len(animations[0].Frames) != 1 {
		t.Fatalf("a line that is not a Pose3D line keeps being skipped, got %+v", animations[0].Frames)
	}
}

func TestParse_CopyActionOfPoseAction_DoesNotShareThePose(t *testing.T) {
	animations := parsePose(t, "[Begin Action 1]\nPose3D: a, 0, 1\n[Begin Action 2]\nCopy Action 1\n")
	animations[1].Frames[0].Pose.Tick = 7
	if animations[0].Frames[0].Pose.Tick != 0 {
		t.Fatalf("copied action aliases the original pose")
	}
}

func TestSerialize_PoseFrames_RoundTrip(t *testing.T) {
	animations := parsePose(t, poseAir)
	var buf bytes.Buffer
	if err := Serialize(&buf, animations); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "Pose3D: Kick Light, 9, -1\n") {
		t.Fatalf("canonical line missing:\n%s", buf.String())
	}
	again := parsePose(t, buf.String())
	var second bytes.Buffer
	if err := Serialize(&second, again); err != nil {
		t.Fatal(err)
	}
	if second.String() != buf.String() || len(again[0].Frames) != 4 {
		t.Fatalf("round trip differs:\n%s\n---\n%s", buf.String(), second.String())
	}
}

func TestSerializeEdited_Pose(t *testing.T) {
	edit := func(t *testing.T, mutate func(a *[]Animation)) string {
		t.Helper()
		doc, err := ParseDocument(strings.NewReader(poseAir))
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := doc.SerializeEdited(&buf, doc.Animations); err != nil || buf.String() != poseAir {
			t.Fatalf("unmodified save must be byte-exact: err=%v\n%s", err, buf.String())
		}
		edited := parsePose(t, poseAir)
		mutate(&edited)
		buf.Reset()
		if err := doc.SerializeEdited(&buf, edited); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}

	t.Run("changed tick rewrites only that line and keeps its comment", func(t *testing.T) {
		out := edit(t, func(a *[]Animation) { (*a)[0].Frames[3].Pose.Tick = 11 })
		want := strings.Replace(poseAir, "POSE3D :  Kick Light , 9 , -1 ; trailing comment", "Pose3D: Kick Light, 11, -1 ; trailing comment", 1)
		if out != want {
			t.Fatalf("got:\n%s\nwant:\n%s", out, want)
		}
	})
	t.Run("changed duration", func(t *testing.T) {
		out := edit(t, func(a *[]Animation) { (*a)[0].Frames[1].Time = 8 })
		want := strings.Replace(poseAir, "Pose3D: kick_light, 2, 3", "Pose3D: kick_light, 2, 8", 1)
		if out != want {
			t.Fatalf("got:\n%s\nwant:\n%s", out, want)
		}
	})
	t.Run("inserted pose frame is canonical", func(t *testing.T) {
		out := edit(t, func(a *[]Animation) {
			f := (*a)[0].Frames
			inserted := Frame{Group: -1, Image: -1, Time: 5, Pose: &Pose3D{Clip: "idle", Tick: 4}, Clsn2: f[1].Clsn2}
			(*a)[0].Frames = append(f[:2:2], append([]Frame{inserted}, f[2:]...)...)
			(*a)[0].LoopStart = 4
		})
		want := strings.Replace(poseAir, "0,1, 0,0, 3\n", "Pose3D: idle, 4, 5\n0,1, 0,0, 3\n", 1)
		if out != want {
			t.Fatalf("got:\n%s\nwant:\n%s", out, want)
		}
	})
	t.Run("sprite frame turned into pose frame", func(t *testing.T) {
		out := edit(t, func(a *[]Animation) {
			fr := &(*a)[0].Frames[2]
			*fr = Frame{Group: -1, Image: -1, Time: 3, Pose: &Pose3D{Clip: "x", Tick: 1}, Clsn2: fr.Clsn2}
		})
		want := strings.Replace(poseAir, "0,1, 0,0, 3", "Pose3D: x, 1, 3", 1)
		if out != want {
			t.Fatalf("got:\n%s\nwant:\n%s", out, want)
		}
	})
}

func TestResolve_PoseFrame_ResolvesAsBlankWithoutError(t *testing.T) {
	frame := parsePose(t, "[Begin Action 1]\nPose3D: a, 0, 1\n")[0].Frames[0]
	sprite, err := NewSpriteResolver(nil).Resolve(frame)
	if err != nil || sprite.Width != 0 {
		t.Fatalf("pose frame must resolve as blank: %+v %v", sprite, err)
	}
}

func invalidPoseFrames() map[string]Frame {
	pose := func(clip string, tick, duration int) Frame {
		return Frame{Group: -1, Image: -1, Time: duration, Pose: &Pose3D{Clip: clip, Tick: tick}}
	}
	return map[string]Frame{
		"zero duration":  pose("a", 0, 0),
		"duration -2":    pose("a", 0, -2),
		"negative tick":  pose("a", -1, 1),
		"empty clip":     pose("", 0, 1),
		"comma in clip":  pose("a,b", 0, 1),
		"semicolon clip": pose("a;b", 0, 1),
		"padded clip":    pose(" a", 0, 1),
	}
}

func TestSerialize_InvalidPoseFrame_ReturnsError(t *testing.T) {
	for name, frame := range invalidPoseFrames() {
		var buf bytes.Buffer
		if err := Serialize(&buf, []Animation{{Number: 1, Frames: []Frame{frame}}}); err == nil {
			t.Errorf("%s: expected an error, wrote %q", name, buf.String())
		}
	}
}

func TestSerializeEdited_InvalidPoseFrame_ReturnsError(t *testing.T) {
	for name, frame := range invalidPoseFrames() {
		doc, err := ParseDocument(strings.NewReader(poseAir))
		if err != nil {
			t.Fatal(err)
		}
		cases := map[string]func() []Animation{
			"changed": func() []Animation {
				a := parsePose(t, poseAir)
				a[0].Frames[1] = frame
				return a
			},
			"inserted": func() []Animation {
				a := parsePose(t, poseAir)
				a[0].Frames = append(a[0].Frames, frame)
				return a
			},
			"new action": func() []Animation {
				a := parsePose(t, poseAir)
				return append(a, Animation{Number: 9, Frames: []Frame{frame}})
			},
		}
		for kind, build := range cases {
			var buf bytes.Buffer
			if err := doc.SerializeEdited(&buf, build()); err == nil {
				t.Errorf("%s/%s: expected an error, wrote %q", name, kind, buf.String())
			}
		}
	}
}
