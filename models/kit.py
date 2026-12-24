"""Hard-surface modelling helpers.

Coordinates are decimetres with Z up. The front of every part faces -Y and
sits at y = 0, which becomes +Z in the exported glTF.
"""
import math
from contextlib import contextmanager

import bmesh
import bpy
from mathutils import Matrix, Vector

PALETTE = {
    "paint": ((0.03, 0.03, 0.033), 0.6, 0.45),
    "case": ((0.4, 0.41, 0.43), 1.0, 0.4),
    "grille": ((0.03, 0.03, 0.033), 0.6, 0.45),
    "mesh": ((0.02, 0.02, 0.022), 0.4, 0.5),
    "trim": ((0.1, 0.1, 0.11), 1.0, 0.3),
    "steel": ((0.55, 0.56, 0.58), 1.0, 0.35),
    "fin": ((0.72, 0.73, 0.75), 1.0, 0.28),
    "plastic": ((0.02, 0.02, 0.022), 0.0, 0.55),
    "rubber": ((0.012, 0.012, 0.012), 0.0, 0.8),
    "cavity": ((0.004, 0.004, 0.005), 0.0, 0.9),
    "board": ((0.012, 0.03, 0.028), 0.1, 0.55),
    "chip": ((0.015, 0.015, 0.017), 0.1, 0.4),
    "gold": ((0.83, 0.61, 0.25), 1.0, 0.3),
    "accent": ((1.0, 0.115, 0.0), 0.0, 0.4),
    "clip": ((0.5, 0.52, 0.55), 0.0, 0.2),
    "jacket": ((1.0, 0.115, 0.0), 0.0, 0.45),
    "print": ((0.6, 0.6, 0.6), 0.0, 0.6),
    "screen": ((0.01, 0.01, 0.012), 0.0, 0.08),
    "smoke": ((0.05, 0.05, 0.055), 0.0, 0.2),
    "glass": ((0.6, 0.65, 0.7), 0.0, 0.05),
}
SMOOTH_ANGLE = math.radians(50)
AXES = {
    "x": Matrix.Rotation(math.pi / 2, 4, "Y"),
    "y": Matrix.Rotation(math.pi / 2, 4, "X"),
    "z": Matrix.Identity(4),
}


def _material(name):
    existing = bpy.data.materials.get(name)
    if existing:
        return existing
    color, metallic, roughness = PALETTE[name]
    material = bpy.data.materials.new(name)
    material.use_nodes = True
    shader = material.node_tree.nodes["Principled BSDF"]
    shader.inputs["Base Color"].default_value = (*color, 1.0)
    shader.inputs["Metallic"].default_value = metallic
    shader.inputs["Roughness"].default_value = roughness
    return material


def _project(mesh):
    """Texture coordinates in decimetres, seen from the side that a face looks to."""
    layer = mesh.uv_layers.new(name="surface")
    for face in mesh.polygons:
        across, up = {0: (1, 2), 1: (0, 2), 2: (0, 1)}[max(range(3), key=lambda axis: abs(face.normal[axis]))]
        for loop in face.loop_indices:
            point = mesh.vertices[mesh.loops[loop].vertex_index].co
            layer.data[loop].uv = (point[across], point[up])


def _area(spline):
    """Area inside of an outline. Its sign tells the direction, which is the other way round for holes."""
    corners = [point.co for point in spline.bezier_points]
    return sum(a.x * b.y - b.x * a.y for a, b in zip(corners, corners[1:] + corners[:1])) / 2


def _surrounds(spline, point):
    corners = [corner.co for corner in spline.bezier_points]
    crossings = 0
    for a, b in zip(corners, corners[1:] + corners[:1]):
        if (a.y > point.y) != (b.y > point.y) and point.x < a.x + (point.y - a.y) / (b.y - a.y) * (b.x - a.x):
            crossings += 1
    return crossings % 2 == 1


def solid_letters(words, font, size, depth, bevel, rounding=1, detail=4, spacing=1.0):
    """Raised letters from the left end of their base line, facing +Z, as one curve object for each piece.

    Some letters of a font are drawn from pieces that overlap. In one curve they would cut holes into each other.
    """
    text = bpy.data.curves.new("text", "FONT")
    text.body, text.size, text.space_character = words, size, spacing
    text.font = bpy.data.fonts.load(str(font), check_existing=True)
    source = bpy.data.objects.new("text", text)
    bpy.context.scene.collection.objects.link(source)
    bpy.context.view_layer.update()
    outlines = source.to_curve(bpy.context.evaluated_depsgraph_get()).splines[:]
    direction = _area(max(outlines, key=lambda outline: abs(_area(outline))))
    holes = [outline for outline in outlines if _area(outline) * direction < 0]
    solids = [outline for outline in outlines if _area(outline) * direction > 0]

    pieces = []
    for index, solid in enumerate(solids):
        curve = bpy.data.curves.new("letter", "CURVE")
        curve.dimensions, curve.fill_mode, curve.resolution_u = "2D", "BOTH", detail
        curve.extrude, curve.bevel_depth, curve.bevel_resolution, curve.offset = depth / 2 - bevel, bevel, rounding, -bevel
        for outline in (solid, *(hole for hole in holes if _surrounds(solid, hole.bezier_points[0].co))):
            copy = curve.splines.new("BEZIER")
            copy.bezier_points.add(len(outline.bezier_points) - 1)
            copy.use_cyclic_u = True
            for new, old in zip(copy.bezier_points, outline.bezier_points):
                new.handle_left_type = new.handle_right_type = "FREE"
                new.co, new.handle_left, new.handle_right = old.co, old.handle_left, old.handle_right
        piece = bpy.data.objects.new("letter", curve)
        # Pieces that overlap must not lie in the same plane, or they would flicker.
        piece.location.z = depth / 2 + (index % 2) * depth * 0.004
        bpy.context.scene.collection.objects.link(piece)
        pieces.append(piece)
    source.to_curve_clear()
    bpy.data.objects.remove(source)
    bpy.context.view_layer.update()
    return pieces


class Part:
    """Collects primitives into a single mesh with one slot per material."""

    def __init__(self, name):
        self.name = name
        self._mesh = bmesh.new()
        self._slots = []
        self._turn = None

    @contextmanager
    def back(self, depth):
        """Puts everything that is added meanwhile on the back of a case, described as seen from behind."""
        self._turn = Matrix.Translation((0, depth, 0)) @ Matrix.Rotation(math.pi, 4, "Z")
        yield
        self._turn = None

    def _merge(self, piece, material, matrix=None):
        if material not in self._slots:
            self._slots.append(material)
        index = self._slots.index(material)
        for face in piece.faces:
            face.material_index = index
            face.smooth = True
        if matrix is not None:
            piece.transform(matrix)
        if self._turn is not None:
            piece.transform(self._turn)
        scratch = bpy.data.meshes.new("scratch")
        piece.to_mesh(scratch)
        piece.free()
        self._mesh.from_mesh(scratch)
        bpy.data.meshes.remove(scratch)

    def box(self, x, y, z, material, bevel=0.01, segments=2, along=None):
        """Axis-aligned box given as (min, max) ranges. With `along`, only the edges in that direction are rounded."""
        piece = bmesh.new()
        bmesh.ops.create_cube(piece, size=1.0)
        size = Vector((x[1] - x[0], y[1] - y[0], z[1] - z[0]))
        for vert in piece.verts:
            vert.co = Vector(vert.co[i] * size[i] for i in range(3))
        if bevel:
            edges = piece.edges[:]
            if along:
                axis = "xyz".index(along)
                edges = [edge for edge in edges if abs(edge.verts[0].co[axis] - edge.verts[1].co[axis]) > 1e-6]
            bmesh.ops.bevel(
                piece, geom=edges, offset=min(bevel, min(size) * 0.45),
                segments=segments, profile=0.5, affect="EDGES", clamp_overlap=True,
            )
        centre = Vector((sum(x) / 2, sum(y) / 2, sum(z) / 2))
        self._merge(piece, material, Matrix.Translation(centre))

    def cylinder(self, at, radius, length, material, axis="z", sides=28, bevel=0.0):
        piece = bmesh.new()
        bmesh.ops.create_cone(
            piece, cap_ends=True, segments=sides, radius1=radius, radius2=radius, depth=length,
        )
        if bevel:
            rims = [e for e in piece.edges if any(len(f.verts) > 4 for f in e.link_faces)]
            bmesh.ops.bevel(piece, geom=rims, offset=bevel, segments=2, profile=0.5, affect="EDGES")
        self._merge(piece, material, Matrix.Translation(at) @ AXES[axis])

    def ring(self, at, radius, thickness, material, axis="y", sides=28, profile=5):
        """Ring of round wire. The axis goes through its opening."""
        piece = bmesh.new()
        rows = []
        for step in range(sides):
            angle = 2 * math.pi * step / sides
            row = []
            for index in range(profile):
                turn = 2 * math.pi * index / profile
                reach = radius + math.cos(turn) * thickness
                row.append(piece.verts.new((math.cos(angle) * reach, math.sin(angle) * reach, math.sin(turn) * thickness)))
            rows.append(row)
        for step, row in enumerate(rows):
            following = rows[(step + 1) % sides]
            for index in range(profile):
                after = (index + 1) % profile
                piece.faces.new((row[index], following[index], following[after], row[after]))
        self._merge(piece, material, Matrix.Translation(at) @ AXES[axis])

    def panel(self, x, z, y, material):
        """Single flat face towards the front."""
        piece = bmesh.new()
        piece.faces.new([piece.verts.new((a, y, b)) for a, b in ((x[0], z[0]), (x[1], z[0]), (x[1], z[1]), (x[0], z[1]))])
        self._merge(piece, material)

    def text(self, words, x, z, size, y=0.0, align="CENTER"):
        """Printed letters on a front."""
        curve = bpy.data.curves.new("text", "FONT")
        curve.body, curve.size, curve.align_x, curve.align_y = words, size, align, "CENTER"
        curve.resolution_u = 2
        letters = bpy.data.objects.new("text", curve)
        bpy.context.scene.collection.objects.link(letters)
        bpy.context.view_layer.update()
        piece = bmesh.new()
        piece.from_mesh(letters.evaluated_get(bpy.context.evaluated_depsgraph_get()).to_mesh())
        bpy.data.objects.remove(letters)
        self._merge(piece, "print", Matrix.Translation((x, y - 0.0012, z)) @ Matrix.Rotation(math.pi / 2, 4, "X"))

    def raised_text(self, words, x, z, size, y, font, depth, bevel, material):
        """Letters that stand out of a front, from the left end of their base line."""
        for letter in solid_letters(words, font, size, depth, bevel, rounding=0, detail=3):
            piece = bmesh.new()
            piece.from_mesh(letter.evaluated_get(bpy.context.evaluated_depsgraph_get()).to_mesh())
            placed = Matrix.Translation((x, y, z)) @ Matrix.Rotation(math.pi / 2, 4, "X") @ letter.matrix_world
            bpy.data.objects.remove(letter)
            self._merge(piece, material, placed)

    def fan_frame(self, half, radius, depth, material, sides=48):
        """Square frame with a round opening, centred on the origin, facing -Y."""
        piece = bmesh.new()
        rings = []
        for y in (-depth / 2, depth / 2):
            inner, outer = [], []
            for step in range(sides):
                angle = 2 * math.pi * step / sides
                cos, sin = math.cos(angle), math.sin(angle)
                reach = half / max(abs(cos), abs(sin))
                inner.append(piece.verts.new((cos * radius, y, sin * radius)))
                outer.append(piece.verts.new((cos * reach, y, sin * reach)))
            rings.append((inner, outer))
        (front_in, front_out), (back_in, back_out) = rings
        for a in range(sides):
            b = (a + 1) % sides
            piece.faces.new((front_in[a], front_in[b], front_out[b], front_out[a]))
            piece.faces.new((back_in[b], back_in[a], back_out[a], back_out[b]))
            piece.faces.new((front_in[b], front_in[a], back_in[a], back_in[b]))
            piece.faces.new((front_out[a], front_out[b], back_out[b], back_out[a]))
        bmesh.ops.recalc_face_normals(piece, faces=piece.faces[:])
        self._merge(piece, material)

    def blades(self, count, hub, tip, chord, pitch, sweep, material, thickness=0.008, at=(0, 0, 0), detail=(5, 4)):
        """Twisted fan blades around the Y axis."""
        radial, across = detail
        for blade in range(count):
            piece = bmesh.new()
            layers = []
            for side in (-0.5, 0.5):
                grid = []
                for i in range(radial + 1):
                    t = i / radial
                    radius = hub + (tip - hub) * t
                    row = []
                    for j in range(across + 1):
                        u = j / across - 0.5
                        angle = 2 * math.pi * blade / count + u * chord + sweep * t * t
                        y = u * pitch * (1 - 0.35 * t) + side * thickness
                        row.append(piece.verts.new((math.cos(angle) * radius, y, math.sin(angle) * radius)))
                    grid.append(row)
                layers.append(grid)
            low, high = layers
            for i in range(radial):
                for j in range(across):
                    piece.faces.new((low[i][j], low[i][j + 1], low[i + 1][j + 1], low[i + 1][j]))
                    piece.faces.new((high[i][j], high[i + 1][j], high[i + 1][j + 1], high[i][j + 1]))
            for i in range(radial):
                piece.faces.new((low[i][0], low[i + 1][0], high[i + 1][0], high[i][0]))
                piece.faces.new((low[i + 1][across], low[i][across], high[i][across], high[i + 1][across]))
            for j in range(across):
                piece.faces.new((low[radial][j], low[radial][j + 1], high[radial][j + 1], high[radial][j]))
            bmesh.ops.recalc_face_normals(piece, faces=piece.faces[:])
            self._merge(piece, material, Matrix.Translation(at))

    def build(self):
        mesh = bpy.data.meshes.new(self.name)
        self._mesh.to_mesh(mesh)
        self._mesh.free()
        for slot in self._slots:
            mesh.materials.append(_material(slot))
        mesh.set_sharp_from_angle(angle=SMOOTH_ANGLE)
        _project(mesh)
        obj = bpy.data.objects.new(self.name, mesh)
        bpy.context.scene.collection.objects.link(obj)
        weighted = obj.modifiers.new("normals", "WEIGHTED_NORMAL")
        weighted.keep_sharp = True
        return obj


def reset():
    bpy.ops.wm.read_factory_settings(use_empty=True)


def export(path):
    bpy.ops.export_scene.gltf(
        filepath=str(path), export_format="GLB", export_apply=True, export_yup=True,
        export_texcoords=True, export_animations=False, export_cameras=False, export_lights=False,
    )
