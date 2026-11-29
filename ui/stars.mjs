import { BufferGeometry, Float32BufferAttribute } from "three";

export function createStars(count = 1000) {
  let seed = 7421;
  const random = () => {
    seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0;
    return seed / 4294967296;
  };
  const positions = [];
  const sizes = [];
  for (let i = 0; i < count; i++) {
    positions.push(
      (random() - 0.5) * 90,
      (random() - 0.5) * 60,
      -8 - random() * 90,
    );
    sizes.push(0.2 + random() * 0.7);
  }
  const geometry = new BufferGeometry();
  geometry.setAttribute("position", new Float32BufferAttribute(positions, 3));
  geometry.setAttribute("starSize", new Float32BufferAttribute(sizes, 1));
  geometry.computeBoundingSphere();
  return geometry;
}
