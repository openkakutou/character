"""Authors the fighting-game clips Quaternius lacks, on the Quaternius rig.

A pose is a dict of joint angles in degrees in the fight plane (the side view).
A positive angle turns the bone counter-clockwise as seen with the character
facing right: a limb hanging down swings forward, but the trunk and head, which
point up, lean back.
Angles are cumulative along a chain, as for forward kinematics: a forearm angle
is added to its upper arm's. A pose is applied on top of the base pose (frame 0
of Idle_Loop), then the hips are lowered or raised so the lowest foot touches
the floor, unless the pose is airborne.
"""
import math

import bpy
from mathutils import Matrix, Vector

FPS = 24

# Pose key -> bone. "_r" is the lead (front) side, "_l" the rear one.
BONES = {
    "hips": "DEF-hips",
    "spine1": "DEF-spine.001", "spine2": "DEF-spine.002", "spine3": "DEF-spine.003",
    "neck": "DEF-neck", "head": "DEF-head",
    "arm_r": "DEF-upper_arm.R", "forearm_r": "DEF-forearm.R", "hand_r": "DEF-hand.R",
    "arm_l": "DEF-upper_arm.L", "forearm_l": "DEF-forearm.L", "hand_l": "DEF-hand.L",
    "thigh_r": "DEF-thigh.R", "shin_r": "DEF-shin.R", "foot_r": "DEF-foot.R",
    "thigh_l": "DEF-thigh.L", "shin_l": "DEF-shin.L", "foot_l": "DEF-foot.L",
}
TOES = ("DEF-toe.R", "DEF-toe.L")

STAND = {}  # the base pose itself

FIGHT = {
    "spine1": -6, "spine2": -4, "head": 6,
    "arm_r": 40, "forearm_r": 85, "arm_l": 30, "forearm_l": 100,
    "thigh_r": 22, "shin_r": -30, "foot_r": 8,
    "thigh_l": -18, "shin_l": -28, "foot_l": 6,
}

CROUCH = {
    "hips": 0, "spine1": -18, "spine2": -8, "head": 14,
    "arm_r": 40, "forearm_r": 85, "arm_l": 30, "forearm_l": 100,
    "thigh_r": 85, "shin_r": -115, "foot_r": 30,
    "thigh_l": 70, "shin_l": -115, "foot_l": 40,
}

GUARD_ARMS = {"arm_r": 55, "forearm_r": 75, "arm_l": 50, "forearm_l": 85}

GUARD_STAND = {**FIGHT, **GUARD_ARMS, "spine1": -2, "spine2": 0, "head": 2}
GUARD_CROUCH = {**CROUCH, **GUARD_ARMS}
GUARD_AIR = {
    "spine1": -8, "head": 6, **GUARD_ARMS,
    "thigh_r": 60, "shin_r": -70, "foot_r": 20,
    "thigh_l": 40, "shin_l": -60, "foot_l": 20,
}

KICK_CHAMBER = {**FIGHT, "spine1": 4, "spine2": 4, "thigh_r": 95, "shin_r": -105, "foot_r": 0,
                "thigh_l": -5, "shin_l": -5, "foot_l": 0}
KICK_EXTEND = {**KICK_CHAMBER, "spine1": 8, "spine2": 8, "thigh_r": 85, "shin_r": 0, "foot_r": 30}

CROUCH_PUNCH = {**CROUCH, "spine1": -24, "arm_r": 125, "forearm_r": -40}

HIT_CROUCH = {**CROUCH, "spine1": -2, "spine2": 8, "head": 12,
              "arm_r": 15, "forearm_r": 40, "arm_l": 5, "forearm_l": 30}
HIT_AIR = {
    "spine1": 14, "spine2": 14, "head": 16,
    "arm_r": -35, "forearm_r": 20, "arm_l": -45, "forearm_l": 30,
    "thigh_r": 10, "shin_r": -35, "thigh_l": -15, "shin_l": -30,
}
FALL_AIR = {**HIT_AIR, "hips": 55, "arm_r": -140, "arm_l": -130, "spine1": -5, "spine2": -5, "head": 0}
TRIP = {"hips": -40, "spine1": -5, "head": 20, "arm_r": 120, "forearm_r": 10, "arm_l": 110, "forearm_l": 10,
        "thigh_r": -10, "shin_r": -60, "thigh_l": -30, "shin_l": -40}
LIE = {"hips": 90, "arm_r": 10, "arm_l": 15, "head": -10}
SIT = {"hips": 90, "spine1": -50, "spine2": -35, "head": 10, "arm_r": -40, "arm_l": -45,
       "shin_r": 0, "shin_l": 0}

# name -> list of (seconds, pose, options). A clip whose last key equals its first loops.
# Options: "ground" False when airborne or lying, "hips_z" absolute hips height in
# metres, "forward"/"up" extra hips offset in metres.
CLIPS = {
    "Fight_Idle_Loop": [(0.0, FIGHT, {}), (0.5, {**FIGHT, "spine1": -9, "head": 9}, {}), (1.0, FIGHT, {})],
    "Crouch_Down": [
        (0.0, FIGHT, {}),
        (0.17, {**CROUCH, "thigh_r": 55, "shin_r": -80, "thigh_l": 45, "shin_l": -75}, {}),
        (0.33, CROUCH, {}),
    ],
    "Crouch_Guard_Loop": [(0.0, CROUCH, {}), (0.5, {**CROUCH, "spine1": -22}, {}), (1.0, CROUCH, {})],
    "Crouch_Punch": [(0.0, CROUCH, {}), (0.08, CROUCH_PUNCH, {}), (0.21, CROUCH_PUNCH, {}), (0.38, CROUCH, {})],
    "Kick_Mid": [
        (0.0, FIGHT, {}), (0.08, KICK_CHAMBER, {}), (0.17, KICK_EXTEND, {}),
        (0.29, KICK_EXTEND, {}), (0.38, KICK_CHAMBER, {}), (0.5, FIGHT, {}),
    ],
    "Guard_Stand": [(0.0, GUARD_STAND, {}), (0.17, {**GUARD_STAND, "spine1": 6}, {"forward": -0.06}), (0.33, GUARD_STAND, {})],
    "Guard_Crouch": [(0.0, GUARD_CROUCH, {}), (0.17, {**GUARD_CROUCH, "spine1": -10}, {"forward": -0.06}), (0.33, GUARD_CROUCH, {})],
    "Guard_Air": [
        (0.0, GUARD_AIR, {"ground": False, "hips_z": 1.1}),
        (0.17, {**GUARD_AIR, "spine1": 2}, {"ground": False, "hips_z": 1.1, "forward": -0.06}),
        (0.33, GUARD_AIR, {"ground": False, "hips_z": 1.1}),
    ],
    "Hit_Crouch": [(0.0, CROUCH, {}), (0.17, HIT_CROUCH, {"forward": -0.05}), (0.33, HIT_CROUCH, {})],
    "Hit_Air": [
        (0.0, {**HIT_AIR, "spine1": 0, "spine2": 0, "head": 0}, {"ground": False, "hips_z": 1.15}),
        (0.17, HIT_AIR, {"ground": False, "hips_z": 1.15, "forward": -0.1}),
        (0.33, HIT_AIR, {"ground": False, "hips_z": 1.15, "forward": -0.15}),
    ],
    "Fall_Air": [
        (0.0, HIT_AIR, {"ground": False, "hips_z": 1.15}),
        (0.25, FALL_AIR, {"ground": False, "hips_z": 1.0, "forward": -0.2}),
        (0.5, FALL_AIR, {"ground": False, "hips_z": 0.7, "forward": -0.3}),
    ],
    "Trip": [
        (0.0, FIGHT, {}),
        (0.25, TRIP, {"ground": False, "hips_z": 0.85, "forward": 0.1}),
        (0.5, {**TRIP, "hips": -60}, {"ground": False, "hips_z": 0.7, "forward": 0.25}),
    ],
    "Get_Up": [
        (0.0, LIE, {"ground": False, "hips_z": 0.15, "forward": 0.1}),
        (0.33, SIT, {"ground": False, "hips_z": 0.15, "forward": 0.1}),
        (0.67, CROUCH, {}),
        (1.0, FIGHT, {}),
    ],
}


def depth(bone):
    return len(bone.parent_recursive)


def swing(bone, degrees):
    """Rotates a pose bone about its head, in the fight plane (armature X axis)."""
    matrix = bone.matrix.copy()
    head = matrix.translation.copy()
    rotation = Matrix.Rotation(math.radians(-degrees), 4, "X")
    bone.matrix = Matrix.Translation(head) @ rotation @ Matrix.Translation(-head) @ matrix
    bpy.context.view_layer.update()


def lowest_toe_z(rig):
    low = None
    for name in TOES:
        bone = rig.pose.bones[name]
        tail = (bone.matrix @ Vector((0.0, bone.length, 0.0))).z
        if low is None or tail < low:
            low = tail
    return low


def shift_hips(rig, forward, up):
    hips = rig.pose.bones["DEF-hips"]
    matrix = hips.matrix.copy()
    matrix.translation += Vector((0.0, -forward, up))
    hips.matrix = matrix
    bpy.context.view_layer.update()


def key_pose(rig, frame):
    for bone in rig.pose.bones:
        bone.keyframe_insert("rotation_quaternion", frame=frame)
    for name in ("root", "DEF-hips"):
        rig.pose.bones[name].keyframe_insert("location", frame=frame)


def author_clip(rig, name, keys, base, floor):
    action = bpy.data.actions.new(name)
    action.use_fake_user = True
    rig.animation_data.action = action
    ordered = sorted(rig.pose.bones, key=depth)
    for seconds, pose, options in keys:
        for bone in ordered:
            bone.rotation_quaternion = base[bone.name][0]
            bone.location = base[bone.name][1]
        bpy.context.view_layer.update()
        for bone in ordered:
            for key, bone_name in BONES.items():
                if bone_name == bone.name and key in pose:
                    swing(bone, pose[key])
        if options.get("ground", True):
            shift_hips(rig, 0.0, floor - lowest_toe_z(rig))
        if "hips_z" in options:
            shift_hips(rig, 0.0, options["hips_z"] - rig.pose.bones["DEF-hips"].matrix.translation.z)
        shift_hips(rig, options.get("forward", 0.0), 0.0)
        key_pose(rig, round(seconds * FPS))


def author_all(rig):
    rig.animation_data_create()
    rig.animation_data.action = bpy.data.actions["Idle_Loop"]
    bpy.context.scene.frame_set(0)
    base = {b.name: (b.rotation_quaternion.copy(), b.location.copy()) for b in rig.pose.bones}
    floor = lowest_toe_z(rig)
    for name, keys in CLIPS.items():
        author_clip(rig, name, keys, base, floor)
    rig.animation_data.action = None
