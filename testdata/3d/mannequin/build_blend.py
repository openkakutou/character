"""Builds mannequin.blend from the Quaternius Universal Animation Library [Standard].

    blender -b --python build_blend.py -- [ual.zip|ual.glb] <out.blend>

Without a source argument the zip is downloaded and checked against its sha256.
Needs Blender 4.0.x with numpy available to its Python.
"""
import hashlib
import os
import sys
import tempfile
import urllib.request
import zipfile

import bpy

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import author_actions

UAL_URL = "https://opengameart.org/sites/default/files/universal_animation_librarystandard.zip"
UAL_SHA256 = "18ff1a7215f4852b320203e8aaf02a1578b5c8eef9027fbaedfcedc7b85a3ac2"
GLB_NAME = "AnimationLibrary_Godot_Standard.glb"

# The Quaternius clips the fixture's .air uses; every other clip is stripped.
KEPT_CLIPS = [
    "Idle_Loop", "Walk_Loop", "Sprint_Loop",
    "Jump_Start", "Jump_Loop", "Jump_Land",
    "Punch_Enter", "Punch_Jab", "Punch_Cross",
    "Hit_Chest", "Hit_Head", "Death01",
]

# Second palette (KHR_materials_variants "pal2"): material name -> RGBA.
PAL2_COLORS = {
    "M_Main_pal2": (0.05, 0.25, 0.80, 1.0),
    "M_Joints_pal2": (0.95, 0.85, 0.10, 1.0),
}


def fetch_glb(source, workdir):
    if source is not None and source.endswith(".glb"):
        return source
    if source is None:
        source = os.path.join(workdir, "ual.zip")
        urllib.request.urlretrieve(UAL_URL, source)
    with open(source, "rb") as f:
        digest = hashlib.sha256(f.read()).hexdigest()
    if digest != UAL_SHA256:
        sys.exit("sha256 mismatch for %s: %s" % (source, digest))
    with zipfile.ZipFile(source) as z:
        member = [n for n in z.namelist() if n.endswith("/" + GLB_NAME)][0]
        return z.extract(member, workdir)


def strip_unused(rig):
    # The Icosphere is a bone-shape helper of the source file, not part of the model.
    helper = bpy.data.objects["Icosphere"]
    bpy.data.objects.remove(helper)
    for action in list(bpy.data.actions):
        action.name = action.name.removesuffix("_Rig")
        if action.name not in KEPT_CLIPS:
            bpy.data.actions.remove(action)
    for action in bpy.data.actions:
        action.use_fake_user = True
        drop_constant_curves(action)
    for mesh in list(bpy.data.meshes):
        if mesh.users == 0:
            bpy.data.meshes.remove(mesh)


def drop_constant_curves(action):
    """Removes location and scale curves that never leave their rest value.

    Such a curve says nothing a bone's rest pose does not already say, and the
    source clips carry hundreds of them.
    """
    rest = {"location": 0.0, "scale": 1.0}
    for curve in list(action.fcurves):
        kind = curve.data_path.rsplit(".", 1)[-1]
        if kind not in rest:
            continue
        if all(abs(key.co[1] - rest[kind]) < 1e-5 for key in curve.keyframe_points):
            action.fcurves.remove(curve)


def add_pal2_materials():
    for name, color in PAL2_COLORS.items():
        material = bpy.data.materials.new(name)
        material.use_nodes = True
        material.node_tree.nodes["Principled BSDF"].inputs["Base Color"].default_value = color
        material.diffuse_color = color
        material.use_fake_user = True


def main():
    args = sys.argv[sys.argv.index("--") + 1:]
    out = args[-1]
    source = args[0] if len(args) > 1 else None

    bpy.ops.wm.read_factory_settings(use_empty=True)
    with tempfile.TemporaryDirectory() as workdir:
        bpy.ops.import_scene.gltf(filepath=fetch_glb(source, workdir))
    rig = bpy.data.objects["Rig"]
    strip_unused(rig)

    # The source model looks toward glTF +Z; the extension wants +X (spec section 3).
    rig.rotation_mode = "XYZ"
    rig.rotation_euler = (0.0, 0.0, 1.5707963267948966)

    add_pal2_materials()
    author_actions.author_all(rig)

    bpy.ops.wm.save_as_mainfile(filepath=out, compress=True)


main()
