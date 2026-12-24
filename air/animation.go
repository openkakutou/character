// Package air defines the pure-data model for MUGEN/Ikemen GO animation
// (.air) files: Animation, Frame, and ClsnBox.
//
// This is the read-path surface — the stable vocabulary a library consumer
// (editor, engine) works with. It carries no parsing, file I/O, or
// write-only (format-preservation) logic; per CLAUDE.md's read/write
// separation constraint, that lives elsewhere so importing this data model
// alone never pulls in write-only dependencies.
//
// Collision boxes on a Frame are already resolved to the boxes active on
// that specific frame — the .air format's Clsn1Default/Clsn2Default
// fallback mechanism is a parsing concern, not part of this data model. See
// .vibe/decisions/001-frame-clsn-boxes-pre-resolved.md.
package air

// Flip is a frame's mirroring axis, matching the tokens used in .air files.
type Flip string

const (
	// FlipNone means the frame is drawn without mirroring.
	FlipNone Flip = ""
	// FlipH mirrors the frame horizontally.
	FlipH Flip = "H"
	// FlipV mirrors the frame vertically.
	FlipV Flip = "V"
	// FlipHV mirrors the frame both horizontally and vertically.
	FlipHV Flip = "HV"
)

// BlendMode is a frame's blending mode token as found in .air files (e.g.
// "A" for additive, "S" for subtractive). The zero value means normal
// blending (no special blend mode).
type BlendMode string

// ClsnBox is an axis-aligned collision box, expressed in the coordinate
// system used by Clsn1 (attack) and Clsn2 (vulnerability) boxes in .air
// files: Left/Top is one corner, Right/Bottom the opposite corner.
type ClsnBox struct {
	Left   int `json:"left"`
	Top    int `json:"top"`
	Right  int `json:"right"`
	Bottom int `json:"bottom"`
}

// Frame is a single displayed image within an Animation: which sprite to
// show (Group, Image), where to show it (X, Y), how long to hold it (Time),
// how to mirror and blend it, and the collision boxes active while it is
// displayed.
//
// Group and Image are normally non-negative sprite indices, but MUGEN/Ikemen
// GO ".air" files also use -1 on either field — most commonly -1,-1 — as a
// sentinel meaning "show no sprite on this frame". Such a frame is not
// malformed; see IsBlank.
type Frame struct {
	Group int       `json:"group"`
	Image int       `json:"image"`
	X     int       `json:"x"`
	Y     int       `json:"y"`
	Time  int       `json:"time"`
	Flip  Flip      `json:"flip"`
	Blend BlendMode `json:"blend"`
	// XScale, YScale and Angle are the optional fields after Blend of a frame line (anim.go:127-160): nil when the
	// line does not write them (a scale of 1 and an angle of 0). Read-only for a save: a frame that changes them
	// is written again with all its fields.
	XScale *float64  `json:"xScale,omitempty"`
	YScale *float64  `json:"yScale,omitempty"`
	Angle  *float64  `json:"angle,omitempty"`
	Clsn1  []ClsnBox `json:"clsn1"`
	Clsn2  []ClsnBox `json:"clsn2"`
	// Pose is set on an OpenKakutou 3D frame ("Pose3D:" line, see
	// docs/3d-character-extension.md) and nil on a sprite frame. A 3D frame
	// has Group and Image of -1 (so it is blank for every sprite consumer),
	// X, Y, Flip and Blend zero, and Time and Clsn1/Clsn2 as a sprite frame.
	Pose *Pose3D `json:"pose,omitempty"`
}

// Pose3D is the 3D part of a frame: the glTF animation clip of the
// character's model and the position in it, in game ticks (1/60 s).
type Pose3D struct {
	Clip string `json:"clip"`
	Tick int    `json:"tick"`
}

// IsBlank reports whether frame uses the ".air" "no sprite shown" sentinel:
// a Group or Image of -1. A blank frame intentionally has no sprite to
// resolve, distinct from a frame whose sprite reference is simply missing
// from the loaded sprite collection.
func (f Frame) IsBlank() bool {
	return f.Group < 0 || f.Image < 0
}

// Animation is a MUGEN/Ikemen "[Begin Action N]" block: an ordered sequence
// of Frames plus the loop point frames return to once they have all played
// through once.
//
// LoopStart is the index into Frames the animation loops back to. Its zero
// value (0) matches .air's own default: an animation with no Loopstart
// marker loops back to its very first frame.
type Animation struct {
	Number    int     `json:"number"`
	Frames    []Frame `json:"frames"`
	LoopStart int     `json:"loopStart"`
	// InterpolateOffset, InterpolateScale, InterpolateAngle and InterpolateBlend list the frames an
	// "Interpolate Offset|Scale|Angle|Blend" directive of the action points at: each value is the number of
	// frames read before the directive (anim.go:397-404), so the frame that follows the line. From a frame to the
	// next one, when the next one is in a list, the property moves between their values over the first frame's
	// time; see Interpolate. A value equal to len(Frames) follows the last frame and has no effect.
	InterpolateOffset []int `json:"interpolateOffset,omitempty"`
	InterpolateScale  []int `json:"interpolateScale,omitempty"`
	InterpolateAngle  []int `json:"interpolateAngle,omitempty"`
	InterpolateBlend  []int `json:"interpolateBlend,omitempty"`
}
