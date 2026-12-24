"""Export one part: blender -b --python models/build.py -- <part> <output directory>"""
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))

import kit  # noqa: E402
import parts  # noqa: E402

name, output = sys.argv[sys.argv.index("--") + 1:]
kit.reset()
objects = [part.build() for part in parts.CATALOG[name]()]
kit.export(Path(output) / f"{name}.glb")
triangles = sum(len(face.vertices) - 2 for obj in objects for face in obj.data.polygons)
print(f"built {name}: {triangles} triangles, {', '.join(obj.name for obj in objects)}")
