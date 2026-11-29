import { BufferGeometry, Float32BufferAttribute } from "three";

export function createRibbon(segments = 320) {
  const positions = [];
  const indices = [];
  for (let i = 0; i <= segments; i++) {
    const u = (i / segments) * Math.PI * 2;
    for (const side of [-1, 1]) {
      const width = side * 0.12;
      const radial = width * Math.cos(u * 2 + 0.4);
      positions.push(
        (3.85 + radial) * Math.cos(u),
        (2.45 + radial) * Math.sin(u),
        0.42 * Math.sin(u * 2) + width * Math.sin(u * 2 + 0.4),
      );
    }
    if (i < segments) {
      const a = i * 2;
      indices.push(a, a + 1, a + 2, a + 1, a + 3, a + 2);
    }
  }
  const geometry = new BufferGeometry();
  geometry.setAttribute("position", new Float32BufferAttribute(positions, 3));
  geometry.setIndex(indices);
  geometry.computeVertexNormals();
  const normals = geometry.getAttribute("normal");
  for (let side = 0; side < 2; side++) {
    const end = segments * 2 + side;
    const x = normals.getX(side) + normals.getX(end);
    const y = normals.getY(side) + normals.getY(end);
    const z = normals.getZ(side) + normals.getZ(end);
    const length = Math.hypot(x, y, z);
    normals.setXYZ(side, x / length, y / length, z / length);
    normals.setXYZ(end, x / length, y / length, z / length);
  }
  geometry.computeBoundingSphere();
  return geometry;
}
