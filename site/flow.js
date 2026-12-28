// Keep a static first frame on data-saving devices and if WebGL fails.
(() => {
  const canvas = document.getElementById("flow");
  const ctx = canvas.getContext("2d");
  if (!ctx) return;
  const TAU = Math.PI * 2;
  function paint() {
    const scale =
      (Math.min(2, window.devicePixelRatio || 1) * canvas.clientWidth) / 1000;
    if (!scale) return;
    canvas.width = Math.ceil(1000 * scale);
    canvas.height = Math.ceil(680 * scale);
    ctx.setTransform(scale, 0, 0, scale, 0, 0);
    let seed = 871;
    function rand() {
      seed = (seed * 16807) % 2147483647;
      return seed / 2147483647;
    }
    // Each bundle has a changing cross section and a common vanishing point.
    function path(x, branch, phase, radius) {
      const t = Math.abs(x - 480) / (branch === 0 ? 480 : 520);
      const offset = phase + t * 5.5;
      if (branch === 0)
        return (
          340 +
          75 * Math.sin(t * 5 - 0.1) * t -
          55 * t +
          radius * (16 + 117 * t) * Math.sin(offset)
        );
      const direction = branch - 2;
      const fork =
        direction *
        (60 * t + (181 * (1 - Math.cos(Math.min(1, t * 1.32) * Math.PI))) / 2);
      const bend = Math.sin(t * 6 + direction * 0.7) * t * 46;
      return (
        340 +
        fork +
        bend +
        radius * (10 + 56 * t) * Math.sin(offset + direction * 0.75)
      );
    }
    for (const branch of [0, 1, 2, 3]) {
      const color = ["94,241,205", "99,238,188", "125,247,238", "95,164,255"][
        branch
      ];
      const incoming = branch === 0;
      const start = incoming ? 0 : 480,
        end = incoming ? 480 : 1000;
      const ink = ctx.createLinearGradient(start, 0, end, 0);
      ink.addColorStop(0, "rgba(" + color + "," + (incoming ? "0" : "1") + ")");
      ink.addColorStop(0.37, "rgba(" + color + ",.95)");
      ink.addColorStop(
        1,
        "rgba(" + color + "," + (incoming ? "1" : ".14") + ")",
      );
      ctx.strokeStyle = ink;
      const count = incoming ? 98 : 58;
      for (let n = 0; n < count; n++) {
        const phase = (TAU * n) / count,
          radius = 0.74 + 0.26 * Math.sin(phase * 2.5);
        ctx.globalAlpha = 0.19 + rand() * 0.5;
        ctx.lineWidth = rand() * 0.75 + 0.35;
        ctx.beginPath();
        for (let x = start; x <= end; x += 4)
          ctx.lineTo(x, path(x, branch, phase, radius));
        ctx.stroke();
      }
      for (let j = 0; j < 1700; j++) {
        const x = start + rand() * (end - start),
          phase = rand() * TAU;
        const y = path(x, branch, phase, rand() * 1.9) + (rand() - 0.5) * 24;
        ctx.fillStyle = "rgb(" + color + ")";
        ctx.globalAlpha = rand() * 0.85 * Math.min(1, x / 175);
        const size = 0.5 + rand() * 1.55;
        ctx.fillRect(x, y, size, size);
      }
      for (let j = 0; j < 4; j++) {
        const x = 480 + (incoming ? -1 : 1) * (176 + j * 64 + rand() * 43);
        const y = path(x, branch, (TAU * j) / 5, 0.85);
        ctx.globalAlpha = 1;
        const flare = ctx.createRadialGradient(x, y, 0, x, y, 11);
        flare.addColorStop(0, "#f5ffff");
        flare.addColorStop(0.18, "rgba(" + color + ",.76)");
        flare.addColorStop(1, "rgba(" + color + ",0)");
        ctx.fillStyle = flare;
        ctx.fillRect(x - 18, y - 18, 36, 36);
        ctx.fillStyle = "#efffff";
        ctx.beginPath();
        ctx.arc(x, y, 1.8, 0, TAU);
        ctx.fill();
      }
    }
  }
  new ResizeObserver(paint).observe(canvas);
  if (navigator.connection?.saveData || !window.IntersectionObserver) return;
  const scene = document.getElementById("scene");
  const context = scene.getContext("webgl2", {
    alpha: true,
    antialias: true,
    powerPreference: "low-power",
  });
  if (!context) return;
  import("./gateway.min.js")
    .then((module) => module.mount(scene, context))
    .catch(() => {
      // Leave the original projection and all page content usable.
      scene.remove();
    });
})();
