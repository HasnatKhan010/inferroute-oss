import { PerspectiveCamera, Scene, WebGLRenderer, MathUtils } from "three";
import { createProcessor } from "./processor.js";
import { createFibres } from "./fibres.js";

const descriptions = [
  ["Validation", "The gateway checks the request body and required fields."],
  ["Model lookup", "The local catalogue lists ir-chat-large."],
  [
    "Provider boundary",
    "No provider is connected yet. The gateway returns HTTP 503.",
  ],
];

export function mount(canvas, context) {
  const art = canvas.closest(".art");
  const controls = art.querySelector(".scene-controls");
  const reduced = matchMedia("(prefers-reduced-motion: reduce)");
  const mobile = matchMedia("(max-width: 760px)");
  const handle = art.querySelector(".rotate");
  const layers = art.querySelector("#layers");
  const pause = art.querySelector("#motion");
  const trace = art.querySelector("#trace");
  const caption = art.querySelector(".trace-caption");
  const renderer = new WebGLRenderer({
    canvas,
    context,
    alpha: true,
    antialias: true,
  });
  const scene = new Scene();
  const camera = new PerspectiveCamera(24, 1000 / 680, 0.1, 60);
  camera.position.z = 16;
  const stack = createProcessor();
  const fibres = createFibres(mobile.matches);
  scene.add(stack, fibres.group);
  const signals = new AbortController();
  const { signal } = signals;
  let frame = 0,
    last = 0,
    time = 0,
    visible = false,
    stopped = reduced.matches;
  let angle = 0.72,
    tilt = 0.55,
    rotation = 0,
    dx = 0,
    dy = 0,
    drag = null;
  let exploded = false,
    scroll = 0,
    spread = 0,
    step = -1;
  let active = true,
    moved = false;

  // Paused scenes render only when the user changes the view.
  function requestFrame() {
    if (active && visible && !document.hidden && !frame)
      frame = requestAnimationFrame(draw);
  }
  function draw(now) {
    frame = 0;
    if (!visible || document.hidden || !active) return;
    if (!stopped && last && now - last < (mobile.matches ? 31 : 16) - 1) {
      requestFrame();
      return;
    }
    const dt = last ? Math.min(0.06, (now - last) / 1000) : 0;
    last = now;
    if (!stopped) time += dt;
    const goal = exploded || step >= 0 ? 1 : scroll;
    const ease = stopped || drag ? 1 : 1 - Math.exp(-dt * 7);
    angle = MathUtils.lerp(angle, 0.72 + rotation + dx * 0.32, ease);
    tilt = MathUtils.lerp(tilt, 0.55 + dy * 0.14, ease);
    spread = MathUtils.lerp(spread, goal, ease);
    stack.rotation.set(
      tilt - spread * 0.11,
      angle + 0.058 * Math.sin(time * 0.53),
      0,
      "XYZ",
    );
    stack.position.y = Math.sin(time * 1.18) * 0.056;
    stack.children.forEach((plate, index) => {
      plate.position.y = (index - 1) * (0.56 + 0.73 * spread);
      const power = step < 0 ? 1 : 2 - index === step ? 1.33 : 0.36;
      const level = plate.material.uniforms.power;
      level.value = MathUtils.lerp(level.value, power, ease);
    });
    fibres.uniforms.clock.value = time;
    fibres.uniforms.spread.value = spread;
    fibres.uniforms.focusLayer.value = step < 0 ? -1 : 2 - step;
    renderer.render(scene, camera);
    if (!stopped) requestFrame();
  }
  function measure() {
    if (!canvas.clientWidth || !canvas.clientHeight) return;
    const w = canvas.clientWidth,
      h = canvas.clientHeight;
    const dpr = Math.min(
      devicePixelRatio,
      mobile.matches ? 1.5 : 1.8,
      Math.sqrt(1450000 / (w * h)),
    );
    renderer.setPixelRatio(dpr);
    renderer.setSize(w, h, false);
    camera.aspect = w / h;
    // Put the focal point above the controls, slightly left of the art centre.
    camera.setViewOffset(w, h, w * 0.02, h * 0.054, w, h);
    camera.updateProjectionMatrix();
    fibres.uniforms.pixels.value = canvas.height / 6.8;
    followScroll();
    requestFrame();
  }
  function followScroll() {
    if (stopped) {
      scroll = 0;
      return;
    }
    const rect = art.getBoundingClientRect();
    scroll = MathUtils.smoothstep(-rect.top / rect.height, -0.1, 0.35);
  }
  function syncMotion() {
    pause.setAttribute(
      "aria-label",
      stopped ? "Play animation" : "Pause animation",
    );
    pause.title = pause.getAttribute("aria-label");
    pause.classList.toggle("paused", stopped);
    dx = dy = 0;
    last = 0;
    followScroll();
    requestFrame();
  }
  function update() {
    const tracing = step >= 0;
    art.classList.toggle("tracing", tracing);
    caption.hidden = !tracing;
    if (tracing) {
      caption.querySelector("strong").textContent = descriptions[step][0];
      caption.querySelector("span").textContent = descriptions[step][1];
    }
    layers.setAttribute("aria-pressed", String(exploded || tracing));
    layers.querySelector("span").textContent = tracing
      ? "Exit trace"
      : exploded
        ? "Collapse"
        : "Layers";
    trace.querySelector("span").textContent = [
      "Trace request",
      "Next step",
      "Next step",
      "View 503",
    ][step + 1];
    requestFrame();
  }
  layers.addEventListener(
    "click",
    () => {
      exploded = step < 0 && !exploded;
      step = -1;
      update();
    },
    { signal },
  );
  trace.addEventListener(
    "click",
    () => {
      if (step === 2) {
        step = -1;
        exploded = false;
        update();
        document.querySelector("#omit").checked = false;
        const chat = document.querySelector('[data-id="2"]');
        chat.click();
        document.querySelector("#response").focus({ preventScroll: true });
        document.querySelector(".result").scrollIntoView({ block: "center" });
        return;
      }
      step++;
      rotation = dx = dy = 0;
      update();
    },
    { signal },
  );
  pause.addEventListener(
    "click",
    () => {
      stopped = !stopped;
      syncMotion();
    },
    { signal },
  );
  reduced.addEventListener(
    "change",
    () => {
      stopped = reduced.matches;
      syncMotion();
    },
    { signal },
  );
  handle.addEventListener(
    "pointerdown",
    (event) => {
      if (!event.isPrimary || event.button !== 0) return;
      handle.setPointerCapture(event.pointerId);
      drag = { x: event.clientX, rotation };
      moved = false;
      dx = dy = 0;
    },
    { signal },
  );
  handle.addEventListener(
    "pointermove",
    (event) => {
      if (!event.isPrimary) return;
      if (drag) {
        if (Math.abs(event.clientX - drag.x) > 4) moved = true;
        rotation =
          drag.rotation + ((event.clientX - drag.x) * 4) / handle.clientWidth;
        requestFrame();
      } else if (!stopped && event.pointerType === "mouse") {
        const box = handle.getBoundingClientRect();
        dx = (2 * (event.clientX - box.left)) / box.width - 1;
        dy = (2 * (event.clientY - box.top)) / box.height - 1;
      }
    },
    { signal },
  );
  handle.addEventListener(
    "lostpointercapture",
    () => {
      drag = null;
    },
    { signal },
  );
  handle.addEventListener(
    "pointerleave",
    () => {
      dx = dy = 0;
    },
    { signal },
  );
  handle.addEventListener(
    "click",
    (event) => {
      if (!moved || event.detail === 0) {
        rotation += Math.PI / 2;
        requestFrame();
      }
    },
    { signal },
  );
  handle.addEventListener(
    "keydown",
    (event) => {
      if (!["ArrowLeft", "ArrowRight", "Home"].includes(event.key)) return;
      event.preventDefault();
      rotation =
        event.key === "Home"
          ? 0
          : rotation + (event.key === "ArrowLeft" ? -0.4 : 0.4);
      requestFrame();
    },
    { signal },
  );

  const resize = new ResizeObserver(measure);
  const observe = new IntersectionObserver(([entry]) => {
    visible = entry.isIntersecting;
    if (visible) {
      last = 0;
      followScroll();
      requestFrame();
    }
  });
  function fallback() {
    if (!active) return;
    active = false;
    cancelAnimationFrame(frame);
    signals.abort();
    observe.disconnect();
    resize.disconnect();
    controls.hidden = caption.hidden = handle.hidden = true;
    art.classList.remove("interactive", "tracing");
    renderer.dispose();
  }
  canvas.addEventListener("webglcontextlost", fallback, { once: true });
  renderer.debug.onShaderError = fallback;
  document.addEventListener(
    "visibilitychange",
    () => {
      last = 0;
      requestFrame();
    },
    { signal },
  );
  window.addEventListener(
    "scroll",
    () => {
      if (visible) followScroll();
    },
    { passive: true, signal },
  );
  measure();
  // Reveal only after a successful first render; keep the static artwork underneath.
  visible = true;
  draw(performance.now());
  if (!active || context.isContextLost()) {
    fallback();
    return;
  }
  art.classList.add("interactive");
  controls.hidden = handle.hidden = false;
  syncMotion();
  resize.observe(canvas);
  observe.observe(art);
}
