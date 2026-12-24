"""Part definitions. Each function returns the pieces of one exported file."""
import json
from pathlib import Path

from kit import Part

LAYOUT = json.loads((Path(__file__).parent.parent / "web/src/scene/layout.json").read_text())
SHEET = 0.025
EAR_REACH = 2.413
# The letters of the web app in one weight, so the name looks the same everywhere. "npm install" brings the file.
FONT = Path(__file__).parent.parent / "web/node_modules/@fontsource/inter-tight/files/inter-tight-latin-700-normal.woff2"


def _tub(part, width, height, depth):
    half = width / 2
    part.box((-half, half), (0.04, depth), (0, SHEET), "case", 0.006)
    for side in (-1, 1):
        x = sorted((side * half, side * (half - SHEET)))
        part.box(x, (0.04, depth), (0, height), "case", 0.006)
        outside = sorted((side * half, side * (half + 0.002)))
        part.box(outside, (0.55, 1.75), (0.09, height - 0.09), "grille", 0)
        for y in (0.35, depth * 0.55, depth - 0.3):
            part.cylinder((side * (half + 0.004), y, height - 0.07), 0.03, 0.012, "steel", "x", 16, 0.003)
    part.box((-half, half), (depth - SHEET, depth), (0, height), "case", 0.006)


def _screw(part, x, z, y):
    """Screw head with a washer and a hexagon socket."""
    part.cylinder((x, y - 0.005, z), 0.054, 0.012, "steel", "y", 24, 0.003)
    part.cylinder((x, y - 0.02, z), 0.037, 0.024, "fin", "y", 24, 0.007)
    part.cylinder((x, y - 0.0325, z), 0.019, 0.004, "cavity", "y", 6)


def _ears(part, width, height, handles=False):
    for side in (-1, 1):
        x = sorted((side * width / 2, side * EAR_REACH))
        part.box(x, (-0.03, 0.05), (0.008, height - 0.008), "paint", 0.01, 3)
        centre = side * (width / 2 + EAR_REACH) / 2
        for z in (0.09, height - 0.09):
            _screw(part, centre, z, -0.03)
        if not handles:
            continue
        grip = side * (width / 2 - 0.025)
        part.box((grip - 0.05, grip + 0.05), (-0.2, -0.145), (0.14, height - 0.14), "trim", 0.022, 4)
        for z in (0.185, height - 0.185):
            part.box((grip - 0.038, grip + 0.038), (-0.17, 0.0), (z - 0.04, z + 0.04), "trim", 0.014, 3)


def _grille(part, x, z, y=0.0, material="grille", rim=0.018, frame="paint"):
    """Perforated field that lies in a raised frame."""
    part.panel(x, z, y, material)
    front, back = y - 0.014, y + 0.02
    if not rim:
        return
    for side in (-1, 1):
        edge = x[0] if side < 0 else x[1]
        part.box(sorted((edge, edge + side * rim)), (front, back), (z[0] - rim, z[1] + rim), frame, 0.005)
        edge = z[0] if side < 0 else z[1]
        part.box(x, (front, back), sorted((edge, edge + side * rim)), frame, 0.005)


def _slots(part, x, z, columns, rows, y=0.0, fill=0.62):
    """Grid of vent slots drawn as thin dark insets on a panel at depth y."""
    step_x, step_z = (x[1] - x[0]) / columns, (z[1] - z[0]) / rows
    for column in range(columns):
        for row in range(rows):
            cx, cz = x[0] + step_x * (column + 0.5), z[0] + step_z * (row + 0.5)
            part.box(
                (cx - step_x * fill / 2, cx + step_x * fill / 2), (y - 0.003, y + 0.01),
                (cz - step_z * fill / 2, cz + step_z * fill / 2), "cavity", 0,
            )


def _socket(part, x, z, y=0.0, width=0.155, height=0.13, outward=-1):
    """Network-style socket: a raised metal rim around a dark opening."""
    rim, lip = 0.01, 0.018
    near, far = sorted((y, y + outward * lip))
    half_w, half_h = width / 2, height / 2
    inner = sorted((y - 0.004, y + 0.004))
    part.box((x - half_w, x + half_w), inner, (z - half_h, z + half_h), "cavity", 0)
    for side in (-1, 1):
        part.box(sorted((x + side * half_w, x + side * (half_w - rim))), (near, far), (z - half_h, z + half_h), "steel", 0.003, 1)
        part.box((x - half_w, x + half_w), (near, far), sorted((z + side * half_h, z + side * (half_h - rim))), "steel", 0.003, 1)
        part.box(
            sorted((x + side * (half_w - rim), x + side * (half_w - rim - 0.016))), (near + 0.003, far),
            (z - half_h + rim, z - half_h + rim + 0.024), "plastic", 0,
        )
    for pin in range(8):
        px = x - half_w * 0.6 + pin * half_w * 1.2 / 7
        part.box((px - 0.003, px + 0.003), (near + 0.002, far - 0.002), (z + half_h - 0.032, z + half_h - rim), "gold", 0)


def _usb(part, x, z, y):
    part.box((x - 0.072, x + 0.072), (y - 0.008, y + 0.01), (z - 0.036, z + 0.036), "steel", 0.005)
    part.box((x - 0.06, x + 0.06), (y - 0.0095, y), (z - 0.026, z + 0.026), "cavity", 0)
    part.box((x - 0.05, x + 0.05), (y - 0.011, y), (z - 0.002, z + 0.014), "plastic", 0)


def _inlet(part, x, z, y=0.0):
    """Mains inlet with three pins."""
    part.box((x - 0.15, x + 0.15), (y - 0.018, y + 0.01), (z - 0.11, z + 0.11), "plastic", 0.02, 2)
    part.box((x - 0.112, x + 0.112), (y - 0.0195, y), (z - 0.076, z + 0.076), "cavity", 0)
    for pin, shift in ((-0.055, 0.012), (0, -0.018), (0.055, 0.012)):
        part.box((x + pin - 0.009, x + pin + 0.009), (y - 0.021, y), (z + shift - 0.026, z + shift + 0.026), "steel", 0)


def _vent(part, x, z, radius, y=0.0):
    """Fan behind a wire guard."""
    part.cylinder((x, y, z), radius, 0.01, "cavity", "y", 32)
    part.blades(7, radius * 0.3, radius * 0.93, 0.62, 0.02, 0.35, "chip", 0.003, (x, y - 0.016, z), (3, 2))
    part.cylinder((x, y - 0.018, z), radius * 0.34, 0.024, "plastic", "y", 24, 0.005)
    for reach in (0.62, 0.99):
        part.ring((x, y - 0.034, z), radius * reach, 0.0055, "steel")
    for across, up in ((radius, 0.005), (0.005, radius)):
        part.box((x - across, x + across), (y - 0.038, y - 0.03), (z - up, z + up), "steel", 0)


def _supply(part, x, z):
    """Power supply that can be pulled out: inlet on the left, then a handle, a latch and a fan."""
    middle = (z[0] + z[1]) / 2
    part.box(x, (-0.03, 0.1), z, "trim", 0.012)
    part.box((x[0] + 0.02, x[1] - 0.02), (-0.034, 0), (z[0] + 0.02, z[1] - 0.02), "plastic", 0.01)
    _inlet(part, x[0] + 0.19, middle, -0.034)
    grip = x[0] + 0.415
    part.box((grip - 0.022, grip + 0.022), (-0.15, -0.115), (middle - 0.13, middle + 0.13), "trim", 0.014, 3)
    for side in (-1, 1):
        part.box((grip - 0.018, grip + 0.018), (-0.13, -0.03), sorted((middle + side * 0.1, middle + side * 0.13)), "trim", 0.008)
    part.box((x[1] - 0.05, x[1] - 0.02), (-0.075, -0.03), (middle - 0.07, middle + 0.07), "accent", 0.01)
    _vent(part, x[1] - 0.24, middle, 0.155, -0.036)


def _slot(part, x, z):
    """Closed place for a card, with a screw at its end."""
    part.box(x, (-0.012, 0.01), z, "fin", 0.006, 1)
    part.panel((x[0] + 0.08, x[1] - 0.2), (z[0] + 0.045, z[1] - 0.045), -0.0135, "mesh")
    part.cylinder((x[1] - 0.09, -0.02, (z[0] + z[1]) / 2), 0.034, 0.03, "steel", "y", 14, 0.005)


def _back_screws(part, width, height):
    for side in (-1, 1):
        for z in (0.05, height - 0.05):
            part.cylinder((side * (width / 2 - 0.05), -0.006, z), 0.024, 0.014, "steel", "y", 14, 0.004)


def _cover(name, width, height, depth):
    """Closed top of a case."""
    cover, half = Part(name), width / 2
    cover.box((-half, half), (0.04, depth), (height, height + 0.02), "case", 0.008)
    for x in (-half + 0.14, half - 0.14):
        for y in (0.3, depth / 2, depth - 0.3):
            cover.cylinder((x, y, height + 0.024), 0.034, 0.012, "steel", "z", 18, 0.003)
    return cover


def _lid(width, height, depth):
    half, rim, top = width / 2, 0.16, (height, height + 0.022)
    frame = Part("lid_frame")
    for side in (-1, 1):
        frame.box(sorted((side * half, side * (half - rim))), (0.04, depth), top, "case", 0.008)
    frame.box((-half, half), (0.04, 1.3), top, "case", 0.008)
    frame.box((-half, half), (depth - 0.3, depth), top, "case", 0.008)
    frame.box((-0.28, 0.28), (1.0, 1.16), (height + 0.02, height + 0.045), "plastic", 0.012)
    glass = Part("lid_glass")
    glass.box((-half + rim, half - rim), (1.3, depth - 0.3), (height + 0.004, height + 0.016), "glass", 0.003, 1)
    return [frame, glass]


def _expansion_cards(part):
    """Riser cage with a storage controller and two network cards."""
    for x in (-2.0, -0.42, 1.05):
        part.box((x - 0.012, x + 0.012), (4.15, 6.7), (0.08, 0.74), "steel", 0.004, 1)
    for y in (4.2, 5.4):
        part.box((-2.0, 1.05), (y - 0.05, y + 0.05), (0.72, 0.745), "steel", 0.006, 1)

    for left, right, front, z in ((-1.92, -0.52, 4.35, 0.5), (-0.34, 0.96, 4.35, 0.5), (-0.34, 0.96, 4.9, 0.24)):
        middle = (left + right) / 2
        part.box((left, right), (front, 6.6), (z, z + 0.02), "board", 0.004, 1)
        part.box((left + 0.1, right - 0.4), (front - 0.03, front + 0.05), (z + 0.004, z + 0.016), "gold", 0)
        part.box((left, right), (6.6, 6.63), (z - 0.03, z + 0.14), "fin", 0.004, 1)
        for column in range(4):
            x = left + 0.18 + column * (right - left - 0.36) / 3
            part.box((x - 0.08, x + 0.08), (6.05, 6.25), (z + 0.02, z + 0.05), "chip", 0.004, 1)
        for index in range(6):
            part.cylinder((left + 0.14 + index * 0.07, 5.75, z + 0.06), 0.024, 0.08, "fin", "z", 12, 0.004)
        for fin in range(9):
            x = middle - 0.22 + fin * 0.055
            part.box((x - 0.008, x + 0.008), (4.75, 5.3), (z + 0.02, z + 0.17), "fin", 0)
    part.box((-1.85, -1.5), (4.6, 5.5), (0.52, 0.64), "plastic", 0.015)
    part.box((-1.8, -1.55), (4.7, 4.76), (0.638, 0.645), "accent", 0)


def _server_back(spec):
    """Two power supplies, two groups of card slots, and the sockets."""
    network = spec["rear"]["network"]
    body = Part("back")
    with body.back(spec["depth"]):
        _back_screws(body, spec["width"], spec["height"])
        for z in ((0.045, 0.42), (0.45, 0.825)):
            _supply(body, (-2.15, -1.2), z)
        for left in (-1.08, 0.14):
            body.box((left - 0.03, left + 1.13), (-0.008, 0.01), (0.07, 0.8), "trim", 0.008)
            for row in range(3):
                low = 0.1 + row * 0.23
                if left < 0 and row == 0:
                    body.box((left, left + 1.1), (-0.012, 0.01), (low, low + 0.21), "fin", 0.006, 1)
                    for index in range(4):
                        _socket(body, left + 0.14 + index * 0.2, low + 0.105, -0.012, 0.15, 0.13)
                    body.cylinder((left + 1.01, -0.02, low + 0.105), 0.034, 0.03, "steel", "y", 14, 0.005)
                else:
                    _slot(body, (left, left + 1.1), (low, low + 0.21))
        _grille(body, (1.42, 2.1), (0.5, 0.78), -0.004, "grille", 0.012)
        for index in range(4):
            _socket(body, -network[0] - index * 0.19, network[1])
        for x, name in ((1.5, "trim"), (1.86, "steel")):
            body.box((x - 0.12, x + 0.12), (-0.022, 0.01), (0.325, 0.42), name, 0.02, 2)
            body.box((x - 0.085, x + 0.085), (-0.0235, 0), (0.345, 0.4), "cavity", 0.004, 1)
        _usb(body, 2.08, 0.372, 0.0)
    return body


def server():
    spec = LAYOUT["server"]
    width, height, depth = spec["width"], spec["height"], spec["depth"]
    half = width / 2
    body = Part("body")
    _tub(body, width, height, depth)
    _ears(body, width, height, handles=True)

    for z in ((0, 0.03), (height - 0.03, height)):
        body.box((-half, half), (-0.018, 0.12), z, "paint", 0.007, 3)
    for x in (-half + 0.012, -0.65, 0.65, 1.41, half - 0.012):
        body.box((x - 0.012, x + 0.012), (-0.02, 1.2), (0.02, height - 0.02), "trim", 0.004)

    _grille(body, (-2.12, -0.71), (0.075, height - 0.075), 0.0)
    body.box((-2.12, -0.71), (0.02, 0.06), (0.04, height - 0.04), "cavity", 0)

    drives = spec["drives"]
    for row in range(1, drives["rows"]):
        z = drives["firstZ"] + drives["pitchZ"] * (row - 0.5)
        body.box((0.66, half - 0.05), (0.03, 1.1), (z - 0.003, z + 0.003), "steel", 0)
    body.box((0.66, half - 0.05), (0.09, 0.11), (0.03, height - 0.03), "cavity", 0)
    body.box((0.66, half - 0.05), (1.15, 1.19), (0.04, height - 0.05), "board", 0.004, 1)

    body.box((-0.63, 0.63), (0.0, 1.1), (0.034, height - 0.034), "paint", 0.01, 3)
    body.box((-0.58, 0.58), (-0.01, 0.02), (0.668, 0.81), "plastic", 0.012, 3)
    body.box((-0.54, 0.34), (-0.0125, 0.0), (0.735, 0.742), "cavity", 0)
    body.box((0.4, 0.55), (-0.02, 0.0), (0.705, 0.773), "trim", 0.012, 3)
    body.box((0.445, 0.505), (-0.023, -0.01), (0.733, 0.745), "accent", 0.003)
    body.box((-0.585, 0.125), (-0.012, 0.02), (0.352, 0.628), "trim", 0.014, 3)
    body.box((-0.56, 0.1), (-0.0145, 0.0), (0.372, 0.608), "screen", 0.006, 3)
    body.cylinder((0.4, -0.004, 0.49), 0.105, 0.032, "steel", "y", 48, 0.008)
    body.cylinder((0.4, -0.018, 0.49), 0.068, 0.012, "trim", "y", 48, 0.004)
    for x in (-0.47, -0.27):
        _usb(body, x, 0.24, 0.0)
    _grille(body, (-0.12, 0.56), (0.09, 0.3), -0.004, "grille", 0.01)

    fans = spec["fans"]
    body.box((-half + 0.04, half - 0.04), (fans["y"] - 0.2, fans["y"] + 0.2), (0.03, 0.07), "steel", 0.006)
    for y in (fans["y"] - 0.19, fans["y"] + 0.19):
        body.box((-half + 0.04, half - 0.04), (y - 0.012, y + 0.012), (0.76, 0.8), "steel", 0.004, 1)

    body.box((-2.12, 2.12), (2.05, 6.75), (0.05, 0.075), "board", 0.004, 1)
    cpus, dimms = spec["cpus"], spec["dimms"]
    for x in cpus["x"]:
        body.box((x - 0.5, x + 0.5), (cpus["y"] - 0.5, cpus["y"] + 0.5), (0.075, 0.095), "steel", 0.004, 1)
        for dx in (-0.46, 0.46):
            for dy in (-0.46, 0.46):
                body.cylinder((x + dx, cpus["y"] + dy, 0.12), 0.03, 0.07, "steel", "z", 14, 0.006)
        side = 1 if x > 0 else -1
        for index in range(dimms["perCpu"]):
            sx = side * (dimms["firstX"] + dimms["pitch"] * index)
            body.box((sx - 0.026, sx + 0.026), (dimms["y"] - 0.7, dimms["y"] + 0.7), (0.075, 0.135), "plastic", 0.004, 1)
            for end in (-1, 1):
                ey = dimms["y"] + end * 0.71
                body.box((sx - 0.02, sx + 0.02), (ey - 0.022, ey + 0.022), (0.075, 0.22), "steel", 0.005, 1)
        for index in range(7):
            cx = x - 0.42 + index * 0.14
            body.box((cx - 0.045, cx + 0.045), (2.18, 2.3), (0.075, 0.14), "chip", 0.006, 1)
            body.cylinder((cx, 3.62, 0.12), 0.032, 0.09, "fin", "z", 14, 0.005)

    _expansion_cards(body)
    body.box((1.25, 1.95), (4.0, 4.6), (0.075, 0.12), "chip", 0.006, 1)
    for fin in range(9):
        fx = 1.3 + fin * 0.075
        body.box((fx - 0.012, fx + 0.012), (4.03, 4.57), (0.12, 0.3), "fin", 0)

    return [body, _server_back(spec), *_lid(width, height, depth), _cover("lid_cover", width, height, depth)]


def nas():
    spec = LAYOUT["nas"]
    width, height, depth = spec["width"], spec["height"], spec["depth"]
    half, drives = width / 2, spec["drives"]
    body = Part("body")
    _tub(body, width, height, depth)
    _ears(body, width, height, handles=True)
    for z in ((0, 0.02), (height - 0.02, height)):
        body.box((-half, half), (-0.018, 0.1), z, "paint", 0.006, 3)
    for column in range(drives["columns"] + 1):
        x = drives["firstX"] + drives["pitchX"] * (column - 0.5)
        x = max(-half + 0.012, min(half - 0.012, x))
        body.box((x - 0.012, x + 0.012), (-0.02, 1.6), (0.018, height - 0.018), "trim", 0.004)
    body.box((-half + 0.03, half - 0.03), (0.09, 0.11), (0.02, height - 0.02), "cavity", 0)
    back = Part("back")
    network = spec["rear"]["network"]
    with back.back(depth):
        _back_screws(back, width, height)
        for z in ((0.045, 0.42), (0.45, 0.825)):
            _supply(back, (-2.15, -1.2), z)
        for x in (-0.7, 0.1, 0.9):
            back.box((x - 0.385, x + 0.385), (-0.03, 0.01), (0.055, 0.815), "plastic", 0.02, 2)
            _vent(back, x, 0.435, 0.34, -0.032)
            for side in (-1, 1):
                for z in (0.1, 0.77):
                    back.cylinder((x + side * 0.335, -0.034, z), 0.022, 0.012, "steel", "y", 12, 0.003)
        back.box((1.36, 2.17), (-0.01, 0.01), (0.07, 0.8), "trim", 0.01)
        for index in range(2):
            _socket(back, -network[0] - index * 0.22, network[1], -0.01)
        for x in (1.46, 1.46 + 0.2):
            _usb(back, x, 0.4, -0.01)
        _grille(back, (1.44, 2.08), (0.52, 0.74), -0.014, "grille", 0.012)
    return [body, back, _cover("lid_cover", width, height, depth)]


def firewall():
    spec = LAYOUT["firewall"]
    width, height, depth = spec["width"], spec["height"], spec["depth"]
    half, ports = width / 2, spec["ports"]
    body = Part("body")
    _tub(body, width, height, depth)
    _ears(body, width, height)
    body.box((-half, half), (0, 0.05), (0.006, height - 0.006), "paint", 0.012, 3)
    body.box((-half, half), (0.04, depth), (height - 0.02, height), "case", 0.008)
    _grille(body, (-2.1, -0.86), (0.095, height - 0.095), -0.003, "grille", 0.014)
    for index in range(ports["count"]):
        x = ports["firstX"] + index * ports["pitch"]
        _socket(body, x, ports["z"])
        body.text(str(index + 1), x, 0.1, 0.05)
    for x in (0.95, 1.13):
        _usb(body, x, ports["z"], 0.0)
    body.box((1.36, 2.1), (-0.008, 0.02), (0.08, height - 0.08), "trim", 0.012, 3)
    body.box((1.385, 2.075), (-0.0105, 0.0), (0.1, height - 0.1), "screen", 0.006, 3)
    back = Part("back")
    with back.back(depth):
        _back_screws(back, width, height)
        inlet = spec["rear"]["power"][0]
        _inlet(back, -inlet[0], inlet[1])
        back.box((-1.66, -1.5), (-0.02, 0.01), (0.13, 0.31), "plastic", 0.012, 2)
        back.box((-1.635, -1.525), (-0.03, 0.0), (0.155, 0.285), "accent", 0.01, 2)
        for x in (-1.05, -0.6):
            back.box((x - 0.2, x + 0.2), (-0.012, 0.01), (0.02, 0.41), "plastic", 0.012, 1)
            _vent(back, x, 0.215, 0.165, -0.014)
        _grille(back, (-0.2, 1.3), (0.1, height - 0.1), -0.004, "grille", 0.012)
        _socket(back, 1.62, 0.215)
        _usb(back, 1.88, 0.215, 0.0)
    return [body, back]


def _outlet(part, x, z, y=0.0):
    """Outlet for the cord of a device, with three slots."""
    part.box((x - 0.15, x + 0.15), (y - 0.012, y + 0.01), (z - 0.115, z + 0.115), "plastic", 0.016, 2)
    part.box((x - 0.115, x + 0.115), (y - 0.0135, y), (z - 0.08, z + 0.08), "trim", 0.01, 1)
    for slot, shift in ((-0.055, 0.014), (0, -0.02), (0.055, 0.014)):
        part.box((x + slot - 0.011, x + slot + 0.011), (y - 0.0145, y), (z + shift - 0.026, z + shift + 0.026), "cavity", 0)


def ups():
    spec = LAYOUT["ups"]
    width, height, depth = spec["width"], spec["height"], spec["depth"]
    half, display, light = width / 2, spec["display"], spec["light"]
    body = Part("body")
    _tub(body, width, height, depth)
    _ears(body, width, height, handles=True)
    # The front is one thick panel. The batteries are behind its left half and slide out.
    body.box((-half, half), (0, 0.06), (0.006, height - 0.006), "paint", 0.014, 3)
    for low, high in ((-half + 0.03, -0.72), (0.72, half - 0.03)):
        body.box((low, high), (-0.035, 0.02), (0.03, height - 0.03), "paint", 0.022, 4)
        _grille(body, (low + 0.1, high - 0.1), (0.13, height - 0.13), -0.038, "grille", 0.014)
    for z in (0.09, height - 0.09):
        for x in (-half + 0.1, -0.79, 0.79, half - 0.1):
            body.cylinder((x, -0.037, z), 0.019, 0.008, "steel", "y", 16, 0.003)

    # Display with a rim, a strip of light below it and a button next to that.
    x = (display["x"] - display["width"] / 2, display["x"] + display["width"] / 2)
    z = (display["z"] - display["height"] / 2, display["z"] + display["height"] / 2)
    body.box((x[0] - 0.09, x[1] + 0.09), (-0.03, 0.02), (0.05, height - 0.05), "trim", 0.024, 4)
    body.box((x[0] - 0.03, x[1] + 0.03), (-0.036, 0), (z[0] - 0.03, z[1] + 0.03), "plastic", 0.014, 3)
    body.box(x, (-0.0385, 0), z, "screen", 0.004, 2)
    reach = light["width"] / 2 + 0.012
    body.box((-reach, reach), (-0.0315, 0), (light["z"] - 0.02, light["z"] + 0.02), "cavity", 0.004, 1)
    body.box((-0.17, 0.17), (-0.034, 0), (height - 0.1, height - 0.092), "accent", 0)

    back = Part("back")
    with back.back(depth):
        _back_screws(back, width, height)
        inlet = spec["rear"]["power"][0]
        _inlet(back, -inlet[0], inlet[1])
        back.cylinder((-inlet[0], -0.012, 0.36), 0.05, 0.03, "plastic", "y", 20, 0.008)
        back.cylinder((-inlet[0], -0.03, 0.36), 0.03, 0.02, "accent", "y", 20, 0.006)
        for group, left in enumerate((-1.5, -0.32)):
            back.box((left - 0.02, left + 1.06), (-0.008, 0.01), (0.09, 0.79), "trim", 0.012, 2)
            for row in range(2):
                for column in range(3):
                    _outlet(back, left + 0.19 + column * 0.33, 0.61 - row * 0.32, -0.008)
        back.box((0.86, 1.62), (-0.016, 0.01), (0.055, 0.815), "plastic", 0.02, 2)
        _vent(back, 1.24, 0.435, 0.33, -0.018)
        for side in (-1, 1):
            for z in (0.11, 0.76):
                back.cylinder((1.24 + side * 0.33, -0.02, z), 0.022, 0.012, "steel", "y", 12, 0.003)
        _usb(back, 1.93, 0.62, 0.0)
        _socket(back, 1.93, 0.38)
        back.box((1.8, 2.06), (-0.006, 0.01), (0.12, 0.24), "print", 0.004, 1)
    return [body, back, _cover("lid_cover", width, height, depth)]


def switch():
    spec = LAYOUT["switch"]
    width, height, depth = spec["width"], spec["height"], spec["depth"]
    half, ports, fiber, lights = width / 2, spec["ports"], spec["fiber"], spec["lights"]
    body = Part("body")
    _tub(body, width, height, depth)
    _ears(body, width, height)
    body.box((-half, half), (0, 0.05), (0.006, height - 0.006), "paint", 0.012, 3)
    body.box((-half, half), (0.04, depth), (height - 0.02, height), "case", 0.008)
    block = (ports["block"] - 1) * ports["pitchX"]
    for index in range(ports["columns"] // ports["block"]):
        left = ports["firstX"] + index * (block + ports["pitchX"] + ports["blockGap"])
        body.box((left - 0.08, left + block + 0.08), (-0.006, 0.02), (0.075, 0.366), "steel", 0.006)
    for column in range(ports["columns"]):
        x = ports["firstX"] + column * ports["pitchX"] + ports["blockGap"] * (column // ports["block"])
        for z in ports["z"]:
            _socket(body, x, z, -0.006, 0.127, 0.125)
        body.text(str(column * 2 + 1), x, 0.05, 0.034)
    for x in fiber["x"]:
        _socket(body, x, fiber["z"], 0.0, 0.14, 0.11)
    body.box((1.3, 1.68), (-0.003, 0.01), (0.31, 0.322), "accent", 0)
    body.cylinder((1.76, 0.0, fiber["z"]), 0.016, 0.01, "cavity", "y", 16)
    for x, number in zip(fiber["x"], (25, 26)):
        body.text(str(number), x, 0.262, 0.036)
    for column in range(ports["columns"]):
        x = lights["firstX"] + column * lights["pitchX"]
        for z in lights["z"]:
            body.box((x - 0.014, x + 0.014), (-0.003, 0.01), (z - 0.012, z + 0.012), "cavity", 0)
    back = Part("back")
    with back.back(depth):
        _back_screws(back, width, height)
        inlet = spec["rear"]["power"][0]
        _inlet(back, -inlet[0], inlet[1])
        for x in (-1.2, -0.76):
            back.box((x - 0.2, x + 0.2), (-0.012, 0.01), (0.02, 0.41), "plastic", 0.012, 1)
            _vent(back, x, 0.215, 0.165, -0.014)
        back.box((0.2, 1.1), (-0.004, 0.01), (0.12, 0.31), "print", 0.004, 1)
        back.box((0.26, 0.62), (-0.0055, 0.0), (0.24, 0.256), "cavity", 0)
        back.box((0.26, 0.9), (-0.0055, 0.0), (0.17, 0.2), "cavity", 0)
        back.cylinder((1.6, -0.01, 0.215), 0.04, 0.02, "gold", "y", 18, 0.005)
    return [body, back]


def _carrier(name, width, height, depth):
    """Hot swap frame of a drive: status lights on the left, a perforated front and a lever on the right."""
    half_w, half_h = width / 2 - 0.004, height / 2 - 0.005
    split, bar, front = half_w - width * 0.22, 0.016, -0.02
    part = Part(name)
    part.box((-half_w + 0.012, half_w - 0.012), (0.05, depth), (-half_h + 0.012, half_h - 0.012), "case", 0.008)
    for z in ((half_h - bar, half_h), (-half_h, -half_h + bar)):
        part.box((-half_w, half_w), (front, 0.06), z, "plastic", 0.005, 3)
    part.box((-half_w, -half_w + 0.085), (front, 0.06), (-half_h, half_h), "plastic", 0.007, 3)
    part.box((split - 0.014, split + 0.006), (front, 0.06), (-half_h, half_h), "plastic", 0.004)
    part.panel((-half_w + 0.08, split - 0.01), (-half_h + bar - 0.002, half_h - bar + 0.002), front + 0.012, "mesh")
    part.box((split + 0.004, half_w), (front - 0.03, 0.04), (-half_h, half_h), "plastic", 0.012, 4)
    part.box((split + 0.026, split + 0.052), (front - 0.036, front - 0.01), (-half_h + 0.018, half_h - 0.018), "accent", 0.006, 3)
    part.box((split + 0.026, half_w - 0.02), (front - 0.036, front - 0.01), (-half_h + 0.018, -half_h + 0.042), "accent", 0.006, 3)
    return [part]


def drive_small():
    return _carrier("drive", 0.735, 0.194, 1.05)


def drive_large():
    return _carrier("drive", 1.045, 0.27, 1.5)


def fan():
    size = LAYOUT["server"]["fans"]["size"]
    half = size / 2
    frame = Part("frame")
    frame.fan_frame(half, half - 0.028, 0.3, "smoke")
    for index in range(3):
        height = -0.11 + 0.11 * index
        frame.box((-half + 0.02, half - 0.02), (0.135, 0.15), (height - 0.006, height + 0.006), "plastic", 0)
    frame.cylinder((0, 0.13, 0), 0.12, 0.04, "plastic", "y", 28, 0.006)
    rotor = Part("rotor")
    rotor.cylinder((0, -0.03, 0), 0.115, 0.2, "chip", "y", 32, 0.02)
    rotor.cylinder((0, -0.133, 0), 0.07, 0.006, "accent", "y", 28)
    rotor.blades(7, 0.11, half - 0.042, 0.72, 0.17, 0.35, "plastic")
    return [frame, rotor]


def heatsink():
    part = Part("heatsink")
    part.box((-0.45, 0.45), (-0.45, 0.45), (0, 0.06), "fin", 0.008)
    for index in range(27):
        x = -0.43 + index * 0.86 / 26
        part.box((x - 0.006, x + 0.006), (-0.44, 0.44), (0.06, 0.62), "fin", 0)
    for y in (-0.26, 0, 0.26):
        part.cylinder((0, y, 0.44), 0.035, 0.9, "gold", "x", 16, 0.008)
    return [part]


def dimm():
    part = Part("dimm")
    part.box((-0.008, 0.008), (-0.665, 0.665), (0.02, 0.33), "board", 0.002, 1)
    part.box((-0.0095, 0.0095), (-0.64, 0.64), (0.02, 0.05), "gold", 0)
    for side in (-1, 1):
        for index in range(9):
            y = -0.58 + index * 0.145
            part.box(sorted((side * 0.008, side * 0.02)), (y - 0.05, y + 0.05), (0.12, 0.27), "chip", 0.003, 1)
    return [part]


def _keyboard():
    """Rows of a full keyboard from the back: start and width of each key, in key widths."""
    def run(start, widths):
        for width in widths:
            yield start, width
            start += width

    arrows, numbers = 15.4, 18.8
    return [
        [*run(0, [1]), *run(2, [1] * 4), *run(6.5, [1] * 4), *run(11, [1] * 4), *run(arrows, [1] * 3), *run(numbers, [1] * 4)],
        [*run(0, [1] * 13 + [2]), *run(arrows, [1] * 3), *run(numbers, [1] * 4)],
        [*run(0, [1.5] + [1] * 12 + [1.5]), *run(arrows, [1] * 3), *run(numbers, [1] * 4)],
        [*run(0, [1.75] + [1] * 11 + [2.25]), *run(numbers, [1] * 4)],
        [*run(0, [2.25] + [1] * 10 + [2.75]), *run(arrows + 1, [1]), *run(numbers, [1] * 4)],
        [*run(0, [1.25] * 3 + [6.25] + [1.25] * 4), *run(arrows, [1] * 3), *run(numbers, [2, 1, 1])],
    ]


def console():
    """Slide-out console: a frame, a tray with a keyboard and a screen that stands on a hinge."""
    spec = LAYOUT["console"]
    width, height, depth = spec["width"], spec["height"], spec["depth"]
    hinge, lid_spec, screen_spec = spec["hinge"], spec["lid"], spec["screen"]

    frame = Part("frame")
    _tub(frame, width, height, depth)
    _ears(frame, width, height)
    frame.box((-width / 2, width / 2), (0.04, depth), (height - 0.02, height), "case", 0.008)
    frame.box((-width / 2 + 0.03, width / 2 - 0.03), (2.6, 2.62), (0.03, height - 0.03), "cavity", 0)
    for x in (-1.98, 1.98):
        frame.box((x - 0.03, x + 0.03), (-hinge["z"] - 0.06, 0.9), (hinge["y"] - 0.045, hinge["y"] + 0.045), "steel", 0.012)
    frame.cylinder((0, -hinge["z"], hinge["y"]), 0.032, 3.98, "steel", "x", 20)

    rear = Part("back")
    with rear.back(depth):
        _back_screws(rear, width, height)
        inlet = spec["rear"]["power"][0]
        _inlet(rear, -inlet[0], inlet[1])
        _grille(rear, (-1.2, 1.2), (0.1, height - 0.1), -0.004, "grille", 0.012)
        _usb(rear, 1.7, 0.215, 0.0)

    tray_spec, keys_spec = spec["tray"], spec["keys"]
    half, back = tray_spec["width"] / 2, tray_spec["depth"]
    tray = Part("tray")
    tray.box((-half, half), (0.05, back), (0.02, 0.045), "paint", 0.006)
    for side in (-1, 1):
        tray.box(sorted((side * half, side * (half - 0.04))), (0.05, back), (0.02, 0.2), "paint", 0.01)
        tray.box(sorted((side * (half + 0.005), side * (half + 0.03))), (0.3, 3.0), (0.06, 0.18), "steel", 0.006)
    tray.box((-half - 0.05, half + 0.05), (0, 0.09), (0.012, 0.275), "paint", 0.03, 3)
    tray.box((-0.66, 0.66), (-0.13, -0.07), (0.11, 0.18), "steel", 0.028, 3)
    for x in (-0.58, 0.58):
        tray.box((x - 0.04, x + 0.04), (-0.09, 0.02), (0.12, 0.17), "steel", 0.01)
    tray.box((1.67, 1.83), (-0.004, 0.01), (0.135, 0.16), "accent", 0)
    front = keys_spec["back"] - keys_spec["depth"]
    tray.box((-half + 0.04, half - 0.04), (0.09, front - 0.02), (0.04, 0.09), "paint", 0.012)
    tray.box((-1.05, 0.05), (0.3, 0.86), (0.08, 0.096), "plastic", 0.006)
    for x in (-0.785, -0.215):
        tray.box((x - 0.265, x + 0.265), (0.16, 0.27), (0.08, 0.104), "plastic", 0.01)

    keys = Part("keys")
    pitch, gap, origin, columns = keys_spec["pitch"], 0.014, 0.004 - keys_spec["width"] / 2, 22.8
    for index, row in enumerate(_keyboard()):
        y = keys_spec["back"] - 0.007 - (index + 0.5) * pitch
        ends = [start + size for start, size in row]
        for end, (start, _) in zip(ends, [*row[1:], (columns, 0)]):
            if start - end > 0.3:
                keys.box(
                    (origin + end * pitch, origin + start * pitch), (y - pitch / 2, y + pitch / 2),
                    (0.05, 0.066), "plastic", 0,
                )
        for start, size in row:
            left = origin + start * pitch
            enter = index == 3 and size == 2.25
            keys.box(
                (left + gap, left + size * pitch - gap), (y - pitch / 2 + gap, y + pitch / 2 - gap),
                (0.062, 0.145), "accent" if enter else "plastic", 0.016, 1,
            )

    lid = Part("lid")
    side, front, top = lid_spec["width"] / 2, -lid_spec["thickness"] / 2, 0.05 + lid_spec["height"]
    lid.box((-side, side), (front, -front), (0.05, top), "paint", 0.035, 5)
    reach_x, reach_z, middle = screen_spec["width"] / 2 + 0.05, screen_spec["height"] / 2 + 0.05, screen_spec["y"]
    lid.box((-reach_x, reach_x), (front - 0.004, 0), (middle - reach_z, middle + reach_z), "screen", 0)
    for x in (-reach_x, reach_x):
        lid.box((x - 0.014, x + 0.014), (front - 0.014, 0), (middle - reach_z - 0.014, middle + reach_z + 0.014), "plastic", 0.005, 1)
    for z in (middle - reach_z, middle + reach_z):
        lid.box((-reach_x, reach_x), (front - 0.014, 0), (z - 0.014, z + 0.014), "plastic", 0.005, 1)
    for index in range(4):
        x = 1.14 + index * 0.13
        lid.box((x - 0.038, x + 0.038), (front - 0.012, 0), (0.152, 0.188), "plastic", 0.006, 1)
    for x in (-1.5, 1.5):
        lid.cylinder((x, 0, 0), 0.062, 0.56, "steel", "x", 28, 0.01)
        lid.box((x - 0.24, x + 0.24), (-0.03, 0.03), (0, 0.1), "steel", 0.008, 1)
    lid.box((-1.3, 1.3), (-front - 0.01, -front + 0.05), (0.5, 1.9), "paint", 0.03, 3)
    for z in (0.75, 1.65):
        for index in range(30):
            x = -1.1 + index * 2.2 / 29
            lid.box((x - 0.022, x + 0.022), (-front + 0.04, -front + 0.053), (z - 0.1, z + 0.1), "cavity", 0)
    return [frame, rear, tray, keys, lid]


def rack():
    unit, spec = LAYOUT["rackUnit"], LAYOUT["rack"]
    inner, post_width, depth = spec["innerWidth"] / 2, spec["postWidth"], spec["depth"]
    outer = inner + post_width

    post = Part("post_unit")
    post.box((0, 0.2), (0, 0.045), (0, unit), "paint", 0.008, along="z")
    post.box((0.17, post_width), (-0.045, 0.4), (0, unit), "paint", 0.02, 3, along="z")
    post.box((0.303, 0.357), (-0.0465, -0.03), (0, unit), "cavity", 0)
    for hole in range(3):
        z = unit * (hole + 0.5) / 3
        post.box((0.045, 0.135), (-0.002, 0.01), (z - 0.043, z + 0.043), "cavity", 0.004, 1)
        post.box((post_width - 0.004, post_width + 0.002), (0.12, 0.2), (z - 0.043, z + 0.043), "cavity", 0)

    base, top = Part("base"), Part("top")
    for part, low, high in ((base, -0.3, 0.0), (top, 0.0, 0.16)):
        for side in (-1, 1):
            part.box(sorted((side * outer, side * (outer - 0.34))), (-0.05, depth + 0.05), (low, high), "paint", 0.022, 4)
            for y in (0.08, depth - 0.08):
                part.cylinder((side * (outer + 0.004), y, (low + high) / 2), 0.05, 0.02, "steel", "x", 24, 0.005)
        for y in ((-0.045, 0.3), (depth - 0.3, depth + 0.045)):
            part.box((-outer + 0.02, outer - 0.02), y, (low + 0.004, high - 0.004), "paint", 0.018, 4)
        for side in (-1, 1):
            _screw(part, side * (outer - 0.17), (low + high) / 2, -0.05)
    base.box((-outer + 0.3, outer - 0.3), (0.2, depth - 0.2), (-0.16, -0.12), "paint", 0.006)
    base.box((-outer + 0.42, outer - 0.42), (-0.0475, -0.03), (-0.166, -0.134), "accent", 0.004)
    for x in (-outer + 0.3, outer - 0.3):
        for y in (0.28, depth - 0.28):
            base.cylinder((x, y, -0.315), 0.11, 0.05, "steel", "z", 32, 0.01)
            base.cylinder((x, y, -0.375), 0.24, 0.1, "rubber", "z", 40, 0.02)
    top.box((-outer + 0.3, outer - 0.3), (0.2, depth - 0.2), (0.1, 0.14), "paint", 0.006)
    top.box((-outer + 0.62, outer - 0.62), (0.6, depth - 0.6), (0.1395, 0.1415), "grille", 0)

    # Holds a deep device at the back, one on each side.
    rail = Part("rail")
    for side in (-1, 1):
        rail.box(sorted((side * (inner - 0.021), side * (inner - 0.003))), (0.06, depth + 0.012), (0.04, 0.36), "paint", 0.004, 1)
        rail.box(sorted((side * (inner - 0.3), side * (inner - 0.01))), (0.3, depth - 0.3), (-0.014, -0.002), "paint", 0, 1)
        rail.box(sorted((side * (inner - 0.021), side * (inner + 0.185))), (depth + 0.001, depth + 0.018), (0.04, 0.4), "paint", 0.006, 1)
    with rail.back(depth + 0.018):
        for side in (-1, 1):
            for z in (0.1, 0.34):
                _screw(rail, side * (inner + 0.09), z, 0.0)

    # Wire ring that leads a cable around a post at the back.
    ring = Part("ring")
    ring.ring((0, 0, 0), 0.13, 0.014, "steel", "x", 28, 8)
    ring.box((-0.05, 0.05), (-0.16, -0.125), (-0.06, 0.06), "steel", 0.008)
    return [post, base, top, rail, ring]


def power_strip():
    """Mains strip that stands on end next to a post, as seen from behind. It is as many units high as the rack."""
    unit, spec = LAYOUT["rackUnit"], LAYOUT["strip"]
    half, depth = spec["width"] / 2, spec["depth"]
    section = Part("section")
    section.box((-half, half), (0, depth), (0, unit), "paint", 0.018, 2, along="z")
    section.box((-half + 0.035, half - 0.035), (-0.004, 0.01), (0, unit), "plastic", 0)
    for z in spec["outlets"]:
        section.box((-0.1, 0.1), (-0.012, 0.0), (z - 0.075, z + 0.075), "chip", 0.012, 1)
        section.box((-0.076, 0.076), (-0.0135, 0.0), (z - 0.054, z + 0.054), "cavity", 0)
        section.box((-0.058, 0.058), (-0.0145, 0.0), (z - 0.036, z + 0.036), "plastic", 0.01, 1)
        for x, shift in ((-0.035, -0.01), (0, 0.014), (0.035, -0.01)):
            section.box((x - 0.006, x + 0.006), (-0.0155, 0.0), (z + shift - 0.014, z + shift + 0.014), "cavity", 0)

    # The upper end with the main switch, and the lower end with the cord.
    head = Part("head")
    head.box((-half, half), (-0.012, depth), (0, 0.05), "trim", 0.014)
    head.box((-half, half), (-0.012, depth), (-0.2, 0.02), "paint", 0.014)
    head.box((-0.085, 0.045), (-0.024, 0), (-0.165, -0.035), "plastic", 0.012)
    head.box((-0.065, 0.025), (-0.036, 0), (-0.145, -0.055), "accent", 0.01)
    head.box((-half, half + 0.12), (0.12, depth - 0.02), (-0.18, -0.06), "steel", 0.006, 1)
    foot = Part("foot")
    foot.box((-half, half), (-0.012, depth), (-0.05, 0.02), "trim", 0.014)
    foot.cylinder((0, depth / 2, -0.09), 0.06, 0.1, "rubber", "z", 20, 0.012)
    foot.box((-half, half + 0.12), (0.12, depth - 0.02), (0.1, 0.22), "steel", 0.006, 1)
    return [section, head, foot]


def floor_box():
    """Outlet in the floor that the cables of the house come out of. One half is closed, the other has brushes."""
    box = Part("floor_box")
    half_x, half_y = (size / 2 for size in LAYOUT["floorBox"]["size"])
    box.box((-half_x, half_x), (-half_y, half_y), (0, 0.018), "cavity", 0)
    for side in (-1, 1):
        box.box(sorted((side * half_x, side * (half_x - 0.09))), (-half_y, half_y), (0, 0.045), "steel", 0.014, 2)
        box.box((-half_x, half_x), sorted((side * half_y, side * (half_y - 0.09))), (0, 0.045), "steel", 0.014, 2)
    box.box((-half_x + 0.1, -0.02), (-half_y + 0.1, half_y - 0.1), (0, 0.04), "case", 0.008)
    box.cylinder((-0.2, 0, 0.036), 0.07, 0.012, "cavity", "z", 24)
    for x in (-half_x + 0.045, half_x - 0.045):
        for y in (-half_y + 0.045, half_y - 0.045):
            box.cylinder((x, y, 0.046), 0.024, 0.008, "fin", "z", 12, 0.002)
    count = 44
    for index in range(count):
        x = 0.01 + (index + 0.5) * (half_x - 0.11) / count
        for side in (-1, 1):
            lean = 0.012 * ((index * 7) % 5 - 2) / 2
            box.box((x - 0.005, x + 0.005), sorted((side * (half_y - 0.1), side * (0.01 + lean))), (0.016, 0.03), "rubber", 0)
    return [box]


def blank():
    unit = LAYOUT["rackUnit"]
    part = Part("blank")
    part.box((-EAR_REACH, EAR_REACH), (-0.025, 0.02), (0.008, unit - 0.008), "paint", 0.01, 3)
    for x in (-2.32, 2.32):
        _screw(part, x, unit / 2, -0.025)
    _grille(part, (-1.98, 1.98), (0.1, unit - 0.1), -0.028, "grille", 0)
    return [part]


def nameplate():
    """Plate with the logo and the name in raised letters, centred on the origin. The bars that light up are apart."""
    half_x, half_z, front = 0.86, 0.17, -0.05
    plate, letters, bars = Part("plate"), Part("letters"), Part("bars")
    plate.box((-half_x, half_x), (front, 0), (-half_z, half_z), "paint", 0.014, 3)
    for x in (-half_x + 0.07, half_x - 0.07):
        plate.cylinder((x, front, 0), 0.024, 0.014, "steel", "y", 24, 0.004)

    # As in the drawn logo: three bars, the one in the middle moved to the side.
    scale, left = 0.0122, -0.625
    for index, shift in enumerate((0, 3.5, 0)):
        x, z = left + shift * scale, (1 - index) * 6.75 * scale
        part, material = (letters, "print") if index == 1 else (bars, "accent")
        part.box((x, x + 18 * scale), (front - 0.026, front), (z - 2.25 * scale, z + 2.25 * scale), material, 0.0145, 4, along="y")
    letters.raised_text("MagiRack", left + 21.5 * scale + 0.075, -0.075, 0.28, front, FONT, 0.026, 0.004, "print")
    return [plate, letters, bars]


def plug():
    """Network plug and mains plug with their boots, seen from the front of a socket at the origin."""
    part = Part("plug")
    part.box((-0.05, 0.05), (-0.07, 0.0), (-0.042, 0.038), "clip", 0.006)
    part.box((-0.049, 0.049), (-0.16, -0.06), (-0.044, 0.044), "jacket", 0.018, 4)
    part.box((-0.018, 0.018), (-0.12, -0.03), (-0.06, -0.042), "jacket", 0.006)
    for ring in range(4):
        part.cylinder((0, -0.174 - ring * 0.018, 0), 0.038 - ring * 0.002, 0.01, "jacket", "y", 18, 0.003)

    mains = Part("mains")
    mains.box((-0.105, 0.105), (-0.17, -0.01), (-0.07, 0.07), "rubber", 0.022, 1)
    mains.box((-0.07, 0.07), (-0.23, -0.15), (-0.05, 0.05), "rubber", 0.024, 1)
    for ring in range(3):
        mains.cylinder((0, -0.245 - ring * 0.024, 0), 0.04 - ring * 0.003, 0.014, "rubber", "y", 14)
    return [part, mains]


CATALOG = {
    "server": server, "nas": nas, "firewall": firewall, "switch": switch, "ups": ups,
    "drive-small": drive_small, "drive-large": drive_large,
    "fan": fan, "heatsink": heatsink, "dimm": dimm, "rack": rack, "blank": blank, "console": console, "plug": plug,
    "nameplate": nameplate,
    "power": lambda: [*power_strip(), *floor_box()],
}
