import {
  BufferGeometry,
  Float32BufferAttribute,
  Group,
  Mesh,
  ShaderMaterial,
  CanvasTexture,
  LinearFilter,
} from "three";

const half = 1.36;
const radius = 0.22;
const samples = 15;

// Sweep the same rounded-square outline through a recessed side, polished
// shoulders and a flat face. A shared indexed mesh serves all three boards.
function boardGeometry() {
  const positions = [],
    normals = [],
    indices = [];
  const stride = 4 * (samples + 1);
  function ring(outer, y, tilt) {
    const start = positions.length / 3;
    for (let corner = 0; corner < 4; corner++) {
      const cx = (corner === 0 || corner === 3 ? 1 : -1) * (half - radius);
      const cz = (corner < 2 ? 1 : -1) * (half - radius);
      for (let j = 0; j <= samples; j++) {
        const a = ((corner + j / samples) * Math.PI) / 2;
        const x = Math.cos(a),
          z = Math.sin(a);
        positions.push(cx + x * (radius + outer), y, cz + z * (radius + outer));
        normals.push(x * Math.cos(tilt), Math.sin(tilt), z * Math.cos(tilt));
      }
    }
    if (start > 0)
      for (let j = 0; j < stride; j++) {
        const a = start + j,
          b = start + ((j + 1) % stride);
        indices.push(a - stride, a, b, b, b - stride, a - stride);
      }
  }
  for (let k = -5; k <= 0; k++) {
    const angle = (k * Math.PI) / 10;
    ring(
      0.058 * (Math.cos(angle) - 1),
      -0.155 + 0.058 * Math.sin(angle),
      angle,
    );
  }
  for (let k = 0; k <= 5; k++) {
    const angle = (k * Math.PI) / 10;
    ring(0.058 * (Math.cos(angle) - 1), 0.155 + 0.058 * Math.sin(angle), angle);
  }
  const last = positions.length / 3 - stride;
  for (let i = 1; i < stride - 1; i++) {
    indices.push(last, last + i + 1, last + i, 0, i, i + 1);
  }
  const geometry = new BufferGeometry();
  geometry.setAttribute("position", new Float32BufferAttribute(positions, 3));
  geometry.setAttribute("normal", new Float32BufferAttribute(normals, 3));
  geometry.setIndex(indices);
  return geometry;
}

// Etched traces, contact pads and the InferRoute mark are an emission mask.
// Lighting and reflections are evaluated in view space as the assembly turns.
function etching(logo) {
  const canvas = document.createElement("canvas");
  canvas.width = canvas.height = 768;
  const pen = canvas.getContext("2d");
  pen.scale(3, 3);
  pen.translate(128, 128);
  pen.lineJoin = "round";
  pen.lineCap = "round";
  function outline(size, alpha, width) {
    pen.strokeStyle = "rgba(255,255,255," + alpha + ")";
    pen.lineWidth = width;
    pen.beginPath();
    pen.roundRect(-size, -size, size * 2, size * 2, Math.max(5, size * 0.13));
    pen.stroke();
  }
  outline(119, 0.68, 0.8);
  outline(116, 0.27, 0.55);
  outline(108, 0.24, 0.55);
  pen.fillStyle = "rgba(255,255,255,.23)";
  for (let x = -99; x <= 99; x += 6)
    for (let y = -99; y <= 99; y += 6) pen.fillRect(x, y, 0.75, 0.75);
  for (let i = 0; i < 4; i++) {
    pen.rotate(Math.PI / 2);
    for (let x = -87; x < 90; x += 3) {
      pen.fillStyle = x % 12 ? "#42655b" : "#c0ffeb";
      pen.fillRect(x, -115, 0.8, x % 12 ? 3 : 5);
    }
    for (let node = 0; node < 8; node++) {
      const x = -84 + node * 5;
      pen.beginPath();
      pen.moveTo(x, -105);
      pen.lineTo(x, -77 - node * 2);
      pen.lineTo(x + 12, -65 - node * 2);
      pen.lineTo(x + 12, -57 - node);
      pen.lineWidth = 0.7;
      pen.strokeStyle = "#395650";
      pen.stroke();
      pen.beginPath();
      pen.arc(x + 12, -57 - node, 1.3, 0, Math.PI * 2);
      pen.fillStyle = "#a6e6d4";
      pen.fill();
    }
    pen.beginPath();
    pen.arc(-103, -103, 2.6, 0, Math.PI * 2);
    pen.fillStyle = "#aefff0";
    pen.fill();
  }
  pen.strokeStyle = "white";
  if (logo) {
    pen.lineWidth = 13;
    pen.shadowBlur = 26;
    pen.shadowColor = "#73fff3";
    pen.beginPath();
    pen.moveTo(-53, 0);
    pen.lineTo(51, 0);
    for (const sign of [-1, 1]) {
      pen.moveTo(-24, 0);
      pen.lineTo(11, sign * 36);
      pen.lineTo(51, sign * 36);
    }
    pen.stroke();
  } else {
    for (const size of [36, 42, 52, 60]) outline(size, 0.84, 1);
    pen.fillStyle = "#81ffe0";
    pen.fillRect(-29, -29, 58, 58);
  }
  const texture = new CanvasTexture(canvas);
  texture.magFilter = LinearFilter;
  return texture;
}

const vertexShader = `
varying vec3 localPoint;
varying vec3 facing;
varying vec3 eye;
void main(){
  localPoint=position;
  facing=normalMatrix*normal;
  vec4 p=modelViewMatrix*vec4(position,1.);
  eye=-p.xyz;
  gl_Position=projectionMatrix*p;
}`;

// Studio strips reflected in the bevels. Positions on the front and side
// faces are independent of the camera, so engraved detail stays registered.
const fragmentShader = `
uniform sampler2D pattern;
uniform float power;
uniform float layer;
varying vec3 localPoint;
varying vec3 facing;
varying vec3 eye;
float band(float t,float center,float width){
  return 1.-smoothstep(width*.45,width,abs(t-center));
}
void main(){
  vec3 n=normalize(facing),v=normalize(eye);
  vec3 r=reflect(-v,n);
  vec3 p=localPoint;
  vec3 aqua=vec3(.29,1.,.82);
  float h=p.y;
  float edge=pow(1.-max(0.,dot(n,v)),3.);
  float strip=dot(r,normalize(vec3(.89,.16,.41)));
  float light=band(strip,.77,.15)+band(strip,-.32,.22)*.55+band(strip,.09,.11)*.8;
  float gloss=band(strip,.88,.025)+band(strip,-.46,.04);
  float sheen=.5+.5*sin(r.x*5.+r.y*2.);
  float coord=abs(p.x)>abs(p.z)?p.z:p.x;
  float corner=smoothstep(1.10,1.34,abs(coord));
  vec3 glass=mix(vec3(.018,.049,.071),vec3(.02,.155,.155),sheen);
  glass+=vec3(.22,.48,.49)*(edge+light*.51+gloss*.9);
  glass+=aqua*corner*(.26+.24*sin(coord*87.+h*3.));
  glass+=vec3(.26,.82,.77)*band(abs(h),.176,.012);
  glass+=vec3(.13,.34,.35)*band(h,.115,.008);
  glass+=vec3(.4,.76,.81)*band(h,-.139,.006);
  float led=band(h,-.075,.032);
  glass+=aqua*(.43*exp(-abs(h+.075)*14.)+led*.85)*power;
  glass+=vec3(.7,.9,1.)*band(h,-.075,.015)*power;
  float pins=step(.54,fract((coord+.06)*19.))*band(h,.046,.053);
  glass+=vec3(.16,.27,.3)*pins*(1.-corner)*smoothstep(.18,.32,abs(coord));
  glass+=aqua*band(h,.04,.016)*band(abs(coord),.096,.043)*power;
  float face=smoothstep(.207,.213,abs(h));
  vec2 uv=vec2(p.x,-p.z)/2.72+.5;
  vec4 ink=texture2D(pattern,uv);
  vec3 surface=mix(vec3(.033,.104,.122),vec3(.068,.26,.246),.5+.5*sin(dot(r,vec3(5.,3.,-6.))));
  surface+=vec3(.061,.13,.12)*band(dot(p.xz,vec2(.68,-.41))+.6*r.x,-.45,.65);
  float rim=max(abs(p.x),abs(p.z));
  surface+=aqua*(pow(rim/1.36,8.)*.11+light*.13);
  surface+=aqua*band(rim,1.298,.011)*.4;
  surface+=ink.a*ink.rgb*mix(vec3(.33,.94,.82),vec3(.95,1.,1.),smoothstep(.64,.94,ink.a))*(.52+.54*power);
  if(layer<1.5)surface*=.7;
  vec3 color=mix(glass,surface,face);
  color*=.59+.41*power;
  gl_FragColor=vec4(color,1.);
}`;

export function createProcessor() {
  const geometry = boardGeometry();
  const circuitry = etching(false);
  const mark = etching(true);
  const group = new Group();
  for (let layer = 0; layer < 3; layer++) {
    const material = new ShaderMaterial({
      uniforms: {
        pattern: { value: layer === 2 ? mark : circuitry },
        layer: { value: layer },
        power: { value: 1 },
      },
      vertexShader,
      fragmentShader,
    });
    group.add(new Mesh(geometry, material));
  }
  return group;
}
