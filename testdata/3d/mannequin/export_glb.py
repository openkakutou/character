"""Exports mannequin.blend to a .glb and adds the two OpenKakutou extensions.

    blender -b mannequin.blend --python export_glb.py -- <out.glb>

The Blender exporter writes the model and one glTF animation per action. This
script then edits the glb's JSON chunk: it declares OPENKAKUTOU_character and
KHR_materials_variants (pal1 = the default materials, pal2 = the *_pal2
materials of the .blend). Needs Blender 4.0.x with numpy available to its Python.
"""
import copy
import json
import struct
import sys

import bpy

CHARACTER_HEIGHT = 170  # character units, see docs/3d-character-extension.md section 3
ROOT_BONE = "root"
JSON_CHUNK = 0x4E4F534A


def export_plain_glb(path):
    bpy.ops.export_scene.gltf(
        filepath=path,
        export_format="GLB",
        export_yup=True,
        export_materials="EXPORT",
        export_animations=True,
        export_animation_mode="ACTIONS",
        export_frame_range=False,
        export_force_sampling=True,
        export_optimize_animation_size=True,
        export_skins=True,
        export_morph=False,
        export_cameras=False,
        export_lights=False,
        export_extras=False,
        export_apply=False,
        export_draco_mesh_compression_enable=False,
    )


def read_glb(path):
    with open(path, "rb") as f:
        data = f.read()
    json_length = struct.unpack("<I", data[12:16])[0]
    document = json.loads(data[20:20 + json_length])
    return document, data[20 + json_length:]


def write_glb(path, document, rest):
    text = json.dumps(document, separators=(",", ":")).encode("utf-8")
    text += b" " * (-len(text) % 4)
    total = 12 + 8 + len(text) + len(rest)
    with open(path, "wb") as f:
        f.write(struct.pack("<4sII", b"glTF", 2, total))
        f.write(struct.pack("<II", len(text), JSON_CHUNK))
        f.write(text)
        f.write(rest)


def model_height(document):
    heights = []
    for mesh in document["meshes"]:
        for primitive in mesh["primitives"]:
            accessor = document["accessors"][primitive["attributes"]["POSITION"]]
            heights.append((accessor["min"][1], accessor["max"][1]))
    return max(h[1] for h in heights) - min(h[0] for h in heights)


def pal2_material(document, material_index):
    original = document["materials"][material_index]
    blender_material = bpy.data.materials[original["name"] + "_pal2"]
    variant = copy.deepcopy(original)
    variant["name"] = blender_material.name
    variant["pbrMetallicRoughness"]["baseColorFactor"] = list(blender_material.diffuse_color)
    return variant


def add_extensions(document):
    height = model_height(document)
    scale = round(CHARACTER_HEIGHT / height)

    pal2_index = {}
    for mesh in document["meshes"]:
        for primitive in mesh["primitives"]:
            default = primitive["material"]
            if default not in pal2_index:
                document["materials"].append(pal2_material(document, default))
                pal2_index[default] = len(document["materials"]) - 1
            primitive["extensions"] = {
                "KHR_materials_variants": {
                    "mappings": [
                        {"variants": [0], "material": default},
                        {"variants": [1], "material": pal2_index[default]},
                    ]
                }
            }

    document["extensionsUsed"] = ["KHR_materials_variants", "OPENKAKUTOU_character"]
    document["extensions"] = {
        "KHR_materials_variants": {"variants": [{"name": "pal1"}, {"name": "pal2"}]},
        "OPENKAKUTOU_character": {
            "version": 1,
            "scale": scale,
            "groundOrigin": [0, 0, 0],
            "rootBone": ROOT_BONE,
        },
    }


def main():
    out = sys.argv[sys.argv.index("--") + 1]
    export_plain_glb(out)
    document, rest = read_glb(out)
    add_extensions(document)
    write_glb(out, document, rest)


main()
