import {
  AdditiveBlending,
  BufferGeometry,
  Float32BufferAttribute,
  Group,
  LineSegments,
  Points,
  ShaderMaterial,
} from "three";

// Branch 0 enters the stack. Branches 1–3 leave it. All ribbons, motes
// and pulses share a curve so changing the layer spacing moves them together.
const vertexShader = `
uniform float clock;
uniform float spread;
uniform float focusLayer;
uniform float pixels;
varying vec3 tint;
varying float strength;
attribute vec2 detail;
void main(){
  float branch=position.x;
  float phase=position.y;
  float t=position.z;
  float strand=detail.x;
  float seed=detail.y;
  bool inputLine=branch<.5;
  float direction=inputLine?-1.:1.;
  float side=inputLine?0.:2.-branch;
  #ifdef PACKETS
    t=fract(t+clock*(.116+.068*seed));
    if(inputLine)t=1.-t;
  #endif
  float u=t*4.5;
  float twist=t*6.+phase+side*.5+.16*sin(clock*.44+side);
  float radius=(.055+t*(inputLine?1.06:.76))*strand;
  float fork=side*(.42+spread*.60+1.44*smoothstep(.06,.86,t));
  float ripple=.43*sin(t*6.1+side*.5+clock*.36)*t;
  vec3 p=vec3(direction*(u+.48),fork+ripple+radius*sin(twist),radius*cos(twist)-.34);
  p.y+=inputLine?-.52*sin(t*4.8):.08;
  float middle=step(1.5,branch)*step(branch,2.5);
  tint=mix(vec3(.18,1.,.72),vec3(.39,.79,1.),middle);
  if(branch>2.5)tint=vec3(.32,.54,1.);
  if(inputLine)tint=vec3(.46,.91,.83);
  float fade=1.-smoothstep(.59,1.,t);
  float focus=focusLayer<0.||inputLine||abs(3.-branch-focusLayer)<.1?1.:.12;
  strength=(.095+.1*seed)*fade*focus;
  #ifdef DUST
    strength=(.34+.53*seed)*fade*focus;
    gl_PointSize=max(1.,pixels*(.006+.017*seed));
  #endif
  #ifdef PACKETS
    strength=fade*focus;
    gl_PointSize=pixels*(.096+.16*seed);
  #endif
  gl_Position=projectionMatrix*modelViewMatrix*vec4(p,1.);
}`;
const fragmentShader = `
varying vec3 tint;
varying float strength;
void main(){
  vec3 color=tint;
  float opacity=strength;
  #ifdef PACKETS
    float dist=length(gl_PointCoord-.5)*2.;
    color=mix(tint,vec3(1.),1.-smoothstep(.03,.19,dist));
    opacity*=.5*exp(-dist*4.7)+1.-smoothstep(.11,.25,dist);
  #endif
  gl_FragColor=vec4(color,opacity);
}`;

export function createFibres(compact) {
  const group = new Group();
  const uniforms = {
    clock: { value: 0 },
    spread: { value: 0 },
    focusLayer: { value: -1 },
    pixels: { value: 1 },
  };
  let seed = 197;
  function random() {
    seed = (seed * 16807) % 2147483647;
    return seed / 2147483647;
  }
  for (const kind of ["STRANDS", "DUST", "PACKETS"]) {
    const positions = [],
      details = [];
    for (let branch = 0; branch < 4; branch++) {
      const count =
        kind === "STRANDS"
          ? compact
            ? 32
            : 54
          : kind === "DUST"
            ? compact
              ? 600
              : 1450
            : 12;
      for (let j = 0; j < count; j++) {
        const phase = (j * 2 * Math.PI) / count;
        const radius =
          kind === "DUST"
            ? random() * 1.8
            : 0.75 + 0.26 * Math.sin(phase * 2.5);
        const variation = random();
        function vertex(t) {
          positions.push(branch, phase, t);
          details.push(radius, variation);
        }
        if (kind === "STRANDS") {
          const steps = compact ? 44 : 68;
          for (let k = 0; k < steps; k++) {
            vertex(k / steps);
            vertex((k + 1) / steps);
          }
        } else vertex(random());
      }
    }
    const geometry = new BufferGeometry();
    geometry.setAttribute("position", new Float32BufferAttribute(positions, 3));
    geometry.setAttribute("detail", new Float32BufferAttribute(details, 2));
    const material = new ShaderMaterial({
      defines: { [kind]: 1 },
      uniforms,
      vertexShader,
      fragmentShader,
      blending: AdditiveBlending,
      transparent: true,
      depthWrite: false,
    });
    const object =
      kind === "STRANDS"
        ? new LineSegments(geometry, material)
        : new Points(geometry, material);
    object.frustumCulled = false;
    group.add(object);
  }
  return { group, uniforms };
}
