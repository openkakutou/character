package air

import (
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Serialize writes animations to w as MUGEN/Ikemen GO .air text, emitting
// one "[Begin Action N]" block per Animation in order.
//
// This is a first-pass write path: it does not attempt a byte-exact
// round-trip of any original file's formatting or comments (a separate,
// not-yet-implemented concern) — it only guarantees valid, readable output
// that Parse reads back into an equivalent []Animation, with one exception: an
// action with no frame that is not the last reads back with the next action's
// frames, as in Ikemen GO (anim.go:1341-1354), which cannot express it. Because Frame's
// Clsn1/Clsn2 already hold each frame's fully resolved collision boxes (see
// .vibe/decisions/001-frame-clsn-boxes-pre-resolved.md), boxes are always
// written per frame rather than reconstructing a
// Clsn1Default/Clsn2Default an original file might have used. A Loopstart
// marker is written only when LoopStart is non-zero, since the zero value
// already matches .air's own default of looping to the first frame. A
// LoopStart past the last frame writes no marker: Ikemen GO ignores a
// Loopstart after the last frame (anim.go:440-442), so Parse never returns
// one and such a marker would not read back as written.
func Serialize(w io.Writer, animations []Animation) error {
	for _, animation := range animations {
		if _, err := fmt.Fprintf(w, "[Begin Action %d]\n", animation.Number); err != nil {
			return fmt.Errorf("air: writing action %d header: %w", animation.Number, err)
		}

		for i, frame := range animation.Frames {
			if animation.LoopStart != 0 && animation.LoopStart == i {
				if _, err := fmt.Fprintln(w, "Loopstart"); err != nil {
					return fmt.Errorf("air: writing Loopstart marker for action %d: %w", animation.Number, err)
				}
			}
			if err := writeDirectives(w, animation, i); err != nil {
				return fmt.Errorf("air: writing action %d frame %d directives: %w", animation.Number, i, err)
			}
			if err := writeClsnBoxes(w, "Clsn1", frame.Clsn1); err != nil {
				return fmt.Errorf("air: writing action %d frame %d: %w", animation.Number, i, err)
			}
			if err := writeClsnBoxes(w, "Clsn2", frame.Clsn2); err != nil {
				return fmt.Errorf("air: writing action %d frame %d: %w", animation.Number, i, err)
			}
			if err := writeFrameLine(w, frame); err != nil {
				return fmt.Errorf("air: writing action %d frame %d line: %w", animation.Number, i, err)
			}
		}

		if err := writeDirectives(w, animation, len(animation.Frames)); err != nil {
			return fmt.Errorf("air: writing action %d directives: %w", animation.Number, err)
		}

		if _, err := fmt.Fprintln(w); err != nil {
			return fmt.Errorf("air: writing action %d separator: %w", animation.Number, err)
		}
	}

	return nil
}

// writeDirectives writes the Interpolate lines that point at frame index (one for each time it is in a list;
// a list past the last frame is written after the last frame).
func writeDirectives(w io.Writer, animation Animation, index int) error {
	lists := []struct {
		name    string
		indexes []int
	}{
		{"Offset", animation.InterpolateOffset}, {"Scale", animation.InterpolateScale},
		{"Angle", animation.InterpolateAngle}, {"Blend", animation.InterpolateBlend},
	}
	for _, list := range lists {
		for _, at := range list.indexes {
			matches := at == index || (index == len(animation.Frames) && at > index)
			if !matches {
				continue
			}
			if _, err := fmt.Fprintf(w, "Interpolate %s\n", list.name); err != nil {
				return err
			}
		}
	}
	return nil
}

// writeClsnBoxes writes a "declType: count" declaration followed by count
// indexed box lines (declType is "Clsn1" or "Clsn2"). It writes nothing
// when boxes is empty.
func writeClsnBoxes(w io.Writer, declType string, boxes []ClsnBox) error {
	if len(boxes) == 0 {
		return nil
	}
	if _, err := fmt.Fprintf(w, "%s: %d\n", declType, len(boxes)); err != nil {
		return fmt.Errorf("writing %s declaration: %w", declType, err)
	}
	for i, box := range boxes {
		if _, err := fmt.Fprintf(w, " %s[%d] = %d,%d,%d,%d\n", declType, i, box.Left, box.Top, box.Right, box.Bottom); err != nil {
			return fmt.Errorf("writing %s[%d] box: %w", declType, i, err)
		}
	}
	return nil
}

// writeFrameLine writes a single frame line ("Pose3D: Clip, Tick, Time" for
// a 3D frame), else: "Group,Image, X,Y, Time[,
// Flip, Blend]". The Flip and Blend fields are only written when at least
// one of them is set, mirroring Parse's treatment of a missing field as
// the zero value.
func writeFrameLine(w io.Writer, frame Frame) error {
	if frame.Pose != nil {
		if err := validatePose(frame); err != nil {
			return fmt.Errorf("invalid Pose3D frame: %w", err)
		}
		_, err := fmt.Fprintf(w, "Pose3D: %s, %d, %d\n", frame.Pose.Clip, frame.Pose.Tick, frame.Time)
		return err
	}
	if frame.XScale != nil || frame.YScale != nil || frame.Angle != nil {
		// a field the frame does not write stays empty, which Ikemen GO reads as "no change" (anim.go:127-160)
		fields := []string{floatText(frame.XScale), floatText(frame.YScale), floatText(frame.Angle)}
		for len(fields) > 0 && fields[len(fields)-1] == "" {
			fields = fields[:len(fields)-1]
		}
		_, err := fmt.Fprintf(w, "%d,%d, %d,%d, %d, %s, %s, %s\n", frame.Group, frame.Image, frame.X, frame.Y, frame.Time, frame.Flip, frame.Blend, strings.Join(fields, ", "))
		return err
	}
	if frame.Flip == FlipNone && frame.Blend == "" {
		_, err := fmt.Fprintf(w, "%d,%d, %d,%d, %d\n", frame.Group, frame.Image, frame.X, frame.Y, frame.Time)
		return err
	}
	_, err := fmt.Fprintf(w, "%d,%d, %d,%d, %d, %s, %s\n", frame.Group, frame.Image, frame.X, frame.Y, frame.Time, frame.Flip, frame.Blend)
	return err
}

// floatText is a frame field that holds a number: the value, or nothing when the frame does not write it.
func floatText(value *float64) string {
	if value == nil {
		return ""
	}
	return strconv.FormatFloat(*value, 'g', -1, 64)
}
