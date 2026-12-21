import { useEffect, useRef } from 'react';

const VERTEX = `
attribute vec2 a_pos;
void main() { gl_Position = vec4(a_pos, 0.0, 1.0); }
`;

const FRAGMENT = `
precision highp float;

uniform vec2  u_resolution;
uniform float u_time;
uniform vec3  u_color;
uniform float u_cell;
uniform float u_dpr;
uniform float u_scale;
uniform float u_low;
uniform float u_high;
uniform float u_alpha;

float hash(vec2 p) {
  return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453123);
}

float valueNoise(vec2 p) {
  vec2 i = floor(p);
  vec2 f = fract(p);
  vec2 u = f * f * (3.0 - 2.0 * f);
  return mix(
    mix(hash(i), hash(i + vec2(1.0, 0.0)), u.x),
    mix(hash(i + vec2(0.0, 1.0)), hash(i + vec2(1.0, 1.0)), u.x),
    u.y
  );
}

float fbm(vec2 p) {
  float total = 0.0;
  float amp = 0.5;
  for (int i = 0; i < 4; i++) {
    total += valueNoise(p) * amp;
    p *= 2.0;
    amp *= 0.5;
  }
  return total;
}

float bayer2(vec2 a) {
  a = floor(a);
  return fract(a.x / 2.0 + a.y * a.y * 0.75);
}
float bayer4(vec2 a) { return bayer2(0.5 * a) * 0.25 + bayer2(a); }
float bayer8(vec2 a) { return bayer4(0.5 * a) * 0.25 + bayer2(a); }

void main() {
  vec2 uv = gl_FragCoord.xy / u_resolution;
  float aspect = u_resolution.x / u_resolution.y;

  vec2 p = vec2(uv.x * aspect, uv.y) * u_scale;
  p.x += u_time * 0.045;

  // Domain-warped FBM for organic drifting ribbon shapes.
  vec2 q = vec2(fbm(p), fbm(p + vec2(5.2, 1.3)));
  float field = fbm(p + 1.9 * q + vec2(0.0, u_time * 0.012));

  float v = smoothstep(u_low, u_high, field);
  float band = 1.0 - smoothstep(0.10, 0.62, abs(uv.y - 0.48));
  v *= band * band;

  if (v <= 0.001) discard;

  vec2 cell = gl_FragCoord.xy / (u_cell * u_dpr);
  if (v < bayer8(cell)) discard;

  gl_FragColor = vec4(u_color * u_alpha, u_alpha);
}
`;

function compile(gl: WebGLRenderingContext, type: number, source: string) {
  const shader = gl.createShader(type);
  if (!shader) return null;
  gl.shaderSource(shader, source);
  gl.compileShader(shader);
  if (!gl.getShaderParameter(shader, gl.COMPILE_STATUS)) {
    gl.deleteShader(shader);
    return null;
  }
  return shader;
}

const COLOR: [number, number, number] = [0x29 / 255, 0x6f / 255, 0xf0 / 255];

function init(canvas: HTMLCanvasElement, alpha: number): (() => void) | null {
  const gl = canvas.getContext('webgl', {
    alpha: true,
    antialias: false,
    premultipliedAlpha: true,
  });
  if (!gl || gl.isContextLost()) return null;

  const vertex = compile(gl, gl.VERTEX_SHADER, VERTEX);
  const fragment = compile(gl, gl.FRAGMENT_SHADER, FRAGMENT);
  const program = gl.createProgram();
  if (!(vertex && fragment && program)) return null;

  gl.attachShader(program, vertex);
  gl.attachShader(program, fragment);
  gl.linkProgram(program);
  if (!gl.getProgramParameter(program, gl.LINK_STATUS)) return null;
  gl.useProgram(program);

  const buffer = gl.createBuffer();
  gl.bindBuffer(gl.ARRAY_BUFFER, buffer);
  gl.bufferData(
    gl.ARRAY_BUFFER,
    new Float32Array([-1, -1, 1, -1, -1, 1, -1, 1, 1, -1, 1, 1]),
    gl.STATIC_DRAW
  );
  const pos = gl.getAttribLocation(program, 'a_pos');
  gl.enableVertexAttribArray(pos);
  gl.vertexAttribPointer(pos, 2, gl.FLOAT, false, 0, 0);

  gl.enable(gl.BLEND);
  gl.blendFunc(gl.ONE, gl.ONE_MINUS_SRC_ALPHA);

  const uniform = (n: string) => gl.getUniformLocation(program, n);
  const uResolution = uniform('u_resolution');
  const uTime = uniform('u_time');
  const dpr = Math.min(2, window.devicePixelRatio || 1);

  gl.uniform3fv(uniform('u_color'), COLOR);
  gl.uniform1f(uniform('u_alpha'), alpha);
  gl.uniform1f(uniform('u_cell'), 2.2);
  gl.uniform1f(uniform('u_scale'), 2.4);
  gl.uniform1f(uniform('u_low'), 0.50);
  gl.uniform1f(uniform('u_high'), 0.72);
  gl.uniform1f(uniform('u_dpr'), dpr);

  const resize = () => {
    const w = Math.floor(canvas.clientWidth * dpr);
    const h = Math.floor(canvas.clientHeight * dpr);
    if (w <= 0 || h <= 0) return false;
    if (canvas.width !== w || canvas.height !== h) {
      canvas.width = w;
      canvas.height = h;
    }
    gl.viewport(0, 0, w, h);
    gl.uniform2f(uResolution, w, h);
    return true;
  };

  const reduced = window.matchMedia('(prefers-reduced-motion: reduce)');
  const observer = new ResizeObserver(() => resize());
  observer.observe(canvas);

  let lost = false;
  const onLost = (e: Event) => { e.preventDefault(); lost = true; };
  const onRestored = () => { lost = false; };
  canvas.addEventListener('webglcontextlost', onLost);
  canvas.addEventListener('webglcontextrestored', onRestored);

  let frame = 0;
  const startedAt = performance.now();
  const draw = () => {
    frame = requestAnimationFrame(draw);
    if (lost || !resize()) return;
    gl.uniform1f(uTime, reduced.matches ? 0 : (performance.now() - startedAt) / 1000);
    gl.clearColor(0, 0, 0, 0);
    gl.clear(gl.COLOR_BUFFER_BIT);
    gl.drawArrays(gl.TRIANGLES, 0, 6);
  };
  draw();

  return () => {
    cancelAnimationFrame(frame);
    observer.disconnect();
    canvas.removeEventListener('webglcontextlost', onLost);
    canvas.removeEventListener('webglcontextrestored', onRestored);
    gl.deleteProgram(program);
    gl.deleteShader(vertex);
    gl.deleteShader(fragment);
    gl.deleteBuffer(buffer);
    setTimeout(() => {
      if (!canvas.isConnected) {
        gl.getExtension('WEBGL_lose_context')?.loseContext();
      }
    }, 0);
  };
}

export function ShaderBackdrop({
  className = 'pointer-events-none absolute inset-x-0 top-0 h-[620px] w-full',
  alpha = 0.5,
}: {
  className?: string;
  alpha?: number;
}) {
  const ref = useRef<HTMLCanvasElement>(null);

  useEffect(() => {
    const canvas = ref.current;
    if (!canvas) return;
    let disposed = false;
    let attempts = 0;
    let teardown: (() => void) | null = null;
    let frame = 0;

    const start = () => {
      if (disposed) return;
      teardown = init(canvas, alpha);
      if (teardown) return;
      if (attempts < 40) {
        attempts += 1;
        frame = requestAnimationFrame(start);
      }
    };
    start();

    return () => {
      disposed = true;
      cancelAnimationFrame(frame);
      teardown?.();
    };
  }, [alpha]);

  return <canvas aria-hidden="true" className={className} ref={ref} />;
}
