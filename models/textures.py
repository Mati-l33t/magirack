"""Surface textures, all of them seamless: blender -b --python models/textures.py -- <output directory>"""
import math
import sys
from pathlib import Path

import bpy
import numpy as np

random = np.random.default_rng(11)


def noise(size, falloff, stretch=(1, 1)):
    """Cloudy noise around zero. A larger falloff gives larger shapes, stretching gives streaks."""
    down, across = np.meshgrid(np.fft.fftfreq(size) * stretch[1], np.fft.fftfreq(size) * stretch[0], indexing="ij")
    distance = np.hypot(down, across)
    distance[0, 0] = 1
    waves = np.fft.fft2(random.standard_normal((size, size))) / distance**falloff
    waves[0, 0] = 0
    picture = np.real(np.fft.ifft2(waves))
    return picture / picture.std()


def grey(picture):
    return np.repeat(np.clip(picture, 0, 1)[..., None], 3, axis=2)


def bumps(height, strength):
    """Normal map of a height map."""
    across = (np.roll(height, -1, 1) - np.roll(height, 1, 1)) * strength
    up = (np.roll(height, -1, 0) - np.roll(height, 1, 0)) * strength
    normal = np.dstack([-across, -up, np.ones_like(height)])
    return normal / np.linalg.norm(normal, axis=2, keepdims=True) * 0.5 + 0.5


def perforated():
    """Sheet metal with staggered round holes: four holes across, two double rows up."""
    width = 512
    height = round(width / 4 * math.sqrt(3) * 2)
    y, x = np.mgrid[0:height, 0:width]
    x, y = (x + 0.5) / width * 4, (y + 0.5) / height * 2 * math.sqrt(3)
    distance = np.full(x.shape, 9.0)
    for shift_x, shift_y in ((0, 0), (0.5, math.sqrt(3) / 2)):
        across = (x - shift_x + 0.5) % 1 - 0.5
        up = (y - shift_y + math.sqrt(3) / 2) % math.sqrt(3) - math.sqrt(3) / 2
        distance = np.minimum(distance, np.hypot(across, up))
    radius, edge = 0.35, 0.012
    metal = np.clip((distance - radius) / edge + 0.5, 0, 1)
    rounded = np.clip((distance - radius) / 0.07, 0, 1)
    # A little light still falls on the lower rim inside of each hole.
    return grey(0.02 + 0.98 * metal), bumps(1 - (1 - rounded) ** 2, 4.0 * metal)


def concrete(size=1024):
    clouds, spots, grain = noise(size, 1.7), noise(size, 1.1), noise(size, 0.35)
    pores = np.clip(noise(size, 0.6) - 3.1, 0, 1)
    picture = 0.82 + 0.017 * clouds + 0.013 * spots + 0.016 * grain - 0.25 * pores
    rough = 0.5 + 0.06 * noise(size, 1.5) + 0.05 * spots + 0.02 * grain + 0.3 * pores
    return picture, rough


def plaster(size=512):
    """Painted wall: almost even, with the marks of the roller."""
    return 0.93 + 0.009 * noise(size, 1.6) + 0.007 * noise(size, 0.5)


def polished(size=1024):
    """Concrete floor that was ground and sealed: calm, with small stones shining through."""
    clouds, spots, grain = noise(size, 1.8), noise(size, 1.0), noise(size, 0.3)
    stones = np.clip(noise(size, 0.8) - 2.3, 0, 1)
    picture = 0.86 + 0.016 * clouds + 0.007 * spots + 0.007 * grain - 0.05 * stones
    return picture, 0.5 + 0.05 * noise(size, 1.6) + 0.03 * spots + 0.12 * stones


def tiles(size=1024, count=2, joint=0.0035):
    """Large floor tiles that differ a little from each other, with narrow joints."""
    picture, rough = concrete(size)
    y, x = np.mgrid[0:size, 0:size] / size * count
    tone = random.uniform(-0.045, 0.045, (count, count))
    row, column = y.astype(int), x.astype(int)
    picture = picture + tone[row, column]
    border = np.minimum(np.minimum(x % 1, 1 - x % 1), np.minimum(y % 1, 1 - y % 1)) / count
    gap = np.clip((joint - border) / 0.0012 + 0.5, 0, 1)
    worn = np.clip(1 - border / 0.02, 0, 1) ** 2 * 0.05
    return (picture + worn) * (1 - gap * 0.72), np.clip(rough + gap * 0.4, 0, 1)


def window(size=512):
    """Light that falls through a window with bars, sharper at the lower end."""
    y, x = np.mgrid[0:size, 0:size] / size

    def soft(value, width):
        t = np.clip(value / width + 0.5, 0, 1)
        return t * t * (3 - 2 * t)

    light = np.ones_like(x)
    blur = 0.014 + 0.02 * y
    for bar in (0.365, 0.635):
        light *= 1 - soft(0.015 - np.abs(x - bar), blur)
    for bar in (0.3, 0.5, 0.7):
        light *= 1 - soft(0.013 - np.abs(y - bar), blur)
    for low, high, along in ((0.1, 0.9, x), (0.1, 0.9, y)):
        light *= soft(along - low, blur * 1.3) * soft(high - along, blur * 1.3)
    return light


def save(name, picture):
    height, width = picture.shape[:2]
    image = bpy.data.images.new(name, width, height)
    image.pixels.foreach_set(np.dstack([np.clip(picture, 0, 1), np.ones((height, width))]).astype(np.float32).ravel())
    image.file_format = "WEBP"
    path = output / f"{name}.webp"
    image.save(filepath=str(path), quality=QUALITY.get(name, 82))
    print(f"built {name}: {width}x{height}, {path.stat().st_size // 1024} KB")


QUALITY = {"holes": 88, "holes-normal": 90, "coat-normal": 86, "window": 70}
output = Path(sys.argv[sys.argv.index("--") + 1])
output.mkdir(parents=True, exist_ok=True)

save("coat-normal", bumps(noise(256, 0.9), 0.05))
save("smudges", grey(0.5 + 0.1 * noise(512, 1.5) + 0.03 * noise(512, 0.7)))
save("brushed", grey(0.62 + 0.075 * noise(512, 0.35, (26, 1)) + 0.012 * noise(512, 1.4)))
for suffix, picture in zip(("", "-normal"), perforated()):
    save(f"holes{suffix}", picture)
save("concrete", grey(concrete()[0]))
for name, make in (("tiles", tiles), ("polished", polished)):
    surface, roughness = make()
    save(name, grey(surface))
    save(f"{name}-rough", grey(roughness))
save("plaster", grey(plaster()))
save("window", grey(window()))
