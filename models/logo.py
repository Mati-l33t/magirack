"""Renders the logo and the name as real objects, for the app icons, the top left corner and the README.

Usage: blender -b --factory-startup --python models/logo.py -- <web/public> <dark | light | icons> [samples]
       blender -b --factory-startup --python models/logo.py -- <docs/images> <mark-dark | mark-light | mark-notes> [samples]
"""
import math
import sys
from pathlib import Path

import bpy
import numpy as np
from mathutils import Matrix, Vector

sys.path.insert(0, str(Path(__file__).parent))

from kit import solid_letters  # noqa: E402

ORANGE = (1.0, 0.102, 0.0)
# As in the drawn logo: left edge and height of the middle of each bar, in its units.
BARS = [(7, 6.75), (10.5, 0), (7, -6.75)]
LENGTH, HEIGHT, DEPTH, CENTRE = 18, 4.5, 5.2, 17.75
ICON_SIZE = 512
# Older versions of Proxmox ignore the width of a picture in their notes, so the file has the size it is shown in.
NOTES_SIZE = 96
# The name next to the logo: its size, left edge and base line in the units of the logo, and the pixels of the picture.
# The picture is shown about six times smaller, so it stays sharp on every display.
NAME = {"size": 20.6, "left": 15.2, "base": -5.5}
NAME_VIEW = {"height": 240, "units": 21.6, "margin": 1.4}
FONT = Path(__file__).parent.parent / "web/node_modules/@fontsource/inter-tight/files/inter-tight-latin-700-normal.woff2"
# Part of an icon that is rounded off, as on phones.
CORNER = 0.223


def material(name, color, metallic, roughness, coat=0.0, glow=0.0):
    made = bpy.data.materials.new(name)
    made.use_nodes = True
    shader = made.node_tree.nodes["Principled BSDF"]
    shader.inputs["Base Color"].default_value = (*color, 1)
    shader.inputs["Metallic"].default_value = metallic
    shader.inputs["Roughness"].default_value = roughness
    shader.inputs["Coat Weight"].default_value = coat
    shader.inputs["Coat Roughness"].default_value = 0.08
    shader.inputs["Emission Color"].default_value = (*color, 1)
    shader.inputs["Emission Strength"].default_value = glow
    return made


def shaded(name, top, bottom, reach, metallic, roughness, coat, glow=0.0):
    """Runs from one colour to another over a height, so that a flat front does not look flat."""
    made = material(name, top, metallic, roughness, coat)
    nodes, links = made.node_tree.nodes, made.node_tree.links
    place, axes, ramp = (nodes.new(f"ShaderNode{kind}") for kind in ("NewGeometry", "SeparateXYZ", "MapRange"))
    ramp.inputs["From Min"].default_value, ramp.inputs["From Max"].default_value = reach
    mix = nodes.new("ShaderNodeMix")
    mix.data_type = "RGBA"
    mix.inputs[6].default_value, mix.inputs[7].default_value = (*bottom, 1), (*top, 1)
    links.new(place.outputs["Position"], axes.inputs[0])
    links.new(axes.outputs["Z"], ramp.inputs["Value"])
    links.new(ramp.outputs[0], mix.inputs[0])
    shader = nodes["Principled BSDF"]
    links.new(mix.outputs[2], shader.inputs["Base Color"])
    links.new(mix.outputs[2], shader.inputs["Emission Color"])
    shader.inputs["Emission Strength"].default_value = glow
    return made


def letters(surface):
    """Puts the name next to the logo and tells where it ends."""
    end = 0
    for piece in solid_letters("MagiRack", FONT, NAME["size"], 2.2, 0.32, rounding=6, detail=16, spacing=1.02):
        piece.data.materials.append(surface)
        piece.matrix_world = Matrix.Translation((NAME["left"], 0, NAME["base"])) @ Matrix.Rotation(math.pi / 2, 4, "X") @ piece.matrix_world
        bpy.context.view_layer.update()
        end = max(end, *((piece.matrix_world @ Vector(corner)).x for corner in piece.bound_box))
    return end


def bar(left, z, surface):
    bpy.ops.mesh.primitive_cube_add(size=1, location=(left + LENGTH / 2 - CENTRE, 0, z))
    shape = bpy.context.object
    shape.scale = (LENGTH, DEPTH, HEIGHT)
    bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
    bevel = shape.modifiers.new("bevel", "BEVEL")
    bevel.width, bevel.segments = 1.0, 8
    bpy.ops.object.shade_smooth()
    shape.data.materials.append(surface)
    return shape


def lamp(position, size, power, color=(1, 1, 1)):
    light = bpy.data.lights.new("lamp", "AREA")
    light.shape, light.size, light.size_y = "RECTANGLE", *size
    light.energy, light.color = power, color
    holder = bpy.data.objects.new("lamp", light)
    holder.location = position
    holder.rotation_euler = (-Vector(position)).to_track_quat("-Z", "Y").to_euler()
    bpy.context.scene.collection.objects.link(holder)
    return holder


def camera(turn, tilt, width, middle=0):
    lens = bpy.data.cameras.new("camera")
    lens.lens_unit, lens.angle = "FOV", math.radians(22)
    holder = bpy.data.objects.new("camera", lens)
    distance = width / 2 / math.tan(lens.angle / 2)
    turn, tilt = math.radians(turn), math.radians(tilt)
    holder.location = (
        math.sin(turn) * math.cos(tilt) * distance, -math.cos(turn) * math.cos(tilt) * distance, math.sin(tilt) * distance,
    )
    holder.rotation_euler = (-holder.location).to_track_quat("-Z", "Y").to_euler()
    holder.location.x += middle
    bpy.context.scene.collection.objects.link(holder)
    bpy.context.scene.camera = holder


def render(name, width, height, transparent):
    scene = bpy.context.scene
    scene.render.resolution_x, scene.render.resolution_y = width, height
    scene.render.film_transparent = transparent
    path = str(Path(bpy.app.tempdir) / f"{name}.png")
    scene.render.filepath = path
    scene.render.image_settings.file_format = "PNG"
    bpy.ops.render.render(write_still=True)
    return bpy.data.images.load(path)


def save(image, path, size=None, rounded=False):
    image = image.copy()
    if size:
        image.scale(size, size)
    if rounded:
        pixels = np.array(image.pixels[:], dtype=np.float32).reshape(size, size, 4)
        radius = CORNER * size
        reach = np.maximum(np.abs(np.arange(size) + 0.5 - size / 2) - (size / 2 - radius), 0)
        pixels[..., 3] *= np.clip(radius - np.hypot(reach[:, None], reach[None, :]) + 0.5, 0, 1)
        image.pixels[:] = pixels.ravel()
    scene = bpy.context.scene
    scene.render.image_settings.file_format = "WEBP" if path.suffix == ".webp" else "PNG"
    scene.render.image_settings.color_mode = "RGBA"
    scene.render.image_settings.quality = 94
    image.save_render(str(path), scene=scene)
    print("built", path.name)


folder, kind, *rest = sys.argv[sys.argv.index("--") + 1:]
output, samples = Path(folder), int(rest[0]) if rest else 200
bpy.ops.wm.read_factory_settings(use_empty=True)
scene = bpy.context.scene
scene.render.engine = "CYCLES"
scene.cycles.samples, scene.cycles.use_denoising = samples, False
scene.view_settings.view_transform = "Standard"
scene.world = bpy.data.worlds.new("world")
scene.world.use_nodes = True
air = scene.world.node_tree.nodes["Background"].inputs
air[0].default_value, air[1].default_value = (0.5, 0.55, 0.65, 1), 0.3

dark = not kind.endswith("light")
enamel = shaded("enamel", (1.0, 0.145, 0.003), (0.94, 0.082, 0.0), (-9, 9), 0.0, 0.3, 0.6, 0.2)
plain = shaded("dark", (1.0, 1.0, 1.0), (0.56, 0.58, 0.63), (-5, 6), 0.0, 0.3, 0.8, 0.16) if dark else shaded(
    "light", (0.075, 0.078, 0.09), (0.012, 0.012, 0.015), (-6, 7), 0.35, 0.26, 1.0)
if kind == "mark-notes":
    # One picture for the dark and the light theme.
    plain = shaded("both", (0.36, 0.37, 0.41), (0.17, 0.175, 0.2), (-5, 6), 0.0, 0.3, 0.8, 0.1)
for index, (left, z) in enumerate(BARS):
    bar(left, z, plain if index == 1 else enamel)

if kind in ("dark", "light"):
    start, end = BARS[0][0] - CENTRE - NAME_VIEW["margin"], letters(plain) + NAME_VIEW["margin"]
    pixels = round((end - start) / NAME_VIEW["units"] * NAME_VIEW["height"])
    for position, size, power, color in (
        ((20, -40, 70), (110, 16), 60000, (1, 1, 1)),
        ((-60, -50, 20), (8, 60), 26000, (0.86, 0.92, 1)),
        ((25, -110, 12), (120, 6), 30000, (1, 1, 1)),
        ((110, -40, 24), (10, 60), 22000, (1, 0.9, 0.8)),
        ((25, -50, -50), (110, 8), 9000, (1, 0.6, 0.34)),
    ):
        lamp(position, size, power, color)
    camera(-5, 6, end - start, (start + end) / 2)
    save(render(kind, pixels, NAME_VIEW["height"], True), output / f"magirack-{kind}.webp")
else:
    lamp((-12, -20, 32), (30, 7), 11000)
    lamp((-34, -16, 6), (3, 30), 5200, (0.86, 0.92, 1))
    lamp((-6, -44, 6), (30, 3), 5200)
    lamp((30, -16, 12), (4, 26), 3600, (1, 0.93, 0.86))
    lamp((6, -34, -20), (26, 4), 1500, (1, 0.62, 0.36))

if kind.startswith("mark"):
    camera(-17, 9, 26)
    picture = render(kind, ICON_SIZE, ICON_SIZE, True)
    if kind == "mark-notes":
        save(picture, output / "logo-notes.png", NOTES_SIZE)
    else:
        save(picture, output / f"logo-{kind.removeprefix('mark-')}.webp")
elif kind == "icons":
    # In a dark room, over a floor that reflects it.
    floor = material("floor", (0.012, 0.012, 0.014), 0.2, 0.2, coat=0.4)
    wall = material("wall", (0.02, 0.02, 0.023), 0.0, 0.7)
    for location, turn, surface in (((0, 0, -10.6), 0, floor), ((0, 26, 0), math.pi / 2, wall)):
        bpy.ops.mesh.primitive_plane_add(size=400, location=location, rotation=(turn, 0, 0))
        bpy.context.object.data.materials.append(surface)
    lamp((0, 18, -6), (46, 5), 5200, (1, 0.34, 0.06)).rotation_euler = (math.radians(100), 0, 0)
    camera(-17, 9, 31)
    picture = render("icon", ICON_SIZE, ICON_SIZE, False)
    save(picture, output / "icons/app-512.png", 512, rounded=True)
    save(picture, output / "icons/app-192.png", 192, rounded=True)
    save(picture, output / "icons/apple-touch-icon.png", 180)
    # Phones cut up to a fifth off each side of this one.
    camera(-17, 9, 40)
    save(render("maskable", ICON_SIZE, ICON_SIZE, False), output / "icons/app-maskable-512.png", 512)
