import { cp, mkdir, readdir } from "node:fs/promises";
import { join } from "node:path";

const root = new URL("..", import.meta.url).pathname.replace(/^\/(.:\/)/, "$1");
const source = join(root, "node_modules");
const target = join(root, "web", "static", "vendor");

await mkdir(target, { recursive: true });
const robotoFiles = await readdir(join(source, "@fontsource", "roboto", "files"));
await mkdir(join(root,"web","static","css","files"), { recursive: true });
await Promise.all([
  cp(join(root,"web","assets","audio"), join(root,"web","static","audio"), { recursive: true }),
  cp(join(source, "alpinejs", "dist", "cdn.min.js"), join(target, "alpine.min.js")),
  cp(join(source, "sweetalert2", "dist", "sweetalert2.all.min.js"), join(target, "sweetalert2.all.min.js")),
  cp(join(source, "sweetalert2", "dist", "sweetalert2.min.css"), join(target, "sweetalert2.min.css")),
  cp(join(source, "@fortawesome", "fontawesome-free", "css", "all.min.css"), join(target, "fontawesome", "css", "all.min.css"), { recursive: true }),
  cp(join(source, "@fortawesome", "fontawesome-free", "webfonts"), join(target, "fontawesome", "webfonts"), { recursive: true }),
  cp(join(source, "@fontsource", "roboto", "400.css"), join(target, "roboto", "400.css")),
  cp(join(source, "@fontsource", "roboto", "500.css"), join(target, "roboto", "500.css")),
  cp(join(source, "@fontsource", "roboto", "700.css"), join(target, "roboto", "700.css")),
  cp(join(root,"web","assets","js","app.js"), join(root,"web","static","js","app.js")),
  cp(join(root,"web","assets","js","audit.js"), join(root,"web","static","js","audit.js")),
  cp(join(root,"web","assets","js","settings.js"), join(root,"web","static","js","settings.js")),
  cp(join(root,"web","assets","js","admin.js"), join(root,"web","static","js","admin.js")),
  cp(join(root,"web","assets","js","announcements.js"), join(root,"web","static","js","announcements.js")),
  cp(join(root,"web","assets","js","bookmarks.js"), join(root,"web","static","js","bookmarks.js")),
  cp(join(root,"web","assets","js","chat-groups.js"), join(root,"web","static","js","chat-groups.js")),
  cp(join(root,"web","assets","js","chat.js"), join(root,"web","static","js","chat.js")),
  ...robotoFiles.filter(name => /-(400|500|700)-normal\.woff2?$/.test(name)).map(name => cp(join(source,"@fontsource","roboto","files",name),join(root,"web","static","css","files",name)))
]);

