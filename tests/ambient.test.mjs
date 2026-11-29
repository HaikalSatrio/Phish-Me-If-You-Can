import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { runInNewContext } from "node:vm";
import { createRibbon } from "../ui/ribbon.mjs";
import { createStars } from "../ui/stars.mjs";
import { journeyStop } from "../ui/journey.mjs";

test("input steps lead to distinct spatial stops and support returning", () => {
  for (const aspect of [0.45, 1, 1.8, 2.5]) {
    const stops = [0, 1, 2].map((step) => journeyStop(step, aspect));
    for (const stop of stops) {
      for (const value of Object.values(stop))
        assert.ok(Number.isFinite(value));
    }
    assert.ok(stops[0].z > stops[1].z && stops[1].z > stops[2].z);
    assert.notEqual(stops[1].x, stops[2].x);
    assert.deepEqual(journeyStop(0, aspect), stops[0]);
  }
});

const bundle = readFileSync(
  new URL("../web/ambient.js", import.meta.url),
  "utf8",
);

test("unsupported WebGL leaves the normal interface available", () => {
  let attempts = 0;
  const canvas = {
    getContext(type) {
      assert.equal(type, "webgl2");
      attempts++;
      return null;
    },
  };
  runInNewContext(bundle, {
    document: { getElementById: () => canvas },
    console,
  });
  assert.equal(attempts, 1);
});

test("a failed graphics context hides only the decorative canvas", () => {
  const canvas = {
    hidden: false,
    getContext() {
      throw new Error("GPU unavailable");
    },
  };
  runInNewContext(bundle, {
    document: { getElementById: () => canvas },
    console,
  });
  assert.equal(canvas.hidden, true);
});

test("ribbon forms a closed finite surface with valid triangles and smooth normals", () => {
  const segments = 320;
  const geometry = createRibbon(segments);
  const positions = geometry.getAttribute("position");
  const normals = geometry.getAttribute("normal");
  assert.equal(positions.count, (segments + 1) * 2);
  assert.equal(geometry.index.count, segments * 6);
  for (const n of positions.array) assert.ok(Number.isFinite(n));
  for (const n of geometry.index.array) assert.ok(n < positions.count);
  for (let i = 0; i < normals.count; i++) {
    assert.ok(
      Math.abs(
        Math.hypot(normals.getX(i), normals.getY(i), normals.getZ(i)) - 1,
      ) < 1e-5,
    );
  }
  for (let i = 0; i < 2; i++) {
    const end = segments * 2 + i;
    for (const get of ["getX", "getY", "getZ"]) {
      assert.ok(Math.abs(positions[get](i) - positions[get](end)) < 1e-5);
      assert.equal(normals[get](i), normals[get](end));
    }
  }
  assert.ok(geometry.boundingSphere.radius < 5);
  geometry.dispose();
});

test("stars occupy multiple depths with stable finite geometry", () => {
  const first = createStars();
  const second = createStars();
  const positions = first.getAttribute("position");
  const sizes = first.getAttribute("starSize");
  assert.equal(positions.count, 1000);
  assert.equal(sizes.count, positions.count);
  assert.deepEqual(positions.array, second.getAttribute("position").array);
  const depths = new Set();
  for (let i = 0; i < positions.count; i++) {
    assert.ok(Number.isFinite(positions.getX(i)));
    assert.ok(Number.isFinite(positions.getY(i)));
    assert.ok(positions.getZ(i) <= -8 && positions.getZ(i) >= -98);
    assert.ok(sizes.getX(i) >= 0.2 && sizes.getX(i) <= 0.9);
    depths.add(Math.floor(positions.getZ(i)));
  }
  assert.ok(depths.size > 80);
  first.dispose();
  second.dispose();
});
