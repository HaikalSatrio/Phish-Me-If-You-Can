export function journeyStop(step, aspect) {
  const index = Math.max(0, Math.min(3, Math.trunc(Number(step) || 0)));
  const base = Math.max(11, 8.6 / (0.61 * Math.max(0.2, aspect)));
  const x = [0, 1.6, -1.2, 0.5][index];
  const y = [0, 0.7, -0.6, 0.2][index];
  return { x, y, z: base - index * 18 };
}
