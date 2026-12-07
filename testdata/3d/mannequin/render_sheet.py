"""Renders a contact sheet: one side-view frame per clip of a .blend.

    blender -b mannequin.blend --python render_sheet.py -- <out.png> [pal2] [clips=A,B]

The view is orthographic along the glTF Z axis, as a renderer would use for the
fight plane. With "pal2" the model gets the second palette's materials; "clips="
limits the sheet to the named clips.
Renders with Workbench, which needs no GPU.
"""
import os
import sys
import tempfile

import bpy
import numpy as np

CELL = (420, 420)
COLUMNS = 5
# Seconds into the clip of the frame shown; the middle of the clip when absent.
SHEET_TIME = {
    "Kick_Mid": [0.08, 0.17], "Punch_Jab": [0.2], "Punch_Cross": [0.2], "Death01": [0.3, 2.3],
    "Crouch_Punch": [0.2], "Get_Up": [0.0, 0.33, 0.75], "Trip": [0.25, 0.5], "Fall_Air": [0.1, 0.5],
}


def setup_scene(scene):
    scene.render.engine = "BLENDER_WORKBENCH"
    scene.render.resolution_x, scene.render.resolution_y = CELL
    scene.render.film_transparent = False
    scene.render.image_settings.file_format = "PNG"
    shading = scene.display.shading
    shading.light = "FLAT"
    shading.color_type = "MATERIAL"
    scene.world = bpy.data.worlds.new("sheet")
    scene.world.color = (0.92, 0.92, 0.92)

    camera = bpy.data.objects.new("cam", bpy.data.cameras.new("cam"))
    camera.data.type = "ORTHO"
    camera.data.ortho_scale = 2.6
    camera.location = (0.0, -10.0, 0.95)
    camera.rotation_euler = (1.5707963267948966, 0.0, 0.0)
    scene.collection.objects.link(camera)
    scene.camera = camera

    bpy.ops.mesh.primitive_cube_add(size=1.0, location=(0.0, 0.5, -0.02))
    floor = bpy.context.active_object
    floor.scale = (2.0, 1.0, 0.04)
    floor.data.materials.append(make_material("floor", (0.55, 0.55, 0.55, 1.0)))

    label = bpy.data.objects.new("label", bpy.data.curves.new("label", "FONT"))
    label.location = (-1.1, -0.5, -0.3)
    label.rotation_euler = (1.5707963267948966, 0.0, 0.0)
    label.data.size = 0.09
    label.data.materials.append(make_material("label", (0.0, 0.0, 0.0, 1.0)))
    scene.collection.objects.link(label)
    return label


def make_material(name, color):
    material = bpy.data.materials.new(name)
    material.diffuse_color = color
    return material


def swap_palette(rig):
    mesh = [c for c in rig.children if c.type == "MESH"][0]
    for slot in mesh.material_slots:
        slot.material = bpy.data.materials[slot.material.name + "_pal2"]


def clip_times(action):
    start, end = action.frame_range
    return SHEET_TIME.get(action.name, [(start + end) / 2 / 24])


def render_cells(rig, label, out_dir, only):
    scene = bpy.context.scene
    paths = []
    for action in sorted(bpy.data.actions, key=lambda a: a.name):
        if only and action.name not in only:
            continue
        rig.animation_data.action = action
        for seconds in clip_times(action):
            frame = seconds * 24
            scene.frame_set(int(frame), subframe=frame - int(frame))
            label.data.body = "%s %.2fs" % (action.name, seconds)
            path = os.path.join(out_dir, "%s_%.2f.png" % (action.name, seconds))
            scene.render.filepath = path
            bpy.ops.render.render(write_still=True)
            paths.append(path)
    return paths


def assemble(paths, out):
    cells = []
    for path in paths:
        image = bpy.data.images.load(path)
        pixels = np.array(image.pixels[:], dtype=np.float32).reshape(CELL[1], CELL[0], 4)
        cells.append(pixels)
    rows = []
    for start in range(0, len(cells), COLUMNS):
        row = cells[start:start + COLUMNS]
        while len(row) < COLUMNS:
            row.append(np.ones_like(cells[0]))
        rows.append(np.concatenate(row, axis=1))
    # Blender images are stored bottom row first.
    sheet = np.concatenate(rows[::-1], axis=0)
    image = bpy.data.images.new("sheet", sheet.shape[1], sheet.shape[0])
    image.pixels = sheet.ravel()
    image.filepath_raw = out
    image.file_format = "PNG"
    image.save()


def main():
    args = sys.argv[sys.argv.index("--") + 1:]
    out = args[0]
    only = [a[len("clips="):].split(",") for a in args if a.startswith("clips=")]
    only = only[0] if only else []
    scene = bpy.context.scene
    label = setup_scene(scene)
    rig = bpy.data.objects["Rig"]
    if "pal2" in args:
        swap_palette(rig)
    with tempfile.TemporaryDirectory() as out_dir:
        assemble(render_cells(rig, label, out_dir, only), out)


main()
