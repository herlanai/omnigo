# Go controls in a browser

Build from the repository root with the Go toolchain used for the application.

```sh
mkdir -p build/wasm-counter
cp examples/wasm-counter/index.html "$(go env GOROOT)/lib/wasm/wasm_exec.js" build/wasm-counter/
GOOS=js GOARCH=wasm CGO_ENABLED=0 go build -o build/wasm-counter/counter.wasm ./examples/wasm-counter
```

Serve that directory over HTTP with the MIME type `application/wasm` for
`.wasm`. Keep the canvas CSS dimensions independent of its bitmap dimensions.
The standalone Go module runs inside the tab and needs no Go application server.
The separate `omni init --template browser` template uses OmniWeb and a Web frontend.

`browser.Run` takes ownership of the event listeners until its context ends.
It coalesces invalidation, respects animation and cursor deadlines, reuses the
RGBA buffer, and caps backing storage at 16 million pixels. The CPU draws the
controls. The WebGL 2 presenter uploads a texture and draws it using a full-screen
triangle. Canvas 2D is the fallback when WebGL 2 is unavailable. A trusted
application-supplied `FragmentShader` requires WebGL 2. For example, a grayscale
post-processing pass can use this GLSL ES 3.00 fragment.

```glsl
#version 300 es
precision highp float;
in vec2 uv;
uniform sampler2D frame;
out vec4 pixel;
void main() {
  vec4 source = texture(frame, uv);
  float gray = dot(source.rgb, vec3(.2126, .7152, .0722));
  pixel = vec4(vec3(gray), source.a);
}
```

The browser can provide missing glyphs via Canvas 2D. Keyboard input, single
pointer capture, wheel, composition, and plain clipboard events are wired.
Canvas controls do not yet expose a full DOM accessibility tree. The Chrome
smoke test exercised resizing, clicking, text and CJK input with WebGL 2 and
with the 2D fallback. Real IMEs, mobile browsers and other browsers require
separate testing. Applications own font and asset licensing.
