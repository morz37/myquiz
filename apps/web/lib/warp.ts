"use client";

// Geometric warp effects for the selfie camera (Photo Booth-style funhouse
// distortions). Colour is never modified; only the image geometry is warped.
// Rendering runs on WebGL so the live preview stays smooth and the chosen
// effect is baked into the uploaded avatar.

export type WarpEffect = {
  name: string;
  mode: number;
  strength: number;
};

// Effect catalogue (fragment-shader branches in MODES below). Strengths are
// picked per capture from the min/max range so repeated selfies differ.
const EFFECTS: { name: string; mode: number; min: number; max: number }[] = [
  { name: "Воронка", mode: 1, min: 0.9, max: 1.7 },
  { name: "Рыбий глаз", mode: 2, min: 0.4, max: 0.7 },
  { name: "Сжатие", mode: 3, min: 0.4, max: 0.7 },
  { name: "Волна", mode: 4, min: 1.0, max: 2.2 },
  { name: "Рябь", mode: 5, min: 1.0, max: 2.2 },
  { name: "Спираль", mode: 6, min: 0.6, max: 1.1 },
];

// randomEffect picks one distortion with a random strength in its range.
export function randomEffect(prevName?: string): WarpEffect {
  let pick = EFFECTS[Math.floor(Math.random() * EFFECTS.length)];
  // Avoid repeating the previous effect back-to-back when possible.
  if (EFFECTS.length > 1 && pick.name === prevName) {
    pick = EFFECTS[(EFFECTS.indexOf(pick) + 1) % EFFECTS.length];
  }
  const strength = pick.min + Math.random() * (pick.max - pick.min);
  return { name: pick.name, mode: pick.mode, strength };
}

const VERT = `
attribute vec2 a_pos;
varying vec2 v_uv;
void main() {
  v_uv = a_pos * 0.5 + 0.5;
  gl_Position = vec4(a_pos, 0.0, 1.0);
}`;

const FRAG = `
precision highp float;
varying vec2 v_uv;
uniform sampler2D u_tex;
uniform vec2 u_crop;
uniform int u_mode;
uniform float u_strength;

void main() {
  vec2 uv = (v_uv - 0.5) * u_crop + 0.5;
  vec2 c = vec2(0.5);
  vec2 p = uv - c;
  float r = length(p);
  vec2 s = uv;

  if (u_mode == 1) {
    // Twirl
    float t = max(0.0, 1.0 - r / 0.6);
    float a = u_strength * t * t;
    float ca = cos(a), sa = sin(a);
    s = c + mat2(ca, -sa, sa, ca) * p;
  } else if (u_mode == 2) {
    // Bulge / fish-eye (magnify centre)
    s = c + p * (1.0 - u_strength * (1.0 - r * r));
  } else if (u_mode == 3) {
    // Pinch / squeeze
    s = c + p * (1.0 + u_strength * (1.0 - r * r));
  } else if (u_mode == 4) {
    // Horizontal wave
    s = uv + vec2(sin(uv.y * 12.0 + 1.5) * 0.02 * u_strength, 0.0);
  } else if (u_mode == 5) {
    // Vertical ripple
    s = uv + vec2(0.0, sin(uv.x * 12.0) * 0.02 * u_strength);
  } else if (u_mode == 6) {
    // Spiral
    float a = u_strength * r * 3.0;
    float ca = cos(a), sa = sin(a);
    s = c + mat2(ca, -sa, sa, ca) * p * (1.0 + 0.15 * u_strength);
  }

  gl_FragColor = texture2D(u_tex, clamp(s, 0.0, 1.0));
}`;

export type Warper = {
  setEffect: (effect: WarpEffect) => void;
  // render draws the current video frame through the active effect.
  render: (video: HTMLVideoElement) => void;
  dispose: () => void;
};

function compile(gl: WebGLRenderingContext, type: number, src: string): WebGLShader | null {
  const sh = gl.createShader(type);
  if (!sh) return null;
  gl.shaderSource(sh, src);
  gl.compileShader(sh);
  if (!gl.getShaderParameter(sh, gl.COMPILE_STATUS)) {
    gl.deleteShader(sh);
    return null;
  }
  return sh;
}

// createWarper builds a WebGL pipeline bound to the given canvas. It returns
// null when WebGL is unavailable so callers can fall back to a plain capture.
export function createWarper(canvas: HTMLCanvasElement): Warper | null {
  const gl = canvas.getContext("webgl", {
    preserveDrawingBuffer: true,
    premultipliedAlpha: false,
    antialias: true,
  });
  if (!gl) return null;

  const vs = compile(gl, gl.VERTEX_SHADER, VERT);
  const fs = compile(gl, gl.FRAGMENT_SHADER, FRAG);
  if (!vs || !fs) return null;
  const program = gl.createProgram();
  if (!program) return null;
  gl.attachShader(program, vs);
  gl.attachShader(program, fs);
  gl.linkProgram(program);
  if (!gl.getProgramParameter(program, gl.LINK_STATUS)) return null;
  gl.useProgram(program);

  const buffer = gl.createBuffer();
  gl.bindBuffer(gl.ARRAY_BUFFER, buffer);
  gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 1, -1, -1, 1, 1, 1]), gl.STATIC_DRAW);
  const aPos = gl.getAttribLocation(program, "a_pos");
  gl.enableVertexAttribArray(aPos);
  gl.vertexAttribPointer(aPos, 2, gl.FLOAT, false, 0, 0);

  const texture = gl.createTexture();
  gl.bindTexture(gl.TEXTURE_2D, texture);
  gl.pixelStorei(gl.UNPACK_FLIP_Y_WEBGL, 1);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR);

  const uTex = gl.getUniformLocation(program, "u_tex");
  const uCrop = gl.getUniformLocation(program, "u_crop");
  const uMode = gl.getUniformLocation(program, "u_mode");
  const uStrength = gl.getUniformLocation(program, "u_strength");
  gl.uniform1i(uTex, 0);

  let mode = 1;
  let strength = 1;

  return {
    setEffect(effect: WarpEffect) {
      mode = effect.mode;
      strength = effect.strength;
    },
    render(video: HTMLVideoElement) {
      if (!video.videoWidth || !video.videoHeight || video.readyState < 2) return;

      // Center square crop of the (possibly non-square) camera frame.
      const vw = video.videoWidth;
      const vh = video.videoHeight;
      const cropX = vw >= vh ? vh / vw : 1;
      const cropY = vw >= vh ? 1 : vw / vh;

      gl.viewport(0, 0, canvas.width, canvas.height);
      gl.bindTexture(gl.TEXTURE_2D, texture);
      gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, video);
      gl.uniform2f(uCrop, cropX, cropY);
      gl.uniform1i(uMode, mode);
      gl.uniform1f(uStrength, strength);
      gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);
    },
    dispose() {
      gl.deleteTexture(texture);
      gl.deleteBuffer(buffer);
      gl.deleteProgram(program);
      gl.deleteShader(vs);
      gl.deleteShader(fs);
    },
  };
}
