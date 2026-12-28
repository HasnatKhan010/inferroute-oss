# Project page

The public page runs entirely in the browser. Its request trace uses the existing
API explorer examples. It never sends a prompt or requires provider credentials.

From the repository root, use Node.js 24 and npm to build the 3D module.

```sh
npm --prefix tools/site ci --ignore-scripts
npm --prefix tools/site run build
python -m http.server 8080 --bind 127.0.0.1 --directory site
```

Open [the local page](http://127.0.0.1:8080/). Rebuild after editing the renderer.
Only the contents of `site/` are deployed. The Pages workflow builds the module
on pull requests and publishes from main. Keep the generated bundle out of Git.

## Check the scene

- Drag the processor horizontally or focus it and use Left, Right and Home.
  On a phone, swiping vertically over the processor should scroll the page.
- Toggle **Layers**, then walk through **Trace request**. **View 503** should
  show the example response with a valid model field in the request.
- Enable reduced motion and reload. The scene should start paused, with
  manual rotation and layer controls available.
- Disable WebGL and reload. The static illustration and API explorer should
  remain usable, with no 3D controls.
