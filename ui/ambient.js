import {
  PerspectiveCamera,
  Points,
  Scene,
  ShaderMaterial,
  Vector3,
  WebGLRenderer,
} from "three";
import { createStars } from "./stars.mjs";
import { journeyStop } from "./journey.mjs";

const canvas = document.getElementById("ambientScene");

function mount() {
  const context = canvas.getContext("webgl2", {
    alpha: true,
    antialias: true,
    powerPreference: "low-power",
  });
  if (!context) return;

  const renderer = new WebGLRenderer({ canvas, context, alpha: true });
  renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 1.5));
  renderer.setClearColor(0x000000, 0);
  const scene = new Scene();
  const camera = new PerspectiveCamera(34, 1, 0.1, 160);
  const starGeometry = createStars();
  const starMaterial = new ShaderMaterial({
    uniforms: {
      pixelRatio: { value: renderer.getPixelRatio() },
      activity: { value: 0 },
      forwardTravel: { value: 0 },
    },
    vertexShader: `
      attribute float starSize;
      uniform float pixelRatio;
      uniform float activity;
      uniform float forwardTravel;
      varying float brightness;
      void main() {
        vec3 star = position;
        star.z = -8.0 - mod(-8.0 - position.z - forwardTravel, 90.0);
        vec4 viewPosition = modelViewMatrix * vec4(star, 1.0);
        gl_Position = projectionMatrix * viewPosition;
        gl_PointSize = clamp(starSize * pixelRatio * 125.0 / -viewPosition.z, 0.8, 3.0 * pixelRatio);
        brightness = (0.35 + starSize * 0.5) * (1.0 + activity * 0.4);
      }
    `,
    fragmentShader: `
      varying float brightness;
      void main() {
        float radius = length(gl_PointCoord - vec2(0.5));
        if (radius > 0.5) discard;
        float alpha = (1.0 - smoothstep(0.1, 0.5, radius)) * brightness;
        gl_FragColor = vec4(vec3(0.85, 0.88, 0.94), alpha);
      }
    `,
    transparent: true,
    depthWrite: false,
  });
  const stars = new Points(starGeometry, starMaterial);
  scene.add(stars);

  const motion = window.matchMedia("(prefers-reduced-motion: reduce)");
  const pointer = { x: 0, y: 0 };
  const target = { x: 0, y: 0 };
  let frame = 0;
  let time = 0;
  let previous = 0;
  let disposed = false;
  let lost = false;
  let step = Number(canvas.getAttribute("data-step")) || 0;
  let initialized = false;
  let pulse = 0;
  let focused = false;
  let searching = false;
  const destination = new Vector3();
  const desired = new Vector3();
  const visible = () => !document.hidden;

  function render() {
    stars.rotation.y = Math.sin(time * 0.012) * 0.018;
    stars.rotation.z = Math.sin(time * 0.008) * 0.012;
    camera.lookAt(camera.position.x * 0.2, camera.position.y * 0.2, -110);
    starMaterial.uniforms.activity.value = motion.matches
      ? 0
      : pulse + (focused ? 0.1 : 0);
    renderer.render(scene, camera);
  }

  function resize() {
    camera.aspect = window.innerWidth / Math.max(window.innerHeight, 1);
    const stop = journeyStop(step, camera.aspect);
    destination.set(stop.x, stop.y, stop.z);
    if (!initialized || motion.matches) camera.position.copy(destination);
    initialized = true;
    camera.updateProjectionMatrix();
    renderer.setSize(window.innerWidth, window.innerHeight, false);
    if (!lost && visible()) render();
  }

  function tick(now) {
    frame = requestAnimationFrame(tick);
    if (now - previous < 1000 / 30) return;
    const delta = Math.min((now - (previous || now)) / 1000, 0.05);
    previous = now;
    time += delta;
    if (searching) {
      const forwardTravel = starMaterial.uniforms.forwardTravel;
      forwardTravel.value = (forwardTravel.value + 5 * delta) % 90;
    }
    pointer.x += (target.x - pointer.x) * 0.035;
    pointer.y += (target.y - pointer.y) * 0.035;
    desired.copy(destination);
    desired.x += pointer.x * 0.18;
    desired.y -= pointer.y * 0.12;
    camera.position.lerp(desired, 1 - Math.exp(-delta * 3.8));
    pulse *= Math.exp(-delta * 3);
    render();
  }

  function sync() {
    searching = document.body.classList.contains("searching");
    cancelAnimationFrame(frame);
    frame = 0;
    previous = 0;
    if (disposed || lost || !visible()) return;
    if (motion.matches) {
      pointer.x = pointer.y = 0;
      camera.position.copy(destination);
      render();
    } else frame = requestAnimationFrame(tick);
  }

  function move(event) {
    if (motion.matches || event.pointerType === "touch") return;
    target.x = (event.clientX / window.innerWidth - 0.5) * 2;
    target.y = (event.clientY / window.innerHeight - 0.5) * 2;
  }

  function reset() {
    target.x = target.y = 0;
  }

  function travel(event) {
    step = event.detail.step;
    const stop = journeyStop(step, camera.aspect);
    destination.set(stop.x, stop.y, stop.z);
    pulse = 0.7;
    sync();
  }

  function activity(event) {
    if (event.detail.focused !== undefined) focused = event.detail.focused;
    if (event.detail.typing) pulse = 0.45;
    if (motion.matches && visible() && !lost) render();
  }

  function lose(event) {
    event.preventDefault();
    lost = true;
    canvas.hidden = true;
    sync();
  }

  function restore() {
    lost = false;
    canvas.hidden = false;
    resize();
    sync();
  }

  const observer = new MutationObserver(sync);
  observer.observe(document.body, {
    attributes: true,
    attributeFilter: ["class"],
  });
  window.addEventListener("resize", resize, { passive: true });
  window.addEventListener("pointermove", move, { passive: true });
  document.addEventListener("pointerleave", reset);
  document.addEventListener("visibilitychange", sync);
  motion.addEventListener("change", sync);
  canvas.addEventListener("webglcontextlost", lose);
  canvas.addEventListener("webglcontextrestored", restore);
  window.addEventListener("pageshow", sync);
  window.addEventListener("pmiyc:journey", travel);
  window.addEventListener("pmiyc:activity", activity);
  window.addEventListener("pagehide", (event) => {
    cancelAnimationFrame(frame);
    if (event.persisted) return;
    disposed = true;
    observer.disconnect();
    window.removeEventListener("resize", resize);
    window.removeEventListener("pointermove", move);
    window.removeEventListener("pageshow", sync);
    window.removeEventListener("pmiyc:journey", travel);
    window.removeEventListener("pmiyc:activity", activity);
    document.removeEventListener("pointerleave", reset);
    document.removeEventListener("visibilitychange", sync);
    motion.removeEventListener("change", sync);
    canvas.removeEventListener("webglcontextlost", lose);
    canvas.removeEventListener("webglcontextrestored", restore);
    starGeometry.dispose();
    starMaterial.dispose();
    renderer.dispose();
  });
  resize();
  sync();
  canvas.classList.add("ready");
}

try {
  if (canvas) mount();
} catch {
  if (canvas) canvas.hidden = true;
}
